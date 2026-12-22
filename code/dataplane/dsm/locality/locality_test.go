// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package locality

import "testing"

// A dominant remote accessor over a page homed on another node => recommends
// migrating the page to that accessor (LaS).
func TestRecommendsDominantAccessor(t *testing.T) {
	s := New(10, 0.6)
	for i := 0; i < 20; i++ {
		s.Record(5, 2) // page 5, always accessed by node 2
	}
	to, ok := s.Recommend(5, 0) // current home = 0
	if !ok || to != 2 {
		t.Fatalf("debió recomendar migrar a node 2, got (to=%d, ok=%v)", to, ok)
	}
}

// If the home is already the dominant accessor, nothing is recommended.
func TestNoRecommendationWhenHomeIsDominant(t *testing.T) {
	s := New(10, 0.6)
	for i := 0; i < 20; i++ {
		s.Record(5, 0)
	}
	if _, ok := s.Recommend(5, 0); ok {
		t.Fatal("no debió recomendar: el home ya es el accesor dominante")
	}
}

// Without a clear dominant accessor (accesses spread out) no migration is recommended.
func TestNoRecommendationWhenContended(t *testing.T) {
	s := New(10, 0.6)
	for i := 0; i < 20; i++ {
		s.Record(5, i%4) // 4 nodes equally -> 25% each < 60%
	}
	if _, ok := s.Recommend(5, 0); ok {
		t.Fatal("no debió recomendar con accesos repartidos (página contendida)")
	}
}

// Below the minimum number of accesses nothing is recommended (avoids premature decisions).
func TestNoRecommendationBelowMin(t *testing.T) {
	s := New(10, 0.6)
	s.Record(5, 2)
	if _, ok := s.Recommend(5, 0); ok {
		t.Fatal("no debió recomendar por debajo del mínimo de accesos")
	}
}

func TestRecommendations(t *testing.T) {
	s := New(5, 0.6)
	for i := 0; i < 10; i++ {
		s.Record(7, 3)
	}
	home := func(p int) int { return 0 } // everything homed at 0
	rec := s.Recommendations(home)
	if len(rec) != 1 || rec[0].Page != 7 || rec[0].To != 3 {
		t.Fatalf("recomendaciones inesperadas: %+v", rec)
	}
}
