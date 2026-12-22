// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package dsm is ION Server's REAL network-distributed DSM: write-invalidate
// coherence in the Ivy style with a fixed MANAGER (anchor = page mod N) and ownership
// MIGRATION governed by locality (specs US-011/US-020/US-021/US-070).
//
// Stable path (contended case): the anchor is the default owner and serves the
// page; the others go through the anchor (home-based, tested with -race). MIGRATION
// (RebalanceLocality): when a remote node dominates the accesses to a page, the
// anchor hands OWNERSHIP (value + copyset) over to that node with an ATOMIC handoff
// held under anchorLock (owner is set as the LAST step); then that node
// serves it locally (locality gain). The anchor never migrates on every write
// (avoids ownership ping-pong), only in governed rebalancing.
//
// Real latency is measured in the lab over wired Ethernet (RNF-01 / ADR-009:
// tuned TCP, no RDMA NICs). This package validates the CORRECTNESS of the protocol.
// Data plane: does not depend on the control plane (INV-1).
package dsm

import (
	"sync"
	"sync/atomic"

	"github.com/uramos89/ion_server/code/dataplane/dsm/directory"
	"github.com/uramos89/ion_server/code/dataplane/dsm/falsesharing"
	"github.com/uramos89/ion_server/code/dataplane/dsm/locality"
	"github.com/uramos89/ion_server/code/dataplane/dsm/protocol"
	"github.com/uramos89/ion_server/code/dataplane/dsm/transport"
)

// Metrics aggregates the counters that would feed the ion_* catalog (RF-24).
type Metrics struct {
	Local              int64 // accesses served locally (own owner or cache)
	Remote             int64 // accesses that crossed the transport
	Invalidations      int64
	Messages           int64
	FalseSharing       int64 // writes detected as thrashing (RF-05)
	Migrations         int64 // pages re-homed due to locality (RF-08/09)
	MigrationsSkipped  int64 // migrations avoided by the governor (contention/cooldown)
	TransportInflight  int64 // Send operations in progress on the TCP transport
	TransportErrors    int64 // definitive Send errors on the TCP transport
	BatchedInvalidSend int64 // BatchInvalidate messages sent (US-016)
}

// migrationCooldownRounds: RebalanceLocality rounds that a page waits after
// migrating before it can migrate again (anti-flapping).
const migrationCooldownRounds = 3

// Node is a node of the distributed DSM (anchor and owner roles, with separate locks).
type Node struct {
	id, n    int
	mgr      *directory.Manager // ANCHOR role for the pages it anchors (home=page mod N)
	home     *directory.Home    // OWNER role for the pages it owns
	fs       *falsesharing.Detector
	loc      locality.Placer
	tr       transport.Transport
	cacheMu  sync.Mutex
	cache    map[int]int64 // Shared copies of remote pages
	migMu    sync.Mutex
	cooldown map[int]int // pages in migration cooldown (anti-flapping)
	m        Metrics
}

func homeOf(page, n int) int { return ((page % n) + n) % n }

func newNode(id, n int, tr transport.Transport) *Node {
	return &Node{
		id: id, n: n,
		mgr:      directory.NewManager(),
		home:     directory.NewHome(),
		fs:       falsesharing.New(8, 4),
		loc:      locality.NewML(0.2, 0.25, 16, locality.New(16, 0.6)),
		cache:    map[int]int64{},
		cooldown: map[int]int{},
		tr:       tr,
	}
}

// WritePair is a (page, value) pair for BatchWrite (US-016).
type WritePair struct {
	Page  int
	Value int64
}

// PageMove is a recommendation/execution of a page migration.
type PageMove struct {
	Page int `json:"page"`
	From int `json:"from"`
	To   int `json:"to"`
}

// NewNode creates and starts a node with TCP transport (":0" = ephemeral port).
func NewNode(id, n int, listenAddr string) (*Node, error) {
	nd := newNode(id, n, nil)
	tcp, err := transport.ListenTCP(listenAddr, nd.handle)
	if err != nil {
		return nil, err
	}
	nd.tr = tcp
	return nd, nil
}

// Addr returns the transport's listening address, if it has one (TCP).
func (nd *Node) Addr() string {
	if a, ok := nd.tr.(interface{ Addr() string }); ok {
		return a.Addr()
	}
	return ""
}

// ID returns the node's id.
func (nd *Node) ID() int { return nd.id }

// SetPeers sets the addresses of all nodes (TCP).
func (nd *Node) SetPeers(addrs []string) {
	if p, ok := nd.tr.(interface{ SetPeers([]string) }); ok {
		p.SetPeers(addrs)
	}
}

// Close stops the node.
func (nd *Node) Close() error { return nd.tr.Close() }

// Metrics returns a consistent snapshot of the counters.
func (nd *Node) Metrics() Metrics {
	var tInflight, tErrors int64
	if tcp, ok := nd.tr.(*transport.TCP); ok {
		tm := tcp.Metrics()
		tInflight = tm.Inflight
		tErrors = tm.SendErrors
	}
	return Metrics{
		Local:              atomic.LoadInt64(&nd.m.Local),
		Remote:             atomic.LoadInt64(&nd.m.Remote),
		Invalidations:      atomic.LoadInt64(&nd.m.Invalidations),
		Messages:           atomic.LoadInt64(&nd.m.Messages),
		FalseSharing:       atomic.LoadInt64(&nd.m.FalseSharing),
		Migrations:         atomic.LoadInt64(&nd.m.Migrations),
		MigrationsSkipped:  atomic.LoadInt64(&nd.m.MigrationsSkipped),
		TransportInflight:  tInflight,
		TransportErrors:    tErrors,
		BatchedInvalidSend: atomic.LoadInt64(&nd.m.BatchedInvalidSend),
	}
}

// LocalHitRate = local accesses / total accesses (RNF-03).
func (m Metrics) LocalHitRate() float64 {
	t := m.Local + m.Remote
	if t == 0 {
		return 0
	}
	return float64(m.Local) / float64(t)
}

func (nd *Node) resp(v int64) protocol.Msg {
	return protocol.Msg{Kind: protocol.Resp, Value: v, From: nd.id}
}

// send counts the message and sends it through the transport.
func (nd *Node) send(node int, m protocol.Msg) (protocol.Msg, error) {
	atomic.AddInt64(&nd.m.Messages, 1)
	return nd.tr.Send(node, m)
}

// batchSendInval sends a BatchInvalidate to node `node` with all the `pages`.
// Used on the BatchWrite path (US-016): replaces N Invalidate messages with 1.
func (nd *Node) batchSendInval(node int, pages []int) {
	atomic.AddInt64(&nd.m.Invalidations, int64(len(pages)))
	if node == nd.id {
		nd.cacheMu.Lock()
		for _, p := range pages {
			delete(nd.cache, p)
		}
		nd.cacheMu.Unlock()
		return
	}
	_, _ = nd.send(node, protocol.Msg{
		Kind: protocol.BatchInvalidate,
		From: nd.id,
		Data: protocol.EncodePages(pages),
	})
	atomic.AddInt64(&nd.m.BatchedInvalidSend, 1)
}

// handle is the server side: anchor (ReadReq/WriteReq/RMWAddReq), owner
// (ShareReq/OwnerWrite/OwnerRMW/RevokeReq/GrantReq) and sharer (Invalidate/BatchInvalidate).
func (nd *Node) handle(m protocol.Msg) protocol.Msg {
	switch m.Kind {
	case protocol.ReadReq:
		v, _, _ := nd.anchorServeRead(m.Page, m.From)
		return nd.resp(v)
	case protocol.WriteReq:
		_, _ = nd.anchorServeWrite(m.Page, m.From, m.Value)
		return nd.resp(0)
	case protocol.RMWAddReq:
		v, _, _ := nd.anchorServeRMW(m.Page, m.From, m.Value)
		return nd.resp(v)
	case protocol.ShareReq:
		return nd.resp(nd.home.Read(m.Page, m.From))
	case protocol.OwnerWrite:
		nd.home.Write(m.Page, m.From, m.Value, func(s int) { nd.invalidate(s, m.Page) })
		return nd.resp(0)
	case protocol.OwnerRMW:
		return nd.resp(nd.home.RMWAdd(m.Page, m.From, m.Value, func(s int) { nd.invalidate(s, m.Page) }))
	case protocol.RevokeReq:
		return nd.resp(nd.home.Release(m.Page, func(s int) { nd.invalidate(s, m.Page) }))
	case protocol.GrantReq:
		nd.home.Take(m.Page, m.Value)
		return nd.resp(0)
	case protocol.Invalidate:
		nd.cacheMu.Lock()
		delete(nd.cache, m.Page)
		nd.cacheMu.Unlock()
		return nd.resp(0)
	case protocol.BatchInvalidate:
		pages := protocol.DecodePages(m.Data)
		nd.cacheMu.Lock()
		for _, p := range pages {
			delete(nd.cache, p)
		}
		nd.cacheMu.Unlock()
		return nd.resp(0)
	default:
		return nd.resp(0)
	}
}

// invalidate orders `node` to discard its copy of `page` (local if it is the node itself).
func (nd *Node) invalidate(node, page int) {
	atomic.AddInt64(&nd.m.Invalidations, 1)
	if node == nd.id {
		nd.cacheMu.Lock()
		delete(nd.cache, page)
		nd.cacheMu.Unlock()
		return
	}
	_, _ = nd.send(node, protocol.Msg{Kind: protocol.Invalidate, Page: page, From: nd.id})
}

func (nd *Node) observeWrite(page, writer int) {
	if nd.fs.Observe(page, writer) {
		atomic.AddInt64(&nd.m.FalseSharing, 1)
	}
}

// ───────── ANCHOR side: serves under anchorLock (serialized with migration) ─────────

func (nd *Node) anchorServeRead(page, requester int) (val int64, remote bool, err error) {
	err = nd.mgr.With(page, nd.id, func(owner int) (int, error) {
		nd.loc.Record(page, requester)
		if owner == nd.id {
			val = nd.home.Read(page, requester)
			return owner, nil
		}
		remote = true
		r, e := nd.send(owner, protocol.Msg{Kind: protocol.ShareReq, Page: page, From: requester})
		if e != nil {
			return owner, e
		}
		val = r.Value
		return owner, nil
	})
	return val, remote, err
}

func (nd *Node) anchorServeWrite(page, writer int, value int64) (remote bool, err error) {
	err = nd.mgr.With(page, nd.id, func(owner int) (int, error) {
		nd.loc.Record(page, writer)
		nd.observeWrite(page, writer)
		if owner == nd.id {
			nd.home.Write(page, writer, value, func(s int) { nd.invalidate(s, page) })
			return owner, nil
		}
		remote = true
		_, e := nd.send(owner, protocol.Msg{Kind: protocol.OwnerWrite, Page: page, Value: value, From: writer})
		return owner, e
	})
	return remote, err
}

func (nd *Node) anchorServeRMW(page, writer int, delta int64) (val int64, remote bool, err error) {
	err = nd.mgr.With(page, nd.id, func(owner int) (int, error) {
		nd.loc.Record(page, writer)
		nd.observeWrite(page, writer)
		if owner == nd.id {
			val = nd.home.RMWAdd(page, writer, delta, func(s int) { nd.invalidate(s, page) })
			return owner, nil
		}
		remote = true
		r, e := nd.send(owner, protocol.Msg{Kind: protocol.OwnerRMW, Page: page, Value: delta, From: writer})
		if e != nil {
			return owner, e
		}
		val = r.Value
		return owner, nil
	})
	return val, remote, err
}

// ───────── CLIENT side (originator): counts Local/Remote once ─────────

// Read returns the value of page as seen by this node.
func (nd *Node) Read(page int) (int64, error) {
	if homeOf(page, nd.n) == nd.id {
		v, remote, err := nd.anchorServeRead(page, nd.id)
		if err != nil {
			return 0, err
		}
		nd.countAccess(remote)
		return v, nil
	}
	if v, ok := nd.home.TryRead(page, nd.id); ok { // migrated owner: local
		atomic.AddInt64(&nd.m.Local, 1)
		return v, nil
	}
	nd.cacheMu.Lock()
	v, ok := nd.cache[page]
	nd.cacheMu.Unlock()
	if ok {
		atomic.AddInt64(&nd.m.Local, 1)
		return v, nil
	}
	atomic.AddInt64(&nd.m.Remote, 1)
	r, err := nd.send(homeOf(page, nd.n), protocol.Msg{Kind: protocol.ReadReq, Page: page, From: nd.id})
	if err != nil {
		return 0, err
	}
	nd.cacheMu.Lock()
	nd.cache[page] = r.Value
	nd.cacheMu.Unlock()
	return r.Value, nil
}

// Write sets the value of page (write-invalidate).
func (nd *Node) Write(page int, value int64) error {
	if homeOf(page, nd.n) == nd.id {
		remote, err := nd.anchorServeWrite(page, nd.id, value)
		if err != nil {
			return err
		}
		nd.countAccess(remote)
		return nil
	}
	if nd.home.TryWrite(page, nd.id, value, func(s int) { nd.invalidate(s, page) }) { // migrated owner
		atomic.AddInt64(&nd.m.Local, 1)
		return nil
	}
	atomic.AddInt64(&nd.m.Remote, 1)
	_, err := nd.send(homeOf(page, nd.n), protocol.Msg{Kind: protocol.WriteReq, Page: page, Value: value, From: nd.id})
	return err
}

// RMWAdd performs an atomic addition on page and returns the new value.
func (nd *Node) RMWAdd(page int, delta int64) (int64, error) {
	if homeOf(page, nd.n) == nd.id {
		v, remote, err := nd.anchorServeRMW(page, nd.id, delta)
		if err != nil {
			return 0, err
		}
		nd.countAccess(remote)
		return v, nil
	}
	if v, ok := nd.home.TryRMWAdd(page, nd.id, delta, func(s int) { nd.invalidate(s, page) }); ok { // migrated owner
		atomic.AddInt64(&nd.m.Local, 1)
		return v, nil
	}
	atomic.AddInt64(&nd.m.Remote, 1)
	r, err := nd.send(homeOf(page, nd.n), protocol.Msg{Kind: protocol.RMWAddReq, Page: page, Value: delta, From: nd.id})
	if err != nil {
		return 0, err
	}
	return r.Value, nil
}

// BatchWrite writes multiple pages, reducing TCP messages (US-016).
//
// For the pages where this node is ANCHOR AND OWNER, it uses Home.WriteBatch, which:
//   - Acquires all ownerLocks in ascending order (no deadlock)
//   - Updates all the values
//   - Collects sharer→pages and sends ONE BatchInvalidate per sharer (vs N×M individual ones)
//   - Releases the locks only after all BatchInvalidates receive an ACK
//
// For the rest it falls back to the individual Write() path.
func (nd *Node) BatchWrite(pairs []WritePair) error {
	// Group pairs by anchor
	type group struct{ pairs []WritePair }
	byAnchor := map[int]*group{}
	for _, p := range pairs {
		a := homeOf(p.Page, nd.n)
		if byAnchor[a] == nil {
			byAnchor[a] = &group{}
		}
		byAnchor[a].pairs = append(byAnchor[a].pairs, p)
	}

	for anchor, g := range byAnchor {
		if anchor != nd.id {
			// remote anchor: individual fallback (optimizable with BulkWriteReq in S14+)
			for _, p := range g.pairs {
				if err := nd.Write(p.Page, p.Value); err != nil {
					return err
				}
			}
			continue
		}

		// local anchor + local owner path: uses WriteBatch for invalidation coalescing
		ops := make([]directory.WriteOp, 0, len(g.pairs))
		fallback := g.pairs[:0:0]
		for _, p := range g.pairs {
			if nd.home.Held(p.Page) {
				ops = append(ops, directory.WriteOp{Page: p.Page, Writer: nd.id, Value: p.Value})
			} else {
				// ownership is on another node (migrated): use an individual Write
				fallback = append(fallback, p)
			}
		}

		if len(ops) > 0 {
			nd.home.WriteBatch(ops, func(sharer int, pages []int) {
				nd.batchSendInval(sharer, pages)
			})
			atomic.AddInt64(&nd.m.Local, int64(len(ops)))
		}
		for _, p := range fallback {
			if err := nd.Write(p.Page, p.Value); err != nil {
				return err
			}
		}
	}
	return nil
}

func (nd *Node) countAccess(remote bool) {
	if remote {
		atomic.AddInt64(&nd.m.Remote, 1)
	} else {
		atomic.AddInt64(&nd.m.Local, 1)
	}
}

// ───────── MIGRATION (locality-governed rebalancing) ─────────

// LocalityAdvice returns the pages of this anchor that it would be advisable to migrate to the node
// that accesses them most (RF-08/09). The "current home" is the current owner.
func (nd *Node) LocalityAdvice() []PageMove {
	curHome := func(p int) int { return nd.mgr.OwnerOf(p, homeOf(p, nd.n)) }
	moves := nd.loc.Recommendations(curHome)
	out := make([]PageMove, 0, len(moves))
	for _, mv := range moves {
		out = append(out, PageMove{Page: mv.Page, From: curHome(mv.Page), To: mv.To})
	}
	return out
}

// RebalanceLocality executes the migration recommendations (LaS), GOVERNED:
// it does not migrate pages under contention (false sharing, Rule 11 of the pre-mortem) nor
// pages in cooldown after a recent migration (anti-flapping). It returns the number of pages
// migrated. It is a control operation (not migrated on writes).
func (nd *Node) RebalanceLocality() int {
	nd.tickCooldowns()
	count := 0
	for _, mv := range nd.LocalityAdvice() {
		if nd.fs.Flagged(mv.Page) { // contention: home-based is better than ping-pong
			atomic.AddInt64(&nd.m.MigrationsSkipped, 1)
			continue
		}
		if nd.inCooldown(mv.Page) {
			atomic.AddInt64(&nd.m.MigrationsSkipped, 1)
			continue
		}
		if nd.migrate(mv.Page, mv.To) {
			count++
			nd.setCooldown(mv.Page, migrationCooldownRounds)
		}
	}
	return count
}

func (nd *Node) tickCooldowns() {
	nd.migMu.Lock()
	defer nd.migMu.Unlock()
	for p, c := range nd.cooldown {
		if c <= 1 {
			delete(nd.cooldown, p)
		} else {
			nd.cooldown[p] = c - 1
		}
	}
}

func (nd *Node) inCooldown(page int) bool {
	nd.migMu.Lock()
	defer nd.migMu.Unlock()
	return nd.cooldown[page] > 0
}

func (nd *Node) setCooldown(page, rounds int) {
	nd.migMu.Lock()
	nd.cooldown[page] = rounds
	nd.migMu.Unlock()
}

// migrate hands the ownership of page over to node `to` with an atomic handoff under
// anchorLock: revokes the current owner (returns value, invalidates copyset), grants it
// to `to`, and sets owner=to as the LAST step. If the grant fails, the anchor retains
// the value (avoids limbo). Returns true if a migration took place.
func (nd *Node) migrate(page, to int) bool {
	if to == nd.id {
		return false
	}
	moved := false
	_ = nd.mgr.With(page, nd.id, func(owner int) (int, error) {
		if owner == to {
			return owner, nil // already the owner
		}
		var v int64
		if owner == nd.id {
			v = nd.home.Release(page, func(s int) { nd.invalidate(s, page) })
		} else {
			r, e := nd.send(owner, protocol.Msg{Kind: protocol.RevokeReq, Page: page, From: nd.id})
			if e != nil {
				return owner, nil // abort: keeps the current owner
			}
			v = r.Value
		}
		if _, e := nd.send(to, protocol.Msg{Kind: protocol.GrantReq, Page: page, Value: v, From: nd.id}); e != nil {
			nd.home.Take(page, v) // the anchor retains the value instead of losing it
			moved = true
			return nd.id, nil
		}
		atomic.AddInt64(&nd.m.Migrations, 1)
		moved = true
		return to, nil
	})
	return moved
}

// ───────── cluster construction ─────────

// NewCluster creates n nodes on loopback (TCP) already interconnected.
func NewCluster(n int) ([]*Node, error) {
	nodes := make([]*Node, n)
	addrs := make([]string, n)
	for i := 0; i < n; i++ {
		nd, err := NewNode(i, n, "127.0.0.1:0")
		if err != nil {
			CloseCluster(nodes)
			return nil, err
		}
		nodes[i] = nd
		addrs[i] = nd.Addr()
	}
	for _, nd := range nodes {
		nd.SetPeers(addrs)
	}
	return nodes, nil
}

// NewMemCluster creates n nodes over the in-memory transport (no sockets).
func NewMemCluster(n int) []*Node {
	mem := transport.NewMem()
	nodes := make([]*Node, n)
	for i := 0; i < n; i++ {
		nd := newNode(i, n, mem)
		mem.Register(i, nd.handle)
		nodes[i] = nd
	}
	return nodes
}

// CloseCluster closes all nodes (ignores the nil ones).
func CloseCluster(nodes []*Node) {
	for _, nd := range nodes {
		if nd != nil {
			_ = nd.Close()
		}
	}
}
