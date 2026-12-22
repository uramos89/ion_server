// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package bytedsm

import (
	"bytes"
	"sync"
	"testing"
	"time"
)

func TestByteReadWriteLocalHome(t *testing.T) {
	nodes := NewMemCluster(2)
	defer CloseCluster(nodes)
	want := bytes.Repeat([]byte{0x5A}, PageSize)
	if err := nodes[0].Write(0, want); err != nil { // page 0 home = node 0
		t.Fatal(err)
	}
	got, err := nodes[0].Read(0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("read local: contenido distinto al escrito")
	}
}

// Coherencia write-invalidate cross-nodo: una escritura en el home invalida la
// copia cacheada del lector, que en su siguiente lectura ve el dato NUEVO.
func TestByteCoherenceCrossNode(t *testing.T) {
	nodes := NewMemCluster(2)
	defer CloseCluster(nodes)

	p0, err := nodes[1].Read(0) // node1 cachea page0 (home node0): ceros
	if err != nil {
		t.Fatal(err)
	}
	if p0[0] != 0 {
		t.Fatalf("estado inicial: got=%d want=0", p0[0])
	}
	if err := nodes[0].Write(0, bytes.Repeat([]byte{0xAB}, PageSize)); err != nil { // invalida node1
		t.Fatal(err)
	}
	p1, err := nodes[1].Read(0) // re-fetch tras invalidación
	if err != nil {
		t.Fatal(err)
	}
	if p1[0] != 0xAB || p1[PageSize-1] != 0xAB {
		t.Fatalf("incoherente: el lector no vio el dato nuevo (got %d, want 0xAB)", p1[0])
	}
}

// El callback onInvalidate (integración userfaultfd) se dispara al invalidar la
// copia cacheada del sharer cuando el home escribe la página.
func TestByteOnInvalidate(t *testing.T) {
	nodes := NewMemCluster(2)
	defer CloseCluster(nodes)
	got := make(chan int, 4)
	nodes[1].SetOnInvalidate(func(p int) { got <- p })

	if _, err := nodes[1].Read(0); err != nil { // page 0 home = node0; node1 cachea
		t.Fatal(err)
	}
	if err := nodes[0].Write(0, []byte{9}); err != nil { // invalida a node1
		t.Fatal(err)
	}
	select {
	case p := <-got:
		if p != 0 {
			t.Fatalf("onInvalidate página inesperada: %d", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("onInvalidate no se disparó")
	}
}

// Estrés concurrente (para -race): lecturas/escrituras en varias páginas.
func TestByteConcurrent(t *testing.T) {
	const n = 3
	nodes := NewMemCluster(n)
	defer CloseCluster(nodes)
	var wg sync.WaitGroup
	for _, nd := range nodes {
		wg.Add(1)
		go func(nd *Node) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				page := i % 5
				if i%3 == 0 {
					if err := nd.Write(page, []byte{byte(i)}); err != nil {
						t.Errorf("write: %v", err)
						return
					}
				} else {
					if _, err := nd.Read(page); err != nil {
						t.Errorf("read: %v", err)
						return
					}
				}
			}
		}(nd)
	}
	wg.Wait()
}
