// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command agent arranca el agente de nodo de ION Server (PoC).
//
// Por defecto descubre el hardware real del nodo (Linux: /proc). En SO de
// desarrollo sin sonda, o para fijar valores, usa -discover=false con -cores/-ram-gib.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"

	agentpkg "github.com/uramos89/ion_server/codigo/control-plane/agent"
	"github.com/uramos89/ion_server/codigo/internal/serve"
)

func main() {
	addr := flag.String("addr", ":9101", "dirección de escucha")
	node := flag.String("node", "node-1", "id del nodo")
	discover := flag.Bool("discover", true, "descubrir hardware real (Linux); false = usar -cores/-ram-gib")
	cores := flag.Int("cores", 0, "núcleos del nodo (override; requerido si -discover=false)")
	ramGiB := flag.Int("ram-gib", 0, "RAM en GiB (override; opcional)")
	flag.Parse()

	if *node == "" {
		slog.Error("flag inválido: -node no puede estar vacío")
		os.Exit(2)
	}
	if *cores < 0 || *ramGiB < 0 {
		slog.Error("flags inválidos: -cores y -ram-gib deben ser >= 0")
		os.Exit(2)
	}

	var a *agentpkg.Agent
	if *discover {
		a = agentpkg.Discover(*node)
		if *cores > 0 {
			a.Inventory.Cores = uint32(*cores)
		}
		if *ramGiB > 0 {
			a.Inventory.RAMBytes = uint64(*ramGiB) << 30
		}
	} else {
		if *cores <= 0 {
			slog.Error("con -discover=false debes pasar -cores > 0")
			os.Exit(2)
		}
		a = agentpkg.New(*node, "manual", uint32(*cores), uint64(*ramGiB)<<30, false)
	}

	slog.Info("ION agent", "version", agentpkg.Version, "node", *node,
		"cores", a.Inventory.Cores, "ram_bytes", a.Inventory.RAMBytes, "virt_ext", a.Inventory.VirtExt)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           a.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if err := serve.Run(srv, "agent/"+*node); err != nil {
		slog.Error("agente terminó con error", "err", err)
		os.Exit(1)
	}
}
