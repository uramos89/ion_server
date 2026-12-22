// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package locality

import "testing"

// TestMLLearnsShift verifica que el MLScheduler adapta la recomendación cuando el
// patrón de acceso cambia de nodo dominante (ventaja sobre la heurística acumulativa).
func TestMLLearnsShift(t *testing.T) {
	ml := NewML(0.3, 0.25, 5, nil)
	page, home := 0, 0

	// Fase 1: nodo 1 domina durante 20 accesos.
	for i := 0; i < 20; i++ {
		ml.Record(page, 1)
	}
	to, ok := ml.Recommend(page, home)
	if !ok || to != 1 {
		t.Fatalf("fase 1: debió recomendar nodo 1, got (to=%d, ok=%v)", to, ok)
	}

	// Fase 2: nodo 2 toma el liderazgo con 60 accesos recientes.
	for i := 0; i < 60; i++ {
		ml.Record(page, 2)
	}
	to, ok = ml.Recommend(page, home)
	if !ok || to != 2 {
		t.Fatalf("fase 2: debió cambiar a nodo 2, got (to=%d, ok=%v)", to, ok)
	}
}

// TestMLFallbackWhenLowConfidence verifica que el ML cae al heurístico cuando los
// accesos están repartidos entre nodos (confianza EWMA baja).
func TestMLFallbackWhenLowConfidence(t *testing.T) {
	fall := New(5, 0.6)
	for i := 0; i < 20; i++ {
		fall.Record(0, i%4) // 5 accesos/nodo, 25% cada uno < 60% → no recomienda
	}
	ml := NewML(0.3, 0.25, 5, fall)
	for i := 0; i < 20; i++ {
		ml.Record(0, i%4) // reparto equitativo → confianza EWMA < 0.25
	}
	// El ML y el fallback no recomiendan: accesos repartidos.
	if _, ok := ml.Recommend(0, 0); ok {
		t.Fatal("no debió recomendar con accesos repartidos (confianza baja)")
	}
}

// TestMLMinHits verifica que por debajo de minHits se usa el fallback heurístico.
func TestMLMinHits(t *testing.T) {
	fall := New(3, 0.6)
	for i := 0; i < 6; i++ {
		fall.Record(1, 2) // fallback sí recomienda: nodo 2 domina
	}
	ml := NewML(0.3, 0.25, 20, fall) // minHits=20 → ML no actúa con 3 accesos
	for i := 0; i < 3; i++ {
		ml.Record(1, 2)
	}
	to, ok := ml.Recommend(1, 0)
	if !ok || to != 2 {
		t.Fatalf("debió usar fallback y recomendar nodo 2, got (to=%d, ok=%v)", to, ok)
	}
}

// TestMLNoRecommendWhenAlreadyHome verifica que no se recomienda migración si el
// mejor nodo EWMA ya es el home actual.
func TestMLNoRecommendWhenAlreadyHome(t *testing.T) {
	ml := NewML(0.3, 0.2, 5, nil)
	for i := 0; i < 30; i++ {
		ml.Record(3, 0) // nodo 0 domina
	}
	if _, ok := ml.Recommend(3, 0); ok { // home=0 ya es el mejor → sin movimiento
		t.Fatal("no debió recomendar: el home ya es el accesor dominante")
	}
}

// TestMLRecommendations verifica el API batch Recommendations de Placer.
func TestMLRecommendations(t *testing.T) {
	ml := NewML(0.3, 0.2, 5, nil)
	for i := 0; i < 20; i++ {
		ml.Record(10, 3)
	}
	home := func(p int) int { return 0 }
	recs := ml.Recommendations(home)
	if len(recs) != 1 || recs[0].Page != 10 || recs[0].To != 3 {
		t.Fatalf("recomendaciones inesperadas: %+v", recs)
	}
}
