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
	nodes := flag.Int("nodes", 4, "número de nodos simulados")
	pages := flag.Int("pages", 64, "páginas en el espacio DSM")
	ops := flag.Int("ops", 20000, "operaciones por nodo")
	locality := flag.Float64("locality", 0.9, "fracción de accesos a la página 'local' del nodo [0..1]")
	flag.Parse()

	if *nodes <= 0 || *pages <= 0 || *ops < 0 {
		fmt.Fprintln(os.Stderr, "flags inválidos: -nodes>0, -pages>0, -ops>=0 requeridos")
		os.Exit(2)
	}
	if *locality < 0 || *locality > 1 {
		fmt.Fprintln(os.Stderr, "flag inválido: -locality debe estar en [0,1]")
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
	fmt.Println(" ION Server — Informe del Spike de DSM (Gate 0, simulación software)")
	fmt.Println("==================================================================")
	fmt.Printf(" Config: nodos=%d páginas=%d ops/nodo=%d localidad=%.2f\n", *nodes, *pages, *ops, *locality)
	fmt.Println(" ------------------------------------------------------------------")
	fmt.Printf(" Accesos locales .............. %d\n", m.Local)
	fmt.Printf(" Accesos remotos .............. %d\n", m.Remote)
	fmt.Printf(" Tasa de aciertos de localidad  %.4f   (RNF-03: métrica de 1ª clase)\n", m.LocalHitRate())
	fmt.Printf(" Invalidaciones ............... %d\n", m.Invalidations)
	fmt.Printf(" Transferencias de propiedad .. %d\n", m.OwnershipTransfers)
	fmt.Printf(" Mensajes DSM (two-sided) ..... %d\n", m.Messages)
	fmt.Printf(" RMW atómicas ................. %d\n", m.RMW)
	fmt.Printf(" Latencia media SIMULADA ...... %.0f ns/acceso (coste, NO medición real)\n", m.EstimatedAvgLatencyNs())
	fmt.Println(" ------------------------------------------------------------------")
	fmt.Println(" Veredicto (parcial, software): el protocolo Ivy/MSI es COHERENTE bajo")
	fmt.Println(" concurrencia (ver `go test ./dataplane/...`, criterio C3-subset). La")
	fmt.Println(" localidad domina el coste, confirmando RNF-03/ADR-006.")
	fmt.Println(" PENDIENTE (requiere lab, no sandbox): latencia real p99 (RNF-01) sobre")
	fmt.Println(" RDMA, intercepción EPT (FR-001) y hooks del TDP MMU. -> decisión Gate 0.")
	fmt.Println("==================================================================")
}
