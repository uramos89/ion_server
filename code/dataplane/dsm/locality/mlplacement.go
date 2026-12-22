// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package locality — mlplacement.go
// MLScheduler: adaptive page-locality scheduler (US-071, RF-08/09).
//
// Outperforms the cumulative heuristic (Scheduler) when the access pattern
// changes over time: it uses an exponential moving average (EWMA) per pair
// (page, node) with lazily evaluated decay, so that recent accesses weigh more than
// historical ones.
//
// Parameters:
//   alpha   ∈ (0,1]: learning factor; effective window ≈ 1/alpha accesses.
//             alpha=0.2 → ~5 accesses of window, a good balance of stability and adaptation.
//   minConf ∈ [0,1]: minimum confidence = (wBest−wSecond)/wTotal to recommend with ML.
//   minHits:  minimum accesses per page before trusting the EWMA (avoids premature decisions).
//
// When the EWMA confidence is below the threshold, or the page does not have
// enough observations, it falls back to a heuristic *Scheduler (if one was provided).

package locality

import (
	"math"
	"sync"
)

// Placer is the abstraction of the page-locality scheduler.
// It is implemented by *Scheduler (heuristic) and *MLScheduler (adaptive EWMA).
type Placer interface {
	Record(page, node int)
	Recommend(page, currentHome int) (int, bool)
	Recommendations(home func(page int) int) []Move
}

// MLScheduler implements Placer with EWMA of accesses per (page, node).
type MLScheduler struct {
	mu      sync.Mutex
	alpha   float64
	minConf float64
	minHits int
	pages   map[int]*mlPage
	fall    *Scheduler // heuristic fallback; nil = no fallback
}

type mlNode struct {
	w        float64 // EWMA weight at the moment of lastStep
	lastStep int64   // step at which it was last updated
}

type mlPage struct {
	nodes map[int]*mlNode
	step  int64 // monotonic counter of accesses to this page
	hits  int   // total accesses (for minHits)
}

// NewML creates an MLScheduler.
// alpha≤0 or >1 → 0.2; minConf<0 or >1 → 0.25; minHits<1 → 10.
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

// Record registers an access of node to page and updates the EWMA weights.
// Formula: w_t = alpha + (1-alpha)^(t-lastStep) * w_lastStep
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

// ewmaAt returns the updated weight of nd at step pgStep (applying lazy decay).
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

// Recommend returns the recommended target node if the model has enough
// confidence; otherwise it uses the heuristic fallback.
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

// Recommendations implements Placer: returns all pages with a migration recommendation.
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
