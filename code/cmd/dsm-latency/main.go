// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command dsm-latency measures the page-fetch latency of the tuned DSM transport
// (ADR-009/FR-003, US-001-T7) between 2 nodes, over whichever medium is in use (WiFi or
// wired: the same binary, FR-003a).
//
// Usage:
//
//	# on the server node (the "owner" serving the pages):
//	dsm-latency -listen :9100
//
//	# on the client node (measures):
//	# dsm-latency -peer <server-ip>:9100 -n 100000 -size 4096
//
// It models the real page-fetch: a small request (PageRead) -> a response of `size`
// bytes (the page). It reports p50/p90/p99/p999/min/max/avg + throughput.
//
// IMPORTANT (RNF-01 honesty): over WiFi the number is NOT valid for Gate 0
// (latency in ms and jitter); the viability number is taken over wired Ethernet.
// This harness works on both media to compare and demonstrate transparent improvement.
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/uramos89/ion_server/code/dataplane/dsm/protocol"
	"github.com/uramos89/ion_server/code/dataplane/dsm/transport"
)

func main() {
	listen := flag.String("listen", "", "modo SERVIDOR: dirección de escucha (p.ej. :9100)")
	peer := flag.String("peer", "", "modo CLIENTE: dirección del servidor (p.ej. 192.0.2.12:9100)")
	n := flag.Int("n", 100000, "round-trips a medir (modo cliente)")
	size := flag.Int("size", 4096, "tamaño de la página en bytes (modo cliente)")
	warm := flag.Int("warm", 2000, "round-trips de calentamiento (no medidos)")
	flag.Parse()

	switch {
	case *listen != "":
		runServer(*listen)
	case *peer != "":
		runClient(*peer, *n, *size, *warm)
	default:
		fmt.Fprintln(os.Stderr, "uso: -listen <addr>  (servidor)  |  -peer <addr> [-n N] [-size B] [-warm W]  (cliente)")
		os.Exit(2)
	}
}

// runServer answers each PageRead with a page of m.Value bytes.
func runServer(addr string) {
	srv, err := transport.ListenTCP(addr, func(m protocol.Msg) protocol.Msg {
		sz := int(m.Value)
		if sz < 0 || sz > 1<<20 {
			sz = 0
		}
		return protocol.Msg{Kind: protocol.Resp, Page: m.Page, Value: m.Value, Data: make([]byte, sz)}
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("dsm-latency servidor escuchando en %s (Ctrl-C para salir)\n", srv.Addr())
	select {} // block indefinitely
}

// runClient executes N page-fetches against the server and reports percentiles.
func runClient(peer string, n, size, warm int) {
	cli, err := transport.ListenTCP("127.0.0.1:0", func(protocol.Msg) protocol.Msg { return protocol.Msg{} })
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen cliente: %v\n", err)
		os.Exit(1)
	}
	defer cli.Close()
	cli.SetPeers([]string{peer})

	req := protocol.Msg{Kind: protocol.PageRead, Value: int64(size), From: 0}

	// Warm-up: establishes the persistent pool connection (no slow-start
	// in the measurement) and loads the caches.
	for i := 0; i < warm; i++ {
		if _, err := cli.Send(0, req); err != nil {
			fmt.Fprintf(os.Stderr, "warmup: %v\n", err)
			os.Exit(1)
		}
	}

	lat := make([]time.Duration, 0, n)
	start := time.Now()
	for i := 0; i < n; i++ {
		t0 := time.Now()
		resp, err := cli.Send(0, req)
		d := time.Since(t0)
		if err != nil {
			fmt.Fprintf(os.Stderr, "send %d: %v\n", i, err)
			os.Exit(1)
		}
		if len(resp.Data) != size {
			fmt.Fprintf(os.Stderr, "send %d: página de %d bytes, esperaba %d\n", i, len(resp.Data), size)
			os.Exit(1)
		}
		lat = append(lat, d)
	}
	wall := time.Since(start)

	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	var sum time.Duration
	for _, d := range lat {
		sum += d
	}
	avg := sum / time.Duration(len(lat))
	thr := float64(n) / wall.Seconds()

	fmt.Printf("\n=== dsm-latency: %d page-fetch de %d B contra %s ===\n", n, size, peer)
	fmt.Printf("  p50   = %v\n", pct(lat, 50))
	fmt.Printf("  p90   = %v\n", pct(lat, 90))
	fmt.Printf("  p99   = %v\n", pct(lat, 99))
	fmt.Printf("  p99.9 = %v\n", pct(lat, 99.9))
	fmt.Printf("  min   = %v\n", lat[0])
	fmt.Printf("  max   = %v\n", lat[len(lat)-1])
	fmt.Printf("  avg   = %v\n", avg)
	fmt.Printf("  throughput = %.0f fetch/s  (wall %v)\n", thr, wall.Round(time.Millisecond))
	fmt.Printf("  referencia Gate 0 (ADR-009, SOLO sobre cable): p50 <= 60us\n")
}

// pct returns the percentile p (0..100) of an ALREADY ascending-sorted slice.
func pct(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(p/100*float64(len(sorted)-1) + 0.5)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}
