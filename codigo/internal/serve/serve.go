// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package serve arranca un http.Server con apagado grácil ante SIGINT/SIGTERM,
// compartido por los binarios del plano de control (agente y backend).
package serve

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Run arranca srv y bloquea hasta recibir una señal de parada o un error fatal.
// Ante SIGINT/SIGTERM intenta un Shutdown ordenado (drena conexiones en curso).
func Run(srv *http.Server, name string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info("escuchando", "service", name, "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("apagando (señal recibida)", "service", name)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// RunTLS arranca srv con TLS usando certFile y keyFile, con el mismo apagado
// grácil que Run. Requiere Go stdlib tls (sin deps externas).
func RunTLS(srv *http.Server, name, certFile, keyFile string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info("escuchando TLS", "service", name, "addr", srv.Addr, "cert", certFile)
		if err := srv.ListenAndServeTLS(certFile, keyFile); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("apagando (señal recibida)", "service", name)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
