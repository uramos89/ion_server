// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package agent

// HostInfo is the hardware inventory discovered for a node (RF-22).
// Discovered=false indicates that the probe could not measure everything (e.g. non-Linux OS):
// the inventory must not be presented as the complete truth.
type HostInfo struct {
	CPUModel   string
	Cores      uint32
	RAMBytes   uint64
	VirtExt    bool // VT-x/AMD-V present (vmx/svm flag) — critical project data
	NIC        string
	Discovered bool
}
