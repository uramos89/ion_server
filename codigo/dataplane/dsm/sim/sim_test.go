// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package sim

import (
	"sync"
	"testing"
)

// C3 (núcleo): bajo concurrencia cross-nodo, las RMW atómicas no pierden
// actualizaciones. Es la prueba de correctitud más importante del spike.
func TestConcurrentRMWNoLostUpdates(t *testing.T) {
	const nodes, iters = 4, 2000
	c := NewCluster(nodes, 1)
	var wg sync.WaitGroup
	for n := 0; n < nodes; n++ {
		wg.Add(1)
		go func(node int) {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				c.RMW(node, 0, func(old int64) int64 { return old + 1 })
			}
		}(n)
	}
	wg.Wait()
	got := c.Read(0, 0)
	want := int64(nodes * iters)
	if got != want {
		t.Fatalf("RMW concurrente perdió actualizaciones: got=%d want=%d", got, want)
	}
}

// Una escritura invalida las copias remotas: las lecturas posteriores ven el último valor.
func TestWriteInvalidatesStaleReads(t *testing.T) {
	c := NewCluster(2, 1)
	c.Write(0, 0, 42)
	if v := c.Read(1, 0); v != 42 {
		t.Fatalf("lectura tras write: got=%d want=42", v)
	}
	c.Write(0, 0, 43) // debe invalidar la copia Shared del nodo 1
	if v := c.Read(1, 0); v != 43 {
		t.Fatalf("lectura obsoleta tras invalidación: got=%d want=43", v)
	}
}

// Una segunda lectura del mismo nodo es un acierto local (no genera tráfico remoto).
func TestRepeatedReadIsLocalHit(t *testing.T) {
	c := NewCluster(2, 1)
	_ = c.Read(1, 0) // remoto (primer fallo)
	before := c.Metrics()
	_ = c.Read(1, 0) // local
	after := c.Metrics()
	if after.Local != before.Local+1 {
		t.Fatalf("la relectura debió ser acierto local: local %d -> %d", before.Local, after.Local)
	}
	if after.Remote != before.Remote {
		t.Fatalf("la relectura no debió generar acceso remoto")
	}
}

// Productor-consumidor: el consumidor observa valores monótonos no decrecientes.
func TestProducerConsumer(t *testing.T) {
	c := NewCluster(2, 1)
	const N = 200
	done := make(chan struct{})
	go func() {
		for i := 1; i <= N; i++ {
			c.Write(0, 0, int64(i))
		}
		close(done)
	}()
	var last int64
	for {
		v := c.Read(1, 0)
		if v < last {
			t.Fatalf("consumidor vio valor decreciente: %d < %d", v, last)
		}
		last = v
		select {
		case <-done:
			if final := c.Read(1, 0); final != N {
				t.Fatalf("valor final: got=%d want=%d", final, N)
			}
			return
		default:
		}
	}
}

// La localidad mejora la tasa de aciertos: trabajo particionado (cada nodo su página)
// produce más aciertos locales que trabajo compartido (todos sobre una página).
func TestLocalityImprovesHitRate(t *testing.T) {
	// Compartido: todos los nodos martillan la misma página -> mucho remoto.
	shared := NewCluster(4, 4)
	for r := 0; r < 50; r++ {
		for n := 0; n < 4; n++ {
			shared.RMW(n, 0, func(o int64) int64 { return o + 1 })
		}
	}
	// Particionado: cada nodo trabaja su propia página -> alta localidad.
	part := NewCluster(4, 4)
	for r := 0; r < 50; r++ {
		for n := 0; n < 4; n++ {
			part.RMW(n, n, func(o int64) int64 { return o + 1 })
		}
	}
	if part.Metrics().LocalHitRate() <= shared.Metrics().LocalHitRate() {
		t.Fatalf("la localidad debió mejorar la tasa de aciertos: part=%.3f shared=%.3f",
			part.Metrics().LocalHitRate(), shared.Metrics().LocalHitRate())
	}
}
