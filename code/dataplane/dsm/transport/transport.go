// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package transport abstracts the sending of DSM messages between nodes of the
// DATA PLANE. The DSM (package dsm) depends on the Transport interface; this way
// the same coherence protocol runs over different transports without changes:
//
//   - TCP: the PRIMARY datapath transport over conventional Ethernet, TUNED
//     (ADR-009, spec 001/FR-003): persistent *pooled* connections per peer, binary
//     length-prefixed framing (no JSON/base64), TCP_NODELAY and reused buffers
//     (sync.Pool). MEDIUM-AGNOSTIC (FR-003a): the same binary runs over WiFi and
//     cable without reconfiguration; a better medium (cable) lowers the latency
//     transparently. Medium-specific accelerators (AF_XDP/busy-poll) remain a
//     future option, never a requirement.
//   - Mem: in-process, for fast and deterministic tests (no sockets).
//
// Data plane: does not import the control plane (INV-1).
package transport

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/uramos89/ion_server/code/dataplane/dsm/protocol"
)

// Handler processes an incoming message (server side) and returns the response.
type Handler func(protocol.Msg) protocol.Msg

// Transport sends a message to another node (by id) and waits for its response.
type Transport interface {
	Send(node int, m protocol.Msg) (protocol.Msg, error)
	Close() error
}

// ───────────────── Binary len-prefixed framing (ADR-009 / FR-003) ─────────────────
//
// Wire frame: [uint32 BE = body length][body].
// Body: Kind(1) · Page(8 BE) · Value(8 BE) · From(8 BE) · DataLen(4 BE) · Data(DataLen).
// It replaces the previous JSON+base64 encoding, which inflated the 4 KiB page
// payload by ~33 % and pressured the GC. It is medium-agnostic: identical over
// WiFi and cable.

const (
	hdrLen         = 4                  // length prefix
	bodyFixed      = 1 + 8 + 8 + 8 + 4 // Kind+Page+Value+From+DataLen
	maxFrame       = 1 << 20            // 1 MiB: anti-DoS bound (the real page is 4 KiB)
	maxIdlePerPeer = 8                  // idle connections kept per peer
)

// encPool reuses encoding buffers (the hot path when sending pages).
var encPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// writeFrame serializes m as a single frame (length + body) and writes it in a
// single call to Write (avoids splitting it into two segments with NODELAY).
func writeFrame(w io.Writer, m protocol.Msg) error {
	b := encPool.Get().(*bytes.Buffer)
	defer encPool.Put(b)
	b.Reset()

	var hdr [hdrLen]byte
	b.Write(hdr[:]) // reserve 4 bytes to patch the length at the end

	b.WriteByte(byte(m.Kind))
	var n8 [8]byte
	binary.BigEndian.PutUint64(n8[:], uint64(int64(m.Page)))
	b.Write(n8[:])
	binary.BigEndian.PutUint64(n8[:], uint64(m.Value))
	b.Write(n8[:])
	binary.BigEndian.PutUint64(n8[:], uint64(int64(m.From)))
	b.Write(n8[:])
	var n4 [4]byte
	binary.BigEndian.PutUint32(n4[:], uint32(len(m.Data)))
	b.Write(n4[:])
	b.Write(m.Data)

	raw := b.Bytes()
	binary.BigEndian.PutUint32(raw[:hdrLen], uint32(len(raw)-hdrLen))
	_, err := w.Write(raw)
	return err
}

// readFrame reads a complete frame and decodes it into protocol.Msg.
func readFrame(r io.Reader) (protocol.Msg, error) {
	var hb [hdrLen]byte
	if _, err := io.ReadFull(r, hb[:]); err != nil {
		return protocol.Msg{}, err
	}
	n := binary.BigEndian.Uint32(hb[:])
	if n < bodyFixed || n > maxFrame {
		return protocol.Msg{}, fmt.Errorf("transport: marco inválido (%d bytes)", n)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return protocol.Msg{}, err
	}

	var m protocol.Msg
	m.Kind = protocol.Kind(body[0])
	off := 1
	m.Page = int(int64(binary.BigEndian.Uint64(body[off:])))
	off += 8
	m.Value = int64(binary.BigEndian.Uint64(body[off:]))
	off += 8
	m.From = int(int64(binary.BigEndian.Uint64(body[off:])))
	off += 8
	dl := int(binary.BigEndian.Uint32(body[off:]))
	off += 4
	if dl > len(body)-off {
		return protocol.Msg{}, fmt.Errorf("transport: DataLen %d excede el marco", dl)
	}
	if dl > 0 {
		m.Data = append([]byte(nil), body[off:off+dl]...)
	}
	return m, nil
}

// ───────────────────────── TCP (tuned, medium-agnostic) ─────────────────────────

// TCP is the PRIMARY datapath transport (ADR-009): it keeps a pool of persistent
// connections per peer, uses binary framing and TCP_NODELAY. The same code serves
// over WiFi and cable without reconfiguration (FR-003a).
type TCP struct {
	ln    net.Listener
	mu    sync.RWMutex
	addrs []string // address per node id

	poolMu sync.Mutex
	pool   map[int][]*pooledConn

	dialTimeout time.Duration // limit for establishing a new connection
	ioTimeout   time.Duration // limit per operation (generous: valid for WiFi and cable)
	idleTimeout time.Duration // the server closes idle connections after this

	// client counters (US-022)
	inflight       atomic.Int64
	sendErrors     atomic.Int64
	msgsSent       atomic.Int64
	bytesSent      atomic.Int64
	latencyNsTotal atomic.Int64
	latencyCount   atomic.Int64

	// server counters (US-022)
	msgsRecv  atomic.Int64
	bytesRecv atomic.Int64
}

// pooledConn pairs a connection with its buffered reader (fewer syscalls).
type pooledConn struct {
	c net.Conn
	r *bufio.Reader
}

// ListenTCP starts the server (":0" = ephemeral port) dispatching to h.
func ListenTCP(addr string, h Handler) (*TCP, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	t := &TCP{
		ln:          ln,
		pool:        map[int][]*pooledConn{},
		dialTimeout: 3 * time.Second,
		ioTimeout:   10 * time.Second,  // high/variable WiFi RTT without false timeouts
		idleTimeout: 120 * time.Second, // keep the pool's connections alive
	}
	go t.serve(h)
	return t, nil
}

// Addr returns the resolved listening address.
func (t *TCP) Addr() string { return t.ln.Addr().String() }

// SetPeers sets the addresses of all nodes (index = id).
func (t *TCP) SetPeers(addrs []string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.addrs = append([]string(nil), addrs...)
}

func (t *TCP) peer(node int) (string, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if node < 0 || node >= len(t.addrs) {
		return "", fmt.Errorf("transport: nodo %d sin dirección configurada (%d peers)", node, len(t.addrs))
	}
	return t.addrs[node], nil
}

// Send sends m to the target node, reusing a connection from the pool, and
// returns the response. If a reused connection is in a bad state (the peer closed
// it due to inactivity), it is retried once with a new connection.
func (t *TCP) Send(node int, m protocol.Msg) (protocol.Msg, error) {
	t0 := time.Now()
	t.inflight.Add(1)
	defer t.inflight.Add(-1)
	var resp protocol.Msg
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		var pc *pooledConn
		var fresh bool
		pc, fresh, err = t.getConn(node)
		if err != nil {
			return protocol.Msg{}, err // dial failure / unconfigured node: do not retry
		}
		var delivered bool
		resp, delivered, err = exchange(pc, m, t.ioTimeout)
		if err == nil {
			t.putConn(node, pc)
			t.msgsSent.Add(1)
			t.bytesSent.Add(int64(hdrLen + bodyFixed + len(m.Data)))
			elapsed := time.Since(t0).Nanoseconds()
			t.latencyNsTotal.Add(elapsed)
			t.latencyCount.Add(1)
			return resp, nil
		}
		_ = pc.c.Close()
		// Retry ONLY if the connection was reused (pooled) AND the request was NOT
		// written: a new connection that fails is a real error, and if the request
		// was already delivered it is NOT retried (avoids duplicating non-idempotent
		// mutations such as OwnerWrite/OwnerRMW — at-most-once in the worst case).
		if fresh || delivered {
			t.sendErrors.Add(1)
			return protocol.Msg{}, err
		}
	}
	t.sendErrors.Add(1)
	return resp, err
}

// exchange writes the request and reads the response over a given connection.
// It returns delivered=true if the request was fully written (even if the read
// later fails): in that case retrying could duplicate the operation on the server.
func exchange(pc *pooledConn, m protocol.Msg, ioTimeout time.Duration) (protocol.Msg, bool, error) {
	_ = pc.c.SetWriteDeadline(time.Now().Add(ioTimeout))
	if err := writeFrame(pc.c, m); err != nil {
		return protocol.Msg{}, false, err // request NOT delivered: safe to retry
	}
	_ = pc.c.SetReadDeadline(time.Now().Add(ioTimeout))
	resp, err := readFrame(pc.r)
	return resp, true, err // request delivered
}

// getConn returns a connection from the pool or a new one (fresh=true if it was
// just established). It enables TCP_NODELAY on new connections.
func (t *TCP) getConn(node int) (*pooledConn, bool, error) {
	t.poolMu.Lock()
	if q := t.pool[node]; len(q) > 0 {
		pc := q[len(q)-1]
		t.pool[node] = q[:len(q)-1]
		t.poolMu.Unlock()
		return pc, false, nil
	}
	t.poolMu.Unlock()

	addr, err := t.peer(node)
	if err != nil {
		return nil, false, err // unconfigured node: error, not panic (like Mem.Send)
	}
	c, err := net.DialTimeout("tcp", addr, t.dialTimeout)
	if err != nil {
		return nil, false, err
	}
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	return &pooledConn{c: c, r: bufio.NewReader(c)}, true, nil
}

// putConn returns the connection to the pool (or closes it if the pool is full).
func (t *TCP) putConn(node int, pc *pooledConn) {
	t.poolMu.Lock()
	if len(t.pool[node]) < maxIdlePerPeer {
		t.pool[node] = append(t.pool[node], pc)
		t.poolMu.Unlock()
		return
	}
	t.poolMu.Unlock()
	_ = pc.c.Close()
}

// Close stops the server and closes the pool's connections.
func (t *TCP) Close() error {
	err := t.ln.Close()
	t.poolMu.Lock()
	for node, q := range t.pool {
		for _, pc := range q {
			_ = pc.c.Close()
		}
		delete(t.pool, node)
	}
	t.poolMu.Unlock()
	return err
}

// TCPMetrics groups the transport counters exposed by the node (US-022).
type TCPMetrics struct {
	Inflight       int64
	SendErrors     int64
	MsgsSent       int64 // messages sent successfully
	BytesSent      int64 // bytes on the wire (including framing)
	MsgsRecv       int64 // messages received by the server
	BytesRecv      int64 // bytes received (including framing)
	LatencyNsTotal int64 // sum of latencies of successful Sends (ns) — divide by LatencyCount for avg
	LatencyCount   int64 // number of latency measurements
}

// Metrics returns an atomic snapshot of the TCP transport counters.
func (t *TCP) Metrics() TCPMetrics {
	return TCPMetrics{
		Inflight:       t.inflight.Load(),
		SendErrors:     t.sendErrors.Load(),
		MsgsSent:       t.msgsSent.Load(),
		BytesSent:      t.bytesSent.Load(),
		MsgsRecv:       t.msgsRecv.Load(),
		BytesRecv:      t.bytesRecv.Load(),
		LatencyNsTotal: t.latencyNsTotal.Load(),
		LatencyCount:   t.latencyCount.Load(),
	}
}

func (t *TCP) serve(h Handler) {
	for {
		c, err := t.ln.Accept()
		if err != nil {
			return // listener closed
		}
		go t.handleConn(c, h)
	}
}

// handleConn serves a persistent connection: it reads frames and replies in a
// loop until the client closes it or the idle timeout expires.
func (t *TCP) handleConn(c net.Conn, h Handler) {
	defer c.Close()
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	r := bufio.NewReader(c)
	for {
		_ = c.SetReadDeadline(time.Now().Add(t.idleTimeout))
		m, err := readFrame(r)
		if err != nil {
			return // connection closed, idle, or invalid frame
		}
		t.msgsRecv.Add(1)
		t.bytesRecv.Add(int64(hdrLen + bodyFixed + len(m.Data)))
		_ = c.SetWriteDeadline(time.Now().Add(t.ioTimeout))
		if err := writeFrame(c, h(m)); err != nil {
			return
		}
	}
}

// ───────────────────────── Mem (in-process) ─────────────────────────

// Mem is a memory transport shared by all nodes of the process: Send dispatches
// synchronously to the Handler of the target node (no sockets). Useful for fast
// and deterministic tests; it exercises the same directory locking.
type Mem struct {
	mu       sync.RWMutex
	handlers map[int]Handler
}

// NewMem creates an in-memory transport registry.
func NewMem() *Mem { return &Mem{handlers: map[int]Handler{}} }

// Register associates the Handler with a node.
func (m *Mem) Register(node int, h Handler) {
	m.mu.Lock()
	m.handlers[node] = h
	m.mu.Unlock()
}

// Send invokes the Handler of the target node in the caller's goroutine.
func (m *Mem) Send(node int, msg protocol.Msg) (protocol.Msg, error) {
	m.mu.RLock()
	h := m.handlers[node]
	m.mu.RUnlock()
	if h == nil {
		return protocol.Msg{}, fmt.Errorf("transport mem: nodo %d no registrado", node)
	}
	return h(msg), nil
}

// Close is a no-op (there are no network resources).
func (m *Mem) Close() error { return nil }
