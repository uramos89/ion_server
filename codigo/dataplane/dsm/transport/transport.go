// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package transport abstrae el envío de mensajes DSM entre nodos del PLANO DE
// DATOS. La DSM (paquete dsm) depende de la interfaz Transport; así el mismo
// protocolo de coherencia corre sobre distintos transportes sin cambios:
//
//   - TCP: transporte PRIMARIO del datapath sobre Ethernet convencional, AFINADO
//     (ADR-009, spec 001/FR-003): conexiones persistentes *pooled* por peer,
//     framing binario len-prefixed (sin JSON/base64), TCP_NODELAY y buffers
//     reutilizados (sync.Pool). AGNÓSTICO AL MEDIO (FR-003a): el mismo binario
//     corre sobre WiFi y cable sin reconfiguración; un medio mejor (cable) baja
//     la latencia de forma transparente. Aceleradores específicos de medio
//     (AF_XDP/busy-poll) quedan como opción futura, nunca un requisito.
//   - Mem: en proceso, para pruebas rápidas y deterministas (sin sockets).
//
// Plano de datos: no importa el plano de control (INV-1).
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

	"github.com/uramos89/ion_server/codigo/dataplane/dsm/protocol"
)

// Handler procesa un mensaje entrante (lado servidor) y devuelve la respuesta.
type Handler func(protocol.Msg) protocol.Msg

// Transport envía un mensaje a otro nodo (por id) y espera su respuesta.
type Transport interface {
	Send(node int, m protocol.Msg) (protocol.Msg, error)
	Close() error
}

// ───────────────── Framing binario len-prefixed (ADR-009 / FR-003) ─────────────────
//
// Marco en el cable: [uint32 BE = longitud del cuerpo][cuerpo].
// Cuerpo: Kind(1) · Page(8 BE) · Value(8 BE) · From(8 BE) · DataLen(4 BE) · Data(DataLen).
// Sustituye al JSON+base64 anterior, que inflaba ~33 % el payload de página de
// 4 KiB y presionaba el GC. Es agnóstico al medio: idéntico sobre WiFi y cable.

const (
	hdrLen         = 4                  // prefijo de longitud
	bodyFixed      = 1 + 8 + 8 + 8 + 4 // Kind+Page+Value+From+DataLen
	maxFrame       = 1 << 20            // 1 MiB: cota anti-DoS (la página real es 4 KiB)
	maxIdlePerPeer = 8                  // conexiones ociosas conservadas por peer
)

// encPool reutiliza buffers de codificación (la ruta caliente al enviar páginas).
var encPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// writeFrame serializa m como un único marco (longitud + cuerpo) y lo escribe en
// una sola llamada a Write (evita fragmentar en dos segmentos con NODELAY).
func writeFrame(w io.Writer, m protocol.Msg) error {
	b := encPool.Get().(*bytes.Buffer)
	defer encPool.Put(b)
	b.Reset()

	var hdr [hdrLen]byte
	b.Write(hdr[:]) // reservar 4 bytes para parchear la longitud al final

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

// readFrame lee un marco completo y lo decodifica a protocol.Msg.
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

// ───────────────────────── TCP (afinado, agnóstico al medio) ─────────────────────────

// TCP es el transporte PRIMARIO del datapath (ADR-009): mantiene un pool de
// conexiones persistentes por peer, usa framing binario y TCP_NODELAY. El mismo
// código sirve sobre WiFi y cable sin reconfiguración (FR-003a).
type TCP struct {
	ln    net.Listener
	mu    sync.RWMutex
	addrs []string // dirección por id de nodo

	poolMu sync.Mutex
	pool   map[int][]*pooledConn

	dialTimeout time.Duration // tope para establecer una conexión nueva
	ioTimeout   time.Duration // tope por operación (generoso: vale WiFi y cable)
	idleTimeout time.Duration // el servidor cierra conexiones ociosas tras esto

	// contadores cliente (US-022)
	inflight       atomic.Int64
	sendErrors     atomic.Int64
	msgsSent       atomic.Int64
	bytesSent      atomic.Int64
	latencyNsTotal atomic.Int64
	latencyCount   atomic.Int64

	// contadores servidor (US-022)
	msgsRecv  atomic.Int64
	bytesRecv atomic.Int64
}

// pooledConn empareja una conexión con su lector buffered (menos syscalls).
type pooledConn struct {
	c net.Conn
	r *bufio.Reader
}

// ListenTCP arranca el servidor (":0" = puerto efímero) despachando a h.
func ListenTCP(addr string, h Handler) (*TCP, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	t := &TCP{
		ln:          ln,
		pool:        map[int][]*pooledConn{},
		dialTimeout: 3 * time.Second,
		ioTimeout:   10 * time.Second,  // RTT alto/variable de WiFi sin falsos timeouts
		idleTimeout: 120 * time.Second, // mantener vivas las conexiones del pool
	}
	go t.serve(h)
	return t, nil
}

// Addr devuelve la dirección de escucha resuelta.
func (t *TCP) Addr() string { return t.ln.Addr().String() }

// SetPeers fija las direcciones de todos los nodos (índice = id).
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

// Send envía m al nodo destino reutilizando una conexión del pool y devuelve la
// respuesta. Si una conexión reutilizada está en mal estado (el peer la cerró por
// inactividad), se reintenta una vez con una conexión nueva.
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
			return protocol.Msg{}, err // fallo de dial / nodo no configurado: no reintentar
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
		// Reintentar SOLO si la conexión era reutilizada (pooled) Y el request NO
		// llegó a escribirse: una conexión nueva que falla es un error real, y si
		// el request ya se entregó NO se reintenta (evita duplicar mutaciones no
		// idempotentes como OwnerWrite/OwnerRMW — at-most-once en el peor caso).
		if fresh || delivered {
			t.sendErrors.Add(1)
			return protocol.Msg{}, err
		}
	}
	t.sendErrors.Add(1)
	return resp, err
}

// exchange escribe el request y lee el response sobre una conexión dada. Devuelve
// delivered=true si el request se escribió por completo (aunque luego falle la
// lectura): en ese caso reintentar podría duplicar la operación en el servidor.
func exchange(pc *pooledConn, m protocol.Msg, ioTimeout time.Duration) (protocol.Msg, bool, error) {
	_ = pc.c.SetWriteDeadline(time.Now().Add(ioTimeout))
	if err := writeFrame(pc.c, m); err != nil {
		return protocol.Msg{}, false, err // request NO entregado: seguro reintentar
	}
	_ = pc.c.SetReadDeadline(time.Now().Add(ioTimeout))
	resp, err := readFrame(pc.r)
	return resp, true, err // request entregado
}

// getConn devuelve una conexión del pool o una nueva (fresh=true si se acaba de
// establecer). Activa TCP_NODELAY en las conexiones nuevas.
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
		return nil, false, err // nodo no configurado: error, no panic (como Mem.Send)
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

// putConn devuelve la conexión al pool (o la cierra si el pool está lleno).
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

// Close detiene el servidor y cierra las conexiones del pool.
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

// TCPMetrics agrupa los contadores de transporte expuestos por el nodo (US-022).
type TCPMetrics struct {
	Inflight       int64
	SendErrors     int64
	MsgsSent       int64 // mensajes enviados exitosamente
	BytesSent      int64 // bytes en el cable (incluyendo framing)
	MsgsRecv       int64 // mensajes recibidos por el servidor
	BytesRecv      int64 // bytes recibidos (incluyendo framing)
	LatencyNsTotal int64 // suma de latencias Send exitosos (ns) — divide por LatencyCount para avg
	LatencyCount   int64 // número de mediciones de latencia
}

// Metrics devuelve una instantánea atómica de los contadores de transporte TCP.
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
			return // listener cerrado
		}
		go t.handleConn(c, h)
	}
}

// handleConn atiende una conexión persistente: lee marcos y responde en bucle
// hasta que el cliente la cierra o expira el idle timeout.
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
			return // conexión cerrada, ociosa o marco inválido
		}
		t.msgsRecv.Add(1)
		t.bytesRecv.Add(int64(hdrLen + bodyFixed + len(m.Data)))
		_ = c.SetWriteDeadline(time.Now().Add(t.ioTimeout))
		if err := writeFrame(c, h(m)); err != nil {
			return
		}
	}
}

// ───────────────────────── Mem (en proceso) ─────────────────────────

// Mem es un transporte en memoria compartido por todos los nodos del proceso:
// Send despacha de forma síncrona al Handler del nodo destino (sin sockets). Útil
// para pruebas rápidas y deterministas; ejercita el mismo bloqueo del directorio.
type Mem struct {
	mu       sync.RWMutex
	handlers map[int]Handler
}

// NewMem crea un registro de transporte en memoria.
func NewMem() *Mem { return &Mem{handlers: map[int]Handler{}} }

// Register asocia el Handler de un nodo.
func (m *Mem) Register(node int, h Handler) {
	m.mu.Lock()
	m.handlers[node] = h
	m.mu.Unlock()
}

// Send invoca el Handler del nodo destino en la goroutine del llamante.
func (m *Mem) Send(node int, msg protocol.Msg) (protocol.Msg, error) {
	m.mu.RLock()
	h := m.handlers[node]
	m.mu.RUnlock()
	if h == nil {
		return protocol.Msg{}, fmt.Errorf("transport mem: nodo %d no registrado", node)
	}
	return h(msg), nil
}

// Close es no-op (no hay recursos de red).
func (m *Mem) Close() error { return nil }
