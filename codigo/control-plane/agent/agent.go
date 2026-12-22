// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package agent es el agente ligero por nodo (RF-22/28): expone /metrics
// (Prometheus) y una API JSON de inventario/salud/estadísticas. En producción
// el canal interno es gRPC (ver control.proto); aquí HTTP+JSON como PoC.
//
// Independencia de planos (§2.4-g, INV-1): el agente NO participa en el datapath;
// su caída solo degrada la observabilidad de su nodo.
package agent

import (
	"encoding/json"
	"log/slog"
	"net/http"

	dsmexporter "github.com/uramos89/ion_server/codigo/control-plane/dsm-exporter"
	ionv1 "github.com/uramos89/ion_server/codigo/control-plane/proto/ion/v1"
)

const Version = "0.2.0-poc"

// Agent mantiene el estado observable de un nodo.
type Agent struct {
	Inventory ionv1.NodeInventory
	Health    ionv1.HealthSample
	Stats     dsmexporter.DSMStats
	Log       *slog.Logger
}

// New crea un agente con un inventario EXPLÍCITO (usado por pruebas y por el modo
// manual del binario). Para descubrir el hardware real usa Discover.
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

// Discover crea un agente leyendo el hardware REAL del nodo (Linux: /proc).
// En SO sin sonda (no-Linux) cae a valores por defecto y marca el estado para
// que el inventario no mienta sobre lo que no pudo medir (RF-22).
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

// Handler devuelve el http.Handler del agente (testeable con httptest).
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
