// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package console

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// La consola sirve su index estático y hace reverse-proxy de /api/ al backend,
// reenviando el header Authorization (Bearer JWT del RBAC, US-120).
func TestConsoleServesIndexAndProxiesAPI(t *testing.T) {
	var gotAuth string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Path == "/api/v1/guest/aggregate" {
			_, _ = w.Write([]byte(`{"total_vcpus":18}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer backend.Close()

	h, err := Handler(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	// 1) index estático en "/"
	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "ION Server") {
		t.Fatalf("index no servido: status=%d", resp.StatusCode)
	}

	// 2) /healthz propio de la consola
	hz, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	hb, _ := io.ReadAll(hz.Body)
	hz.Body.Close()
	if strings.TrimSpace(string(hb)) != "ok" {
		t.Fatalf("healthz inesperado: %q", hb)
	}

	// 3) proxy de /api/ con Authorization reenviado
	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/guest/aggregate", nil)
	req.Header.Set("Authorization", "Bearer tok123")
	pr, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	pb, _ := io.ReadAll(pr.Body)
	pr.Body.Close()
	if !strings.Contains(string(pb), `"total_vcpus":18`) {
		t.Fatalf("proxy no devolvió el cuerpo del backend: %q", pb)
	}
	if gotAuth != "Bearer tok123" {
		t.Fatalf("el proxy no reenvió Authorization: %q", gotAuth)
	}
}

func TestConsoleBadBackendURL(t *testing.T) {
	if _, err := Handler("://nope"); err == nil {
		t.Fatal("una URL de backend inválida debió devolver error")
	}
}
