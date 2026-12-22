// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package dsm

import (
	"testing"
)

// TestBatchWriteCoherenceAndMessageReduction verifica US-016:
// BatchWrite con N páginas que tienen el mismo sharer genera 1 BatchInvalidate
// en lugar de N mensajes Invalidate individuales, y la coherencia se mantiene.
func TestBatchWriteCoherenceAndMessageReduction(t *testing.T) {
	const nNodes = 3
	nodes, err := NewCluster(nNodes)
	if err != nil {
		t.Fatal(err)
	}
	defer CloseCluster(nodes)

	// pages 0, 3, 6 → homeOf(p, 3)==0, todos anclados en node[0]
	batchPages := []int{0, 3, 6}

	// node[1] y node[2] leen las páginas para poblar su caché (sharer)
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

	// BatchWrite desde node[0] (que es anchor+owner de todas las páginas)
	pairs := make([]WritePair, len(batchPages))
	for i, p := range batchPages {
		pairs[i] = WritePair{Page: p, Value: int64(100 + i)}
	}
	if err := nodes[0].BatchWrite(pairs); err != nil {
		t.Fatalf("BatchWrite: %v", err)
	}

	msgAfter := nodes[0].Metrics().Messages
	batchAfter := nodes[0].Metrics().BatchedInvalidSend

	// Verificar que se usaron BatchInvalidate: debe haber 2 (uno por sharer node1 y node2)
	batchSends := batchAfter - batchBefore
	if batchSends < 1 {
		t.Errorf("BatchedInvalidSend: got %d, want >= 1 (esperaba batching)", batchSends)
	}

	// Verificar reducción de mensajes vs N×sharers individuales:
	// Con N=3 páginas y 2 sharers, individual = 3×2=6 invalidaciones;
	// con batch = 2 mensajes BatchInvalidate (uno por sharer).
	// Contamos mensajes totales del batch: debe ser < 6 (N*sharers).
	msgUsed := msgAfter - msgBefore
	maxIndividual := int64(len(batchPages) * (nNodes - 1))
	if msgUsed >= maxIndividual {
		t.Errorf("BatchWrite usó %d mensajes, esperaba < %d (beneficio de batching)", msgUsed, maxIndividual)
	}
	t.Logf("BatchWrite: %d mensajes vs %d individual-máximo; %d BatchInvalidate enviados", msgUsed, maxIndividual, batchSends)

	// Verificar coherencia: node[1] y node[2] deben ver los nuevos valores
	// (sus cachés fueron invalidadas; re-leen del origen)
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
