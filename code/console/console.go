// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package console serves the MVP web console of ION Server (US-110, RF-20/21/23):
// unified resources, nodes, live metrics (SSE) and the guest lifecycle.
//
// The static UI is served embedded (go:embed) and the calls to /api/ and /stream/
// are forwarded by reverse-proxy to the control-plane backend. Serving UI and API
// from the SAME origin avoids CORS and lets the Authorization header (Bearer
// JWT of the RBAC, US-120) and SSE streaming pass through without extra configuration.
//
// Plane independence (§2.4-g, INV-1): the console is presentation; it consumes the
// backend over HTTP and does not import the data plane. If the console goes down, the guest
// keeps running.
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

// Handler returns the console's http.Handler: static files + reverse-proxy of
// /api/ to the backend at backendBase (e.g. "http://127.0.0.1:9090").
func Handler(backendBase string) (http.Handler, error) {
	bu, err := url.Parse(backendBase)
	if err != nil {
		return nil, err
	}
	proxy := httputil.NewSingleHostReverseProxy(bu)
	proxy.FlushInterval = 100 * time.Millisecond // SSE: incremental flush, no buffering

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		return nil, err
	}
	files := http.FileServer(http.FS(static))

	mux := http.NewServeMux()
	mux.Handle("/api/", proxy) // REST + SSE of the backend (Authorization forwarded)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.Handle("/", files) // index.html and console assets
	return mux, nil
}
