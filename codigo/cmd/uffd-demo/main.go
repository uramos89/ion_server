// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && uffd

// Command uffd-demo demuestra MEMORIA DE DEMANDA PAGINADA DISTRIBUIDA entre
// máquinas: un nodo "server" sirve el contenido de las páginas; un nodo "client"
// mapea una región con userfaultfd y, al ACCEDER a la memoria, cada página que
// falta se trae del server por la red y se resuelve de forma transparente. Es el
// single-system-image de memoria (lectura) entre hosts reales.
//
// Se compila solo con la etiqueta `uffd` (cgo + Linux). Uso:
//
//	# node0 (dueño de las páginas):
//	uffd-demo -role server -addr 0.0.0.0:9500
//	# node1 (accede a la memoria; las páginas llegan de node0):
//	uffd-demo -role client -addr 192.0.2.21:9500 -pages 256
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/uramos89/ion_server/codigo/dataplane/uffd"
)

// pageByte es el patrón determinista de la página p (para verificar coherencia).
func pageByte(p int) byte { return byte(p%251 + 1) }

func main() {
	role := flag.String("role", "server", "server | client")
	addr := flag.String("addr", ":9500", "server: dirección de escucha; client: ip:port del server")
	pages := flag.Int("pages", 256, "client: nº de páginas de la región")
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
		fmt.Printf("page server escuchando en %s (Ctrl-C para parar)\n", a)
		select {} // servir indefinidamente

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
			got := mem[p*uffd.PageSize] // acceso => fallo => fetch remoto => resolver
			if got == pageByte(p) {
				ok++
			}
		}
		fmt.Println("==================================================================")
		fmt.Println(" ION Server — Memoria de demanda paginada DISTRIBUIDA (cross-host)")
		fmt.Println("==================================================================")
		fmt.Printf(" Páginas accedidas ............ %d\n", *pages)
		fmt.Printf(" Traídas del server (remoto) .. %d (fallos resueltos)\n", r.Faults())
		fmt.Printf(" Contenido correcto ........... %d/%d   %s\n", ok, *pages, verdict(ok == *pages))
		fmt.Printf(" Tiempo ....................... %s (%.2f us/página)\n", time.Since(start).Round(time.Millisecond), float64(time.Since(start).Microseconds())/float64(*pages))
		fmt.Println(" La memoria de node1 está respaldada por node0, transparente vía")
		fmt.Println(" userfaultfd. Es el primitivo SSI de memoria entre hosts reales.")
		fmt.Println("==================================================================")
		if ok != *pages {
			os.Exit(1)
		}

	default:
		fmt.Fprintln(os.Stderr, "role inválido (server|client)")
		os.Exit(2)
	}
}

func verdict(ok bool) string {
	if ok {
		return "OK COHERENTE"
	}
	return "FALLO"
}
