// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command agent starts the node agent of ION Server (PoC).
//
// By default it discovers the node's real hardware (Linux: /proc). On development OSes
// without a probe, or to fix values, use -discover=false with -cores/-ram-gib.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"

	agentpkg "github.com/uramos89/ion_server/code/control-plane/agent"
	"github.com/uramos89/ion_server/code/internal/serve"
)

func main() {
	addr := flag.String("addr", ":9101", "listen address")
	node := flag.String("node", "node-1", "node id")
	discover := flag.Bool("discover", true, "discover real hardware (Linux); false = use -cores/-ram-gib")
	cores := flag.Int("cores", 0, "node cores (override; required if -discover=false)")
	ramGiB := flag.Int("ram-gib", 0, "RAM in GiB (override; optional)")
	flag.Parse()

	if *node == "" {
		slog.Error("invalid flag: -node cannot be empty")
		os.Exit(2)
	}
	if *cores < 0 || *ramGiB < 0 {
		slog.Error("invalid flags: -cores and -ram-gib must be >= 0")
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
			slog.Error("with -discover=false you must pass -cores > 0")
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
		slog.Error("agent exited with error", "err", err)
		os.Exit(1)
	}
}
