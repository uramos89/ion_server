// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package backend es el backend del plano de control (RF-18/21/23/27/28):
// agrega el inventario de los agentes en una vista unificada (RF-21), expone una
// API REST + SSE hacia la consola y aplica RBAC por token (RF-27, ISO 27001).
//
// En producción habla gRPC con los agentes (control.proto) sobre la red de
// gestión segregada; aquí HTTP+JSON (PoC). Independencia de planos (§2.4-g): si
// el backend cae, el huésped sigue; los agentes operan con last-known-good.
//
// Las mutaciones (compose/drain/evict/role/lifecycle) son STUBS de PoC: registran
// auditoría (RF-27) y devuelven OpStatus, pero NO tocan datapath (no existe aún).
package backend

import (
	"context"
	"crypto/rsa"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	ionv1 "github.com/uramos89/ion_server/codigo/control-plane/proto/ion/v1"
)

const (
	// maxBodyBytes acota el cuerpo de las mutaciones (anti-DoS de memoria).
	maxBodyBytes = 1 << 20 // 1 MiB
	// maxAuditEntries acota el log de auditoría en memoria (ring buffer).
	maxAuditEntries = 1000
)

// Backend agrega N agentes. AgentURLs son las URLs base de cada agente.
type Backend struct {
	AgentURLs []string
	Token     string // RBAC legacy: bearer estático; vacío = sin auth (solo PoC)
	JWTSecret []byte // US-120: si != nil, RBAC por roles vía JWT HS256 (precede a Token)
	JWKSurl   string // US-120 RS256: si != "" y JWTSecret == nil, usa OIDC RS256 vía JWKS
	jwksMu sync.Mutex
	jwksC  *JWKSCache // caché JWKS TTL; init lazy en getJWKSKey
	Client    *http.Client
	Log       *slog.Logger

	mu    sync.Mutex
	audit []ionv1.OpStatus
	seq   int64
}

func New(agentURLs []string, token string) *Backend {
	return &Backend{
		AgentURLs: agentURLs,
		Token:     token,
		Client:    &http.Client{Timeout: 3 * time.Second},
		Log:       slog.Default(),
	}
}

// AggregateResult es la vista unificada (RF-21) más el estado de alcance de los
// nodos: la degradación se reporta de forma explícita (INV-2), no se traga.
type AggregateResult struct {
	View        ionv1.AggregateView `json:"view"`
	Reached     []string            `json:"reached"`
	Unreachable []string            `json:"unreachable"`
}

// nodeStats es el subconjunto de /v1/stats que el backend necesita para la
// localidad agregada (RF-24). Las claves coinciden con los campos de DSMStats.
type nodeStats struct {
	AccessLocal  int64
	AccessRemote int64
}

// Aggregate consulta a cada agente y construye la vista unificada (RF-21).
// Un agente caído se excluye y se anota en Unreachable (INV-2). Solo devuelve
// error si NINGÚN agente respondió (degradación total). Usa un contexto de fondo;
// para cancelar junto con la petición (p.ej. SSE) usa AggregateCtx.
func (b *Backend) Aggregate() (AggregateResult, error) {
	return b.AggregateCtx(context.Background())
}

// AggregateCtx es como Aggregate pero propaga ctx a las llamadas salientes: al
// cancelarse (cliente SSE desconectado) las peticiones a los agentes se abortan
// en vez de seguir consumiendo hasta el timeout (evita amplificar carga).
func (b *Backend) AggregateCtx(ctx context.Context) (AggregateResult, error) {
	var res AggregateResult
	var localAcc, remoteAcc int64
	for _, base := range b.AgentURLs {
		inv, err := b.fetchInventory(ctx, base)
		if err != nil {
			res.Unreachable = append(res.Unreachable, base)
			b.logger().Warn("agente no alcanzable; excluido de la vista", "agent", base, "err", err)
			continue
		}
		res.Reached = append(res.Reached, inv.NodeID)
		res.View.TotalVCPUs += inv.Cores
		res.View.RAMTotal += inv.RAMBytes
		role := "worker"
		if len(res.View.PerNode) == 0 {
			role = "primary" // el primer nodo alcanzado actúa de primario (PoC)
		}
		res.View.PerNode = append(res.View.PerNode, ionv1.NodeContribution{
			NodeID: inv.NodeID, VCPUs: inv.Cores, RAMBytes: inv.RAMBytes, Role: role,
		})
		if st, err := b.fetchStats(ctx, base); err == nil {
			localAcc += st.AccessLocal
			remoteAcc += st.AccessRemote
		}
		if h, err := b.fetchHealth(ctx, base); err == nil {
			res.View.NodeHealths = append(res.View.NodeHealths, h)
		}
	}
	res.View.RAMFree = res.View.RAMTotal - res.View.RAMUsed
	if t := localAcc + remoteAcc; t > 0 {
		res.View.LocalityHitRate = float64(localAcc) / float64(t)
	}
	if len(b.AgentURLs) > 0 && len(res.Reached) == 0 {
		return res, fmt.Errorf("ningún agente alcanzable (%d configurados)", len(b.AgentURLs))
	}
	return res, nil
}

func (b *Backend) fetchInventory(ctx context.Context, base string) (ionv1.NodeInventory, error) {
	var inv ionv1.NodeInventory
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/inventory", nil)
	if err != nil {
		return inv, err
	}
	resp, err := b.Client.Do(req)
	if err != nil {
		return inv, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return inv, fmt.Errorf("agente %s: status %d", base, resp.StatusCode)
	}
	return inv, json.NewDecoder(resp.Body).Decode(&inv)
}

func (b *Backend) fetchHealth(ctx context.Context, base string) (ionv1.HealthSample, error) {
	var h ionv1.HealthSample
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/health", nil)
	if err != nil {
		return h, err
	}
	resp, err := b.Client.Do(req)
	if err != nil {
		return h, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return h, fmt.Errorf("agente %s: health status %d", base, resp.StatusCode)
	}
	return h, json.NewDecoder(resp.Body).Decode(&h)
}

func (b *Backend) fetchStats(ctx context.Context, base string) (nodeStats, error) {
	var st nodeStats
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/stats", nil)
	if err != nil {
		return st, err
	}
	resp, err := b.Client.Do(req)
	if err != nil {
		return st, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return st, fmt.Errorf("agente %s: stats status %d", base, resp.StatusCode)
	}
	return st, json.NewDecoder(resp.Body).Decode(&st)
}

// Handler devuelve el http.Handler del backend (REST + SSE), con RBAC por rol.
// Rutas conformes a documentacion/desarrollo/12 §3 (prefijo /api/v1). Las lecturas
// exigen >= viewer; las mutaciones >= operator (US-120, contrato §2/§3).
func (b *Backend) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/cluster/nodes", b.auth(scopeRead, b.handleNodes))
	mux.HandleFunc("POST /api/v1/cluster/compose", b.auth(scopeMutate, b.handleCompose))
	mux.HandleFunc("GET /api/v1/guest/aggregate", b.auth(scopeRead, b.handleAggregate))
	mux.HandleFunc("POST /api/v1/guest/start", b.auth(scopeMutate, b.handleLifecycle("start")))
	mux.HandleFunc("POST /api/v1/guest/stop", b.auth(scopeMutate, b.handleLifecycle("stop")))
	mux.HandleFunc("POST /api/v1/guest/reboot", b.auth(scopeMutate, b.handleLifecycle("reboot")))
	mux.HandleFunc("POST /api/v1/nodes/{id}/drain", b.auth(scopeMutate, b.handleNodeOp("drain")))
	mux.HandleFunc("POST /api/v1/nodes/{id}/evict", b.auth(scopeMutate, b.handleNodeOp("evict")))
	mux.HandleFunc("POST /api/v1/nodes/{id}/role", b.auth(scopeMutate, b.handleSetRole))
	mux.HandleFunc("GET /api/v1/stream/metrics", b.auth(scopeRead, b.handleStream))
	mux.HandleFunc("GET /api/v1/stream/events", b.auth(scopeRead, b.handleEvents))
	mux.HandleFunc("GET /api/v1/audit", b.auth(scopeRead, b.handleAudit))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	return mux
}

// auth aplica RBAC (RF-27, US-120) según el scope de la ruta:
//   - Modo JWT HS256 (JWTSecret != nil): exige Bearer JWT válido y rol suficiente
//     (lectura >= viewer, mutación >= operator); 401 si falta/inválido, 403 si el
//     rol es insuficiente. El sujeto se propaga al audit log.
//   - Modo JWT RS256 (JWKSurl != "" y JWTSecret == nil): obtiene la clave pública
//     desde el JWKS endpoint del IdP y valida con RS256.
//   - Modo legacy (solo Token): bearer estático sin separación de roles.
//   - Sin nada configurado: abierto (solo PoC; el binario falla-cerrado salvo -insecure).
func (b *Backend) auth(sc scope, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if len(b.JWTSecret) > 0 {
			authz := r.Header.Get("Authorization")
			if !strings.HasPrefix(authz, "Bearer ") {
				b.logger().Warn("RBAC: falta bearer JWT", "path", r.URL.Path)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			claims, err := parseJWTHS256(strings.TrimPrefix(authz, "Bearer "), b.JWTSecret, time.Now())
			if err != nil {
				b.logger().Warn("RBAC: JWT inválido", "path", r.URL.Path, "err", err)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if roleRank(claims.Role) < sc.minRank() {
				b.logger().Warn("RBAC: rol insuficiente", "path", r.URL.Path, "sub", claims.Sub, "role", claims.Role)
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next(w, r.WithContext(context.WithValue(r.Context(), subjectKey, claims.Sub)))
			return
		}
		if b.JWKSurl != "" && len(b.JWTSecret) == 0 {
			authz := r.Header.Get("Authorization")
			if !strings.HasPrefix(authz, "Bearer ") {
				b.logger().Warn("RBAC RS256: falta bearer JWT", "path", r.URL.Path)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			kid := jwtKid(strings.TrimPrefix(authz, "Bearer "))
			pubKey, err := b.getJWKSKey(r.Context(), kid)
			if err != nil {
				b.logger().Warn("RBAC RS256: no se pudo obtener JWKS", "path", r.URL.Path, "err", err)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			claims, err := parseJWTRS256(strings.TrimPrefix(authz, "Bearer "), pubKey, time.Now())
			if err != nil {
				b.logger().Warn("RBAC RS256: JWT inválido", "path", r.URL.Path, "err", err)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if roleRank(claims.Role) < sc.minRank() {
				b.logger().Warn("RBAC RS256: rol insuficiente", "path", r.URL.Path, "sub", claims.Sub, "role", claims.Role)
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next(w, r.WithContext(context.WithValue(r.Context(), subjectKey, claims.Sub)))
			return
		}
		if b.Token != "" {
			want := []byte("Bearer " + b.Token)
			got := []byte(r.Header.Get("Authorization"))
			if subtle.ConstantTimeCompare(got, want) != 1 {
				b.logger().Warn("RBAC: petición no autorizada", "path", r.URL.Path, "remote", r.RemoteAddr)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		next(w, r)
	}
}


func (b *Backend) getJWKSKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	b.jwksMu.Lock()
	if b.jwksC == nil {
		b.jwksC = NewJWKSCache(0)
	}
	c := b.jwksC
	b.jwksMu.Unlock()
	return c.Get(ctx, b.JWKSurl, kid)
}

func (b *Backend) handleNodes(w http.ResponseWriter, r *http.Request) {
	invs := []ionv1.NodeInventory{}
	for _, base := range b.AgentURLs {
		if inv, err := b.fetchInventory(r.Context(), base); err == nil {
			invs = append(invs, inv)
		} else {
			b.logger().Warn("inventario no disponible", "agent", base, "err", err)
		}
	}
	b.writeJSON(w, invs)
}

func (b *Backend) handleAggregate(w http.ResponseWriter, r *http.Request) {
	res, err := b.AggregateCtx(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	b.writeJSON(w, res.View)
}

func (b *Backend) handleCompose(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var c ionv1.Composition
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		http.Error(w, "JSON inválido: "+err.Error(), http.StatusBadRequest)
		return
	}
	st := b.record(subjectFromCtx(r), "compose: máquina con %d nodos, perfil=%q (PoC: sin datapath, no arranca huésped)", len(c.Nodes), c.Profile)
	b.writeJSON(w, ionv1.MachineRef{MachineID: "machine-" + st.AuditID})
}

func (b *Backend) handleLifecycle(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st := b.record(subjectFromCtx(r), "guest %s (PoC: sin datapath, no afecta a ningún huésped real)", action)
		b.writeJSON(w, st)
	}
}

func (b *Backend) handleNodeOp(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if id == "" {
			http.Error(w, "falta node id", http.StatusBadRequest)
			return
		}
		st := b.record(subjectFromCtx(r), "nodo %s: %s (PoC: registrado, sin migración de páginas/vCPU)", id, op)
		b.writeJSON(w, st)
	}
}

func (b *Backend) handleSetRole(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req ionv1.SetRoleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "JSON inválido: "+err.Error(), http.StatusBadRequest)
		return
	}
	switch req.Role {
	case "primary", "worker", "spare":
	default:
		http.Error(w, "rol inválido (primary|worker|spare)", http.StatusBadRequest)
		return
	}
	st := b.record(subjectFromCtx(r), "nodo %s: set role=%s (PoC)", id, req.Role)
	b.writeJSON(w, st)
}

// handleStream emite la vista agregada por SSE periódicamente (RF-21/24), hasta
// que el cliente se desconecta (respeta r.Context()).
func (b *Backend) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming no soportado", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	send := func() bool {
		res, aerr := b.AggregateCtx(r.Context())
		if aerr != nil {
			// Degradación TOTAL: señalizar explícitamente en vez de emitir una vista
			// en cero (indistinguible de un clúster sano vacío) — honra INV-2 en SSE.
			if _, err := fmt.Fprintf(w, "event: error\ndata: %q\n\n", aerr.Error()); err != nil {
				return false
			}
			flusher.Flush()
			return true
		}
		data, err := json.Marshal(res.View)
		if err != nil {
			b.logger().Error("marshal SSE aggregate", "err", err)
			return true
		}
		if _, err := fmt.Fprintf(w, "event: aggregate\ndata: %s\n\n", data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	if !send() {
		return
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if !send() {
				return
			}
		}
	}
}

// handleEvents emite por SSE el estado de alcance del clúster (alertas/timeline,
// RF-25): un heartbeat periódico con nodos alcanzados/caídos.
func (b *Backend) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming no soportado", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	send := func() bool {
		res, _ := b.AggregateCtx(r.Context())
		data, err := json.Marshal(map[string]any{
			"reached":     res.Reached,
			"unreachable": res.Unreachable,
		})
		if err != nil {
			b.logger().Error("marshal SSE events", "err", err)
			return true
		}
		if _, err := fmt.Fprintf(w, "event: cluster_status\ndata: %s\n\n", data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send() {
		return
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if !send() {
				return
			}
		}
	}
}

func (b *Backend) handleAudit(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	out := make([]ionv1.OpStatus, len(b.audit))
	copy(out, b.audit)
	b.mu.Unlock()
	b.writeJSON(w, out)
}

// record registra una operación de control en el log de auditoría (RF-27),
// anteponiendo el sujeto autenticado (US-120) al mensaje cuando hay JWT.
func (b *Backend) record(subject, format string, args ...any) ionv1.OpStatus {
	msg := fmt.Sprintf(format, args...)
	if subject != "" {
		msg = "[" + subject + "] " + msg
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	st := ionv1.OpStatus{OK: true, Message: msg, AuditID: fmt.Sprintf("audit-%d", b.seq)}
	b.audit = append(b.audit, st)
	if len(b.audit) > maxAuditEntries {
		b.audit = b.audit[len(b.audit)-maxAuditEntries:] // ring buffer: descarta las más antiguas
	}
	b.logger().Info("operación de control", "audit_id", st.AuditID, "subject", subject, "msg", st.Message)
	return st
}

func (b *Backend) writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		b.logger().Error("codificando respuesta JSON", "err", err)
	}
}

func (b *Backend) logger() *slog.Logger {
	if b.Log != nil {
		return b.Log
	}
	return slog.Default()
}
