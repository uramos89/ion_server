// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package falsesharing detecta false sharing / page thrashing en la DSM (RF-05):
// el rebote ("ping-pong") de una página entre escritores de distintos nodos, que
// es el factor dominante de degradación en DSM por software (arquitectura §5,
// Riesgo 3). Es una señal para el planificador de localidad (ADR-006) y alimenta
// la métrica ion_dsm_false_sharing_events_total (RF-24).
//
// Heurística: por página se observa la secuencia de los últimos `window`
// escritores; si el nº de cambios de escritor (transiciones A->B) en esa ventana
// alcanza `threshold`, la página se considera en thrashing. Escritura estable de
// un solo nodo => 0 transiciones (no se marca); alternancia A,B,A,B => muchas.
//
// Plano de datos: no importa el plano de control (INV-1).
package falsesharing

import "sync"

// Detector observa escrituras por página y marca las que hacen thrashing.
type Detector struct {
	mu         sync.Mutex
	window     int
	threshold  int
	hist       map[int][]int
	flagged    map[int]bool
	flagEvents int64
}

// New crea un detector con la ventana y el umbral de transiciones dados.
// window<2 se eleva a 2; threshold<1 se eleva a 1.
func New(window, threshold int) *Detector {
	if window < 2 {
		window = 2
	}
	if threshold < 1 {
		threshold = 1
	}
	return &Detector{window: window, threshold: threshold, hist: map[int][]int{}, flagged: map[int]bool{}}
}

// Observe registra que `node` escribió `page` y devuelve true si la página está
// en thrashing según la ventana/umbral.
func (d *Detector) Observe(page, node int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	h := append(d.hist[page], node)
	if len(h) > d.window {
		h = h[len(h)-d.window:]
	}
	d.hist[page] = h

	transitions := 0
	for i := 1; i < len(h); i++ {
		if h[i] != h[i-1] {
			transitions++
		}
	}
	thrash := transitions >= d.threshold
	d.flagged[page] = thrash
	if thrash {
		d.flagEvents++
	}
	return thrash
}

// Stats es una instantánea para telemetría.
type Stats struct {
	FlaggedPages int   // páginas actualmente en thrashing
	FlagEvents   int64 // total de escrituras detectadas como thrashing
}

// Flagged indica si la página está actualmente marcada como thrashing (lo usa el
// gobernador de migración para NO re-homear páginas en contención, RF-05/ADR-006).
func (d *Detector) Flagged(page int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.flagged[page]
}

// Stats devuelve el estado actual del detector.
func (d *Detector) Stats() Stats {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, f := range d.flagged {
		if f {
			n++
		}
	}
	return Stats{FlaggedPages: n, FlagEvents: d.flagEvents}
}
