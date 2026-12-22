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
		t.Fatalf("read local: content differs from what was written")
	}
}

// Cross-node write-invalidate coherence: a write at the home invalidates the
// cached copy of the reader, which on its next read sees the NEW data.
func TestByteCoherenceCrossNode(t *testing.T) {
	nodes := NewMemCluster(2)
	defer CloseCluster(nodes)

	p0, err := nodes[1].Read(0) // node1 caches page0 (home node0): zeros
	if err != nil {
		t.Fatal(err)
	}
	if p0[0] != 0 {
		t.Fatalf("initial state: got=%d want=0", p0[0])
	}
	if err := nodes[0].Write(0, bytes.Repeat([]byte{0xAB}, PageSize)); err != nil { // invalidates node1
		t.Fatal(err)
	}
	p1, err := nodes[1].Read(0) // re-fetch after invalidation
	if err != nil {
		t.Fatal(err)
	}
	if p1[0] != 0xAB || p1[PageSize-1] != 0xAB {
		t.Fatalf("incoherent: the reader did not see the new data (got %d, want 0xAB)", p1[0])
	}
}

// The onInvalidate callback (userfaultfd integration) fires when invalidating the
// cached copy of the sharer when the home writes the page.
func TestByteOnInvalidate(t *testing.T) {
	nodes := NewMemCluster(2)
	defer CloseCluster(nodes)
	got := make(chan int, 4)
	nodes[1].SetOnInvalidate(func(p int) { got <- p })

	if _, err := nodes[1].Read(0); err != nil { // page 0 home = node0; node1 caches
		t.Fatal(err)
	}
	if err := nodes[0].Write(0, []byte{9}); err != nil { // invalidates node1
		t.Fatal(err)
	}
	select {
	case p := <-got:
		if p != 0 {
			t.Fatalf("onInvalidate unexpected page: %d", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("onInvalidate did not fire")
	}
}

// Concurrent stress (for -race): reads/writes on several pages.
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
