// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command dsm-cluster starts N nodes of the REAL distributed DSM (on loopback,
// TCP transport) and runs a concurrent load to demonstrate coherence over a real
// network: atomic RMWs on a shared page (no lost updates) + accesses to the node's
// own page (locality). It emits a report.
//
// It is the "over the network" counterpart of the in-memory spike cmd/dsm-spike.
// The latency is NOT that of RDMA (RNF-01, requires a lab); what it validates is
// CORRECTNESS.
package main

import (
	"flag"
	"fmt"
	"os"
	"sync"

	dsmexporter "github.com/uramos89/ion_server/code/control-plane/dsm-exporter"
	"github.com/uramos89/ion_server/code/dataplane/dsm"
)

func main() {
	nodes := flag.Int("nodes", 4, "número de nodos del clúster")
	ops := flag.Int("ops", 2000, "operaciones por nodo")
	metrics := flag.Bool("metrics", false, "imprime el catálogo Prometheus ion_* con las métricas REALES de la DSM")
	flag.Parse()
	if *nodes <= 0 || *ops < 0 {
		fmt.Fprintln(os.Stderr, "flags inválidos: -nodes>0, -ops>=0")
		os.Exit(2)
	}

	cluster, err := dsm.NewCluster(*nodes)
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo crear el clúster:", err)
		os.Exit(1)
	}
	defer dsm.CloseCluster(cluster)

	var wg sync.WaitGroup
	for _, nd := range cluster {
		wg.Add(1)
		go func(nd *dsm.Node) {
			defer wg.Done()
			for i := 0; i < *ops; i++ {
				_, _ = nd.RMWAdd(0, 1)  // shared page (home = node 0): cross-node contention
				_, _ = nd.Read(nd.ID()) // own page (local home): local hit
			}
		}(nd)
	}
	wg.Wait()

	// Locality phase: each node hammers a page whose home is ANOTHER node;
	// that home detects a dominant remote accessor and MIGRATES ownership (LaS).
	for _, nd := range cluster {
		target := *nodes + ((nd.ID() + 1) % *nodes) // home(target) = (id+1) % n != id
		for i := 0; i < 64; i++ {
			_ = nd.Write(target, int64(i))
		}
	}
	// Governed rebalancing: the anchor transfers ownership to its dominant accessor.
	migrations := 0
	for _, nd := range cluster {
		migrations += nd.RebalanceLocality()
	}
	// After migrating, the new owner accesses its page LOCALLY.
	localAfter := 0
	for _, nd := range cluster {
		target := *nodes + ((nd.ID() + 1) % *nodes)
		before := nd.Metrics().Local
		_, _ = nd.Read(target)
		if nd.Metrics().Local == before+1 {
			localAfter++
		}
	}

	final, _ := cluster[0].Read(0)
	want := int64(*nodes) * int64(*ops)

	var agg dsm.Metrics
	for _, nd := range cluster {
		m := nd.Metrics()
		agg.Local += m.Local
		agg.Remote += m.Remote
		agg.Invalidations += m.Invalidations
		agg.Messages += m.Messages
		agg.FalseSharing += m.FalseSharing
	}

	fmt.Println("==================================================================")
	fmt.Println(" ION Server — DSM distribuida REAL (transporte TCP, software)")
	fmt.Println("==================================================================")
	fmt.Printf(" Config: nodos=%d ops/nodo=%d (RMW sobre página compartida + read local)\n", *nodes, *ops)
	fmt.Println(" ------------------------------------------------------------------")
	fmt.Printf(" Contador compartido final .... %d\n", final)
	fmt.Printf(" Esperado (sin pérdidas) ...... %d   %s\n", want, verdict(final == want))
	fmt.Printf(" Accesos locales .............. %d\n", agg.Local)
	fmt.Printf(" Accesos remotos .............. %d\n", agg.Remote)
	fmt.Printf(" Tasa de aciertos de localidad  %.4f   (RNF-03)\n", agg.LocalHitRate())
	fmt.Printf(" Invalidaciones ............... %d\n", agg.Invalidations)
	fmt.Printf(" Eventos de false sharing ..... %d   (RF-05, thrashing detectado)\n", agg.FalseSharing)
	fmt.Printf(" Migraciones ejecutadas ....... %d   (RF-08/09, LaS: propiedad re-homeada)\n", migrations)
	fmt.Printf(" Dueños nuevos sirviendo local  %d/%d   (acceso local tras migrar)\n", localAfter, *nodes)
	fmt.Printf(" Mensajes DSM (red) ........... %d\n", agg.Messages)
	fmt.Println(" ------------------------------------------------------------------")
	fmt.Println(" Coherencia Ivy/MSI write-invalidate con directorio por home,")
	fmt.Println(" verificada sobre RED real (no solo en memoria). PENDIENTE (lab):")
	fmt.Println(" latencia p99 sobre RDMA (RNF-01) e intercepción EPT (FR-001).")
	fmt.Println("==================================================================")

	// Data plane -> control plane bridge: the DSM's REAL metrics are rendered with
	// the control-plane Prometheus exporter (ion_* catalog).
	// INV-1 OK: control-plane may import dataplane (not the reverse); here the
	// binary joins them. Replace the placeholders with numbers measured in the simulation.
	if *metrics {
		stats := make([]dsmexporter.DSMStats, 0, len(cluster))
		for _, nd := range cluster {
			m := nd.Metrics()
			stats = append(stats, dsmexporter.DSMStats{
				Node:           fmt.Sprintf("node-%d", nd.ID()),
				AccessLocal:    m.Local,
				AccessRemote:   m.Remote,
				Invalidations:  m.Invalidations,
				FalseSharing:   m.FalseSharing,
				PageMigrations: m.Migrations,
				ControlPlaneUp: 1,
			})
		}
		fmt.Println("\n# Catálogo Prometheus ion_* (telemetría DSM real)")
		fmt.Print(dsmexporter.Render(stats))
	}

	if final != want {
		os.Exit(1) // coherence broken: updates were lost
	}
}

func verdict(ok bool) string {
	if ok {
		return "OK (coherente)"
	}
	return "FALLO (se perdieron updates)"
}
