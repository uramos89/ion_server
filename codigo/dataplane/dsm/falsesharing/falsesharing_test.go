// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package falsesharing

import "testing"

// Alternancia de escritores en la misma página (ping-pong) => thrashing.
func TestDetectsThrashing(t *testing.T) {
	d := New(8, 4)
	flagged := false
	for i := 0; i < 8; i++ {
		flagged = d.Observe(0, i%2) // 0,1,0,1,... -> muchas transiciones
	}
	if !flagged {
		t.Fatal("la alternancia de escritores debió marcarse como thrashing")
	}
	if s := d.Stats(); s.FlaggedPages != 1 || s.FlagEvents == 0 {
		t.Fatalf("stats inesperadas: %+v", s)
	}
}

// Escritura estable de un solo nodo por página => NO thrashing (0 transiciones).
func TestStableWritesNotFlagged(t *testing.T) {
	d := New(8, 4)
	for i := 0; i < 20; i++ {
		if d.Observe(0, 7) { // siempre el mismo escritor
			t.Fatal("escritura estable no debió marcarse")
		}
	}
	if s := d.Stats(); s.FlaggedPages != 0 || s.FlagEvents != 0 {
		t.Fatalf("no debió haber thrashing: %+v", s)
	}
}

// Trabajo particionado (cada página su escritor) no genera thrashing.
func TestPartitionedNotFlagged(t *testing.T) {
	d := New(8, 4)
	for r := 0; r < 10; r++ {
		for node := 0; node < 4; node++ {
			if d.Observe(node, node) { // página node escrita solo por node
				t.Fatalf("partición node=%d no debió hacer thrashing", node)
			}
		}
	}
}
