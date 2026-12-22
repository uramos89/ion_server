// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && amd64 && uffdnode && fuse

// S13-002: UFFD CGO Phase 2 — integration shim for ion-fuse-node.
//
// Build with UFFD support:
//
//	CGO_ENABLED=1 go build -tags uffdnode ./cmd/ion-fuse-node/
//
// DEPLOYMENT GATE — DO NOT activate on hosts with < 32 GB RAM:
//
//	UFFD region node1+node2 (virtual, fills as model loads) :  8.0 GB physical
//	QEMU anon pages node1+node2 (served via FOPEN_DIRECT_IO) :  8.0 GB physical
//	QEMU node0 file-backed                                   :  4.0 GB physical
//	Total                                                    : 20.0 GB
//
// The default build (no uffdnode tag) uses FOPEN_KEEP_CACHE, which shares
// physical pages between ion-fuse-node and QEMU → only ONE copy of the model
// in host RAM.  Current lab-node-0 has 14 GB; UFFD deployment requires upgrade
// to ≥ 32 GB before this file can be wired into the serving path.
//
// API surface is intentionally kept separate from pageClient so this file
// can be integrated by replacing the clients map in main() once hardware allows.
package main

import (
	"fmt"
	"log/slog"

	"github.com/uramos89/ion_server/codigo/dataplane/uffd"
)

// uffdNode wraps a uffd.Region to provide demand-paged 4 GiB address space
// backed by a TCP page server.  Pages are fetched on first fault; subsequent
// accesses hit the mmap at sub-microsecond latency.
type uffdNode struct {
	pc     *pageClient
	region *uffd.Region
	npages int
}

// newUFFDNode creates a 4 GiB demand-paged region whose Fetch callback calls
// pc.tryRead (direct TCP, bypasses the write-behind queue for simplicity —
// writePage already calls tryWrite and keeps the pending buffer coherent).
func newUFFDNode(pc *pageClient) (*uffdNode, error) {
	npages := int(nodeSize / pageSize)
	r, err := uffd.New(npages, func(pageIdx int) []byte {
		offset := uint64(pageIdx) * uint64(pageSize)
		data, fetchErr := pc.tryRead(offset)
		if fetchErr != nil {
			slog.Warn("uffd: TCP fetch failed; serving zeros",
				"addr", pc.addr,
				"offset", fmt.Sprintf("%#x", offset),
				"err", fetchErr)
			return make([]byte, uffd.PageSize) // zeros on error
		}
		return data[:]
	})
	if err != nil {
		return nil, fmt.Errorf("uffdNode for %s: %w", pc.addr, err)
	}
	return &uffdNode{pc: pc, region: r, npages: npages}, nil
}

// readPage returns the 4 KiB page at the given node-relative byte offset.
// First access triggers a UFFD fault → TCP fetch → UFFDIO_COPY.
// Subsequent accesses to the same page return from the mmap (sub-µs).
// Write-behind pending buffer (S13-005) is checked first so a failed-write
// page is never fetched from the page server (which has zeros).
func (u *uffdNode) readPage(offset uint64) ([4096]byte, error) {
	if v, ok := u.pc.pending.Load(offset); ok {
		pw := v.(*pendingWrite)
		pw.mu.Lock()
		page := pw.page
		pw.mu.Unlock()
		return page, nil
	}
	b := u.region.Bytes()
	end := offset + uint64(pageSize)
	if end > uint64(len(b)) {
		return [4096]byte{}, fmt.Errorf("uffd: offset %#x out of range", offset)
	}
	var page [4096]byte
	copy(page[:], b[offset:end])
	return page, nil
}

// invalidate evicts offset from the mmap so the next readPage refetches via TCP.
// Call after a writePage succeeds to keep the mmap coherent with remote state.
func (u *uffdNode) invalidate(offset uint64) {
	u.region.Invalidate(int(offset / uint64(pageSize)))
}
