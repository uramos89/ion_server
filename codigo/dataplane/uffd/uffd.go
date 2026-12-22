// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && amd64

// Package uffd es el prototipo en ESPACIO DE USUARIO del hook de fallos de página
// del datapath de ION Server (análogo de la intercepción EPT/TDP MMU del kmod,
// FR-001): registra una región de memoria con `userfaultfd` y, ante un fallo de
// página (acceso a una página aún no materializada), TRAE la página (de la DSM
// remota en producción) y la resuelve con UFFDIO_COPY. Es el bucle nuclear
// "acceso → fallo → fetch → resolver", verificable sin módulo de kernel.
//
// Se compila SOLO con la etiqueta `uffd` (necesita cgo + Linux). El build por
// defecto y el CI no lo incluyen. Probar en el lab:
//
//	CGO_ENABLED=1 go test -tags uffd ./dataplane/uffd/
//
// Plano de datos: no importa el plano de control (INV-1).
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
    // UFFD_USER_MODE_ONLY permite uso sin privilegios en kernels recientes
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
// Bloquea hasta un fallo de página; devuelve la dirección que falló (0 si fd cerrado/error).
static uint64_t uffd_wait_fault(int fd) {
    struct pollfd p; p.fd = fd; p.events = POLLIN; p.revents = 0;
    if (poll(&p, 1, -1) <= 0) return 0;
    struct uffd_msg msg;
    if (read(fd, &msg, sizeof(msg)) != sizeof(msg)) return 0;
    if (msg.event != UFFD_EVENT_PAGEFAULT) return 0;
    return msg.arg.pagefault.address;
}
// Copia una página (resuelve el fallo).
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

// PageSize es el tamaño de página del datapath (4 KiB, igual que la DSM/EPT).
const PageSize = 4096

// Fetch devuelve el contenido (PageSize bytes) de la página `page` cuando se
// produce un fallo. En producción la trae del dueño remoto vía la DSM coherente.
type Fetch func(page int) []byte

// Region es una región de memoria respaldada por demanda vía userfaultfd.
type Region struct {
	base   unsafe.Pointer
	bytes  int
	npages int
	fd     C.int
	fetch  Fetch
	faults int64
}

// New crea una región de npages páginas; los accesos a páginas no materializadas
// disparan fetch y se resuelven de forma transparente.
func New(npages int, fetch Fetch) (*Region, error) {
	if npages <= 0 {
		return nil, fmt.Errorf("uffd: npages debe ser > 0")
	}
	size := C.uint64_t(npages * PageSize)
	base := C.mmap_anon(size)
	if base == nil {
		return nil, fmt.Errorf("uffd: mmap anónimo falló")
	}
	fd := C.uffd_create()
	if fd < 0 {
		C.munmap(base, size)
		return nil, fmt.Errorf("uffd: userfaultfd no disponible (rc=%d); ¿vm.unprivileged_userfaultfd?", int(fd))
	}
	if C.uffd_register(fd, base, size) != 0 {
		C.region_close(fd, base, size)
		return nil, fmt.Errorf("uffd: UFFDIO_REGISTER falló")
	}
	r := &Region{base: unsafe.Pointer(base), bytes: npages * PageSize, npages: npages, fd: fd, fetch: fetch}
	go r.serve()
	return r, nil
}

func (r *Region) serve() {
	for {
		addr := uint64(C.uffd_wait_fault(r.fd))
		if addr == 0 {
			return // fd cerrado o error
		}
		page := int((addr - uint64(uintptr(r.base))) / PageSize)
		if page < 0 || page >= r.npages {
			continue
		}
		data := r.fetch(page)
		buf := make([]byte, PageSize)
		copy(buf, data) // trunca/rellena a PageSize
		// noescape: single expression — safe for CGO mmap (not a Go object the GC owns).
		C.uffd_copy(r.fd, unsafe.Pointer(uintptr(r.base)+uintptr(page*PageSize)), unsafe.Pointer(&buf[0]), C.uint64_t(PageSize))
		atomic.AddInt64(&r.faults, 1)
	}
}

// Bytes expone la región como slice (los accesos disparan demanda transparente).
func (r *Region) Bytes() []byte {
	return unsafe.Slice((*byte)(r.base), r.bytes)
}

// Faults devuelve el número de fallos de página resueltos.
func (r *Region) Faults() int64 { return atomic.LoadInt64(&r.faults) }

// Invalidate des-materializa la página (MADV_DONTNEED): el siguiente acceso
// volverá a fallar y se resolverá con Fetch, trayendo el dato coherente. Es el
// gancho que conecta la invalidación de la DSM (bytedsm) con la memoria mapeada:
// cuando otro nodo escribe la página, ésta se invalida aquí y el próximo acceso
// la re-trae actualizada.
func (r *Region) Invalidate(page int) {
	if page < 0 || page >= r.npages {
		return
	}
	addr := unsafe.Pointer(uintptr(r.base) + uintptr(page*PageSize))
	C.madvise(addr, C.size_t(PageSize), C.MADV_DONTNEED)
}

// Close libera la región y detiene el manejador.
func (r *Region) Close() error {
	C.region_close(r.fd, r.base, C.uint64_t(r.bytes))
	return nil
}
