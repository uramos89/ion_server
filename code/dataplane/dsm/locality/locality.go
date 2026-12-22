// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package locality is the DSM locality scheduler (RF-08/RF-09,
// ADR-006): locality is the project's first-class metric, because the gap between
// local RAM (~100 ns) and a remote page (~µs) is 1-2 orders of magnitude, and
// what must be minimized is the FREQUENCY of remote accesses.
//
// This is the heuristic DECISION layer ("LaS"): the home of each page aggregates
// who accesses it and, if a remote node dominates the accesses, it recommends reassigning
// the home of that page to that node (page migration). The real migration MECHANISM
// (atomic directory handoff + data over the network) IS ALREADY implemented
// in dsm.go (Node.RebalanceLocality -> migrate, under anchorLock); this layer only
// produces the recommendation, debuggable and measurable (ADR-006: heuristic first).
//
// Data plane: it does not import the control plane (INV-1).
package locality

import "sync"

// Scheduler aggregates accesses per page (the home uses it for ITS pages) and decides.
type Scheduler struct {
	mu        sync.Mutex
	min       int                 // minimum accesses before recommending
	dominance float64             // minimum fraction of the dominant accessor [0..1]
	byNode    map[int]map[int]int // page -> (node -> number of accesses)
	total     map[int]int         // page -> total accesses
}

// New creates a scheduler. minAccesses<1 -> 1; dominance outside (0,1] -> 0.6.
func New(minAccesses int, dominance float64) *Scheduler {
	if minAccesses < 1 {
		minAccesses = 1
	}
	if dominance <= 0 || dominance > 1 {
		dominance = 0.6
	}
	return &Scheduler{min: minAccesses, dominance: dominance, byNode: map[int]map[int]int{}, total: map[int]int{}}
}

// Record counts one access from node to page.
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

// Recommend returns the node to which the home of page should be reassigned (the
// dominant accessor) if it exceeds the thresholds and is not already currentHome.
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

// Move is a page migration recommendation.
type Move struct {
	Page int
	To   int
}

// Recommendations returns all pages with a migration recommendation, given
// the current home of each page (function home(page)).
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
