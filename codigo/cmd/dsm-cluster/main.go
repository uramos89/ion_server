// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command dsm-cluster levanta N nodos de la DSM REAL distribuida (en loopback,
// transporte TCP) y corre una carga concurrente para demostrar coherencia bajo
// red real: RMW atómicas sobre una página compartida (sin pérdida de updates) +
// accesos a la página propia (localidad). Emite un informe.
//
// Es el equivalente "en red" del spike en memoria cmd/dsm-spike. La latencia NO
// es la de RDMA (RNF-01, requiere lab); lo que valida es la CORRECTITUD.
package main

import (
	"flag"
	"fmt"
	"os"
	"sync"

	dsmexporter "github.com/uramos89/ion_server/codigo/control-plane/dsm-exporter"
	"github.com/uramos89/ion_server/codigo/dataplane/dsm"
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
				_, _ = nd.RMWAdd(0, 1)  // página compartida (home = nodo 0): contención cross-nodo
				_, _ = nd.Read(nd.ID()) // página propia (home local): acierto local
			}
		}(nd)
	}
	wg.Wait()

	// Fase de localidad: cada nodo martillea una página cuyo home es OTRO nodo;
	// ese home detecta un accesor dominante remoto y MIGRA la propiedad (LaS).
	for _, nd := range cluster {
		target := *nodes + ((nd.ID() + 1) % *nodes) // home(target) = (id+1) % n != id
		for i := 0; i < 64; i++ {
			_ = nd.Write(target, int64(i))
		}
	}
	// Rebalanceo gobernado: el ancla traspasa la propiedad a su accesor dominante.
	migrations := 0
	for _, nd := range cluster {
		migrations += nd.RebalanceLocality()
	}
	// Tras migrar, el nuevo dueño accede LOCALMENTE a su página.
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

	// Puente plano de datos -> plano de control: las métricas REALES de la DSM se
	// renderizan con el exporter Prometheus del control-plane (catálogo ion_*).
	// INV-1 OK: control-plane puede importar dataplane (no al revés); aquí lo une
	// el binario. Sustituye los placeholders por números medidos en la simulación.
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
		os.Exit(1) // coherencia rota: se perdieron actualizaciones
	}
}

func verdict(ok bool) string {
	if ok {
		return "OK (coherente)"
	}
	return "FALLO (se perdieron updates)"
}
