// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build rdma

package dsm

import (
	"os"
	"sync"
	"testing"
)

// TestRDMAClusterNoLostUpdates runs the full DSM coherence (Ivy/MSI + RMW
// atomic) over the real RDMA transport: N nodes perform concurrent RMWs on the
// same page and no update is lost (criterion C3, now over
// verbs). It requires ION_RDMA_IP (IP of an RDMA device, e.g. rxe0); it is skipped
// if not defined. Run in the lab:
//
//	ION_RDMA_IP=192.0.2.12 CGO_ENABLED=1 go test -tags rdma -race -run TestRDMACluster ./dataplane/dsm/
func TestRDMAClusterNoLostUpdates(t *testing.T) {
	ip := os.Getenv("ION_RDMA_IP")
	if ip == "" {
		t.Skip("ION_RDMA_IP no definido; el test de clúster RDMA requiere un dispositivo RDMA")
	}
	const n, perNode = 3, 100
	nodes, err := NewRDMACluster(ip, 18600, n)
	if err != nil {
		t.Fatalf("NewRDMACluster: %v", err)
	}
	defer CloseCluster(nodes)

	var wg sync.WaitGroup
	for _, nd := range nodes {
		wg.Add(1)
		go func(nd *Node) {
			defer wg.Done()
			for i := 0; i < perNode; i++ {
				if _, err := nd.RMWAdd(0, 1); err != nil {
					t.Errorf("RMWAdd: %v", err)
					return
				}
			}
		}(nd)
	}
	wg.Wait()

	got, err := nodes[0].Read(0)
	if err != nil {
		t.Fatal(err)
	}
	if want := int64(n * perNode); got != want {
		t.Fatalf("RMW concurrente sobre RDMA perdió actualizaciones: got=%d want=%d", got, want)
	}
}
