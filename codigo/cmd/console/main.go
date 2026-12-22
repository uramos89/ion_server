// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command console sirve la consola web MVP de ION Server (US-110): UI estática +
// reverse-proxy al backend del plano de control. La autenticación (Bearer JWT,
// RBAC US-120) la pone el navegador; la consola solo la reenvía.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"

	consolepkg "github.com/uramos89/ion_server/codigo/console"
	"github.com/uramos89/ion_server/codigo/internal/serve"
)

func main() {
	addr := flag.String("addr", ":9080", "dirección de escucha de la consola")
	backend := flag.String("backend", "http://127.0.0.1:9090", "URL base del backend del plano de control")
	flag.Parse()

	h, err := consolepkg.Handler(*backend)
	if err != nil {
		slog.Error("backend URL inválida", "backend", *backend, "err", err)
		os.Exit(2)
	}
	slog.Info("ION console", "addr", *addr, "backend", *backend)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		// Sin WriteTimeout: hay proxy de SSE (stream de larga duración).
	}
	if err := serve.Run(srv, "console"); err != nil {
		slog.Error("consola terminó con error", "err", err)
		os.Exit(1)
	}
}
