// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && uffd

// Command bytedsm-demo demonstrates COHERENT SHARED MEMORY between machines: the
// "home" role owns the page and rewrites it periodically; the "mem" role maps a
// region with userfaultfd backed by the byte-page DSM and READS the
// memory — when home writes, the page is invalidated in "mem" (write-invalidate
// -> madvise -> re-fault) and the next read sees the NEW data, transparently.
// It is the single-system-image of COHERENT memory (reads) across real hosts.
//
// Compiled only with `-tags uffd` (cgo + Linux). Usage (n=2):
//
//	# node0:  bytedsm-demo -role home -id 0 -n 2 -listen :9600 -peers 192.0.2.21:9600,192.0.2.22:9600
//	# node1:  bytedsm-demo -role mem  -id 1 -n 2 -listen :9600 -peers 192.0.2.21:9600,192.0.2.22:9600
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/uramos89/ion_server/code/dataplane/bytedsm"
	"github.com/uramos89/ion_server/code/dataplane/uffd"
)

func main() {
	role := flag.String("role", "mem", "home | mem")
	id := flag.Int("id", 0, "id of this node")
	n := flag.Int("n", 2, "number of nodes")
	listen := flag.String("listen", ":9600", "listen address")
	peers := flag.String("peers", "", "ip:port per id, comma-separated")
	rounds := flag.Int("rounds", 8, "home: number of writes; mem: number of reads")
	interval := flag.Duration("interval", 1*time.Second, "interval between operations")
	flag.Parse()

	addrs := splitNonEmpty(*peers)
	if *id < 0 || *id >= *n || len(addrs) != *n {
		fmt.Fprintf(os.Stderr, "invalid flags: -id in [0,%d) and -peers with %d addresses\n", *n, *n)
		os.Exit(2)
	}

	nd, err := bytedsm.NewNode(*id, *n, *listen)
	if err != nil {
		fmt.Fprintln(os.Stderr, "could not start node:", err)
		os.Exit(1)
	}
	defer nd.Close()
	nd.SetPeers(addrs)
	fmt.Printf("bytedsm node %d (%s) on %s; peers=%v\n", *id, *role, nd.Addr(), addrs)
	time.Sleep(3 * time.Second) // let both come up

	switch *role {
	case "home":
		for k := 1; k <= *rounds; k++ {
			val := byte(k)
			buf := make([]byte, bytedsm.PageSize)
			for i := range buf {
				buf[i] = val
			}
			if err := nd.Write(0, buf); err != nil {
				fmt.Fprintln(os.Stderr, "Write:", err)
			} else {
				fmt.Printf("home: wrote page0 = %d (invalidates remote copies)\n", val)
			}
			time.Sleep(*interval)
		}
		time.Sleep(3 * time.Second)

	case "mem":
		// userfaultfd region backed by the byte-page DSM
		region, err := uffd.New(64, func(p int) []byte {
			b, e := nd.Read(p)
			if e != nil {
				return nil
			}
			return b
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "uffd.New:", err)
			os.Exit(1)
		}
		defer region.Close()
		nd.SetOnInvalidate(region.Invalidate) // on DSM invalidation -> de-materialize the page
		mem := region.Bytes()

		seen := map[byte]bool{}
		var seq []byte
		for i := 0; i < *rounds; i++ {
			v := mem[0] // MEMORY READ: if it was invalidated, re-fault -> coherent re-fetch
			seen[v] = true
			seq = append(seq, v)
			fmt.Printf("mem: mem[0] = %d\n", v)
			time.Sleep(*interval)
		}
		fmt.Println("==================================================================")
		fmt.Println(" ION Server — COHERENT shared memory between machines (cross-host)")
		fmt.Println("==================================================================")
		fmt.Printf(" Distinct values seen in mem[0]: %d   sequence=%v\n", len(seen), seq)
		ok := len(seen) >= 3
		fmt.Printf(" Coherence (home writes are seen in mem) ........ %s\n", verdict(ok))
		m := nd.Metrics()
		fmt.Printf(" mem: local=%d remote=%d invalidations=%d faults=%d\n", m.Local, m.Remote, m.Invalidations, region.Faults())
		fmt.Println(" This node memory is backed by the coherent DSM; remote")
		fmt.Println(" writes propagate transparently via userfaultfd.")
		fmt.Println("==================================================================")
		if !ok {
			os.Exit(1)
		}

	default:
		fmt.Fprintln(os.Stderr, "invalid role (home|mem)")
		os.Exit(2)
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
	return "inconclusive (check timing/network)"
}
