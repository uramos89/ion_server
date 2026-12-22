// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package bytedsm es la DSM coherente de PÁGINAS-BYTE (4 KiB) de ION Server:
// write-invalidate con home fijo (home = page mod N), igual idea que dataplane/dsm
// pero la unidad es una página de bytes (no un int64). Es lo que respalda la
// memoria de un huésped vía userfaultfd (paquete dataplane/uffd): un fallo de
// página trae la página coherente del home, y una escritura en el home invalida
// las copias remotas para que la siguiente lectura vea el dato nuevo.
//
// Reusa el transporte (TCP/Mem/RDMA) y protocol.Msg (campo Data + ops PageRead/
// PageWrite/PageInval). Plano de datos: no importa el plano de control (INV-1).
package bytedsm

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/uramos89/ion_server/codigo/dataplane/dsm/protocol"
	"github.com/uramos89/ion_server/codigo/dataplane/dsm/transport"
)

// PageSize es el tamaño de página (4 KiB, igual que la DSM/EPT/userfaultfd).
const PageSize = 4096

// Metrics agrega contadores para el catálogo ion_* (RF-24).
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

// Node es un nodo de la DSM de páginas-byte.
type Node struct {
	id, n   int
	tr      transport.Transport
	hmu     sync.Mutex
	home    map[int]*hpage // páginas de las que este nodo es home (dato autoritativo)
	cmu     sync.Mutex
	cache   map[int][]byte // copias Shared de páginas remotas
	onInval func(page int) // hook al invalidar una página cacheada (uffd: madvise)
	m       Metrics
}

func homeOf(page, n int) int { return ((page % n) + n) % n }

func newNode(id, n int, tr transport.Transport) *Node {
	return &Node{id: id, n: n, tr: tr, home: map[int]*hpage{}, cache: map[int][]byte{}}
}

// SetOnInvalidate registra un callback invocado cuando se invalida la copia
// cacheada de una página (la integración userfaultfd lo usa para des-materializar
// la página y forzar un re-fault que traiga el dato nuevo).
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

// handle es el lado servidor (home + sharer).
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

// Read devuelve los 4 KiB de la página vista por este nodo (la cachea como Shared).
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

// Write fija los 4 KiB de la página (write-invalidate: invalida copias remotas).
func (nd *Node) Write(page int, data []byte) error {
	buf := make([]byte, PageSize)
	copy(buf, data) // trunca/rellena a PageSize
	if homeOf(page, nd.n) == nd.id {
		atomic.AddInt64(&nd.m.Local, 1)
		nd.homeWrite(page, nd.id, buf)
		return nil
	}
	atomic.AddInt64(&nd.m.Remote, 1)
	_, err := nd.send(homeOf(page, nd.n), protocol.Msg{Kind: protocol.PageWrite, Page: page, Data: buf, From: nd.id})
	nd.cmu.Lock()
	delete(nd.cache, page) // el escritor remoto no conserva copia (write-invalidate)
	nd.cmu.Unlock()
	return err
}

// ───────── construcción de clústeres ─────────

// NewNode crea y arranca un nodo con transporte TCP (":0" = puerto efímero).
func NewNode(id, n int, listenAddr string) (*Node, error) {
	nd := newNode(id, n, nil)
	tcp, err := transport.ListenTCP(listenAddr, nd.handle)
	if err != nil {
		return nil, err
	}
	nd.tr = tcp
	return nd, nil
}

// NewMemCluster crea n nodos sobre el transporte en memoria (pruebas).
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

// NewCluster crea n nodos en loopback (TCP) ya interconectados.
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

// CloseCluster cierra todos los nodos (ignora nil).
func CloseCluster(nodes []*Node) {
	for _, nd := range nodes {
		if nd != nil {
			_ = nd.Close()
		}
	}
}
