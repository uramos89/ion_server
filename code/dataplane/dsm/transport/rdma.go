// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build rdma

// RDMA implementation of the DSM Transport. Per ADR-009 the PRIMARY datapath
// is TCP/Ethernet; RDMA remains a FUTURE contract absorbable by this same
// Transport interface. It uses rsockets from librdmacm: a socket-style API over real RDMA.
//
// It is compiled ONLY with the build tag `rdma` and requires cgo + librdmacm +
// an RDMA device (e.g. Soft-RoCE `rxe` for development, or a real NIC in
// the lab). The default build (TCP + Mem, no cgo) does NOT include this file, so
// `go build ./...` and CI still have no RDMA dependencies.
//
//	Build/test:       CGO_ENABLED=1 go build -tags rdma ./...
//	                  ION_RDMA_IP=<ip-of-rdma-device> go test -tags rdma ./dataplane/dsm/transport/
//
// Data plane: does not import the control plane (INV-1).
package transport

/*
#cgo LDFLAGS: -lrdmacm
#include <rdma/rsocket.h>
#include <netinet/in.h>
#include <arpa/inet.h>
#include <string.h>
#include <stdlib.h>

// C wrappers to avoid manipulating sockaddr from Go.
static int rs_listen(const char* ip, int port) {
    int s = rsocket(AF_INET, SOCK_STREAM, 0);
    if (s < 0) return -1;
    int one = 1;
    rsetsockopt(s, SOL_SOCKET, SO_REUSEADDR, &one, sizeof(one));
    struct sockaddr_in a; memset(&a, 0, sizeof(a));
    a.sin_family = AF_INET; a.sin_port = htons(port);
    if (inet_pton(AF_INET, ip, &a.sin_addr) != 1) { rclose(s); return -2; }
    if (rbind(s, (struct sockaddr*)&a, sizeof(a)) < 0) { rclose(s); return -3; }
    if (rlisten(s, 16) < 0) { rclose(s); return -4; }
    return s;
}
static int rs_accept(int s) { return raccept(s, NULL, NULL); }
static int rs_connect(const char* ip, int port) {
    int s = rsocket(AF_INET, SOCK_STREAM, 0);
    if (s < 0) return -1;
    struct sockaddr_in a; memset(&a, 0, sizeof(a));
    a.sin_family = AF_INET; a.sin_port = htons(port);
    if (inet_pton(AF_INET, ip, &a.sin_addr) != 1) { rclose(s); return -2; }
    if (rconnect(s, (struct sockaddr*)&a, sizeof(a)) < 0) { rclose(s); return -3; }
    return s;
}
static int rs_send(int s, void* buf, int len) { return rsend(s, buf, len, 0); }
static int rs_recv(int s, void* buf, int len) { return rrecv(s, buf, len, 0); }
static int rs_close(int s) { return rclose(s); }
*/
import "C"

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"sync"
	"unsafe"

	"github.com/uramos89/ion_server/code/dataplane/dsm/protocol"
)

// RDMA implements Transport over rsockets (RDMA verbs). Same semantics as TCP:
// one ephemeral connection per operation (request -> Resp).
type RDMA struct {
	lfd   C.int
	ip    string
	port  int
	mu    sync.RWMutex
	addrs []string // "ip:port" per node id
}

var _ Transport = (*RDMA)(nil)

// ListenRDMA starts an rsocket server on ip:port, dispatching each connection to h.
func ListenRDMA(ip string, port int, h Handler) (*RDMA, error) {
	cip := C.CString(ip)
	defer C.free(unsafe.Pointer(cip))
	fd := C.rs_listen(cip, C.int(port))
	if fd < 0 {
		return nil, fmt.Errorf("rs_listen(%s:%d): rc=%d", ip, port, int(fd))
	}
	r := &RDMA{lfd: fd, ip: ip, port: port}
	go r.serve(h)
	return r, nil
}

// Addr returns the listen address (ip:port).
func (r *RDMA) Addr() string { return net.JoinHostPort(r.ip, strconv.Itoa(r.port)) }

// SetPeers sets the "ip:port" addresses of all nodes (index = id).
func (r *RDMA) SetPeers(addrs []string) {
	r.mu.Lock()
	r.addrs = append([]string(nil), addrs...)
	r.mu.Unlock()
}

// Close stops the server.
func (r *RDMA) Close() error {
	C.rs_close(r.lfd)
	return nil
}

// Send opens an RDMA connection to the destination node, sends m and returns the response.
func (r *RDMA) Send(node int, m protocol.Msg) (protocol.Msg, error) {
	r.mu.RLock()
	addr := r.addrs[node]
	r.mu.RUnlock()
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return protocol.Msg{}, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return protocol.Msg{}, err
	}
	cip := C.CString(host)
	defer C.free(unsafe.Pointer(cip))
	fd := C.rs_connect(cip, C.int(port))
	if fd < 0 {
		return protocol.Msg{}, fmt.Errorf("rs_connect(%s): rc=%d", addr, int(fd))
	}
	defer C.rs_close(fd)
	if err := sendMsg(fd, m); err != nil {
		return protocol.Msg{}, err
	}
	return recvMsg(fd)
}

func (r *RDMA) serve(h Handler) {
	for {
		cfd := C.rs_accept(r.lfd)
		if cfd < 0 {
			return // listener closed
		}
		go func(fd C.int) {
			defer C.rs_close(fd)
			m, err := recvMsg(fd)
			if err != nil {
				return
			}
			_ = sendMsg(fd, h(m))
		}(cfd)
	}
}

// ---- framing: length (4B big-endian) + JSON ----

func sendMsg(fd C.int, m protocol.Msg) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(b)))
	if err := writeAll(fd, hdr[:]); err != nil {
		return err
	}
	return writeAll(fd, b)
}

func recvMsg(fd C.int) (protocol.Msg, error) {
	var hdr [4]byte
	if err := readAll(fd, hdr[:]); err != nil {
		return protocol.Msg{}, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n == 0 || n > 1<<20 {
		return protocol.Msg{}, fmt.Errorf("rdma: longitud de mensaje inválida %d", n)
	}
	buf := make([]byte, n)
	if err := readAll(fd, buf); err != nil {
		return protocol.Msg{}, err
	}
	var m protocol.Msg
	return m, json.Unmarshal(buf, &m)
}

func writeAll(fd C.int, b []byte) error {
	for len(b) > 0 {
		n := int(C.rs_send(fd, unsafe.Pointer(&b[0]), C.int(len(b))))
		if n <= 0 {
			return fmt.Errorf("rs_send: rc=%d", n)
		}
		b = b[n:]
	}
	return nil
}

func readAll(fd C.int, b []byte) error {
	for len(b) > 0 {
		n := int(C.rs_recv(fd, unsafe.Pointer(&b[0]), C.int(len(b))))
		if n <= 0 {
			return fmt.Errorf("rs_recv: rc=%d", n)
		}
		b = b[n:]
	}
	return nil
}
