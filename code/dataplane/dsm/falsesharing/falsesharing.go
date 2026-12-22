// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package falsesharing detects false sharing / page thrashing in the DSM (RF-05):
// the bouncing ("ping-pong") of a page between writers on different nodes, which
// is the dominant cause of degradation in software DSM (architecture §5,
// Risk 3). It is a signal for the locality scheduler (ADR-006) and feeds
// the ion_dsm_false_sharing_events_total metric (RF-24).
//
// Heuristic: per page, the sequence of the last `window`
// writers is observed; if the number of writer changes (transitions A->B) in that window
// reaches `threshold`, the page is considered to be thrashing. Stable writes from
// a single node => 0 transitions (not flagged); alternation A,B,A,B => many.
//
// Data plane: it does not import the control plane (INV-1).
package falsesharing

import "sync"

// Detector observes writes per page and flags the ones that cause thrashing.
type Detector struct {
	mu         sync.Mutex
	window     int
	threshold  int
	hist       map[int][]int
	flagged    map[int]bool
	flagEvents int64
}

// New creates a detector with the given window and transition threshold.
// window<2 is raised to 2; threshold<1 is raised to 1.
func New(window, threshold int) *Detector {
	if window < 2 {
		window = 2
	}
	if threshold < 1 {
		threshold = 1
	}
	return &Detector{window: window, threshold: threshold, hist: map[int][]int{}, flagged: map[int]bool{}}
}

// Observe records that `node` wrote `page` and returns true if the page is
// thrashing according to the window/threshold.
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

// Stats is a snapshot for telemetry.
type Stats struct {
	FlaggedPages int   // pages currently thrashing
	FlagEvents   int64 // total writes detected as thrashing
}

// Flagged reports whether the page is currently flagged as thrashing (used by the
// migration governor to NOT re-home pages under contention, RF-05/ADR-006).
func (d *Detector) Flagged(page int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.flagged[page]
}

// Stats returns the current state of the detector.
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
