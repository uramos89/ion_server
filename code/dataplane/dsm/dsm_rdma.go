// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build rdma

package dsm

import "github.com/uramos89/ion_server/code/dataplane/dsm/transport"

// NewRDMACluster creates n nodes whose DSM runs over the RDMA transport (verbs via
// rsockets), listening on ip:(basePort+i). Same Ivy/MSI coherence + migration
// as the TCP cluster, but over real RDMA (FUTURE contract; ADR-009 made the
// primary datapath TCP/Ethernet). It is
// compiled only with the `rdma` build tag. It requires an RDMA device reachable via
// `ip` (e.g. the Soft-RoCE netdev rxe0, or a real NIC in the lab).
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
