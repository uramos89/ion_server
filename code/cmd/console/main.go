// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command console serves the MVP web console of ION Server (US-110): static UI +
// reverse-proxy to the control-plane backend. Authentication (Bearer JWT,
// RBAC US-120) is handled by the browser; the console only forwards it.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"

	consolepkg "github.com/uramos89/ion_server/code/console"
	"github.com/uramos89/ion_server/code/internal/serve"
)

func main() {
	addr := flag.String("addr", ":9080", "console listen address")
	backend := flag.String("backend", "http://127.0.0.1:9090", "base URL of the control-plane backend")
	flag.Parse()

	h, err := consolepkg.Handler(*backend)
	if err != nil {
		slog.Error("invalid backend URL", "backend", *backend, "err", err)
		os.Exit(2)
	}
	slog.Info("ION console", "addr", *addr, "backend", *backend)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		// No WriteTimeout: there is an SSE proxy (long-lived stream).
	}
	if err := serve.Run(srv, "console"); err != nil {
		slog.Error("console exited with error", "err", err)
		os.Exit(1)
	}
}
