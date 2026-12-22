// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build !linux

package agent

import "runtime"

// discoverHost on an OS without /proc (development Windows/macOS): it only knows the
// number of logical CPUs; RAM and VT-x require Linux. Discovered=false so as not to
// present the inventory as complete (the datapath runs on Linux, ADR-001).
func discoverHost() HostInfo {
	return HostInfo{
		CPUModel:   "unknown-" + runtime.GOARCH,
		Cores:      uint32(runtime.NumCPU()),
		NIC:        "unknown",
		Discovered: false,
	}
}
