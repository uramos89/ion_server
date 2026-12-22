// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package locality es el planificador de localidad de la DSM (RF-08/RF-09,
// ADR-006): la localidad es la métrica de primera clase del proyecto, porque el
// gap RAM local (~100 ns) vs página remota (~µs) es de 1-2 órdenes de magnitud y
// lo que hay que minimizar es la FRECUENCIA de accesos remotos.
//
// Esta es la capa de DECISIÓN heurística ("LaS"): el home de cada página agrega
// quién la accede y, si un nodo remoto domina los accesos, recomienda re-asignar
// el home de esa página a ese nodo (page migration). El MECANISMO de migración
// real (handoff atómico del directorio + datos por la red) YA ESTÁ implementado
// en dsm.go (Node.RebalanceLocality -> migrate, bajo anchorLock); esta capa solo
// produce la recomendación, depurable y medible (ADR-006: heurística primero).
//
// Plano de datos: no importa el plano de control (INV-1).
package locality

import "sync"

// Scheduler agrega accesos por página (lo usa el home para SUS páginas) y decide.
type Scheduler struct {
	mu        sync.Mutex
	min       int                 // accesos mínimos antes de recomendar
	dominance float64             // fracción mínima del accesor dominante [0..1]
	byNode    map[int]map[int]int // page -> (node -> nº de accesos)
	total     map[int]int         // page -> total de accesos
}

// New crea un planificador. minAccesses<1 -> 1; dominance fuera de (0,1] -> 0.6.
func New(minAccesses int, dominance float64) *Scheduler {
	if minAccesses < 1 {
		minAccesses = 1
	}
	if dominance <= 0 || dominance > 1 {
		dominance = 0.6
	}
	return &Scheduler{min: minAccesses, dominance: dominance, byNode: map[int]map[int]int{}, total: map[int]int{}}
}

// Record contabiliza un acceso de node a page.
func (s *Scheduler) Record(page, node int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.byNode[page]
	if m == nil {
		m = map[int]int{}
		s.byNode[page] = m
	}
	m[node]++
	s.total[page]++
}

// Recommend devuelve el nodo al que convendría re-asignar el home de page (el
// accesor dominante) si supera los umbrales y no es ya currentHome.
func (s *Scheduler) Recommend(page, currentHome int) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recommendLocked(page, currentHome)
}

func (s *Scheduler) recommendLocked(page, currentHome int) (int, bool) {
	total := s.total[page]
	if total < s.min {
		return 0, false
	}
	best, bestCount := -1, -1
	for node, c := range s.byNode[page] {
		if c > bestCount {
			best, bestCount = node, c
		}
	}
	if best < 0 || best == currentHome {
		return 0, false
	}
	if float64(bestCount)/float64(total) < s.dominance {
		return 0, false
	}
	return best, true
}

// Move es una recomendación de migración de página.
type Move struct {
	Page int
	To   int
}

// Recommendations devuelve todas las páginas con recomendación de migración, dado
// el home actual de cada página (función home(page)).
func (s *Scheduler) Recommendations(home func(page int) int) []Move {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Move
	for page := range s.byNode {
		if to, ok := s.recommendLocked(page, home(page)); ok {
			out = append(out, Move{Page: page, To: to})
		}
	}
	return out
}
