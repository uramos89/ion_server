// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package agent

// HostInfo es el inventario de hardware descubierto de un nodo (RF-22).
// Discovered=false indica que la sonda no pudo medir todo (p.ej. SO no-Linux):
// el inventario no debe presentarse como verdad completa.
type HostInfo struct {
	CPUModel   string
	Cores      uint32
	RAMBytes   uint64
	VirtExt    bool // VT-x/AMD-V presente (flag vmx/svm) — dato crítico del proyecto
	NIC        string
	Discovered bool
}
