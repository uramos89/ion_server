// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && uffd

// Command uffd-demo demonstrates DISTRIBUTED PAGED ON-DEMAND MEMORY across
// machines: a "server" node serves the page contents; a "client" node
// maps a region with userfaultfd and, when MEMORY is ACCESSED, each page that
// is missing is fetched from the server over the network and resolved transparently. This is the
// single-system-image of memory (read) across real hosts.
//
// It is compiled only with the `uffd` build tag (cgo + Linux). Usage:
//
//	# node0 (owner of the pages):
//	uffd-demo -role server -addr 0.0.0.0:9500
//	# node1 (accesses the memory; the pages arrive from node0):
//	uffd-demo -role client -addr 192.0.2.21:9500 -pages 256
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/uramos89/ion_server/code/dataplane/uffd"
)

// pageByte is the deterministic pattern of page p (to verify coherence).
func pageByte(p int) byte { return byte(p%251 + 1) }

func main() {
	role := flag.String("role", "server", "server | client")
	addr := flag.String("addr", ":9500", "server: listen address; client: ip:port of the server")
	pages := flag.Int("pages", 256, "client: number of pages in the region")
	flag.Parse()

	switch *role {
	case "server":
		srv, a, err := uffd.ServePages(*addr, func(p int) []byte {
			b := make([]byte, uffd.PageSize)
			for i := range b {
				b[i] = pageByte(p)
			}
			return b
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "ServePages:", err)
			os.Exit(1)
		}
		defer srv.Close()
		fmt.Printf("page server listening on %s (Ctrl-C to stop)\n", a)
		select {} // serve indefinitely

	case "client":
		r, err := uffd.New(*pages, uffd.FetchFrom(*addr))
		if err != nil {
			fmt.Fprintln(os.Stderr, "uffd.New:", err)
			os.Exit(1)
		}
		defer r.Close()
		mem := r.Bytes()
		start := time.Now()
		ok := 0
		for p := 0; p < *pages; p++ {
			got := mem[p*uffd.PageSize] // access => fault => remote fetch => resolve
			if got == pageByte(p) {
				ok++
			}
		}
		fmt.Println("==================================================================")
		fmt.Println(" ION Server — DISTRIBUTED paged on-demand memory (cross-host)")
		fmt.Println("==================================================================")
		fmt.Printf(" Pages accessed ............... %d\n", *pages)
		fmt.Printf(" Fetched from server (remote) .. %d (faults resolved)\n", r.Faults())
		fmt.Printf(" Correct content ............... %d/%d   %s\n", ok, *pages, verdict(ok == *pages))
		fmt.Printf(" Time ........................ %s (%.2f us/page)\n", time.Since(start).Round(time.Millisecond), float64(time.Since(start).Microseconds())/float64(*pages))
		fmt.Println(" node1 memory is backed by node0, transparently via")
		fmt.Println(" userfaultfd. It is the SSI memory primitive across real hosts.")
		fmt.Println("==================================================================")
		if ok != *pages {
			os.Exit(1)
		}

	default:
		fmt.Fprintln(os.Stderr, "invalid role (server|client)")
		os.Exit(2)
	}
}

func verdict(ok bool) string {
	if ok {
		return "OK COHERENT"
	}
	return "FAILURE"
}
