// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package locality

import "testing"

// Un accesor remoto dominante sobre una página homed en otro nodo => recomienda
// migrar la página a ese accesor (LaS).
func TestRecommendsDominantAccessor(t *testing.T) {
	s := New(10, 0.6)
	for i := 0; i < 20; i++ {
		s.Record(5, 2) // página 5, siempre accedida por el nodo 2
	}
	to, ok := s.Recommend(5, 0) // home actual = 0
	if !ok || to != 2 {
		t.Fatalf("debió recomendar migrar a node 2, got (to=%d, ok=%v)", to, ok)
	}
}

// Si el home ya es el accesor dominante, no se recomienda nada.
func TestNoRecommendationWhenHomeIsDominant(t *testing.T) {
	s := New(10, 0.6)
	for i := 0; i < 20; i++ {
		s.Record(5, 0)
	}
	if _, ok := s.Recommend(5, 0); ok {
		t.Fatal("no debió recomendar: el home ya es el accesor dominante")
	}
}

// Sin un accesor dominante claro (accesos repartidos) no se recomienda migración.
func TestNoRecommendationWhenContended(t *testing.T) {
	s := New(10, 0.6)
	for i := 0; i < 20; i++ {
		s.Record(5, i%4) // 4 nodos por igual -> 25% cada uno < 60%
	}
	if _, ok := s.Recommend(5, 0); ok {
		t.Fatal("no debió recomendar con accesos repartidos (página contendida)")
	}
}

// Por debajo del mínimo de accesos no se recomienda (evita decisiones prematuras).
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
	home := func(p int) int { return 0 } // todo homed en 0
	rec := s.Recommendations(home)
	if len(rec) != 1 || rec[0].Page != 7 || rec[0].To != 3 {
		t.Fatalf("recomendaciones inesperadas: %+v", rec)
	}
}
