// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package console sirve la consola web MVP de ION Server (US-110, RF-20/21/23):
// recursos unificados, nodos, métricas en vivo (SSE) y ciclo de vida del huésped.
//
// La UI estática se sirve embebida (go:embed) y las llamadas a /api/ y /stream/
// se reenvían por reverse-proxy al backend del plano de control. Servir UI y API
// desde el MISMO origen evita CORS y deja pasar el header Authorization (Bearer
// JWT del RBAC, US-120) y el streaming SSE sin configuración extra.
//
// Independencia de planos (§2.4-g, INV-1): la consola es presentación; consume el
// backend por HTTP, no importa el plano de datos. Si la consola cae, el huésped
// sigue.
package console

import (
	"embed"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

//go:embed web/index.html
var webFS embed.FS

// Handler devuelve el http.Handler de la consola: estáticos + reverse-proxy de
// /api/ al backend en backendBase (p.ej. "http://127.0.0.1:9090").
func Handler(backendBase string) (http.Handler, error) {
	bu, err := url.Parse(backendBase)
	if err != nil {
		return nil, err
	}
	proxy := httputil.NewSingleHostReverseProxy(bu)
	proxy.FlushInterval = 100 * time.Millisecond // SSE: flush incremental, no buffer

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		return nil, err
	}
	files := http.FileServer(http.FS(static))

	mux := http.NewServeMux()
	mux.Handle("/api/", proxy) // REST + SSE del backend (Authorization reenviado)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.Handle("/", files) // index.html y assets de la consola
	return mux, nil
}
