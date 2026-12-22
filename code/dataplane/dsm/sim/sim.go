// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package sim is a SOFTWARE SIMULATION (Gate 0 spike) of the DSM coherence protocol
// of ION Server (Ivy/MSI: Modified/Shared/Invalid + copyset).
//
// What it validates: the CORRECTNESS of the coherence protocol under concurrency
// (no lost updates, no stale reads) — the core risk of the project
// (criterion C3 / FR-006 of spec 001).
//
// What it is NOT: it is NOT the real datapath. EPT interception (FR-001), the real
// RDMA transport and µs latency (FR-003/004, RNF-01) require the modified kernel
// and the lab, and remain outside this sandbox (gate-driven).
// Here "latency" is a SIMULATED COST for reasoning about locality, not a hardware
// measurement.
//
// Traceability: docs/pmo/specs/001-dsm-derisk-spike/ (FR-002/005/006).
package sim

import (
	"sync"
	"sync/atomic"
)

// State is the MSI state of a page for a node/owner.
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

// SIMULATED costs (not measured): only to estimate the impact of locality.
// RemoteAccessNs recalibrated by ADR-009: the datapath uses conventional Ethernet
// (tuned TCP), not RDMA. A wired 4 KiB page-fetch is roughly ~30-50 µs (vs
// ~1-3 µs for RDMA). The real figure comes from the lab; this is only for the model.
const (
	LocalAccessNs  = 100   // ~local RAM
	RemoteAccessNs = 40000 // ~remote page fault over wired TCP/Ethernet (~40 µs, ADR-009)
)

// page models a 4 KiB page of the global physical space.
// The value is the single source of truth (the data transfer is abstracted).
type page struct {
	mu      sync.Mutex
	value   int64
	owner   int          // node with the Modified copy, or -1
	sharers map[int]bool // nodes with a Shared copy
}

func (p *page) hasCopy(node int) bool {
	return p.owner == node || p.sharers[node]
}

// Metrics aggregates the counters that would feed the ion_* catalog (RF-24).
type Metrics struct {
	Local              int64
	Remote             int64
	Invalidations      int64
	OwnershipTransfers int64
	Messages           int64 // DSM messages (two-sided: request+reply)
	RMW                int64
}

// Cluster is the DSM space shared by N nodes.
type Cluster struct {
	nodes int
	pages []*page
	m     Metrics
}

// NewCluster creates a simulated cluster with `nodes` nodes and `npages` pages.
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

// LocalHitRate = local accesses / total accesses (RNF-03, first-class metric).
func (m Metrics) LocalHitRate() float64 {
	t := m.Local + m.Remote
	if t == 0 {
		return 0
	}
	return float64(m.Local) / float64(t)
}

// EstimatedAvgLatencyNs applies the SIMULATED cost; it is not a real measurement.
func (m Metrics) EstimatedAvgLatencyNs() float64 {
	t := m.Local + m.Remote
	if t == 0 {
		return 0
	}
	return float64(m.Local*LocalAccessNs+m.Remote*RemoteAccessNs) / float64(t)
}

// acquireExclusiveLocked transfers Modified ownership to `node`, invalidating
// all other copies (write-invalidate). Must be called with p.mu held.
// Returns true if it was a local hit (the node already was the exclusive owner).
func (c *Cluster) acquireExclusiveLocked(node int, p *page) bool {
	if p.owner == node && len(p.sharers) == 0 {
		atomic.AddInt64(&c.m.Local, 1)
		return true
	}
	// invalidate foreign copies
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
		atomic.AddInt64(&c.m.Messages, inv) // one INVALIDATE message per copy
	}
	p.sharers = map[int]bool{}
	p.owner = node
	atomic.AddInt64(&c.m.OwnershipTransfers, 1)
	atomic.AddInt64(&c.m.Remote, 1)
	atomic.AddInt64(&c.m.Messages, 2) // request + reply (two-sided)
	return false
}

// Read returns the value of page `pg` as seen by `node`.
func (c *Cluster) Read(node, pg int) int64 {
	p := c.pages[pg]
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hasCopy(node) {
		atomic.AddInt64(&c.m.Local, 1)
		return p.value
	}
	// read miss: fetch a copy from the owner (degrades Modified->Shared)
	atomic.AddInt64(&c.m.Remote, 1)
	atomic.AddInt64(&c.m.Messages, 2)
	if p.owner != -1 && p.owner != node {
		p.sharers[p.owner] = true 	// the old owner keeps a Shared copy
		p.owner = -1
	}
	p.sharers[node] = true
	return p.value
}

// Write sets the value of `pg` from `node` (acquires exclusive Modified).
func (c *Cluster) Write(node, pg int, value int64) {
	p := c.pages[pg]
	p.mu.Lock()
	defer p.mu.Unlock()
	c.acquireExclusiveLocked(node, p)
	p.value = value
}

// RMW performs an ATOMIC read-modify-write on `pg` from `node`.
// Models a LOCK/CAS instruction of the guest: requires exclusive ownership (Modified)
// for the whole operation → sequential semantics, no lost updates.
func (c *Cluster) RMW(node, pg int, fn func(old int64) int64) int64 {
	p := c.pages[pg]
	p.mu.Lock()
	defer p.mu.Unlock()
	c.acquireExclusiveLocked(node, p)
	p.value = fn(p.value)
	atomic.AddInt64(&c.m.RMW, 1)
	return p.value
}
