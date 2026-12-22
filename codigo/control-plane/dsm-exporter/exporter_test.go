// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package dsmexporter

import (
	"strings"
	"testing"
)

func TestRenderHasCatalogAndLabels(t *testing.T) {
	out := Render([]DSMStats{
		{Node: "node-1", AccessLocal: 90, AccessRemote: 10, Invalidations: 3, FailureRisk: 0.2, ControlPlaneUp: 1},
	})
	for _, want := range []string{
		"# TYPE ion_dsm_access_total counter",
		`ion_dsm_access_total{node="node-1",result="local"} 90`,
		`ion_dsm_access_total{node="node-1",result="remote"} 10`,
		`ion_dsm_locality_hit_rate{node="node-1"} 0.9`,
		`ion_node_failure_risk{node="node-1"} 0.2`,
		`ion_control_plane_up{node="node-1"} 1`,
		"# TYPE ion_transport_inflight gauge",
		"# TYPE ion_transport_retransmits_total counter",
		"# TYPE ion_dsm_vcpu_migration_total counter",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("salida Prometheus sin %q\n---\n%s", want, out)
		}
	}
}

// La tasa de localidad con cero accesos no debe dividir por cero (devuelve 0).
func TestLocalityHitRateZeroAccesses(t *testing.T) {
	out := Render([]DSMStats{{Node: "node-z"}})
	if !strings.Contains(out, `ion_dsm_locality_hit_rate{node="node-z"} 0`) {
		t.Fatalf("con 0 accesos la localidad debe ser 0\n---\n%s", out)
	}
}

func TestRenderDeterministicOrder(t *testing.T) {
	a := Render([]DSMStats{{Node: "b"}, {Node: "a"}})
	b := Render([]DSMStats{{Node: "a"}, {Node: "b"}})
	if a != b {
		t.Fatal("la salida debe ser determinista (orden por nodo)")
	}
}

// Render NO debe mutar el slice del llamante (copia defensiva antes de ordenar).
func TestRenderDoesNotMutateInput(t *testing.T) {
	in := []DSMStats{{Node: "b"}, {Node: "a"}}
	_ = Render(in)
	if in[0].Node != "b" || in[1].Node != "a" {
		t.Fatalf("Render mutó el slice del llamante: [%s %s]", in[0].Node, in[1].Node)
	}
}
