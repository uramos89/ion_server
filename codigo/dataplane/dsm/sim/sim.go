// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package sim es una SIMULACIÓN SOFTWARE (spike del Gate 0) del protocolo de
// coherencia DSM de ION Server (Ivy/MSI: Modified/Shared/Invalid + copyset).
//
// Qué valida: la CORRECTITUD del protocolo de coherencia bajo concurrencia
// (sin pérdida de actualizaciones, sin lecturas obsoletas) — el riesgo nuclear
// del proyecto (criterio C3 / FR-006 de la spec 001).
//
// Qué NO es: NO es el datapath real. La intercepción por EPT (FR-001), el
// transporte RDMA real y la latencia µs (FR-003/004, RNF-01) requieren el kernel
// modificado y el laboratorio, y quedan fuera de este sandbox (gate-driven).
// Aquí la "latencia" es un COSTE SIMULADO para razonar sobre localidad, no una
// medición de hardware.
//
// Trazabilidad: documentacion/pmo/specs/001-dsm-derisk-spike/ (FR-002/005/006).
package sim

import (
	"sync"
	"sync/atomic"
)

// State es el estado MSI de una página para un nodo/propietario.
type State int

const (
	Invalid State = iota
	Shared
	Modified
)

func (s State) String() string {
	switch s {
	case Shared:
		return "Shared"
	case Modified:
		return "Modified"
	default:
		return "Invalid"
	}
}

// Costes SIMULADOS (no medidos): solo para estimar el impacto de la localidad.
// RemoteAccessNs recalibrado por ADR-009: el datapath usa Ethernet convencional
// (TCP afinado), no RDMA. Un page-fetch de 4 KiB cableado ronda ~30-50 µs (vs
// ~1-3 µs de RDMA). El número real lo da el lab; esto es solo para el modelo.
const (
	LocalAccessNs  = 100   // ~RAM local
	RemoteAccessNs = 40000 // ~fallo de página remota sobre TCP/Ethernet cableado (~40 µs, ADR-009)
)

// page modela una página de 4 KiB del espacio físico global.
// El valor es la fuente única de verdad (la transferencia de datos se abstrae).
type page struct {
	mu      sync.Mutex
	value   int64
	owner   int          // nodo con copia Modified, o -1
	sharers map[int]bool // nodos con copia Shared
}

func (p *page) hasCopy(node int) bool {
	return p.owner == node || p.sharers[node]
}

// Metrics agrega los contadores que alimentarían el catálogo ion_* (RF-24).
type Metrics struct {
	Local              int64
	Remote             int64
	Invalidations      int64
	OwnershipTransfers int64
	Messages           int64 // mensajes DSM (two-sided: request+reply)
	RMW                int64
}

// Cluster es el espacio DSM compartido por N nodos.
type Cluster struct {
	nodes int
	pages []*page
	m     Metrics
}

// NewCluster crea un clúster simulado con `nodes` nodos y `npages` páginas.
func NewCluster(nodes, npages int) *Cluster {
	c := &Cluster{nodes: nodes, pages: make([]*page, npages)}
	for i := range c.pages {
		c.pages[i] = &page{owner: -1, sharers: map[int]bool{}}
	}
	return c
}

func (c *Cluster) Nodes() int { return c.nodes }
func (c *Cluster) Metrics() Metrics {
	return Metrics{
		Local:              atomic.LoadInt64(&c.m.Local),
		Remote:             atomic.LoadInt64(&c.m.Remote),
		Invalidations:      atomic.LoadInt64(&c.m.Invalidations),
		OwnershipTransfers: atomic.LoadInt64(&c.m.OwnershipTransfers),
		Messages:           atomic.LoadInt64(&c.m.Messages),
		RMW:                atomic.LoadInt64(&c.m.RMW),
	}
}

// LocalHitRate = accesos locales / accesos totales (RNF-03, métrica de 1ª clase).
func (m Metrics) LocalHitRate() float64 {
	t := m.Local + m.Remote
	if t == 0 {
		return 0
	}
	return float64(m.Local) / float64(t)
}

// EstimatedAvgLatencyNs aplica el coste SIMULADO; no es una medición real.
func (m Metrics) EstimatedAvgLatencyNs() float64 {
	t := m.Local + m.Remote
	if t == 0 {
		return 0
	}
	return float64(m.Local*LocalAccessNs+m.Remote*RemoteAccessNs) / float64(t)
}

// acquireExclusiveLocked transfiere la propiedad Modified a `node`, invalidando
// todas las demás copias (write-invalidate). Debe llamarse con p.mu tomado.
// Devuelve true si fue un acierto local (el nodo ya era propietario exclusivo).
func (c *Cluster) acquireExclusiveLocked(node int, p *page) bool {
	if p.owner == node && len(p.sharers) == 0 {
		atomic.AddInt64(&c.m.Local, 1)
		return true
	}
	// invalidar copias ajenas
	var inv int64
	for s := range p.sharers {
		if s != node {
			inv++
		}
	}
	if p.owner != -1 && p.owner != node {
		inv++
	}
	if inv > 0 {
		atomic.AddInt64(&c.m.Invalidations, inv)
		atomic.AddInt64(&c.m.Messages, inv) // un mensaje INVALIDATE por copia
	}
	p.sharers = map[int]bool{}
	p.owner = node
	atomic.AddInt64(&c.m.OwnershipTransfers, 1)
	atomic.AddInt64(&c.m.Remote, 1)
	atomic.AddInt64(&c.m.Messages, 2) // request + reply (two-sided)
	return false
}

// Read devuelve el valor de la página `pg` visto por `node`.
func (c *Cluster) Read(node, pg int) int64 {
	p := c.pages[pg]
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hasCopy(node) {
		atomic.AddInt64(&c.m.Local, 1)
		return p.value
	}
	// fallo de lectura: traer copia del propietario (degrada Modified->Shared)
	atomic.AddInt64(&c.m.Remote, 1)
	atomic.AddInt64(&c.m.Messages, 2)
	if p.owner != -1 && p.owner != node {
		p.sharers[p.owner] = true // el antiguo propietario conserva copia Shared
		p.owner = -1
	}
	p.sharers[node] = true
	return p.value
}

// Write fija el valor de `pg` desde `node` (adquiere Modified exclusivo).
func (c *Cluster) Write(node, pg int, value int64) {
	p := c.pages[pg]
	p.mu.Lock()
	defer p.mu.Unlock()
	c.acquireExclusiveLocked(node, p)
	p.value = value
}

// RMW ejecuta una lectura-modificación-escritura ATÓMICA sobre `pg` desde `node`.
// Modela una instrucción LOCK/CAS del huésped: exige propiedad exclusiva (Modified)
// durante toda la operación → semántica secuencial, sin pérdida de actualizaciones.
func (c *Cluster) RMW(node, pg int, fn func(old int64) int64) int64 {
	p := c.pages[pg]
	p.mu.Lock()
	defer p.mu.Unlock()
	c.acquireExclusiveLocked(node, p)
	p.value = fn(p.value)
	atomic.AddInt64(&c.m.RMW, 1)
	return p.value
}
