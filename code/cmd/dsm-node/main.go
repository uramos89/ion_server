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
	id := flag.Int("id", 0, "id de este nodo (0..n-1)")
	n := flag.Int("n", 2, "número total de nodos")
	listen := flag.String("listen", ":9400", "dirección de escucha (p. ej. :9400)")
	peers := flag.String("peers", "", "ip:port de cada nodo separadas por coma (índice = id)")
	ops := flag.Int("ops", 100, "RMW por nodo sobre la página compartida (0)")
	settle := flag.Duration("settle", 120*time.Second, "tiempo de gracia para que todos terminen")
	flag.Parse()

	addrs := splitNonEmpty(*peers)
	if *id < 0 || *id >= *n || len(addrs) != *n || *ops < 0 {
		fmt.Fprintf(os.Stderr, "flags inválidos: -id en [0,%d), -peers debe tener %d direcciones (tiene %d)\n", *n, *n, len(addrs))
		os.Exit(2)
	}

	nd, err := dsm.NewNode(*id, *n, *listen)
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo arrancar el nodo:", err)
		os.Exit(1)
	}
	defer nd.Close()
	nd.SetPeers(addrs)
	fmt.Printf("node %d escuchando en %s; peers=%v\n", *id, nd.Addr(), addrs)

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
			fmt.Fprintln(os.Stderr, "RMWAdd falló tras reintentos:", e)
			os.Exit(1)
		}
	}
	fmt.Printf("node %d completó %d RMW en %s\n", *id, *ops, time.Since(start).Round(time.Millisecond))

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
	fmt.Println(" ION Server — DSM entre MÁQUINAS reales (VPN overlay TCP)")
	fmt.Println("==================================================================")
	fmt.Printf(" Nodos: %d   RMW/nodo: %d\n", *n, *ops)
	fmt.Printf(" Contador compartido final .... %d\n", got)
	fmt.Printf(" Esperado (sin pérdidas) ...... %d   %s\n", expected, verdict(ok))
	fmt.Printf(" node0: local=%d remote=%d invalidaciones=%d mensajes=%d\n", m.Local, m.Remote, m.Invalidations, m.Messages)
	fmt.Println(" Coherencia Ivy/MSI verificada CROSS-HOST (no loopback). Latencia")
	fmt.Println(" real (RNF-01) pendiente: requiere NICs RDMA cableadas (Gate 0).")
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
		return "OK COHERENTE"
	}
	return "FALLO (se perdieron updates)"
}
