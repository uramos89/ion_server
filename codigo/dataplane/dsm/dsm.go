// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package dsm es la DSM REAL distribuida por red de ION Server: coherencia
// write-invalidate estilo Ivy con MANAGER fijo (ancla = page mod N) y MIGRACIÓN de
// propiedad gobernada por la localidad (specs US-011/US-020/US-021/US-070).
//
// Camino estable (caso contendido): el ancla es el dueño por defecto y sirve la
// página; los demás van por el ancla (home-based, probado con -race). MIGRACIÓN
// (RebalanceLocality): cuando un nodo remoto domina los accesos a una página, el
// ancla traspasa la PROPIEDAD (value + copyset) a ese nodo con un handoff ATÓMICO
// sostenido bajo el anchorLock (owner se fija como ÚLTIMO paso); luego ese nodo la
// sirve localmente (ganancia de localidad). El ancla nunca migra en cada escritura
// (evita el ping-pong de propiedad), solo en el rebalanceo gobernado.
//
// La latencia real se mide en el lab sobre Ethernet cableado (RNF-01 / ADR-009:
// TCP afinado, sin NICs RDMA). Este paquete valida la CORRECTITUD del protocolo.
// Plano de datos: no importa el plano de control (INV-1).
package dsm

import (
	"sync"
	"sync/atomic"

	"github.com/uramos89/ion_server/codigo/dataplane/dsm/directory"
	"github.com/uramos89/ion_server/codigo/dataplane/dsm/falsesharing"
	"github.com/uramos89/ion_server/codigo/dataplane/dsm/locality"
	"github.com/uramos89/ion_server/codigo/dataplane/dsm/protocol"
	"github.com/uramos89/ion_server/codigo/dataplane/dsm/transport"
)

// Metrics agrega los contadores que alimentarían el catálogo ion_* (RF-24).
type Metrics struct {
	Local              int64 // accesos servidos localmente (dueño propio o caché)
	Remote             int64 // accesos que cruzaron el transporte
	Invalidations      int64
	Messages           int64
	FalseSharing       int64 // escrituras detectadas como thrashing (RF-05)
	Migrations         int64 // páginas re-homeadas por localidad (RF-08/09)
	MigrationsSkipped  int64 // migraciones evitadas por el gobernador (contención/cooldown)
	TransportInflight  int64 // operaciones Send en curso en el transporte TCP
	TransportErrors    int64 // errores definitivos de Send en el transporte TCP
	BatchedInvalidSend int64 // mensajes BatchInvalidate enviados (US-016)
}

// migrationCooldownRounds: rondas de RebalanceLocality que una página espera tras
// migrar antes de poder volver a migrar (anti-flapping).
const migrationCooldownRounds = 3

// Node es un nodo de la DSM distribuida (roles ancla y dueño con locks separados).
type Node struct {
	id, n    int
	mgr      *directory.Manager // rol ANCLA de las páginas que ancla (home=page mod N)
	home     *directory.Home    // rol DUEÑO de las páginas que posee
	fs       *falsesharing.Detector
	loc      locality.Placer
	tr       transport.Transport
	cacheMu  sync.Mutex
	cache    map[int]int64 // copias Shared de páginas remotas
	migMu    sync.Mutex
	cooldown map[int]int // páginas en cooldown de migración (anti-flapping)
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

// WritePair es una pareja (página, valor) para BatchWrite (US-016).
type WritePair struct {
	Page  int
	Value int64
}

// PageMove es una recomendación/ejecución de migración de página.
type PageMove struct {
	Page int `json:"page"`
	From int `json:"from"`
	To   int `json:"to"`
}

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

// Addr devuelve la dirección de escucha del transporte, si la tiene (TCP).
func (nd *Node) Addr() string {
	if a, ok := nd.tr.(interface{ Addr() string }); ok {
		return a.Addr()
	}
	return ""
}

// ID devuelve el id del nodo.
func (nd *Node) ID() int { return nd.id }

// SetPeers fija las direcciones de todos los nodos (TCP).
func (nd *Node) SetPeers(addrs []string) {
	if p, ok := nd.tr.(interface{ SetPeers([]string) }); ok {
		p.SetPeers(addrs)
	}
}

// Close detiene el nodo.
func (nd *Node) Close() error { return nd.tr.Close() }

// Metrics devuelve una instantánea consistente de los contadores.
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

// LocalHitRate = accesos locales / accesos totales (RNF-03).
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

// send cuenta el mensaje y lo envía por el transporte.
func (nd *Node) send(node int, m protocol.Msg) (protocol.Msg, error) {
	atomic.AddInt64(&nd.m.Messages, 1)
	return nd.tr.Send(node, m)
}

// batchSendInval envía un BatchInvalidate al nodo `node` con todas las `pages`.
// Se usa en el camino BatchWrite (US-016): reemplaza N mensajes Invalidate por 1.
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

// handle es el lado servidor: ancla (ReadReq/WriteReq/RMWAddReq), dueño
// (ShareReq/OwnerWrite/OwnerRMW/RevokeReq/GrantReq) y sharer (Invalidate/BatchInvalidate).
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

// invalidate ordena a `node` descartar su copia de `page` (local si es uno mismo).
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

// ───────── lado ANCLA: sirve bajo anchorLock (serializa con la migración) ─────────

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

// ───────── lado CLIENTE (originador): cuenta Local/Remote una vez ─────────

// Read devuelve el valor de page visto por este nodo.
func (nd *Node) Read(page int) (int64, error) {
	if homeOf(page, nd.n) == nd.id {
		v, remote, err := nd.anchorServeRead(page, nd.id)
		if err != nil {
			return 0, err
		}
		nd.countAccess(remote)
		return v, nil
	}
	if v, ok := nd.home.TryRead(page, nd.id); ok { // dueño migrado: local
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

// Write fija el valor de page (write-invalidate).
func (nd *Node) Write(page int, value int64) error {
	if homeOf(page, nd.n) == nd.id {
		remote, err := nd.anchorServeWrite(page, nd.id, value)
		if err != nil {
			return err
		}
		nd.countAccess(remote)
		return nil
	}
	if nd.home.TryWrite(page, nd.id, value, func(s int) { nd.invalidate(s, page) }) { // dueño migrado
		atomic.AddInt64(&nd.m.Local, 1)
		return nil
	}
	atomic.AddInt64(&nd.m.Remote, 1)
	_, err := nd.send(homeOf(page, nd.n), protocol.Msg{Kind: protocol.WriteReq, Page: page, Value: value, From: nd.id})
	return err
}

// RMWAdd ejecuta una suma atómica sobre page y devuelve el nuevo valor.
func (nd *Node) RMWAdd(page int, delta int64) (int64, error) {
	if homeOf(page, nd.n) == nd.id {
		v, remote, err := nd.anchorServeRMW(page, nd.id, delta)
		if err != nil {
			return 0, err
		}
		nd.countAccess(remote)
		return v, nil
	}
	if v, ok := nd.home.TryRMWAdd(page, nd.id, delta, func(s int) { nd.invalidate(s, page) }); ok { // dueño migrado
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

// BatchWrite escribe múltiples páginas reduciendo mensajes TCP (US-016).
//
// Para las páginas donde este nodo es ANCLA Y DUEÑO, usa Home.WriteBatch que:
//   - Adquiere todos los ownerLock en orden ascendente (sin deadlock)
//   - Actualiza todos los valores
//   - Colecta sharer→páginas y envía UN BatchInvalidate por sharer (vs N×M individuales)
//   - Libera los locks solo después de que todos los BatchInvalidate reciben ACK
//
// Para el resto cae al camino individual Write().
func (nd *Node) BatchWrite(pairs []WritePair) error {
	// Agrupar pares por ancla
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
			// remote anchor: fallback individual (optimizable con BulkWriteReq en S14+)
			for _, p := range g.pairs {
				if err := nd.Write(p.Page, p.Value); err != nil {
					return err
				}
			}
			continue
		}

		// local anchor + local owner path: usa WriteBatch para coalescing de invalidaciones
		ops := make([]directory.WriteOp, 0, len(g.pairs))
		fallback := g.pairs[:0:0]
		for _, p := range g.pairs {
			if nd.home.Held(p.Page) {
				ops = append(ops, directory.WriteOp{Page: p.Page, Writer: nd.id, Value: p.Value})
			} else {
				// la propiedad está en otro nodo (migrada): usar Write individual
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

// ───────── MIGRACIÓN (rebalanceo gobernado por localidad) ─────────

// LocalityAdvice devuelve las páginas de este ancla que convendría migrar al nodo
// que más las accede (RF-08/09). El "home actual" es el dueño actual.
func (nd *Node) LocalityAdvice() []PageMove {
	curHome := func(p int) int { return nd.mgr.OwnerOf(p, homeOf(p, nd.n)) }
	moves := nd.loc.Recommendations(curHome)
	out := make([]PageMove, 0, len(moves))
	for _, mv := range moves {
		out = append(out, PageMove{Page: mv.Page, From: curHome(mv.Page), To: mv.To})
	}
	return out
}

// RebalanceLocality ejecuta las recomendaciones de migración (LaS), GOBERNADAS:
// no migra páginas en contención (false-sharing, Regla 11 del pre-mortem) ni en
// cooldown tras una migración reciente (anti-flapping). Devuelve el nº de páginas
// migradas. Es una operación de control (no se migra por escritura).
func (nd *Node) RebalanceLocality() int {
	nd.tickCooldowns()
	count := 0
	for _, mv := range nd.LocalityAdvice() {
		if nd.fs.Flagged(mv.Page) { // contención: mejor home-based que ping-pong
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

// migrate traspasa la propiedad de page al nodo `to` con un handoff atómico bajo
// el anchorLock: revoca al dueño actual (devuelve value, invalida copyset), concede
// a `to`, y fija owner=to como ÚLTIMO paso. Si la concesión falla, el ancla retiene
// el valor (evita el limbo). Devuelve true si hubo migración.
func (nd *Node) migrate(page, to int) bool {
	if to == nd.id {
		return false
	}
	moved := false
	_ = nd.mgr.With(page, nd.id, func(owner int) (int, error) {
		if owner == to {
			return owner, nil // ya es dueño
		}
		var v int64
		if owner == nd.id {
			v = nd.home.Release(page, func(s int) { nd.invalidate(s, page) })
		} else {
			r, e := nd.send(owner, protocol.Msg{Kind: protocol.RevokeReq, Page: page, From: nd.id})
			if e != nil {
				return owner, nil // aborta: conserva el dueño actual
			}
			v = r.Value
		}
		if _, e := nd.send(to, protocol.Msg{Kind: protocol.GrantReq, Page: page, Value: v, From: nd.id}); e != nil {
			nd.home.Take(page, v) // el ancla retiene el valor en lugar de perderlo
			moved = true
			return nd.id, nil
		}
		atomic.AddInt64(&nd.m.Migrations, 1)
		moved = true
		return to, nil
	})
	return moved
}

// ───────── construcción de clústeres ─────────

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

// NewMemCluster crea n nodos sobre el transporte en memoria (sin sockets).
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

// CloseCluster cierra todos los nodos (ignora los nil).
func CloseCluster(nodes []*Node) {
	for _, nd := range nodes {
		if nd != nil {
			_ = nd.Close()
		}
	}
}
