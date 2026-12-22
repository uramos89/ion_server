// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package backend

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	agentpkg "github.com/uramos89/ion_server/codigo/control-plane/agent"
	ionv1 "github.com/uramos89/ion_server/codigo/control-plane/proto/ion/v1"
)

// Levanta 2 agentes reales (httptest) y verifica que el backend agrega vCPUs/RAM (RF-21).
func TestBackendAggregatesAgents(t *testing.T) {
	a1 := httptest.NewServer(agentpkg.New("node-1", "Xeon", 32, 100<<30, true).Handler())
	defer a1.Close()
	a2 := httptest.NewServer(agentpkg.New("node-2", "Xeon", 16, 50<<30, true).Handler())
	defer a2.Close()

	b := New([]string{a1.URL, a2.URL}, "")
	res, err := b.Aggregate()
	if err != nil {
		t.Fatal(err)
	}
	if res.View.TotalVCPUs != 48 {
		t.Fatalf("vCPUs agregadas: got=%d want=48", res.View.TotalVCPUs)
	}
	if res.View.RAMTotal != 150<<30 {
		t.Fatalf("RAM agregada: got=%d want=%d", res.View.RAMTotal, uint64(150)<<30)
	}
	if len(res.View.PerNode) != 2 || len(res.Reached) != 2 {
		t.Fatalf("desglose por nodo: perNode=%d reached=%d want=2", len(res.View.PerNode), len(res.Reached))
	}
	if res.View.PerNode[0].Role != "primary" {
		t.Fatalf("el primer nodo debió ser primary, got %q", res.View.PerNode[0].Role)
	}
}

// Un agente caído no tumba la vista (INV-2) y se anota en Unreachable.
func TestBackendToleratesDownAgent(t *testing.T) {
	a1 := httptest.NewServer(agentpkg.New("node-1", "Xeon", 32, 100<<30, true).Handler())
	defer a1.Close()
	b := New([]string{a1.URL, "http://127.0.0.1:1/down"}, "")
	res, err := b.Aggregate()
	if err != nil {
		t.Fatal(err)
	}
	if res.View.TotalVCPUs != 32 || len(res.Reached) != 1 || len(res.Unreachable) != 1 {
		t.Fatalf("no toleró/registró agente caído: %+v", res)
	}
}

// Degradación total: si NINGÚN agente responde, Aggregate devuelve error.
func TestBackendTotalOutageErrors(t *testing.T) {
	b := New([]string{"http://127.0.0.1:1/down"}, "")
	if _, err := b.Aggregate(); err == nil {
		t.Fatal("con todos los agentes caídos debió devolver error")
	}
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/guest/aggregate")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("degradación total debió ser 503, got %d", resp.StatusCode)
	}
}

// La localidad agregada se calcula desde /v1/stats de los agentes (RF-24).
func TestBackendAggregatesLocality(t *testing.T) {
	ag := agentpkg.New("node-1", "Xeon", 8, 8<<30, true)
	ag.Stats.AccessLocal = 90
	ag.Stats.AccessRemote = 10
	a1 := httptest.NewServer(ag.Handler())
	defer a1.Close()
	b := New([]string{a1.URL}, "")
	res, _ := b.Aggregate()
	if res.View.LocalityHitRate != 0.9 {
		t.Fatalf("locality agregada: got=%v want=0.9", res.View.LocalityHitRate)
	}
}

// RBAC: con token configurado, sin Bearer -> 401; con Bearer correcto -> 200 (RF-27).
func TestBackendRBAC(t *testing.T) {
	b := New(nil, "s3cr3t")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/guest/aggregate")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sin token debió ser 401, got %d", resp.StatusCode)
	}
	resp.Body.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/guest/aggregate", nil)
	req.Header.Set("Authorization", "Bearer s3cr3t")
	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("con token debió ser 200, got %d", resp2.StatusCode)
	}
	var v ionv1.AggregateView
	if err := json.NewDecoder(resp2.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
}

// Comportamiento PELIGROSO documentado: token vacío DESACTIVA la auth (solo PoC).
func TestBackendNoAuthWhenTokenEmpty(t *testing.T) {
	b := New(nil, "")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/guest/aggregate")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sin token configurado el PoC permite acceso, got %d", resp.StatusCode)
	}
}

// Las mutaciones devuelven OpStatus con audit_id y quedan en el log de auditoría (RF-27).
func TestBackendNodeOpAudits(t *testing.T) {
	b := New(nil, "")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/api/v1/nodes/node-7/drain", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var st ionv1.OpStatus
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	if !st.OK || st.AuditID == "" {
		t.Fatalf("drain debió devolver OpStatus OK con audit_id: %+v", st)
	}

	r2, err := http.Get(srv.URL + "/api/v1/audit")
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Body.Close()
	var log []ionv1.OpStatus
	if err := json.NewDecoder(r2.Body).Decode(&log); err != nil {
		t.Fatal(err)
	}
	if len(log) != 1 {
		t.Fatalf("audit log debió tener 1 entrada, got %d", len(log))
	}
}

// Compose devuelve un MachineRef (RF-13).
func TestBackendCompose(t *testing.T) {
	b := New(nil, "")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	body := strings.NewReader(`{"nodes":[{"node_id":"n1"}],"profile":"hana"}`)
	resp, err := http.Post(srv.URL+"/api/v1/cluster/compose", "application/json", body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var ref ionv1.MachineRef
	if err := json.NewDecoder(resp.Body).Decode(&ref); err != nil {
		t.Fatal(err)
	}
	if ref.MachineID == "" {
		t.Fatal("compose debió devolver machine_id")
	}
}

// SetRole rechaza roles inválidos (400).
func TestBackendSetRoleValidation(t *testing.T) {
	b := New(nil, "")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/api/v1/nodes/n1/role", "application/json", strings.NewReader(`{"role":"bogus"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("rol inválido debió ser 400, got %d", resp.StatusCode)
	}
}

// El stream SSE emite al menos un evento aggregate inmediatamente y respeta la
// cancelación del cliente (no se cuelga).
func TestBackendSSEStream(t *testing.T) {
	a1 := httptest.NewServer(agentpkg.New("node-1", "Xeon", 8, 8<<30, true).Handler())
	defer a1.Close()
	b := New([]string{a1.URL}, "")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/stream/metrics", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 512)
	n, _ := resp.Body.Read(buf)
	cancel()
	if !strings.Contains(string(buf[:n]), "event: aggregate") {
		t.Fatalf("SSE no emitió el evento aggregate inicial: %q", string(buf[:n]))
	}
}

// GET /api/v1/cluster/nodes devuelve el inventario de los agentes alcanzables.
func TestBackendHandleNodes(t *testing.T) {
	a1 := httptest.NewServer(agentpkg.New("n1", "Xeon", 4, 4<<30, true).Handler())
	defer a1.Close()
	b := New([]string{a1.URL, "http://127.0.0.1:1/down"}, "")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/cluster/nodes")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var invs []ionv1.NodeInventory
	if err := json.NewDecoder(resp.Body).Decode(&invs); err != nil {
		t.Fatal(err)
	}
	if len(invs) != 1 || invs[0].NodeID != "n1" {
		t.Fatalf("esperaba 1 nodo (n1) y el caído excluido, got %+v", invs)
	}
}

// Las tres acciones de ciclo de vida del huésped devuelven OpStatus con auditoría.
func TestBackendLifecycle(t *testing.T) {
	b := New(nil, "")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	for _, act := range []string{"start", "stop", "reboot"} {
		resp, err := http.Post(srv.URL+"/api/v1/guest/"+act, "application/json", nil)
		if err != nil {
			t.Fatalf("%s: %v", act, err)
		}
		var st ionv1.OpStatus
		_ = json.NewDecoder(resp.Body).Decode(&st)
		resp.Body.Close()
		if !st.OK || st.AuditID == "" {
			t.Fatalf("%s debió devolver OpStatus OK con audit_id: %+v", act, st)
		}
	}
}

// SetRole con rol válido responde 200.
func TestBackendSetRoleValid(t *testing.T) {
	b := New(nil, "")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	resp, err := http.Post(srv.URL+"/api/v1/nodes/n1/role", "application/json", strings.NewReader(`{"role":"spare"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rol válido debió ser 200, got %d", resp.StatusCode)
	}
}

// compose y set-role rechazan JSON inválido con 400.
func TestBackendBadJSON(t *testing.T) {
	b := New(nil, "")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	for _, path := range []string{"/api/v1/cluster/compose", "/api/v1/nodes/n1/role"} {
		resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader("{bad"))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s con JSON inválido debió ser 400, got %d", path, resp.StatusCode)
		}
	}
}

// El stream SSE de eventos emite cluster_status y respeta la cancelación.
func TestBackendEventsSSE(t *testing.T) {
	a1 := httptest.NewServer(agentpkg.New("n1", "Xeon", 2, 2<<30, true).Handler())
	defer a1.Close()
	b := New([]string{a1.URL}, "")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/stream/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 512)
	n, _ := resp.Body.Read(buf)
	cancel()
	if !strings.Contains(string(buf[:n]), "event: cluster_status") {
		t.Fatalf("SSE events no emitió cluster_status: %q", string(buf[:n]))
	}
}

// plainRW es un ResponseWriter SIN Flush: ejercita la rama "streaming no soportado".
type plainRW struct {
	hdr  http.Header
	code int
}

func (p *plainRW) Header() http.Header {
	if p.hdr == nil {
		p.hdr = http.Header{}
	}
	return p.hdr
}
func (p *plainRW) Write(b []byte) (int, error) { return len(b), nil }
func (p *plainRW) WriteHeader(c int)           { p.code = c }

func TestBackendSSENoFlusher(t *testing.T) {
	b := New(nil, "")
	for _, h := range []http.HandlerFunc{b.handleStream, b.handleEvents} {
		rw := &plainRW{}
		h(rw, httptest.NewRequest(http.MethodGet, "/x", nil))
		if rw.code != http.StatusInternalServerError {
			t.Fatalf("sin Flusher debió ser 500, got %d", rw.code)
		}
	}
}

// handleNodeOp sin id (invocación directa) responde 400.
func TestBackendNodeOpMissingID(t *testing.T) {
	b := New(nil, "")
	rw := httptest.NewRecorder()
	b.handleNodeOp("drain")(rw, httptest.NewRequest(http.MethodPost, "/x", nil))
	if rw.Code != http.StatusBadRequest {
		t.Fatalf("sin node id debió ser 400, got %d", rw.Code)
	}
}

// failRW falla al escribir: cubre la rama de error de writeJSON + logger().
type failRW struct{ hdr http.Header }

func (f *failRW) Header() http.Header {
	if f.hdr == nil {
		f.hdr = http.Header{}
	}
	return f.hdr
}
func (f *failRW) Write([]byte) (int, error) { return 0, errors.New("escritura falló (test)") }
func (f *failRW) WriteHeader(int)           {}

func TestBackendWriteJSONError(t *testing.T) {
	b := New(nil, "")
	b.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	b.writeJSON(&failRW{}, map[string]string{"a": "b"}) // no debe entrar en pánico
}

func TestBackendLoggerFallback(t *testing.T) {
	b := &Backend{} // Log nil -> slog.Default()
	if b.logger() == nil {
		t.Fatal("logger() no debe ser nil con Log nil")
	}
	l := slog.New(slog.NewTextHandler(io.Discard, nil))
	b.Log = l
	if b.logger() != l {
		t.Fatal("logger() debe devolver el Log configurado")
	}
}

// stubAgent simula un agente con códigos de estado configurables por ruta.
func stubAgent(invStatus, statsStatus int) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/inventory", func(w http.ResponseWriter, r *http.Request) {
		if invStatus != http.StatusOK {
			w.WriteHeader(invStatus)
			return
		}
		_ = json.NewEncoder(w).Encode(ionv1.NodeInventory{NodeID: "stub", Cores: 4, RAMBytes: 4 << 30})
	})
	mux.HandleFunc("/v1/stats", func(w http.ResponseWriter, r *http.Request) {
		if statsStatus != http.StatusOK {
			w.WriteHeader(statsStatus)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]int64{"AccessLocal": 5, "AccessRemote": 5})
	})
	return httptest.NewServer(mux)
}

// Un agente que responde 5xx en inventario queda Unreachable (cubre status!=200).
func TestBackendInventoryNon200(t *testing.T) {
	s := stubAgent(http.StatusServiceUnavailable, http.StatusOK)
	defer s.Close()
	b := New([]string{s.URL}, "")
	res, err := b.Aggregate()
	if err == nil {
		t.Fatal("inventario 503 en el único agente debió dar error (ninguno alcanzable)")
	}
	if len(res.Unreachable) != 1 {
		t.Fatalf("debió anotar 1 unreachable, got %+v", res.Unreachable)
	}
}

// Stats caído (5xx) no rompe la agregación; la localidad queda en 0 (RF-24).
func TestBackendFetchStatsDegrades(t *testing.T) {
	s := stubAgent(http.StatusOK, http.StatusInternalServerError)
	defer s.Close()
	b := New([]string{s.URL}, "")
	res, err := b.Aggregate()
	if err != nil {
		t.Fatalf("inventario OK + stats 500 no debió romper la agregación: %v", err)
	}
	if res.View.TotalVCPUs != 4 {
		t.Fatalf("debió sumar vCPUs pese a stats caído: %+v", res.View)
	}
	if res.View.LocalityHitRate != 0 {
		t.Fatalf("sin stats la localidad debió quedar 0, got %v", res.View.LocalityHitRate)
	}
}

// /healthz responde 200 'ok' sin requerir auth (liveness).
func TestBackendHealthz(t *testing.T) {
	b := New(nil, "tok")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "ok" {
		t.Fatalf("healthz debió ser 200 'ok', got %d %q", resp.StatusCode, body)
	}
}

// Un cuerpo POST mayor que el límite (MaxBytesReader) es rechazado.
func TestBackendComposeBodyTooLarge(t *testing.T) {
	b := New(nil, "")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	big := strings.NewReader(`{"profile":"` + strings.Repeat("a", (1<<20)+16) + `"}`)
	resp, err := http.Post(srv.URL+"/api/v1/cluster/compose", "application/json", big)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("cuerpo > 1 MiB debió rechazarse (400/413), got %d", resp.StatusCode)
	}
}

// mintHS256 genera un JWT HS256 de prueba con sub/role/exp.
func mintHS256(secret []byte, sub, role string, exp time.Time) string {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	pl, _ := json.Marshal(map[string]any{"sub": sub, "role": role, "exp": exp.Unix()})
	payload := base64.RawURLEncoding.EncodeToString(pl)
	signing := hdr + "." + payload
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signing))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signing + "." + sig
}

func doReq(t *testing.T, method, url, bearer string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// RBAC por roles (US-120): viewer puede leer pero no mutar; operator sí muta y
// queda registrado en auditoría con su sujeto.
func TestBackendRBACRoles(t *testing.T) {
	secret := []byte("supersecreto-de-prueba")
	b := New(nil, "")
	b.JWTSecret = secret
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	exp := time.Now().Add(time.Hour)
	viewer := mintHS256(secret, "alice", RoleViewer, exp)
	operator := mintHS256(secret, "bob", RoleOperator, exp)

	if r := doReq(t, "GET", srv.URL+"/api/v1/guest/aggregate", viewer); r.StatusCode != http.StatusOK {
		r.Body.Close()
		t.Fatalf("viewer GET aggregate debió 200, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(t, "POST", srv.URL+"/api/v1/guest/start", viewer); r.StatusCode != http.StatusForbidden {
		r.Body.Close()
		t.Fatalf("viewer POST start debió 403, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(t, "POST", srv.URL+"/api/v1/guest/start", operator); r.StatusCode != http.StatusOK {
		r.Body.Close()
		t.Fatalf("operator POST start debió 200, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}

	r := doReq(t, "GET", srv.URL+"/api/v1/audit", operator)
	defer r.Body.Close()
	var auditLog []ionv1.OpStatus
	if err := json.NewDecoder(r.Body).Decode(&auditLog); err != nil {
		t.Fatal(err)
	}
	if len(auditLog) != 1 || !strings.Contains(auditLog[0].Message, "[bob]") {
		t.Fatalf("la auditoría debió registrar al sujeto 'bob': %+v", auditLog)
	}
}

// Rechazos del JWT: sin token (401), firma inválida (401), expirado (401), rol
// desconocido (401).
func TestBackendRBACRejects(t *testing.T) {
	secret := []byte("supersecreto-de-prueba")
	b := New(nil, "")
	b.JWTSecret = secret
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	cases := []struct {
		name, method, path, bearer string
		want                       int
	}{
		{"sin-jwt", "GET", "/api/v1/guest/aggregate", "", http.StatusUnauthorized},
		{"firma-mala", "GET", "/api/v1/guest/aggregate", mintHS256([]byte("otro"), "eve", RoleAdmin, time.Now().Add(time.Hour)), http.StatusUnauthorized},
		{"expirado", "POST", "/api/v1/guest/start", mintHS256(secret, "alice", RoleOperator, time.Now().Add(-time.Minute)), http.StatusUnauthorized},
		{"rol-desconocido", "GET", "/api/v1/guest/aggregate", mintHS256(secret, "alice", "superuser", time.Now().Add(time.Hour)), http.StatusUnauthorized},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := doReq(t, c.method, srv.URL+c.path, c.bearer)
			r.Body.Close()
			if r.StatusCode != c.want {
				t.Fatalf("%s: got %d want %d", c.name, r.StatusCode, c.want)
			}
		})
	}
}

// parseJWTHS256 rechaza tokens malformados y algoritmos no soportados.
func TestParseJWTMalformed(t *testing.T) {
	secret := []byte("s")
	for _, tok := range []string{"", "a.b", "a.b.c.d", "@@@.x.y"} {
		if _, err := parseJWTHS256(tok, secret, time.Now()); err == nil {
			t.Fatalf("token malformado %q debió fallar", tok)
		}
	}
	// alg distinto de HS256 (firma válida pero header 'none').
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	pl := base64.RawURLEncoding.EncodeToString([]byte(`{"role":"admin"}`))
	signing := hdr + "." + pl
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signing))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if _, err := parseJWTHS256(signing+"."+sig, secret, time.Now()); err == nil {
		t.Fatal("alg 'none' debió rechazarse")
	}
}

// Un JWT con exp=0 (sin expiración) debe rechazarse.
func TestBackendRBACRequiresExp(t *testing.T) {
	secret := []byte("supersecreto-de-prueba")
	tok := mintHS256(secret, "x", RoleOperator, time.Unix(0, 0)) // exp=0
	if _, err := parseJWTHS256(tok, secret, time.Now()); err == nil {
		t.Fatal("un JWT con exp=0 debió rechazarse")
	}
}
