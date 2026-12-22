// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package directory implements the two roles of the DSM's distributed directory
// (ADR-004; specs US-011/US-070), with locks SEPARATED by role (pre-mortem):
//
//   - Home  = OWNER role: stores value + copyset of the pages this node owns,
//     with one lock per page (ownerLock). Serves local reads/writes.
//   - Manager = ANCHOR role (fixed manager, home = page mod N): tracks who the
//     current owner of each page is, with one lock per page (anchorLock) that is
//     HELD throughout the whole migration handoff (atomic commit, owner last).
//
// LOCK ORDER RULE: anchorLock(p) ALWAYS before ownerLock(p). The owner never
// contacts the anchor while holding its ownerLock. They are DISTINCT mutexes even
// when both roles live on the same node (avoids the self-deadlock caused by a
// merged lock).
//
// Data plane: does not import the control plane (INV-1).
package directory

import (
	"sort"
	"sync"
)

// ───────────────────────── Home (OWNER role) ─────────────────────────

type entry struct {
	mu      sync.Mutex
	value   int64
	copyset map[int]bool
	held    bool // true if this node owns the page
}

// Home is the owner's store: value + copyset of the pages it holds.
type Home struct {
	mu    sync.Mutex
	pages map[int]*entry
}

// NewHome creates an empty owner store.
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

// Held reports whether this node owns the page (under ownerLock).
func (h *Home) Held(page int) bool {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.held
}

// Read (owner): marks ownership, records the reader in the copyset and returns
// the value. Used by the anchor when it is the owner, and by the owner when
// serving a ShareReq.
func (h *Home) Read(page, reader int) int64 {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = true
	e.copyset[reader] = true
	return e.value
}

// Write (owner): invalidates the copyset (except writer) and sets the value.
func (h *Home) Write(page, writer int, value int64, inv func(node int)) {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = true
	h.invalidate(e, writer, inv)
	e.value = value
}

// RMWAdd (owner): atomic add that invalidates the copyset; returns the new value.
func (h *Home) RMWAdd(page, writer int, delta int64, inv func(node int)) int64 {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = true
	h.invalidate(e, writer, inv)
	e.value += delta
	return e.value
}

// TryRead serves a read ONLY if this node is the owner (fast path for the
// migrated owner). (value, true) if it is the owner; (0, false) otherwise
// (reroute to the anchor).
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

// TryWrite writes ONLY if this node is the owner. true if it served the request;
// false if it is not the owner.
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

// TryRMWAdd performs an RMW ONLY if this node is the owner. (value,true) or (0,false).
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

// Take installs ownership of the page with value (new owner after migration).
func (h *Home) Take(page int, value int64) {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.held = true
	e.value = value
	e.copyset = map[int]bool{}
}

// Release invalidates the copyset, relinquishes ownership and returns the value
// (used by the owner when handing the page over in a migration).
func (h *Home) Release(page int, inv func(node int)) int64 {
	e := h.ent(page)
	e.mu.Lock()
	defer e.mu.Unlock()
	h.invalidate(e, -1, inv)
	e.held = false
	return e.value
}

// WriteOp describes an atomic page write for WriteBatch.
type WriteOp struct {
	Page   int
	Writer int
	Value  int64
}

// WriteBatch writes multiple pages atomically (all under ownerLock simultaneously,
// acquired in ascending page order to avoid deadlock). It returns the sharer→pages
// map so the caller can send BatchInvalidate. The ownerLocks ARE HELD while
// BatchInvalidate is sent: the caller must invoke `inv` synchronously before
// WriteBatch returns (via defer). US-016: reduces N Invalidate messages to 1
// BatchInvalidate per sharer.
func (h *Home) WriteBatch(ops []WriteOp, inv func(sharer int, pages []int)) {
	// sort by page to acquire locks in canonical order (no deadlock)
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

	// collect sharer → []pages while the locks are held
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

	// send BatchInvalidate while locks are still held → coherence guaranteed
	for sharer, pages := range sharers {
		inv(sharer, pages)
	}
}

// ───────────────────────── Manager (ANCHOR role) ─────────────────────────

type mentry struct {
	mu    sync.Mutex
	owner int
}

// Manager tracks the current owner of each page that this node anchors.
type Manager struct {
	mu    sync.Mutex
	pages map[int]*mentry
}

// NewManager creates an empty manager.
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

// OwnerOf returns the current owner of the page (def if it was not yet known).
func (mgr *Manager) OwnerOf(page, def int) int {
	e := mgr.ment(page, def)
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.owner
}

// With runs fn under the page's anchorLock, passing it the current owner and
// setting the owner to the returned value (last step of the handoff). fn may
// perform network I/O while the lock is held (RULE: the handoff is atomic here);
// any concurrent operation on the same page waits on this lock and never observes
// a half-migrated owner pointer.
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
