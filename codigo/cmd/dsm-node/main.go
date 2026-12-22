// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command dsm-node ejecuta UN nodo de la DSM distribuida que se une por la RED a
// sus peers (a diferencia de cmd/dsm-cluster, que levanta N nodos en un proceso).
// Permite correr la DSM entre MÁQUINAS reales: cada host arranca un dsm-node con
// su -id y la lista -peers (ip:port por id). Valida coherencia cross-host (C3).
//
//	# en node0 (id 0):   dsm-node -id 0 -n 2 -listen :9400 -peers 192.0.2.21:9400,192.0.2.22:9400 -ops 100
//	# en node1 (id 1):   dsm-node -id 1 -n 2 -listen :9400 -peers 192.0.2.21:9400,192.0.2.22:9400 -ops 100
//
// La latencia no es la de RDMA (RNF-01, requiere NICs); valida la CORRECTITUD de
// la coherencia entre hosts. El nodo 0 imprime el veredicto al final.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/uramos89/ion_server/codigo/dataplane/dsm"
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

	time.Sleep(3 * time.Second) // dar tiempo a que todos los nodos levanten su listener

	start := time.Now()
	for i := 0; i < *ops; i++ {
		var e error
		for try := 0; try < 100; try++ { // reintenta si un peer aún no está listo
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
		time.Sleep(*settle) // mantener el proceso vivo mientras node0 verifica
		return
	}

	// node0 es el home de la página 0: sondea hasta ver todas las actualizaciones.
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
