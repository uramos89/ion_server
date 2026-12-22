// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package falsesharing

import "testing"

// Alternating writers on the same page (ping-pong) => thrashing.
func TestDetectsThrashing(t *testing.T) {
	d := New(8, 4)
	flagged := false
	for i := 0; i < 8; i++ {
		flagged = d.Observe(0, i%2) // 0,1,0,1,... -> many transitions
	}
	if !flagged {
		t.Fatal("writer alternation should have been flagged as thrashing")
	}
	if s := d.Stats(); s.FlaggedPages != 1 || s.FlagEvents == 0 {
		t.Fatalf("unexpected stats: %+v", s)
	}
}

// Stable writes from a single node per page => NO thrashing (0 transitions).
func TestStableWritesNotFlagged(t *testing.T) {
	d := New(8, 4)
	for i := 0; i < 20; i++ {
		if d.Observe(0, 7) { // always the same writer
			t.Fatal("stable write should not have been flagged")
		}
	}
	if s := d.Stats(); s.FlaggedPages != 0 || s.FlagEvents != 0 {
		t.Fatalf("there should have been no thrashing: %+v", s)
	}
}

// Partitioned work (each page has its own writer) does not generate thrashing.
func TestPartitionedNotFlagged(t *testing.T) {
	d := New(8, 4)
	for r := 0; r < 10; r++ {
		for node := 0; node < 4; node++ {
			if d.Observe(node, node) { // page node written only by node
				t.Fatalf("partition node=%d should not cause thrashing", node)
			}
		}
	}
}
