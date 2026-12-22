// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build rdma

package dsm

import "github.com/uramos89/ion_server/codigo/dataplane/dsm/transport"

// NewRDMACluster crea n nodos cuya DSM corre sobre el transporte RDMA (verbs vía
// rsockets), escuchando en ip:(basePort+i). Misma coherencia Ivy/MSI + migración
// que el clúster TCP, pero sobre RDMA real (contrato FUTURO; ADR-009 hizo el
// datapath primario TCP/Ethernet). Se
// compila solo con la etiqueta `rdma`. Requiere un dispositivo RDMA accesible por
// `ip` (p. ej. el netdev de Soft-RoCE rxe0, o una NIC real en el lab).
func NewRDMACluster(ip string, basePort, n int) ([]*Node, error) {
	nodes := make([]*Node, n)
	addrs := make([]string, n)
	for i := 0; i < n; i++ {
		nd := newNode(i, n, nil)
		r, err := transport.ListenRDMA(ip, basePort+i, nd.handle)
		if err != nil {
			CloseCluster(nodes)
			return nil, err
		}
		nd.tr = r
		nodes[i] = nd
		addrs[i] = r.Addr()
	}
	for _, nd := range nodes {
		nd.SetPeers(addrs)
	}
	return nodes, nil
}
