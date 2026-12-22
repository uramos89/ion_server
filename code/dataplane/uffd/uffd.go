// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && amd64

// Package uffd is the USER-SPACE prototype of the page-fault hook of the ION Server
// datapath (analogous to the EPT/TDP MMU interception of the kmod, FR-001): it registers
// a memory region with `userfaultfd` and, on a page fault (access to a page not yet
// materialized), FETCHES the page (from the remote DSM in production) and resolves it
// with UFFDIO_COPY. It is the core loop "access → fault → fetch → resolve", verifiable
// without a kernel module.
//
// It is compiled ONLY with the `uffd` tag (needs cgo + Linux). The default build and CI
// do not include it. To test in the lab:
//
//	CGO_ENABLED=1 go test -tags uffd ./dataplane/uffd/
//
// Data plane: does not import the control plane (INV-1).
package uffd

/*
#include <linux/userfaultfd.h>
#include <sys/syscall.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <unistd.h>
#include <poll.h>
#include <string.h>
#include <stdint.h>
#include <fcntl.h>

static void* mmap_anon(uint64_t len) {
    void* p = mmap(NULL, len, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0);
    return (p == MAP_FAILED) ? NULL : p;
}
static int uffd_create() {
    // UFFD_USER_MODE_ONLY allows unprivileged use on recent kernels
    int fd = syscall(SYS_userfaultfd, O_CLOEXEC | O_NONBLOCK | UFFD_USER_MODE_ONLY);
    if (fd < 0) fd = syscall(SYS_userfaultfd, O_CLOEXEC | O_NONBLOCK); // fallback (root)
    if (fd < 0) return -1;
    struct uffdio_api api; memset(&api, 0, sizeof(api));
    api.api = UFFD_API;
    if (ioctl(fd, UFFDIO_API, &api) < 0) { close(fd); return -2; }
    return fd;
}
static int uffd_register(int fd, void* addr, uint64_t len) {
    struct uffdio_register reg; memset(&reg, 0, sizeof(reg));
    reg.range.start = (uint64_t)(uintptr_t)addr;
    reg.range.len = len;
    reg.mode = UFFDIO_REGISTER_MODE_MISSING;
    return ioctl(fd, UFFDIO_REGISTER, &reg) < 0 ? -1 : 0;
}
// Blocks until a page fault; returns the faulting address (0 if fd is closed or on error).
static uint64_t uffd_wait_fault(int fd) {
    struct pollfd p; p.fd = fd; p.events = POLLIN; p.revents = 0;
    if (poll(&p, 1, -1) <= 0) return 0;
    struct uffd_msg msg;
    if (read(fd, &msg, sizeof(msg)) != sizeof(msg)) return 0;
    if (msg.event != UFFD_EVENT_PAGEFAULT) return 0;
    return msg.arg.pagefault.address;
}
// Copies a page (resolves the fault).
static int uffd_copy(int fd, void* dst, void* src, uint64_t len) {
    struct uffdio_copy c; memset(&c, 0, sizeof(c));
    c.dst = (uint64_t)(uintptr_t)dst;
    c.src = (uint64_t)(uintptr_t)src;
    c.len = len;
    return ioctl(fd, UFFDIO_COPY, &c) < 0 ? -1 : 0;
}
static void region_close(int fd, void* base, uint64_t len) { close(fd); munmap(base, len); }
*/
import "C"

import (
	"fmt"
	"sync/atomic"
	"unsafe"
)

// PageSize is the page size of the datapath (4 KiB, same as the DSM/EPT).
const PageSize = 4096

// Fetch returns the content (PageSize bytes) of page `page` when a fault
// occurs. In production it fetches it from the remote owner via the coherent DSM.
type Fetch func(page int) []byte

// Region is a memory region backed on demand via userfaultfd.
type Region struct {
	base   unsafe.Pointer
	bytes  int
	npages int
	fd     C.int
	fetch  Fetch
	faults int64
}

// New creates a region of npages pages; accesses to unmaterialized pages
// trigger fetch and are resolved transparently.
func New(npages int, fetch Fetch) (*Region, error) {
	if npages <= 0 {
		return nil, fmt.Errorf("uffd: npages must be > 0")
	}
	size := C.uint64_t(npages * PageSize)
	base := C.mmap_anon(size)
	if base == nil {
		return nil, fmt.Errorf("uffd: anonymous mmap failed")
	}
	fd := C.uffd_create()
	if fd < 0 {
		C.munmap(base, size)
		return nil, fmt.Errorf("uffd: userfaultfd not available (rc=%d); check vm.unprivileged_userfaultfd", int(fd))
	}
	if C.uffd_register(fd, base, size) != 0 {
		C.region_close(fd, base, size)
		return nil, fmt.Errorf("uffd: UFFDIO_REGISTER failed")
	}
	r := &Region{base: unsafe.Pointer(base), bytes: npages * PageSize, npages: npages, fd: fd, fetch: fetch}
	go r.serve()
	return r, nil
}

func (r *Region) serve() {
	for {
		addr := uint64(C.uffd_wait_fault(r.fd))
		if addr == 0 {
			return // fd closed or error
		}
		page := int((addr - uint64(uintptr(r.base))) / PageSize)
		if page < 0 || page >= r.npages {
			continue
		}
		data := r.fetch(page)
		buf := make([]byte, PageSize)
		copy(buf, data) // truncates/pads to PageSize
		// noescape: single expression — safe for CGO mmap (not a Go object the GC owns).
		C.uffd_copy(r.fd, unsafe.Pointer(uintptr(r.base)+uintptr(page*PageSize)), unsafe.Pointer(&buf[0]), C.uint64_t(PageSize))
		atomic.AddInt64(&r.faults, 1)
	}
}

// Bytes exposes the region as a slice (accesses trigger transparent on-demand loading).
func (r *Region) Bytes() []byte {
	return unsafe.Slice((*byte)(r.base), r.bytes)
}

// Faults returns the number of page faults resolved.
func (r *Region) Faults() int64 { return atomic.LoadInt64(&r.faults) }

// Invalidate de-materializes the page (MADV_DONTNEED): the next access
// will fault again and be resolved with Fetch, bringing in the coherent data. It is the
// hook that connects the DSM invalidation (bytedsm) with the mapped memory:
// when another node writes the page, it is invalidated here and the next access
// re-fetches it updated.
func (r *Region) Invalidate(page int) {
	if page < 0 || page >= r.npages {
		return
	}
	addr := unsafe.Pointer(uintptr(r.base) + uintptr(page*PageSize))
	C.madvise(addr, C.size_t(PageSize), C.MADV_DONTNEED)
}

// Close frees the region and stops the handler.
func (r *Region) Close() error {
	C.region_close(r.fd, r.base, C.uint64_t(r.bytes))
	return nil
}
