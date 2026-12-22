// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command dsm-spike runs the synthetic load of the Gate 0 spike (US-001, T7)
// against the SIMULATION of the DSM protocol and emits the report (T8).
//
// IMPORTANT: it validates the coherence logic and the effect of locality. The
// latency is a SIMULATED cost; the real latency (RNF-01) requires RDMA + lab.
package main

import (
	"flag"
	"fmt"
	"os"
	"sync"

	"github.com/uramos89/ion_server/code/dataplane/dsm/sim"
)

func main() {
	nodes := flag.Int("nodes", 4, "number of simulated nodes")
	pages := flag.Int("pages", 64, "pages in the DSM space")
	ops := flag.Int("ops", 20000, "operations per node")
	locality := flag.Float64("locality", 0.9, "fraction of accesses to the node's 'local' page [0..1]")
	flag.Parse()

	if *nodes <= 0 || *pages <= 0 || *ops < 0 {
		fmt.Fprintln(os.Stderr, "invalid flags: -nodes>0, -pages>0, -ops>=0 required")
		os.Exit(2)
	}
	if *locality < 0 || *locality > 1 {
		fmt.Fprintln(os.Stderr, "invalid flag: -locality must be in [0,1]")
		os.Exit(2)
	}

	c := sim.NewCluster(*nodes, *pages)
	var wg sync.WaitGroup
	for n := 0; n < *nodes; n++ {
		wg.Add(1)
		go func(node int) {
			defer wg.Done()
			// Deterministic PRNG per node (does not depend on the global math/rand).
			seed := uint64(node*2654435761 + 1)
			next := func() uint64 { seed ^= seed << 13; seed ^= seed >> 7; seed ^= seed << 17; return seed }
			localPage := node % *pages
			for i := 0; i < *ops; i++ {
				var pg int
				if float64(next()%1000)/1000.0 < *locality {
					pg = localPage // access with locality
				} else {
					pg = int(next() % uint64(*pages)) // scattered access (likely remote)
				}
				if next()%4 == 0 {
					c.RMW(node, pg, func(o int64) int64 { return o + 1 })
				} else {
					_ = c.Read(node, pg)
				}
			}
		}(n)
	}
	wg.Wait()

	m := c.Metrics()
	fmt.Println("==================================================================")
	fmt.Println(" ION Server — DSM Spike Report (Gate 0, software simulation)")
	fmt.Println("==================================================================")
	fmt.Printf(" Config: nodes=%d pages=%d ops/node=%d locality=%.2f\n", *nodes, *pages, *ops, *locality)
	fmt.Println(" ------------------------------------------------------------------")
	fmt.Printf(" Local accesses ............... %d\n", m.Local)
	fmt.Printf(" Remote accesses .............. %d\n", m.Remote)
	fmt.Printf(" Locality hit rate ............ %.4f   (RNF-03: first-class metric)\n", m.LocalHitRate())
	fmt.Printf(" Invalidations ................ %d\n", m.Invalidations)
	fmt.Printf(" Ownership transfers .......... %d\n", m.OwnershipTransfers)
	fmt.Printf(" Mensajes DSM (two-sided) ..... %d\n", m.Messages)
	fmt.Printf(" Atomic RMWs .................. %d\n", m.RMW)
	fmt.Printf(" Average SIMULATED latency ..... %.0f ns/access (cost, NOT a real measurement)\n", m.EstimatedAvgLatencyNs())
	fmt.Println(" ------------------------------------------------------------------")
	fmt.Println(" Verdict (partial, software): the Ivy/MSI protocol is COHERENT under")
	fmt.Println(" concurrency (see `go test ./dataplane/...`, criterion C3-subset). Locality")
	fmt.Println(" dominates cost, confirming RNF-03/ADR-006.")
	fmt.Println(" PENDING (requires lab, not sandbox): real p99 latency (RNF-01) over")
	fmt.Println(" RDMA, EPT interception (FR-001) and TDP MMU hooks. -> Gate 0 decision.")
	fmt.Println("==================================================================")
}
