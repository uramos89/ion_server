// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package locality

import "testing"

// TestMLLearnsShift verifies that the MLScheduler adapts its recommendation when the
// access pattern changes its dominant node (advantage over the cumulative heuristic).
func TestMLLearnsShift(t *testing.T) {
	ml := NewML(0.3, 0.25, 5, nil)
	page, home := 0, 0

	// Phase 1: node 1 dominates for 20 accesses.
	for i := 0; i < 20; i++ {
		ml.Record(page, 1)
	}
	to, ok := ml.Recommend(page, home)
	if !ok || to != 1 {
		t.Fatalf("phase 1: should have recommended node 1, got (to=%d, ok=%v)", to, ok)
	}

	// Phase 2: node 2 takes the lead with 60 recent accesses.
	for i := 0; i < 60; i++ {
		ml.Record(page, 2)
	}
	to, ok = ml.Recommend(page, home)
	if !ok || to != 2 {
		t.Fatalf("phase 2: should have switched to node 2, got (to=%d, ok=%v)", to, ok)
	}
}

// TestMLFallbackWhenLowConfidence verifies that the ML falls back to the heuristic when the
// accesses are spread across nodes (low EWMA confidence).
func TestMLFallbackWhenLowConfidence(t *testing.T) {
	fall := New(5, 0.6)
	for i := 0; i < 20; i++ {
		fall.Record(0, i%4) // 5 accesses/node, 25% each < 60% → no recommendation
	}
	ml := NewML(0.3, 0.25, 5, fall)
	for i := 0; i < 20; i++ {
		ml.Record(0, i%4) // even split → EWMA confidence < 0.25
	}
	// The ML and the fallback do not recommend: accesses are spread out.
	if _, ok := ml.Recommend(0, 0); ok {
		t.Fatal("should not recommend with spread accesses (low confidence)")
	}
}

// TestMLMinHits verifies that below minHits the heuristic fallback is used.
func TestMLMinHits(t *testing.T) {
	fall := New(3, 0.6)
	for i := 0; i < 6; i++ {
		fall.Record(1, 2) // the fallback does recommend: node 2 dominates
	}
	ml := NewML(0.3, 0.25, 20, fall) // minHits=20 → ML does not act with 3 accesses
	for i := 0; i < 3; i++ {
		ml.Record(1, 2)
	}
	to, ok := ml.Recommend(1, 0)
	if !ok || to != 2 {
		t.Fatalf("should have used the fallback and recommended node 2, got (to=%d, ok=%v)", to, ok)
	}
}

// TestMLNoRecommendWhenAlreadyHome verifies that no migration is recommended if the
// best EWMA node is already the current home.
func TestMLNoRecommendWhenAlreadyHome(t *testing.T) {
	ml := NewML(0.3, 0.2, 5, nil)
	for i := 0; i < 30; i++ {
		ml.Record(3, 0) // node 0 dominates
	}
	if _, ok := ml.Recommend(3, 0); ok { // home=0 is already the best → no movement
		t.Fatal("should not recommend: the home is already the dominant accessor")
	}
}

// TestMLRecommendations verifies the Recommendations batch API of Placer.
func TestMLRecommendations(t *testing.T) {
	ml := NewML(0.3, 0.2, 5, nil)
	for i := 0; i < 20; i++ {
		ml.Record(10, 3)
	}
	home := func(p int) int { return 0 }
	recs := ml.Recommendations(home)
	if len(recs) != 1 || recs[0].Page != 10 || recs[0].To != 3 {
		t.Fatalf("unexpected recommendations: %+v", recs)
	}
}
