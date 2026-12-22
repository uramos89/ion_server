// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command backend arranca el backend del plano de control de ION Server (PoC).
// Soporta TLS (--tls-cert + --tls-key) y OIDC RS256 vía JWKS (--jwks-url).
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	backendpkg "github.com/uramos89/ion_server/codigo/control-plane/backend"
	"github.com/uramos89/ion_server/codigo/internal/serve"
)

func main() {
	addr := flag.String("addr", ":9090", "dirección de escucha")
	agents := flag.String("agents", "", "URLs de agentes separadas por coma")
	token := flag.String("token", "", "token RBAC legacy; si vacío usa $ION_BACKEND_TOKEN")
	jwtSecret := flag.String("jwt-secret", "", "secreto HS256 para RBAC por roles (JWT); si vacío usa $ION_BACKEND_JWT_SECRET")
	jwksURL := flag.String("jwks-url", "", "JWKS endpoint del IdP para OIDC RS256 (p.ej. https://idp.ejemplo.com/keys); si vacío usa $ION_BACKEND_JWKS_URL")
	tlsCert := flag.String("tls-cert", "", "ruta al certificado TLS PEM; si vacío usa $ION_BACKEND_TLS_CERT")
	tlsKey := flag.String("tls-key", "", "ruta a la clave privada TLS PEM; si vacío usa $ION_BACKEND_TLS_KEY")
	insecure := flag.Bool("insecure", false, "arrancar SIN auth (solo desarrollo local); por defecto se exige alguna forma de auth")
	flag.Parse()

	// Resolver credenciales desde env si no están en flags (evita secretos en ps/args).
	tok := *token
	if tok == "" {
		tok = os.Getenv("ION_BACKEND_TOKEN")
	}
	jwt := *jwtSecret
	if jwt == "" {
		jwt = os.Getenv("ION_BACKEND_JWT_SECRET")
	}
	jwks := *jwksURL
	if jwks == "" {
		jwks = os.Getenv("ION_BACKEND_JWKS_URL")
	}
	cert := *tlsCert
	if cert == "" {
		cert = os.Getenv("ION_BACKEND_TLS_CERT")
	}
	key := *tlsKey
	if key == "" {
		key = os.Getenv("ION_BACKEND_TLS_KEY")
	}

	if tok == "" && jwt == "" && jwks == "" {
		if !*insecure {
			slog.Error("backend SIN auth: arranque abortado. Configura --jwt-secret (HS256), --jwks-url (OIDC RS256) o --token (legacy). Usa --insecure solo para desarrollo local.")
			os.Exit(2)
		}
		slog.Warn("backend en modo --insecure: SIN autenticación. Solo para desarrollo local.")
	}

	var urls []string
	for _, u := range strings.Split(*agents, ",") {
		if u = strings.TrimSpace(u); u != "" {
			urls = append(urls, u)
		}
	}

	b := backendpkg.New(urls, tok)
	authMode := "ninguna"
	switch {
	case jwt != "":
		b.JWTSecret = []byte(jwt)
		authMode = "jwt-hs256"
	case jwks != "":
		b.JWKSurl = jwks
		authMode = "oidc-rs256 jwks=" + jwks
	case tok != "":
		authMode = "token-legacy"
	}

	tlsMode := "plain"
	if cert != "" && key != "" {
		tlsMode = "tls cert=" + cert
	}
	slog.Info("ION backend", "addr", *addr, "agents", urls, "auth", authMode, "transport", tlsMode)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           b.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       120 * time.Second,
		// WriteTimeout deliberadamente sin fijar: endpoints SSE de larga duración.
	}

	var runErr error
	if cert != "" && key != "" {
		runErr = serve.RunTLS(srv, "backend", cert, key)
	} else {
		runErr = serve.Run(srv, "backend")
	}
	if runErr != nil {
		slog.Error("backend terminó con error", "err", runErr)
		os.Exit(1)
	}
}
