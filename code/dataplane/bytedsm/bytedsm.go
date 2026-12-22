// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package bytedsm is the coherent DSM of BYTE-PAGES (4 KiB) of ION Server:
// write-invalidate with a fixed home (home = page mod N), same idea as dataplane/dsm
// but the unit is a page of bytes (not an int64). It backs the memory of a guest via
// userfaultfd (package dataplane/uffd): a page fault brings the coherent page from the
// home, and a write at the home invalidates the remote copies so that the next read
// sees the new data.
//
// Reuses the transport (TCP/Mem/RDMA) and protocol.Msg (Data field + PageRead/
// PageWrite/PageInval ops). Data plane: does not import the control plane (INV-1).
package bytedsm

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/uramos89/ion_server/code/dataplane/dsm/protocol"
	"github.com/uramos89/ion_server/code/dataplane/dsm/transport"
)

// PageSize is the page size (4 KiB, same as the DSM/EPT/userfaultfd).
const PageSize = 4096

// Metrics aggregates counters for the ion_* catalog (RF-24).
type Metrics struct {
	Local         int64
	Remote        int64
	Invalidations int64
	Messages      int64
}

type hpage struct {
	mu      sync.Mutex
	data    []byte
	copyset map[int]bool
}

// Node is a node of the byte-page DSM.
type Node struct {
	id, n   int
	tr      transport.Transport
	hmu     sync.Mutex
	home    map[int]*hpage // pages of which this node is the home (authoritative data)
	cmu     sync.Mutex
	cache   map[int][]byte // Shared copies of remote pages
	onInval func(page int) // hook invoked when a cached page is invalidated (uffd: madvise)
	m       Metrics
}

func homeOf(page, n int) int { return ((page % n) + n) % n }

func newNode(id, n int, tr transport.Transport) *Node {
	return &Node{id: id, n: n, tr: tr, home: map[int]*hpage{}, cache: map[int][]byte{}}
}

// SetOnInvalidate registers a callback invoked when the cached copy of a page is
// invalidated (the userfaultfd integration uses it to de-materialize the page and force
// a re-fault that brings in the new data).
func (nd *Node) SetOnInvalidate(fn func(page int)) { nd.onInval = fn }

// ID, Addr, SetPeers, Close, Metrics
func (nd *Node) ID() int { return nd.id }
func (nd *Node) Addr() string {
	if a, ok := nd.tr.(interface{ Addr() string }); ok {
		return a.Addr()
	}
	return ""
}
func (nd *Node) SetPeers(addrs []string) {
	if p, ok := nd.tr.(interface{ SetPeers([]string) }); ok {
		p.SetPeers(addrs)
	}
}
func (nd *Node) Close() error { return nd.tr.Close() }
func (nd *Node) Metrics() Metrics {
	return Metrics{
		Local:         atomic.LoadInt64(&nd.m.Local),
		Remote:        atomic.LoadInt64(&nd.m.Remote),
		Invalidations: atomic.LoadInt64(&nd.m.Invalidations),
		Messages:      atomic.LoadInt64(&nd.m.Messages),
	}
}

func (nd *Node) hp(page int) *hpage {
	nd.hmu.Lock()
	defer nd.hmu.Unlock()
	h := nd.home[page]
	if h == nil {
		h = &hpage{data: make([]byte, PageSize), copyset: map[int]bool{}}
		nd.home[page] = h
	}
	return h
}

func (nd *Node) send(node int, m protocol.Msg) (protocol.Msg, error) {
	atomic.AddInt64(&nd.m.Messages, 1)
	return nd.tr.Send(node, m)
}

// handle is the server side (home + sharer).
func (nd *Node) handle(m protocol.Msg) protocol.Msg {
	switch m.Kind {
	case protocol.PageRead:
		return protocol.Msg{Kind: protocol.Resp, Data: nd.homeRead(m.Page, m.From), From: nd.id}
	case protocol.PageWrite:
		nd.homeWrite(m.Page, m.From, m.Data)
		return protocol.Msg{Kind: protocol.Resp, From: nd.id}
	case protocol.PageInval:
		nd.dropCache(m.Page)
		return protocol.Msg{Kind: protocol.Resp, From: nd.id}
	default:
		return protocol.Msg{Kind: protocol.Resp, From: nd.id}
	}
}

func (nd *Node) homeRead(page, reader int) []byte {
	h := nd.hp(page)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.copyset[reader] = true
	out := make([]byte, PageSize)
	copy(out, h.data)
	return out
}

func (nd *Node) homeWrite(page, writer int, data []byte) {
	h := nd.hp(page)
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.copyset {
		if s != writer {
			nd.invalidate(s, page)
		}
	}
	h.copyset = map[int]bool{}
	copy(h.data, data)
}

func (nd *Node) invalidate(node, page int) {
	atomic.AddInt64(&nd.m.Invalidations, 1)
	if node == nd.id {
		nd.dropCache(page)
		return
	}
	atomic.AddInt64(&nd.m.Messages, 1)
	_, _ = nd.tr.Send(node, protocol.Msg{Kind: protocol.PageInval, Page: page, From: nd.id})
}

func (nd *Node) dropCache(page int) {
	nd.cmu.Lock()
	delete(nd.cache, page)
	nd.cmu.Unlock()
	if nd.onInval != nil {
		nd.onInval(page)
	}
}

// Read returns the 4 KiB of the page as seen by this node (caches it as Shared).
func (nd *Node) Read(page int) ([]byte, error) {
	if homeOf(page, nd.n) == nd.id {
		atomic.AddInt64(&nd.m.Local, 1)
		return nd.homeRead(page, nd.id), nil
	}
	nd.cmu.Lock()
	c, ok := nd.cache[page]
	nd.cmu.Unlock()
	if ok {
		atomic.AddInt64(&nd.m.Local, 1)
		out := make([]byte, PageSize)
		copy(out, c)
		return out, nil
	}
	atomic.AddInt64(&nd.m.Remote, 1)
	r, err := nd.send(homeOf(page, nd.n), protocol.Msg{Kind: protocol.PageRead, Page: page, From: nd.id})
	if err != nil {
		return nil, err
	}
	if len(r.Data) != PageSize {
		return nil, fmt.Errorf("bytedsm: página %d con tamaño %d (esperado %d)", page, len(r.Data), PageSize)
	}
	nd.cmu.Lock()
	nd.cache[page] = r.Data
	nd.cmu.Unlock()
	out := make([]byte, PageSize)
	copy(out, r.Data)
	return out, nil
}

// Write sets the 4 KiB of the page (write-invalidate: invalidates remote copies).
func (nd *Node) Write(page int, data []byte) error {
	buf := make([]byte, PageSize)
	copy(buf, data) // truncates/pads to PageSize
	if homeOf(page, nd.n) == nd.id {
		atomic.AddInt64(&nd.m.Local, 1)
		nd.homeWrite(page, nd.id, buf)
		return nil
	}
	atomic.AddInt64(&nd.m.Remote, 1)
	_, err := nd.send(homeOf(page, nd.n), protocol.Msg{Kind: protocol.PageWrite, Page: page, Data: buf, From: nd.id})
	nd.cmu.Lock()
	delete(nd.cache, page) // the remote writer keeps no copy (write-invalidate)
	nd.cmu.Unlock()
	return err
}

// ───────── cluster construction ─────────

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

// NewMemCluster creates n nodes over the in-memory transport (tests).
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

// NewCluster creates n nodes over loopback (TCP), already interconnected.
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

// CloseCluster closes all nodes (ignores nil).
func CloseCluster(nodes []*Node) {
	for _, nd := range nodes {
		if nd != nil {
			_ = nd.Close()
		}
	}
}
