// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && amd64

package uffd

import (
	"encoding/binary"
	"io"
	"net"
)

// pager.go une la intercepción de fallos (userfaultfd) con la RED: una página que
// falla se trae de un nodo REMOTO. Es la "memoria de demanda paginada distribuida"
// — la promesa de ION Server (acceder a memoria => la página llega por la red),
// demostrada en espacio de usuario. El servidor de páginas modela al dueño de la
// página en la DSM; el transporte es TCP afinado (ADR-009); RDMA es contrato futuro.

// PageServer sirve el contenido de páginas (4 KiB) a clientes remotos por TCP.
type PageServer struct{ ln net.Listener }

// ServePages arranca un servidor de páginas en addr; store(p) devuelve el
// contenido de la página p. Devuelve el servidor y la dirección resuelta.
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

// Addr devuelve la dirección de escucha.
func (s *PageServer) Addr() string { return s.ln.Addr().String() }

// Close detiene el servidor.
func (s *PageServer) Close() error { return s.ln.Close() }

// FetchFrom devuelve un Fetch que trae cada página del PageServer en addr. Es el
// callback que conecta una Region userfaultfd con el dueño remoto de la página.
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
