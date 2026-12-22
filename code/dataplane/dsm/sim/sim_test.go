// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package sim

import (
	"sync"
	"testing"
)

// C3 (core): under cross-node concurrency, atomic RMWs do not lose
// updates. It is the most important correctness test of the spike.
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

// A write invalidates the remote copies: subsequent reads see the latest value.
func TestWriteInvalidatesStaleReads(t *testing.T) {
	c := NewCluster(2, 1)
	c.Write(0, 0, 42)
	if v := c.Read(1, 0); v != 42 {
		t.Fatalf("lectura tras write: got=%d want=42", v)
	}
	c.Write(0, 0, 43) // must invalidate the Shared copy of node 1
	if v := c.Read(1, 0); v != 43 {
		t.Fatalf("lectura obsoleta tras invalidación: got=%d want=43", v)
	}
}

// A second read from the same node is a local hit (generates no remote traffic).
func TestRepeatedReadIsLocalHit(t *testing.T) {
	c := NewCluster(2, 1)
	_ = c.Read(1, 0) // remote (first miss)
	before := c.Metrics()
	_ = c.Read(1, 0) // local hit
	after := c.Metrics()
	if after.Local != before.Local+1 {
		t.Fatalf("la relectura debió ser acierto local: local %d -> %d", before.Local, after.Local)
	}
	if after.Remote != before.Remote {
		t.Fatalf("la relectura no debió generar acceso remoto")
	}
}

// Producer-consumer: the consumer observes monotonic, non-decreasing values.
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

// Locality improves the hit rate: partitioned work (each node its own page)
// yields more local hits than shared work (all on one page).
func TestLocalityImprovesHitRate(t *testing.T) {
	// Shared: all nodes hammer the same page -> many remote accesses.
	shared := NewCluster(4, 4)
	for r := 0; r < 50; r++ {
		for n := 0; n < 4; n++ {
			shared.RMW(n, 0, func(o int64) int64 { return o + 1 })
		}
	}
	// Partitioned: each node works on its own page -> high locality.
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
