// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package directory implementa los dos roles del directorio distribuido de la DSM
// (ADR-004; specs US-011/US-070), con locks SEPARADOS por rol (pre-mortem):
//
//   - Home  = rol DUEÑO: guarda value + copyset de las páginas que este nodo posee,
//     con un lock por página (ownerLock). Sirve lecturas/escrituras locales.
//   - Manager = rol ANCLA (manager fijo, home = page mod N): rastrea quién es el
//     dueño actual de cada página, con un lock por página (anchorLock) que se
//     SOSTIENE durante todo el handoff de migración (commit atómico, owner último).
//
// REGLA de orden de locks: anchorLock(p) SIEMPRE antes que ownerLock(p). El dueño
// nunca contacta al ancla con su ownerLock tomado. Son mutexes DISTINTOS aunque
// ambos roles vivan en el mismo nodo (evita el auto-deadlock por lock fusionado).
//
// Plano de datos: no importa el plano de control (INV-1).
package directory

import (
	"sort"
	"sync"
)

// ───────────────────────── Home (rol DUEÑO) ─────────────────────────

type entry struct {
	mu      sync.Mutex
	value   int64
	copyset map[int]bool
	held    bool // true si este nodo es dueño de la página
}

// Home es el almacén del dueño: value + copyset de las páginas poseídas.
type Home struct {
	mu    sync.Mutex
	pages map[int]*entry
}

// NewHome crea un almacén de dueño vacío.
func NewHome() *Home { return &Home{pages: map[int]*entry{}} }

func (h *Home) ent(page int) *entry {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := h.pages[page]
	if e == nil {
		e = &entry{copyset: map[int]bool{}}
		h.pages[page] = e
	}
	return e
}

func (h *Home) invalidate(e *entry, except int, inv func(node int)) {
	for s := range e.copyset {
		if s != except {
			inv(s)
		}
	}
	e.copyset = map[int]bool{}
}

// Held indica si este nodo es dueño de la página (bajo ownerLock).
func (h *Home) Held(page int) bool {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.held
}

// Read (dueño): marca posesión, registra al lector en el copyset y devuelve el
// valor. Lo usa el ancla cuando es dueño y el dueño al servir un ShareReq.
func (h *Home) Read(page, reader int) int64 {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = true
	e.copyset[reader] = true
	return e.value
}

// Write (dueño): invalida el copyset (excepto writer) y fija el valor.
func (h *Home) Write(page, writer int, value int64, inv func(node int)) {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = true
	h.invalidate(e, writer, inv)
	e.value = value
}

// RMWAdd (dueño): suma atómica e invalida el copyset; devuelve el nuevo valor.
func (h *Home) RMWAdd(page, writer int, delta int64, inv func(node int)) int64 {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = true
	h.invalidate(e, writer, inv)
	e.value += delta
	return e.value
}

// TryRead sirve una lectura SOLO si este nodo es dueño (fast-path del dueño
// migrado). (valor, true) si es dueño; (0, false) si no (reencaminar al ancla).
func (h *Home) TryRead(page, reader int) (int64, bool) {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.held {
		return 0, false
	}
	e.copyset[reader] = true
	return e.value, true
}

// TryWrite escribe SOLO si este nodo es dueño. true si sirvió; false si no lo es.
func (h *Home) TryWrite(page, writer int, value int64, inv func(node int)) bool {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.held {
		return false
	}
	h.invalidate(e, writer, inv)
	e.value = value
	return true
}

// TryRMWAdd hace RMW SOLO si este nodo es dueño. (valor,true) o (0,false).
func (h *Home) TryRMWAdd(page, writer int, delta int64, inv func(node int)) (int64, bool) {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.held {
		return 0, false
	}
	h.invalidate(e, writer, inv)
	e.value += delta
	return e.value, true
}

// Take instala la propiedad de la página con value (nuevo dueño tras migración).
func (h *Home) Take(page int, value int64) {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = true
	e.value = value
	e.copyset = map[int]bool{}
}

// Release invalida el copyset, suelta la propiedad y devuelve el valor (lo usa el
// dueño al ceder la página en una migración).
func (h *Home) Release(page int, inv func(node int)) int64 {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	h.invalidate(e, -1, inv)
	e.held = false
	return e.value
}

// WriteOp describe una escritura atómica de página para WriteBatch.
type WriteOp struct {
	Page   int
	Writer int
	Value  int64
}

// WriteBatch escribe múltiples páginas de forma atómica (todas bajo ownerLock
// simultaneo, adquirido en orden ascendente de page para evitar deadlock).
// Devuelve el mapa sharer→páginas para que el llamador envíe BatchInvalidate.
// Los ownerLock SE MANTIENEN durante el envío de BatchInvalidate: el llamador
// debe invocar `inv` sincrónicamente antes de que WriteBatch retorne (via defer).
// US-016: reduce N mensajes Invalidate a 1 BatchInvalidate por sharer.
func (h *Home) WriteBatch(ops []WriteOp, inv func(sharer int, pages []int)) {
	// sort por page para adquirir locks en orden canónico (sin deadlock)
	sorted := make([]WriteOp, len(ops))
	copy(sorted, ops)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Page < sorted[j].Page })

	entries := make([]*entry, len(sorted))
	for i, op := range sorted {
		entries[i] = h.ent(op.Page)
		entries[i].mu.Lock()
	}
	defer func() {
		for _, e := range entries {
			e.mu.Unlock()
		}
	}()

	// collect sharer → []pages mientras los locks están tomados
	sharers := map[int][]int{}
	for i, op := range sorted {
		e := entries[i]
		e.held = true
		for s := range e.copyset {
			if s != op.Writer {
				sharers[s] = append(sharers[s], op.Page)
			}
		}
		e.copyset = map[int]bool{}
		e.value = op.Value
	}

	// enviar BatchInvalidate con locks aún sostenidos → coherencia garantizada
	for sharer, pages := range sharers {
		inv(sharer, pages)
	}
}

// ───────────────────────── Manager (rol ANCLA) ─────────────────────────

type mentry struct {
	mu    sync.Mutex
	owner int
}

// Manager rastrea al dueño actual de cada página que este nodo ancla.
type Manager struct {
	mu    sync.Mutex
	pages map[int]*mentry
}

// NewManager crea un manager vacío.
func NewManager() *Manager { return &Manager{pages: map[int]*mentry{}} }

func (mgr *Manager) ment(page, def int) *mentry {
	mgr.mu.Lock()
	defer mgr.mu.Unlock()
	e := mgr.pages[page]
	if e == nil {
		e = &mentry{owner: def}
		mgr.pages[page] = e
	}
	return e
}

// OwnerOf devuelve el dueño actual de la página (def si no se conocía aún).
func (mgr *Manager) OwnerOf(page, def int) int {
	e := mgr.ment(page, def)
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.owner
}

// With ejecuta fn bajo el anchorLock de la página, pasándole el dueño actual y
// fijando el dueño al valor devuelto (último paso del handoff). fn puede hacer
// E/S de red con el lock sostenido (REGLA: el handoff es atómico aquí); cualquier
// operación concurrente de la misma página espera en este lock y nunca observa un
// puntero de dueño a medio migrar.
func (mgr *Manager) With(page, def int, fn func(owner int) (int, error)) error {
	e := mgr.ment(page, def)
	e.mu.Lock()
	defer e.mu.Unlock()
	newOwner, err := fn(e.owner)
	if err != nil {
		return err
	}
	e.owner = newOwner
	return nil
}
