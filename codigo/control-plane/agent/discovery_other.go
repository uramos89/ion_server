// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build !linux

package agent

import "runtime"

// discoverHost en SO sin /proc (Windows/macOS de desarrollo): solo conoce el
// número de CPUs lógicas; RAM y VT-x requieren Linux. Discovered=false para no
// presentar el inventario como completo (el datapath corre en Linux, ADR-001).
func discoverHost() HostInfo {
	return HostInfo{
		CPUModel:   "unknown-" + runtime.GOARCH,
		Cores:      uint32(runtime.NumCPU()),
		NIC:        "unknown",
		Discovered: false,
	}
}
