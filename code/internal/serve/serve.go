// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package serve starts an http.Server with graceful shutdown on SIGINT/SIGTERM,
// shared by the control-plane binaries (agent and backend).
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

// Run starts srv and blocks until it receives a stop signal or a fatal error.
// On SIGINT/SIGTERM it attempts an orderly Shutdown (drains in-flight connections).
func Run(srv *http.Server, name string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "service", name, "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down (signal received)", "service", name)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// RunTLS starts srv with TLS using certFile and keyFile, with the same shutdown
// behavior as Run. It requires the Go stdlib tls (no external deps).
func RunTLS(srv *http.Server, name, certFile, keyFile string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening TLS", "service", name, "addr", srv.Addr, "cert", certFile)
		if err := srv.ListenAndServeTLS(certFile, keyFile); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("shutting down (signal received)", "service", name)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
