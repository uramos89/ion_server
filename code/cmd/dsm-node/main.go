// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command dsm-node runs ONE node of the distributed DSM that joins its peers
// over the NETWORK (unlike cmd/dsm-cluster, which starts N nodes in one process).
// It makes it possible to run the DSM across REAL MACHINES: each host starts a dsm-node with
// its -id and the -peers list (ip:port per id). It validates cross-host coherence (C3).
//
//	# on node0 (id 0):   dsm-node -id 0 -n 2 -listen :9400 -peers 192.0.2.21:9400,192.0.2.22:9400 -ops 100
//	# on node1 (id 1):   dsm-node -id 1 -n 2 -listen :9400 -peers 192.0.2.21:9400,192.0.2.22:9400 -ops 100
//
// The latency is not that of RDMA (RNF-01, requires NICs); it validates the CORRECTNESS of
// coherence between hosts. Node 0 prints the verdict at the end.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/uramos89/ion_server/code/dataplane/dsm"
)

func main() {
	id := flag.Int("id", 0, "id of this node (0..n-1)")
	n := flag.Int("n", 2, "total number of nodes")
	listen := flag.String("listen", ":9400", "listen address (e.g. :9400)")
	peers := flag.String("peers", "", "ip:port of each node, comma-separated (index = id)")
	ops := flag.Int("ops", 100, "RMW per node on the shared page (0)")
	settle := flag.Duration("settle", 120*time.Second, "grace time for all nodes to finish")
	flag.Parse()

	addrs := splitNonEmpty(*peers)
	if *id < 0 || *id >= *n || len(addrs) != *n || *ops < 0 {
		fmt.Fprintf(os.Stderr, "invalid flags: -id in [0,%d), -peers must have %d addresses (has %d)\n", *n, *n, len(addrs))
		os.Exit(2)
	}

	nd, err := dsm.NewNode(*id, *n, *listen)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not start node:", err)
		os.Exit(1)
	}
	defer nd.Close()
	nd.SetPeers(addrs)
	fmt.Printf("node %d listening on %s; peers=%v\n", *id, nd.Addr(), addrs)

	time.Sleep(3 * time.Second) // give all nodes time to bring up their listener

	start := time.Now()
	for i := 0; i < *ops; i++ {
		var e error
		for try := 0; try < 100; try++ { // retry if a peer is not yet ready
			if _, e = nd.RMWAdd(0, 1); e == nil {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		if e != nil {
			fmt.Fprintln(os.Stderr, "RMWAdd failed after retries:", e)
			os.Exit(1)
		}
	}
	fmt.Printf("node %d completed %d RMW in %s\n", *id, *ops, time.Since(start).Round(time.Millisecond))

	if *id != 0 {
		time.Sleep(*settle) // keep the process alive while node0 verifies
		return
	}

	// node0 is the home of page 0: it polls until it sees all updates.
	expected := int64(*n) * int64(*ops)
	deadline := time.Now().Add(*settle)
	var got int64
	for time.Now().Before(deadline) {
		got, _ = nd.Read(0)
		if got == expected {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	m := nd.Metrics()
	ok := got == expected
	fmt.Println("==================================================================")
	fmt.Println(" ION Server — DSM across REAL MACHINES (VPN overlay TCP)")
	fmt.Println("==================================================================")
	fmt.Printf(" Nodes: %d   RMW/node: %d\n", *n, *ops)
	fmt.Printf(" Final shared counter ......... %d\n", got)
	fmt.Printf(" Expected (no losses) ......... %d   %s\n", expected, verdict(ok))
	fmt.Printf(" node0: local=%d remote=%d invalidations=%d messages=%d\n", m.Local, m.Remote, m.Invalidations, m.Messages)
	fmt.Println(" Ivy/MSI coherence verified CROSS-HOST (not loopback). Real latency")
	fmt.Println(" (RNF-01) pending: requires wired RDMA NICs (Gate 0).")
	fmt.Println("==================================================================")
	if !ok {
		os.Exit(1)
	}
}

func splitNonEmpty(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func verdict(ok bool) string {
	if ok {
		return "OK COHERENT"
	}
	return "FAILURE (updates were lost)"
}
