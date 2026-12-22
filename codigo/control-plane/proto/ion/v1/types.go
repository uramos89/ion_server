// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package ionv1 contiene los tipos del contrato del plano de control de ION Server.
//
// Nota: en producción estos tipos se GENERAN desde control.proto con protoc/buf
// (gRPC). Aquí se escriben a mano (protoc no está disponible en el entorno) como
// el mismo contrato, serializable a JSON para el PoC REST/SSE. El .proto sigue
// siendo la fuente de verdad. Trazabilidad: RF-28; documentacion/desarrollo/12.
package ionv1

// NodeRef identifica un nodo. (RF-22)
type NodeRef struct {
	NodeID string `json:"node_id"`
}

// NodeInventory describe un nodo físico. (RF-22)
type NodeInventory struct {
	NodeID       string `json:"node_id"`
	CPUModel     string `json:"cpu_model"`
	Cores        uint32 `json:"cores"`
	RAMBytes     uint64 `json:"ram_bytes"`
	NIC          string `json:"nic"`
	VirtExt      bool   `json:"virt_ext"` // VT-x/EPT presente
	AgentVersion string `json:"agent_version"`
	State        string `json:"state"` // discovered|registered|active|draining|spare|evicted|failed
}

// NodeContribution: aporte de un nodo a la máquina agregada.
type NodeContribution struct {
	NodeID   string `json:"node_id"`
	VCPUs    uint32 `json:"vcpus"`
	RAMBytes uint64 `json:"ram_bytes"`
	Role     string `json:"role"` // primary|worker|spare
}

// Composition: solicitud para componer la máquina agregada. (RF-13/RF-30)
type Composition struct {
	Nodes   []NodeContribution `json:"nodes"`
	Profile string             `json:"profile"`
}

// AggregateView: recursos unificados presentados como una sola máquina. (RF-21)
type AggregateView struct {
	TotalVCPUs      uint32             `json:"total_vcpus"`
	RAMTotal        uint64             `json:"ram_total"`
	RAMUsed         uint64             `json:"ram_used"`
	RAMFree         uint64             `json:"ram_free"`
	PerNode         []NodeContribution `json:"per_node"`
	LocalityHitRate float64            `json:"locality_hit_rate"` // RF-24
}

// HealthSample: telemetría de salud por nodo (predicción de fallos). (RF-25)
type HealthSample struct {
	NodeID        string  `json:"node_id"`
	ECCCERate     float64 `json:"ecc_ce_rate"` // errores corregibles/seg
	TemperatureC  float64 `json:"temperature_c"`
	FailureRisk   float64 `json:"failure_risk"` // [0..1]
	WarningWindow float64 `json:"warning_window_s"`
}

// OpStatus: resultado de una operación de control (con id de auditoría). (RF-27)
type OpStatus struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	AuditID string `json:"audit_id"`
}

// DrainRequest: drenar un nodo migrando su carga hacia un spare. (RF-16/RF-17)
type DrainRequest struct {
	NodeID  string `json:"node_id"`
	ToSpare bool   `json:"to_spare"`
}

// SetRoleRequest: fija el rol de un nodo (primary|worker|spare).
type SetRoleRequest struct {
	NodeID string `json:"node_id"`
	Role   string `json:"role"`
}

// MachineRef identifica una máquina agregada.
type MachineRef struct {
	MachineID string `json:"machine_id"`
}
