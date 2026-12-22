// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && amd64

package uffd

import (
	"encoding/binary"
	"io"
	"net"
)

// pager.go joins fault interception (userfaultfd) with the NETWORK: a page that
// faults is fetched from a REMOTE node. It is the "distributed paged on-demand memory"
// — the promise of ION Server (accessing memory => the page arrives over the network),
// demonstrated in user space. The page server models the owner of the
// page in the DSM; the transport is tuned TCP (ADR-009); RDMA is a future contract.

// PageServer serves page contents (4 KiB) to remote clients over TCP.
type PageServer struct{ ln net.Listener }

// ServePages starts a page server at addr; store(p) returns the
// contents of page p. It returns the server and the resolved address.
func ServePages(addr string, store func(p int) []byte) (*PageServer, string, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, "", err
	}
	s := &PageServer{ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				var idx [4]byte
				if _, err := io.ReadFull(c, idx[:]); err != nil {
					return
				}
				p := int(binary.BigEndian.Uint32(idx[:]))
				buf := make([]byte, PageSize)
				copy(buf, store(p))
				_, _ = c.Write(buf)
			}(c)
		}
	}()
	return s, ln.Addr().String(), nil
}

// Addr returns the listening address.
func (s *PageServer) Addr() string { return s.ln.Addr().String() }

// Close stops the server.
func (s *PageServer) Close() error { return s.ln.Close() }

// FetchFrom returns a Fetch that fetches each page from the PageServer at addr. It is the
// callback that connects a userfaultfd Region with the remote owner of the page.
func FetchFrom(addr string) Fetch {
	return func(p int) []byte {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			return nil
		}
		defer c.Close()
		var idx [4]byte
		binary.BigEndian.PutUint32(idx[:], uint32(p))
		if _, err := c.Write(idx[:]); err != nil {
			return nil
		}
		buf := make([]byte, PageSize)
		if _, err := io.ReadFull(c, buf); err != nil {
			return nil
		}
		return buf
	}
}
