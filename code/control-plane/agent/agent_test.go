// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package agent

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	dsmexporter "github.com/uramos89/ion_server/code/control-plane/dsm-exporter"
	ionv1 "github.com/uramos89/ion_server/code/control-plane/proto/ion/v1"
)

func TestAgentInventoryEndpoint(t *testing.T) {
	a := New("node-1", "Xeon", 32, 256<<30, true)
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/v1/inventory")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var inv ionv1.NodeInventory
	if err := json.NewDecoder(resp.Body).Decode(&inv); err != nil {
		t.Fatal(err)
	}
	if inv.NodeID != "node-1" || inv.Cores != 32 || !inv.VirtExt {
		t.Fatalf("unexpected inventory: %+v", inv)
	}
}

func TestAgentMetricsEndpoint(t *testing.T) {
	a := New("node-1", "Xeon", 32, 256<<30, true)
	a.Stats.AccessLocal = 100
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 8192)
	n, _ := resp.Body.Read(buf)
	if !strings.Contains(string(buf[:n]), "ion_dsm_access_total") {
		t.Fatal("/metrics does not expose the ion_* catalog")
	}
}

func TestAgentStatsEndpoint(t *testing.T) {
	a := New("node-1", "Xeon", 32, 256<<30, true)
	a.Stats.AccessLocal = 7
	a.Stats.AccessRemote = 3
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/v1/stats")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var st dsmexporter.DSMStats
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	if st.AccessLocal != 7 || st.AccessRemote != 3 {
		t.Fatalf("unexpected /v1/stats: %+v", st)
	}
}

// Discover must not panic nor enter the OS path without a probe; it always returns a usable inventory.
func TestDiscoverDoesNotPanic(t *testing.T) {
	a := Discover("node-x")
	if a.Inventory.NodeID != "node-x" || a.Inventory.Cores == 0 {
		t.Fatalf("Discover should populate id and cores: %+v", a.Inventory)
	}
}

// The default inventory must declare Ethernet (ADR-009: no RDMA), not "rdma".
func TestAgentDefaultNICIsEthernet(t *testing.T) {
	a := New("node-1", "Xeon", 8, 64<<30, true)
	if a.Inventory.NIC != "ethernet" {
		t.Fatalf("default NIC must be ethernet (ADR-009), got %q", a.Inventory.NIC)
	}
}

// /v1/health and /healthz must respond 200 (coverage of those routes of the Handler).
func TestAgentHealthAndHealthz(t *testing.T) {
	a := New("node-1", "Xeon", 8, 64<<30, true)
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	for _, path := range []string{"/v1/health", "/healthz"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status %d", path, resp.StatusCode)
		}
	}
}

// failWriter is a ResponseWriter whose Write always fails: it exercises the
// agent's write-error paths (/metrics and writeJSON) and its logger() without panicking.
type failWriter struct{ hdr http.Header }

func (f *failWriter) Header() http.Header {
	if f.hdr == nil {
		f.hdr = http.Header{}
	}
	return f.hdr
}
func (f *failWriter) Write([]byte) (int, error) { return 0, errors.New("write failed (test)") }
func (f *failWriter) WriteHeader(int)           {}

func TestAgentWriteErrorPaths(t *testing.T) {
	a := New("node-1", "Xeon", 8, 64<<30, true)
	a.Log = slog.New(slog.NewTextHandler(io.Discard, nil)) // don't clutter the output
	h := a.Handler()
	for _, path := range []string{"/metrics", "/v1/inventory", "/v1/health", "/v1/stats"} {
		h.ServeHTTP(&failWriter{}, httptest.NewRequest(http.MethodGet, path, nil))
	}
}

func TestAgentLoggerFallback(t *testing.T) {
	a := &Agent{} // Log nil -> must fall back to slog.Default()
	if a.logger() == nil {
		t.Fatal("logger() must not return nil when Log is nil")
	}
	custom := slog.New(slog.NewTextHandler(io.Discard, nil))
	a.Log = custom
	if a.logger() != custom {
		t.Fatal("logger() must return the configured Log")
	}
}
