// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package locality — mlplacement.go
// MLScheduler: planificador adaptativo de localidad de página (US-071, RF-08/09).
//
// Supera a la heurística acumulativa (Scheduler) cuando el patrón de acceso
// cambia con el tiempo: usa una media móvil exponencial (EWMA) por par
// (página, nodo) con decaimiento lazy-evaluated, de modo que los accesos
// recientes pesan más que los históricos.
//
// Parámetros:
//   alpha   ∈ (0,1]: factor de aprendizaje; ventana efectiva ≈ 1/alpha accesos.
//             alpha=0.2 → ~5 accesos de ventana, buen equilibrio estabilidad/adaptación.
//   minConf ∈ [0,1]: confianza mínima = (wBest−wSecond)/wTotal para recomendar con ML.
//   minHits:  accesos mínimos por página antes de confiar en EWMA (evita decisiones prematuras).
//
// Cuando la confianza EWMA está por debajo del umbral, o la página no tiene
// suficientes observaciones, cae a un *Scheduler heurístico (si se proporcionó).

package locality

import (
	"math"
	"sync"
)

// Placer es la abstracción del planificador de localidad de página.
// La implementan *Scheduler (heurística) y *MLScheduler (adaptativa EWMA).
type Placer interface {
	Record(page, node int)
	Recommend(page, currentHome int) (int, bool)
	Recommendations(home func(page int) int) []Move
}

// MLScheduler implementa Placer con EWMA de accesos por (página, nodo).
type MLScheduler struct {
	mu      sync.Mutex
	alpha   float64
	minConf float64
	minHits int
	pages   map[int]*mlPage
	fall    *Scheduler // fallback heurístico; nil = sin fallback
}

type mlNode struct {
	w        float64 // peso EWMA en el momento lastStep
	lastStep int64   // paso en que se actualizó por última vez
}

type mlPage struct {
	nodes map[int]*mlNode
	step  int64 // contador monotónico de accesos a esta página
	hits  int   // total de accesos (para minHits)
}

// NewML crea un MLScheduler.
// alpha≤0 o >1 → 0.2; minConf<0 o >1 → 0.25; minHits<1 → 10.
func NewML(alpha, minConf float64, minHits int, fall *Scheduler) *MLScheduler {
	if alpha <= 0 || alpha > 1 {
		alpha = 0.2
	}
	if minConf < 0 || minConf > 1 {
		minConf = 0.25
	}
	if minHits < 1 {
		minHits = 10
	}
	return &MLScheduler{
		alpha:   alpha,
		minConf: minConf,
		minHits: minHits,
		pages:   map[int]*mlPage{},
		fall:    fall,
	}
}

// Record registra un acceso de node a page y actualiza los pesos EWMA.
// Fórmula: w_t = alpha + (1-alpha)^(t-lastStep) * w_lastStep
func (m *MLScheduler) Record(page, node int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	pg := m.pages[page]
	if pg == nil {
		pg = &mlPage{nodes: map[int]*mlNode{}}
		m.pages[page] = pg
	}
	pg.step++
	pg.hits++

	nd := pg.nodes[node]
	if nd == nil {
		nd = &mlNode{}
		pg.nodes[node] = nd
	}
	nd.w = m.alpha + math.Pow(1-m.alpha, float64(pg.step-nd.lastStep))*nd.w
	nd.lastStep = pg.step

	if m.fall != nil {
		m.fall.Record(page, node)
	}
}

// ewmaAt devuelve el peso actualizado de nd al paso pgStep (aplicando decaimiento lazy).
func (m *MLScheduler) ewmaAt(nd *mlNode, pgStep int64) float64 {
	if nd == nil || nd.lastStep == 0 && nd.w == 0 {
		return 0
	}
	stale := pgStep - nd.lastStep
	if stale <= 0 {
		return nd.w
	}
	return nd.w * math.Pow(1-m.alpha, float64(stale))
}

// Recommend devuelve el nodo destino recomendado si el modelo tiene suficiente
// confianza; en caso contrario usa el fallback heurístico.
func (m *MLScheduler) Recommend(page, currentHome int) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	pg := m.pages[page]
	if pg == nil || pg.hits < m.minHits {
		if m.fall != nil {
			return m.fall.Recommend(page, currentHome)
		}
		return 0, false
	}

	best := -1
	wBest, wSecond, wTotal := 0.0, 0.0, 0.0
	for node, nd := range pg.nodes {
		w := m.ewmaAt(nd, pg.step)
		wTotal += w
		if w > wBest {
			wSecond = wBest
			best, wBest = node, w
		} else if w > wSecond {
			wSecond = w
		}
	}

	if best < 0 || wTotal == 0 {
		return 0, false
	}
	conf := (wBest - wSecond) / wTotal
	if conf < m.minConf {
		if m.fall != nil {
			return m.fall.Recommend(page, currentHome)
		}
		return 0, false
	}
	if best == currentHome {
		return 0, false
	}
	return best, true
}

// Recommendations implementa Placer: devuelve todas las páginas con recomendación de migración.
func (m *MLScheduler) Recommendations(home func(page int) int) []Move {
	m.mu.Lock()
	pages := make([]int, 0, len(m.pages))
	for page := range m.pages {
		pages = append(pages, page)
	}
	m.mu.Unlock()

	var out []Move
	for _, page := range pages {
		if to, ok := m.Recommend(page, home(page)); ok {
			out = append(out, Move{Page: page, To: to})
		}
	}
	return out
}
