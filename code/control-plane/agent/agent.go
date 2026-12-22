// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package agent is the lightweight per-node agent (RF-22/28): it exposes /metrics
// (Prometheus) and a JSON API for inventory/health/statistics. In production
// the internal channel is gRPC (see control.proto); here HTTP+JSON as a PoC.
//
// Plane independence (§2.4-g, INV-1): the agent does NOT take part in the datapath;
// its failure only degrades the observability of its node.
package agent

import (
	"encoding/json"
	"log/slog"
	"net/http"

	dsmexporter "github.com/uramos89/ion_server/code/control-plane/dsm-exporter"
	ionv1 "github.com/uramos89/ion_server/code/control-plane/proto/ion/v1"
)

const Version = "0.2.0-poc"

// Agent holds the observable state of a node.
type Agent struct {
	Inventory ionv1.NodeInventory
	Health    ionv1.HealthSample
	Stats     dsmexporter.DSMStats
	Log       *slog.Logger
}

// New creates an agent with an EXPLICIT inventory (used by tests and by the
// manual mode of the binary). To discover the real hardware, use Discover.
func New(nodeID, cpuModel string, cores uint32, ramBytes uint64, virtExt bool) *Agent {
	return &Agent{
		Inventory: ionv1.NodeInventory{
			NodeID: nodeID, CPUModel: cpuModel, Cores: cores, RAMBytes: ramBytes,
			NIC: "ethernet", VirtExt: virtExt, AgentVersion: Version, State: "active",
		},
		Health: ionv1.HealthSample{NodeID: nodeID},
		Stats:  dsmexporter.DSMStats{Node: nodeID, ControlPlaneUp: 1},
		Log:    slog.Default(),
	}
}

// Discover creates an agent by reading the REAL hardware of the node (Linux: /proc).
// On an OS without a probe (non-Linux) it falls back to default values and marks the state so
// that the inventory does not misrepresent what it could not measure (RF-22).
func Discover(nodeID string) *Agent {
	h := discoverHost()
	a := New(nodeID, h.CPUModel, h.Cores, h.RAMBytes, h.VirtExt)
	if h.NIC != "" {
		a.Inventory.NIC = h.NIC
	}
	if !h.Discovered {
		a.Inventory.State = "active-partial-discovery"
		a.Log.Warn("descubrimiento de hardware incompleto (SO sin sonda /proc); inventario parcial",
			"node", nodeID, "os_arch", h.CPUModel)
	}
	return a
}

// Handler returns the agent's http.Handler (testable with httptest).
func (a *Agent) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		if _, err := w.Write([]byte(dsmexporter.Render([]dsmexporter.DSMStats{a.Stats}))); err != nil {
			a.logger().Error("escribiendo /metrics", "err", err)
		}
	})
	mux.HandleFunc("GET /v1/inventory", func(w http.ResponseWriter, r *http.Request) { a.writeJSON(w, a.Inventory) })
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, r *http.Request) { a.writeJSON(w, a.Health) })
	mux.HandleFunc("GET /v1/stats", func(w http.ResponseWriter, r *http.Request) { a.writeJSON(w, a.Stats) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	return mux
}

func (a *Agent) writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		a.logger().Error("codificando respuesta JSON", "err", err)
	}
}

func (a *Agent) logger() *slog.Logger {
	if a.Log != nil {
		return a.Log
	}
	return slog.Default()
}
