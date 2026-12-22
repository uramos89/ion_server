// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package dsm

import (
	"testing"
)

// TestBatchWriteCoherenceAndMessageReduction verifies US-016:
// BatchWrite with N pages that have the same sharer generates 1 BatchInvalidate
// instead of N individual Invalidate messages, and coherence is maintained.
func TestBatchWriteCoherenceAndMessageReduction(t *testing.T) {
	const nNodes = 3
	nodes, err := NewCluster(nNodes)
	if err != nil {
		t.Fatal(err)
	}
	defer CloseCluster(nodes)

	// pages 0, 3, 6 → homeOf(p, 3)==0, all anchored at node[0]
	batchPages := []int{0, 3, 6}

	// node[1] and node[2] read the pages to populate their cache (sharer)
	for _, p := range batchPages {
		if _, err := nodes[1].Read(p); err != nil {
			t.Fatalf("Read inicial node1 page %d: %v", p, err)
		}
		if _, err := nodes[2].Read(p); err != nil {
			t.Fatalf("Read inicial node2 page %d: %v", p, err)
		}
	}

	msgBefore := nodes[0].Metrics().Messages
	batchBefore := nodes[0].Metrics().BatchedInvalidSend

	// BatchWrite from node[0] (which is anchor+owner of all pages)
	pairs := make([]WritePair, len(batchPages))
	for i, p := range batchPages {
		pairs[i] = WritePair{Page: p, Value: int64(100 + i)}
	}
	if err := nodes[0].BatchWrite(pairs); err != nil {
		t.Fatalf("BatchWrite: %v", err)
	}

	msgAfter := nodes[0].Metrics().Messages
	batchAfter := nodes[0].Metrics().BatchedInvalidSend

	// Verify that BatchInvalidate was used: there must be 2 (one per sharer, node1 and node2)
	batchSends := batchAfter - batchBefore
	if batchSends < 1 {
		t.Errorf("BatchedInvalidSend: got %d, want >= 1 (esperaba batching)", batchSends)
	}

	// Verify the message reduction vs N×sharers individual messages:
	// With N=3 pages and 2 sharers, individual = 3×2=6 invalidations;
	// with batch = 2 BatchInvalidate messages (one per sharer).
	// We count the total messages of the batch: it must be < 6 (N*sharers).
	msgUsed := msgAfter - msgBefore
	maxIndividual := int64(len(batchPages) * (nNodes - 1))
	if msgUsed >= maxIndividual {
		t.Errorf("BatchWrite usó %d mensajes, esperaba < %d (beneficio de batching)", msgUsed, maxIndividual)
	}
	t.Logf("BatchWrite: %d mensajes vs %d individual-máximo; %d BatchInvalidate enviados", msgUsed, maxIndividual, batchSends)

	// Verify coherence: node[1] and node[2] must see the new values
	// (their caches were invalidated; they re-read from the origin)
	for i, p := range batchPages {
		want := int64(100 + i)
		if v, err := nodes[1].Read(p); err != nil || v != want {
			t.Errorf("node1.Read(%d) = (%d, %v), want %d", p, v, err, want)
		}
		if v, err := nodes[2].Read(p); err != nil || v != want {
			t.Errorf("node2.Read(%d) = (%d, %v), want %d", p, v, err, want)
		}
	}
}
