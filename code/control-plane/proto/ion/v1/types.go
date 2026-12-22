// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package ionv1 contains the types of the control-plane contract of ION Server.
//
// Note: in production these types are GENERATED from control.proto with protoc/buf
// (gRPC). Here they are written by hand (protoc is not available in the environment) as
// the same contract, serializable to JSON for the REST/SSE PoC. The .proto remains
// the source of truth. Traceability: RF-28; docs/development/12.
package ionv1

// NodeRef identifies a node. (RF-22)
type NodeRef struct {
	NodeID string `json:"node_id"`
}

// NodeInventory describes a physical node. (RF-22)
type NodeInventory struct {
	NodeID       string `json:"node_id"`
	CPUModel     string `json:"cpu_model"`
	Cores        uint32 `json:"cores"`
	RAMBytes     uint64 `json:"ram_bytes"`
	NIC          string `json:"nic"`
	VirtExt      bool   `json:"virt_ext"` // VT-x/EPT present
	AgentVersion string `json:"agent_version"`
	State        string `json:"state"` // discovered|registered|active|draining|spare|evicted|failed
}

// NodeContribution: contribution of a node to the aggregated machine.
type NodeContribution struct {
	NodeID   string `json:"node_id"`
	VCPUs    uint32 `json:"vcpus"`
	RAMBytes uint64 `json:"ram_bytes"`
	Role     string `json:"role"` // primary|worker|spare
}

// Composition: request to compose the aggregated machine. (RF-13/RF-30)
type Composition struct {
	Nodes   []NodeContribution `json:"nodes"`
	Profile string             `json:"profile"`
}

// AggregateView: unified resources presented as a single machine. (RF-21)
type AggregateView struct {
	TotalVCPUs      uint32             `json:"total_vcpus"`
	RAMTotal        uint64             `json:"ram_total"`
	RAMUsed         uint64             `json:"ram_used"`
	RAMFree         uint64             `json:"ram_free"`
	PerNode         []NodeContribution `json:"per_node"`
	LocalityHitRate float64            `json:"locality_hit_rate"` // RF-24
}

// HealthSample: per-node health telemetry (failure prediction). (RF-25)
type HealthSample struct {
	NodeID        string  `json:"node_id"`
	ECCCERate     float64 `json:"ecc_ce_rate"` // correctable errors/sec
	TemperatureC  float64 `json:"temperature_c"`
	FailureRisk   float64 `json:"failure_risk"` // [0..1]
	WarningWindow float64 `json:"warning_window_s"`
}

// OpStatus: result of a control operation (with audit id). (RF-27)
type OpStatus struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	AuditID string `json:"audit_id"`
}

// DrainRequest: drain a node by migrating its load to a spare. (RF-16/RF-17)
type DrainRequest struct {
	NodeID  string `json:"node_id"`
	ToSpare bool   `json:"to_spare"`
}

// SetRoleRequest: sets the role of a node (primary|worker|spare).
type SetRoleRequest struct {
	NodeID string `json:"node_id"`
	Role   string `json:"role"`
}

// MachineRef identifies an aggregated machine.
type MachineRef struct {
	MachineID string `json:"machine_id"`
}
