// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && uffd

// Command bytedsm-demo demuestra MEMORIA COMPARTIDA COHERENTE entre máquinas: el
// rol "home" posee la página y la reescribe periódicamente; el rol "mem" mapea
// una región con userfaultfd respaldada por la DSM de páginas-byte y LEE la
// memoria — al escribir el home, la página se invalida en "mem" (write-invalidate
// -> madvise -> re-fault) y la siguiente lectura ve el dato NUEVO, transparente.
// Es el single-system-image de memoria COHERENTE (lectura) entre hosts reales.
//
// Se compila solo con `-tags uffd` (cgo + Linux). Uso (n=2):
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

	"github.com/uramos89/ion_server/codigo/dataplane/bytedsm"
	"github.com/uramos89/ion_server/codigo/dataplane/uffd"
)

func main() {
	role := flag.String("role", "mem", "home | mem")
	id := flag.Int("id", 0, "id de este nodo")
	n := flag.Int("n", 2, "número de nodos")
	listen := flag.String("listen", ":9600", "dirección de escucha")
	peers := flag.String("peers", "", "ip:port por id, separadas por coma")
	rounds := flag.Int("rounds", 8, "home: nº de escrituras; mem: nº de lecturas")
	interval := flag.Duration("interval", 1*time.Second, "intervalo entre operaciones")
	flag.Parse()

	addrs := splitNonEmpty(*peers)
	if *id < 0 || *id >= *n || len(addrs) != *n {
		fmt.Fprintf(os.Stderr, "flags inválidos: -id en [0,%d) y -peers con %d direcciones\n", *n, *n)
		os.Exit(2)
	}

	nd, err := bytedsm.NewNode(*id, *n, *listen)
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo arrancar el nodo:", err)
		os.Exit(1)
	}
	defer nd.Close()
	nd.SetPeers(addrs)
	fmt.Printf("bytedsm node %d (%s) en %s; peers=%v\n", *id, *role, nd.Addr(), addrs)
	time.Sleep(3 * time.Second) // que ambos levanten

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
				fmt.Printf("home: escribió page0 = %d (invalida copias remotas)\n", val)
			}
			time.Sleep(*interval)
		}
		time.Sleep(3 * time.Second)

	case "mem":
		// región userfaultfd respaldada por la DSM de páginas-byte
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
		nd.SetOnInvalidate(region.Invalidate) // al invalidar la DSM -> des-materializar la página
		mem := region.Bytes()

		seen := map[byte]bool{}
		var seq []byte
		for i := 0; i < *rounds; i++ {
			v := mem[0] // LECTURA DE MEMORIA: si fue invalidada, re-fault -> re-fetch coherente
			seen[v] = true
			seq = append(seq, v)
			fmt.Printf("mem: mem[0] = %d\n", v)
			time.Sleep(*interval)
		}
		fmt.Println("==================================================================")
		fmt.Println(" ION Server — Memoria compartida COHERENTE entre máquinas (cross-host)")
		fmt.Println("==================================================================")
		fmt.Printf(" Valores distintos vistos en mem[0]: %d   secuencia=%v\n", len(seen), seq)
		ok := len(seen) >= 3
		fmt.Printf(" Coherencia (las escrituras del home se ven en mem) ... %s\n", verdict(ok))
		m := nd.Metrics()
		fmt.Printf(" mem: local=%d remote=%d invalidaciones=%d faults=%d\n", m.Local, m.Remote, m.Invalidations, region.Faults())
		fmt.Println(" La memoria de este nodo está respaldada por la DSM coherente; las")
		fmt.Println(" escrituras remotas se propagan transparentes vía userfaultfd.")
		fmt.Println("==================================================================")
		if !ok {
			os.Exit(1)
		}

	default:
		fmt.Fprintln(os.Stderr, "role inválido (home|mem)")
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
		return "OK COHERENTE"
	}
	return "no concluyente (revisar timing/red)"
}
