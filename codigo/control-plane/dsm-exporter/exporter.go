// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package dsmexporter renderiza el catálogo de métricas DSM en formato de
// exposición Prometheus (RF-24). Trazabilidad: documentacion/desarrollo/12.
//
// El catálogo cubre las métricas del doc 12 §4. Las series cuyo origen es el
// datapath real (latencia remota, migraciones, false sharing, transporte, TLB) son
// PLACEHOLDERS a cero hasta que exista el datapath y el laboratorio (post Gate 0):
// se exponen para fijar el contrato de telemetría, no porque ya se midan.
package dsmexporter

import (
	"fmt"
	"sort"
	"strings"
)

// DSMStats son los contadores/gauges por nodo que alimentan el catálogo ion_*.
type DSMStats struct {
	Node                 string
	AccessLocal          int64
	AccessRemote         int64
	RemoteLatencyP99S    float64 // segundos (placeholder hasta medición real en lab)
	PageMigrations       int64
	PageReplicas         int64
	VCPUMigrations       int64
	FalseSharing         int64
	Invalidations        int64
	TLBShootdowns        int64
	TransportInflight    float64 // operaciones de transporte en vuelo (saturación del datapath, ADR-009)
	TransportRetransmits int64   // retransmisiones del transporte (congestión; señal de cola TCP, ADR-009/R-12)
	// US-022: métricas de transporte TCP reales (desde transport.TCPMetrics)
	TransportMsgsSent       int64
	TransportBytesSent      int64
	TransportMsgsRecv       int64
	TransportBytesRecv      int64
	TransportLatencyNsTotal int64 // suma de latencias Send exitosos (ns) — divide por Count para avg
	TransportLatencyCount   int64
	IfaceBandwidth          int64 // bytes acumulados de interconexión
	ECCCETotal              int64
	FailureRisk             float64
	ControlPlaneUp          float64 // 1 = agente sano (no afecta al datapath, §2.4-g)
	AggVCPUs                int64
	AggRAMBytes             int64
}

func (s DSMStats) localityHitRate() float64 {
	t := s.AccessLocal + s.AccessRemote
	if t == 0 {
		return 0
	}
	return float64(s.AccessLocal) / float64(t)
}

// Render produce el texto de exposición Prometheus para un conjunto de nodos.
func Render(stats []DSMStats) string {
	// copia defensiva: Render NO debe mutar el slice del llamante (orden interno).
	stats = append([]DSMStats(nil), stats...)
	// orden determinista por nodo (estabilidad de salida/tests)
	sort.Slice(stats, func(i, j int) bool { return stats[i].Node < stats[j].Node })
	var b strings.Builder
	help := func(name, typ, doc string) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n", name, doc, name, typ)
	}
	counter := func(name, node string, v int64) {
		fmt.Fprintf(&b, "%s{node=%q} %d\n", name, node, v)
	}
	gauge := func(name, node string, v float64) {
		fmt.Fprintf(&b, "%s{node=%q} %g\n", name, node, v)
	}
	// emit recorre todos los nodos aplicando fn (mantiene el orden determinista).
	emit := func(name, typ, doc string, fn func(s DSMStats)) {
		help(name, typ, doc)
		for _, s := range stats {
			fn(s)
		}
	}

	help("ion_dsm_access_total", "counter", "Accesos DSM por resultado (local/remoto).")
	for _, s := range stats {
		fmt.Fprintf(&b, "ion_dsm_access_total{node=%q,result=\"local\"} %d\n", s.Node, s.AccessLocal)
		fmt.Fprintf(&b, "ion_dsm_access_total{node=%q,result=\"remote\"} %d\n", s.Node, s.AccessRemote)
	}
	emit("ion_dsm_locality_hit_rate", "gauge", "Tasa de aciertos de localidad (RNF-03).",
		func(s DSMStats) { gauge("ion_dsm_locality_hit_rate", s.Node, s.localityHitRate()) })
	emit("ion_dsm_remote_latency_p99_seconds", "gauge", "Latencia p99 de pagina remota (placeholder gauge; el histograma real ion_dsm_remote_latency_seconds llega con el lab, RNF-01).",
		func(s DSMStats) { gauge("ion_dsm_remote_latency_p99_seconds", s.Node, s.RemoteLatencyP99S) })
	emit("ion_dsm_page_migration_total", "counter", "Migraciones de pagina entre nodos.",
		func(s DSMStats) { counter("ion_dsm_page_migration_total", s.Node, s.PageMigrations) })
	emit("ion_dsm_page_replica_total", "counter", "Replicas de pagina de solo lectura (RF-03).",
		func(s DSMStats) { counter("ion_dsm_page_replica_total", s.Node, s.PageReplicas) })
	emit("ion_dsm_vcpu_migration_total", "counter", "Migraciones de vCPU (RF-08).",
		func(s DSMStats) { counter("ion_dsm_vcpu_migration_total", s.Node, s.VCPUMigrations) })
	emit("ion_dsm_false_sharing_events_total", "counter", "Eventos de false sharing/thrashing (RF-05).",
		func(s DSMStats) { counter("ion_dsm_false_sharing_events_total", s.Node, s.FalseSharing) })
	emit("ion_dsm_invalidations_total", "counter", "Invalidaciones (write-invalidate).",
		func(s DSMStats) { counter("ion_dsm_invalidations_total", s.Node, s.Invalidations) })
	emit("ion_dsm_tlb_shootdown_total", "counter", "TLB shootdowns cross-nodo (RF-10).",
		func(s DSMStats) { counter("ion_dsm_tlb_shootdown_total", s.Node, s.TLBShootdowns) })
	emit("ion_transport_inflight", "gauge", "Operaciones de transporte en vuelo (saturacion del datapath, ADR-009).",
		func(s DSMStats) { gauge("ion_transport_inflight", s.Node, s.TransportInflight) })
	emit("ion_transport_retransmits_total", "counter", "Retransmisiones del transporte (congestion; senal de cola TCP, ADR-009/R-12).",
		func(s DSMStats) { counter("ion_transport_retransmits_total", s.Node, s.TransportRetransmits) })
	emit("ion_transport_msgs_sent_total", "counter", "Mensajes TCP enviados exitosamente (US-022).",
		func(s DSMStats) { counter("ion_transport_msgs_sent_total", s.Node, s.TransportMsgsSent) })
	emit("ion_transport_bytes_sent_total", "counter", "Bytes TCP enviados incluyendo framing (US-022).",
		func(s DSMStats) { counter("ion_transport_bytes_sent_total", s.Node, s.TransportBytesSent) })
	emit("ion_transport_msgs_recv_total", "counter", "Mensajes TCP recibidos por el servidor (US-022).",
		func(s DSMStats) { counter("ion_transport_msgs_recv_total", s.Node, s.TransportMsgsRecv) })
	emit("ion_transport_bytes_recv_total", "counter", "Bytes TCP recibidos incluyendo framing (US-022).",
		func(s DSMStats) { counter("ion_transport_bytes_recv_total", s.Node, s.TransportBytesRecv) })
	emit("ion_transport_latency_ns_total", "counter", "Suma de latencias Send exitosos en ns; divide por ion_transport_latency_count para obtener la media (US-022).",
		func(s DSMStats) { counter("ion_transport_latency_ns_total", s.Node, s.TransportLatencyNsTotal) })
	emit("ion_transport_latency_count", "counter", "Numero de mediciones de latencia de transporte (US-022).",
		func(s DSMStats) { counter("ion_transport_latency_count", s.Node, s.TransportLatencyCount) })
	emit("ion_iface_bandwidth_bytes", "counter", "Ancho de banda de interconexion (bytes).",
		func(s DSMStats) { counter("ion_iface_bandwidth_bytes", s.Node, s.IfaceBandwidth) })
	emit("ion_node_ecc_ce_total", "counter", "Errores ECC corregibles (prediccion de fallo, RF-25).",
		func(s DSMStats) { counter("ion_node_ecc_ce_total", s.Node, s.ECCCETotal) })
	emit("ion_node_failure_risk", "gauge", "Riesgo de fallo estimado [0..1] (RF-17/25).",
		func(s DSMStats) { gauge("ion_node_failure_risk", s.Node, s.FailureRisk) })
	emit("ion_agg_vcpus", "gauge", "vCPUs agregadas presentadas al huesped (RF-14/21).",
		func(s DSMStats) { gauge("ion_agg_vcpus", s.Node, float64(s.AggVCPUs)) })
	emit("ion_agg_ram_bytes", "gauge", "RAM agregada presentada al huesped (RF-14/21).",
		func(s DSMStats) { gauge("ion_agg_ram_bytes", s.Node, float64(s.AggRAMBytes)) })
	emit("ion_control_plane_up", "gauge", "Salud del plano de control (NO afecta al datapath, §2.4-g).",
		func(s DSMStats) { gauge("ion_control_plane_up", s.Node, s.ControlPlaneUp) })
	return b.String()
}
