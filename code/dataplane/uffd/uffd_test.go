// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && amd64

package uffd

import "testing"

// Accessing a page that is not materialized triggers a fault that is resolved by fetching
// the page (transparent demand paging) — the datapath primitive (FR-001).
func TestUffdDemandPaging(t *testing.T) {
	const n = 16
	// fetch fills page p with the byte (p+1) across its whole content.
	r, err := New(n, func(p int) []byte {
		b := make([]byte, PageSize)
		for i := range b {
			b[i] = byte(p + 1)
		}
		return b
	})
	if err != nil {
		t.Skipf("userfaultfd no disponible en este entorno: %v", err)
	}
	defer r.Close()

	mem := r.Bytes()
	// Read pages not yet fetched: each access triggers fault -> fetch -> resolve.
	if got := mem[5*PageSize]; got != 6 {
		t.Fatalf("página 5 byte 0: got=%d want=6", got)
	}
	if got := mem[10*PageSize+123]; got != 11 {
		t.Fatalf("página 10 byte 123: got=%d want=11", got)
	}
	if got := mem[0]; got != 1 {
		t.Fatalf("página 0 byte 0: got=%d want=1", got)
	}
	if r.Faults() < 3 {
		t.Fatalf("se esperaban >=3 fallos resueltos, got %d", r.Faults())
	}
}

// Capstone: DISTRIBUTED paged on-demand memory. Accessing a page triggers
// a fault that brings the contents from a REMOTE node over the network, and is resolved
// transparently (the promise of ION Server, in software).
func TestUffdRemotePaging(t *testing.T) {
	srv, addr, err := ServePages("127.0.0.1:0", func(p int) []byte {
		b := make([]byte, PageSize)
		for i := range b {
			b[i] = byte(p + 1)
		}
		return b
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	r, err := New(8, FetchFrom(addr)) // fetch = bring the page from the remote node
	if err != nil {
		t.Skipf("userfaultfd no disponible: %v", err)
	}
	defer r.Close()

	mem := r.Bytes()
	if got := mem[3*PageSize]; got != 4 { // access -> fault -> remote fetch -> resolve
		t.Fatalf("página 3 traída de remoto: got=%d want=4", got)
	}
	if got := mem[7*PageSize+10]; got != 8 {
		t.Fatalf("página 7 traída de remoto: got=%d want=8", got)
	}
	if r.Faults() < 2 {
		t.Fatalf("se esperaban >=2 páginas traídas de remoto, got %d", r.Faults())
	}
}
