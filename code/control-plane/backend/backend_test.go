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

	agentpkg "github.com/uramos89/ion_server/code/control-plane/agent"
	ionv1 "github.com/uramos89/ion_server/code/control-plane/proto/ion/v1"
)

// Starts 2 real agents (httptest) and verifies that the backend aggregates vCPUs/RAM (RF-21).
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
		t.Fatalf("aggregated vCPUs: got=%d want=48", res.View.TotalVCPUs)
	}
	if res.View.RAMTotal != 150<<30 {
		t.Fatalf("aggregated RAM: got=%d want=%d", res.View.RAMTotal, uint64(150)<<30)
	}
	if len(res.View.PerNode) != 2 || len(res.Reached) != 2 {
		t.Fatalf("per-node breakdown: perNode=%d reached=%d want=2", len(res.View.PerNode), len(res.Reached))
	}
	if res.View.PerNode[0].Role != "primary" {
		t.Fatalf("the first node should be primary, got %q", res.View.PerNode[0].Role)
	}
}

// An unreachable agent does not take down the view (INV-2) and is noted in Unreachable.
func TestBackendToleratesDownAgent(t *testing.T) {
	a1 := httptest.NewServer(agentpkg.New("node-1", "Xeon", 32, 100<<30, true).Handler())
	defer a1.Close()
	b := New([]string{a1.URL, "http://127.0.0.1:1/down"}, "")
	res, err := b.Aggregate()
	if err != nil {
		t.Fatal(err)
	}
	if res.View.TotalVCPUs != 32 || len(res.Reached) != 1 || len(res.Unreachable) != 1 {
		t.Fatalf("did not tolerate/record a down agent: %+v", res)
	}
}

// Total degradation: if NO agent responds, Aggregate returns an error.
func TestBackendTotalOutageErrors(t *testing.T) {
	b := New([]string{"http://127.0.0.1:1/down"}, "")
	if _, err := b.Aggregate(); err == nil {
		t.Fatal("with all agents down it should return an error")
	}
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/v1/guest/aggregate")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("total degradation should be 503, got %d", resp.StatusCode)
	}
}

// The aggregate locality is computed from the agents' /v1/stats (RF-24).
func TestBackendAggregatesLocality(t *testing.T) {
	ag := agentpkg.New("node-1", "Xeon", 8, 8<<30, true)
	ag.Stats.AccessLocal = 90
	ag.Stats.AccessRemote = 10
	a1 := httptest.NewServer(ag.Handler())
	defer a1.Close()
	b := New([]string{a1.URL}, "")
	res, _ := b.Aggregate()
	if res.View.LocalityHitRate != 0.9 {
		t.Fatalf("aggregated locality: got=%v want=0.9", res.View.LocalityHitRate)
	}
}

// RBAC: with a token configured, no Bearer -> 401; with the correct Bearer -> 200 (RF-27).
func TestBackendRBAC(t *testing.T) {
	b := New(nil, "s3cr3t")
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/guest/aggregate")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without token should be 401, got %d", resp.StatusCode)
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
		t.Fatalf("with token should be 200, got %d", resp2.StatusCode)
	}
	var v ionv1.AggregateView
	if err := json.NewDecoder(resp2.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
}

// Documented DANGEROUS behavior: an empty token DISABLES auth (PoC only).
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
		t.Fatalf("with no token configured the PoC allows access, got %d", resp.StatusCode)
	}
}

// Mutations return OpStatus with audit_id and are recorded in the audit log (RF-27).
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
		t.Fatalf("drain should return OpStatus OK with audit_id: %+v", st)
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
		t.Fatalf("audit log should have 1 entry, got %d", len(log))
	}
}

// Compose returns a MachineRef (RF-13).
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
		t.Fatal("compose should return machine_id")
	}
}

// SetRole rejects invalid roles (400).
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
		t.Fatalf("invalid role should be 400, got %d", resp.StatusCode)
	}
}

// The SSE stream immediately emits at least one aggregate event and respects the
// client's cancellation (it does not hang).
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
		t.Fatalf("SSE did not emit the initial aggregate event: %q", string(buf[:n]))
	}
}

// GET /api/v1/cluster/nodes returns the inventory of reachable agents.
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
		t.Fatalf("expected 1 node (n1) with the down one excluded, got %+v", invs)
	}
}

// The three guest lifecycle actions return OpStatus with auditing.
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
			t.Fatalf("%s should return OpStatus OK with audit_id: %+v", act, st)
		}
	}
}

// SetRole with a valid role responds 200.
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
		t.Fatalf("valid role should be 200, got %d", resp.StatusCode)
	}
}

// compose and set-role reject invalid JSON with 400.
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
			t.Fatalf("%s with invalid JSON should be 400, got %d", path, resp.StatusCode)
		}
	}
}

// The SSE events stream emits cluster_status and respects cancellation.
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
		t.Fatalf("SSE events did not emit cluster_status: %q", string(buf[:n]))
	}
}

// plainRW is a ResponseWriter WITHOUT Flush: exercises the "streaming not supported" branch.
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
			t.Fatalf("without Flusher should be 500, got %d", rw.code)
		}
	}
}

// handleNodeOp without id (direct invocation) responds 400.
func TestBackendNodeOpMissingID(t *testing.T) {
	b := New(nil, "")
	rw := httptest.NewRecorder()
	b.handleNodeOp("drain")(rw, httptest.NewRequest(http.MethodPost, "/x", nil))
	if rw.Code != http.StatusBadRequest {
		t.Fatalf("without node id should be 400, got %d", rw.Code)
	}
}

// failRW fails on write: covers the writeJSON + logger() error branch.
type failRW struct{ hdr http.Header }

func (f *failRW) Header() http.Header {
	if f.hdr == nil {
		f.hdr = http.Header{}
	}
	return f.hdr
}
func (f *failRW) Write([]byte) (int, error) { return 0, errors.New("write failed (test)") }
func (f *failRW) WriteHeader(int)           {}

func TestBackendWriteJSONError(t *testing.T) {
	b := New(nil, "")
	b.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	b.writeJSON(&failRW{}, map[string]string{"a": "b"}) // must not panic
}

func TestBackendLoggerFallback(t *testing.T) {
	b := &Backend{} // Log nil -> slog.Default()
	if b.logger() == nil {
		t.Fatal("logger() must not be nil with Log nil")
	}
	l := slog.New(slog.NewTextHandler(io.Discard, nil))
	b.Log = l
	if b.logger() != l {
		t.Fatal("logger() must return the configured Log")
	}
}

// stubAgent simulates an agent with status codes configurable per route.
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

// An agent that responds 5xx on inventory ends up Unreachable (covers status!=200).
func TestBackendInventoryNon200(t *testing.T) {
	s := stubAgent(http.StatusServiceUnavailable, http.StatusOK)
	defer s.Close()
	b := New([]string{s.URL}, "")
	res, err := b.Aggregate()
	if err == nil {
		t.Fatal("503 inventory on the only agent should error (none reachable)")
	}
	if len(res.Unreachable) != 1 {
		t.Fatalf("should record 1 unreachable, got %+v", res.Unreachable)
	}
}

// Stats down (5xx) do not break the aggregation; the locality stays at 0 (RF-24).
func TestBackendFetchStatsDegrades(t *testing.T) {
	s := stubAgent(http.StatusOK, http.StatusInternalServerError)
	defer s.Close()
	b := New([]string{s.URL}, "")
	res, err := b.Aggregate()
	if err != nil {
		t.Fatalf("inventory OK + stats 500 should not break the aggregation: %v", err)
	}
	if res.View.TotalVCPUs != 4 {
		t.Fatalf("should sum vCPUs despite stats down: %+v", res.View)
	}
	if res.View.LocalityHitRate != 0 {
		t.Fatalf("without stats the locality should be 0, got %v", res.View.LocalityHitRate)
	}
}

// /healthz responds 200 'ok' without requiring auth (liveness).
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
		t.Fatalf("healthz should be 200 'ok', got %d %q", resp.StatusCode, body)
	}
}

// A POST body larger than the limit (MaxBytesReader) is rejected.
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
		t.Fatalf("body > 1 MiB should be rejected (400/413), got %d", resp.StatusCode)
	}
}

// mintHS256 generates a test HS256 JWT with sub/role/exp.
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

// RBAC by role (US-120): viewer can read but not mutate; operator can mutate and
// is recorded in the audit log with its subject.
func TestBackendRBACRoles(t *testing.T) {
	secret := []byte("supersecret-test-value")
	b := New(nil, "")
	b.JWTSecret = secret
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	exp := time.Now().Add(time.Hour)
	viewer := mintHS256(secret, "alice", RoleViewer, exp)
	operator := mintHS256(secret, "bob", RoleOperator, exp)

	if r := doReq(t, "GET", srv.URL+"/api/v1/guest/aggregate", viewer); r.StatusCode != http.StatusOK {
		r.Body.Close()
		t.Fatalf("viewer GET aggregate should be 200, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(t, "POST", srv.URL+"/api/v1/guest/start", viewer); r.StatusCode != http.StatusForbidden {
		r.Body.Close()
		t.Fatalf("viewer POST start should be 403, got %d", r.StatusCode)
	} else {
		r.Body.Close()
	}
	if r := doReq(t, "POST", srv.URL+"/api/v1/guest/start", operator); r.StatusCode != http.StatusOK {
		r.Body.Close()
		t.Fatalf("operator POST start should be 200, got %d", r.StatusCode)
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
		t.Fatalf("the audit log should record subject 'bob': %+v", auditLog)
	}
}

// JWT rejections: no token (401), invalid signature (401), expired (401), unknown
// role (401).
func TestBackendRBACRejects(t *testing.T) {
	secret := []byte("supersecret-test-value")
	b := New(nil, "")
	b.JWTSecret = secret
	srv := httptest.NewServer(b.Handler())
	defer srv.Close()

	cases := []struct {
		name, method, path, bearer string
		want                       int
	}{
		{"no-jwt", "GET", "/api/v1/guest/aggregate", "", http.StatusUnauthorized},
		{"bad-signature", "GET", "/api/v1/guest/aggregate", mintHS256([]byte("otro"), "eve", RoleAdmin, time.Now().Add(time.Hour)), http.StatusUnauthorized},
		{"expired", "POST", "/api/v1/guest/start", mintHS256(secret, "alice", RoleOperator, time.Now().Add(-time.Minute)), http.StatusUnauthorized},
		{"unknown-role", "GET", "/api/v1/guest/aggregate", mintHS256(secret, "alice", "superuser", time.Now().Add(time.Hour)), http.StatusUnauthorized},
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

// parseJWTHS256 rejects malformed tokens and unsupported algorithms.
func TestParseJWTMalformed(t *testing.T) {
	secret := []byte("s")
	for _, tok := range []string{"", "a.b", "a.b.c.d", "@@@.x.y"} {
		if _, err := parseJWTHS256(tok, secret, time.Now()); err == nil {
			t.Fatalf("malformed token %q should fail", tok)
		}
	}
	// alg other than HS256 (valid signature but 'none' header).
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	pl := base64.RawURLEncoding.EncodeToString([]byte(`{"role":"admin"}`))
	signing := hdr + "." + pl
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signing))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if _, err := parseJWTHS256(signing+"."+sig, secret, time.Now()); err == nil {
		t.Fatal("alg 'none' should be rejected")
	}
}

// A JWT with exp=0 (no expiration) must be rejected.
func TestBackendRBACRequiresExp(t *testing.T) {
	secret := []byte("supersecret-test-value")
	tok := mintHS256(secret, "x", RoleOperator, time.Unix(0, 0)) // exp=0
	if _, err := parseJWTHS256(tok, secret, time.Now()); err == nil {
		t.Fatal("a JWT with exp=0 should be rejected")
	}
}
