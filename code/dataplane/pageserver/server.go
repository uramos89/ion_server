// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && amd64

// Package pageserver implements the ION TCP page server.
//
// Each NUMA node that does not run on lab-node-0 (the QEMU host) runs an
// instance of this server.  When the EPT handler on lab-node-0 needs a page
// from a remote node, it opens a TCP connection on port 9096 and sends:
//
// Binary frame: [4-byte LE body_len][body]
//
// Supported operations (S13-001 binary protocol, replaces JSON+base64):
//
//	Read request  body (9 bytes):  [1 op=0x01][8 LE gpa]
//	Read response body (4097 bytes ok): [1 ok=0x01][4096 data]
//	Read response body (error):   [1 ok=0x00][msg...]
//
//	Write request  body (4105 bytes): [1 op=0x02][8 LE gpa][4096 data]
//	Write response body (1 byte ok):  [1 ok=0x01]
//	Write response body (error):     [1 ok=0x00][msg...]
//
// The backing store is a file in /dev/shm (memory-backed tmpfs), pre-created
// as a 4 GiB sparse file by ion-page-server on startup.
package pageserver

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
)

const defaultPageSize = 4096

// Binary protocol opcodes.
const (
	opRead  = 0x01
	opWrite = 0x02
)

// Server is a TCP page server that serves pages from a memory-backed file.
type Server struct {
	addr     string // listen address, e.g. ":9096"
	memPath  string // path to the backing file, e.g. /dev/shm/ion-node1
	pageSize int    // always 4096 for this PoC
	f        *os.File
}

// NewServer creates a Server that listens on addr and reads/writes pages to
// the file at memPath.
func NewServer(addr, memPath string) *Server {
	return &Server{
		addr:     addr,
		memPath:  memPath,
		pageSize: defaultPageSize,
	}
}

// ListenAndServe binds the TCP listener and accepts connections until ctx is
// cancelled.  Each connection is handled in its own goroutine.
func (s *Server) ListenAndServe(ctx context.Context) error {
	// Open backing file once and keep fd alive for the process lifetime.
	// O_RDWR|O_CREATE so we can recover if the directory entry was removed
	// externally (e.g. by systemd RemoveIPC between restarts); the inode is
	// preserved via the fd even if the name disappears while we are running.
	f, err := os.OpenFile(s.memPath, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return fmt.Errorf("open backing file %s: %w", s.memPath, err)
	}
	s.f = f
	go func() {
		<-ctx.Done()
		_ = f.Close()
	}()

	lc := net.ListenConfig{}
	ln, err := lc.Listen(ctx, "tcp", s.addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.addr, err)
	}
	slog.Info("page server listening", "addr", s.addr, "mem", s.memPath)

	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
			}
			slog.Warn("accept error", "err", err)
			continue
		}
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		go s.handleConn(ctx, conn)
	}
}

// handleConn processes a single client connection, reading binary frames until
// EOF or an error.
func (s *Server) handleConn(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	remote := conn.RemoteAddr()
	slog.Debug("page server: new connection", "remote", remote)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		op, gpa, pageData, err := readBinReq(conn)
		if err != nil {
			if err != io.EOF {
				slog.Debug("page server: read frame error", "remote", remote, "err", err)
			}
			return
		}

		switch op {
		case opRead:
			data, err := s.readPage(gpa)
			if err != nil {
				slog.Warn("page server: read error",
					"gpa", fmt.Sprintf("%#x", gpa), "err", err)
				if werr := writeErrResp(conn, err.Error()); werr != nil {
					slog.Debug("page server: write error response failed", "err", werr)
					return
				}
			} else {
				if err := writeOKRead(conn, data); err != nil {
					slog.Debug("page server: write read response failed", "remote", remote, "err", err)
					return
				}
			}

		case opWrite:
			if err := s.writePage(gpa, pageData); err != nil {
				slog.Warn("page server: write error",
					"gpa", fmt.Sprintf("%#x", gpa), "err", err)
				if werr := writeErrResp(conn, err.Error()); werr != nil {
					slog.Debug("page server: write error response failed", "err", werr)
					return
				}
			} else {
				if err := writeOKWrite(conn); err != nil {
					slog.Debug("page server: write write-response failed", "remote", remote, "err", err)
					return
				}
			}

		default:
			msg := fmt.Sprintf("unknown op %#x", op)
			slog.Warn("page server: " + msg)
			if err := writeErrResp(conn, msg); err != nil {
				return
			}
		}
	}
}

// readPage reads one page (pageSize bytes) from the backing file at the given
// GPA offset using the pre-opened fd.
func (s *Server) readPage(gpa uint64) ([defaultPageSize]byte, error) {
	var buf [defaultPageSize]byte
	n, err := s.f.ReadAt(buf[:], int64(gpa))
	if err != nil && err != io.EOF {
		return [defaultPageSize]byte{}, fmt.Errorf("pread at %#x: %w", gpa, err)
	}
	_ = n
	return buf, nil
}

// writePage writes one page (pageSize bytes) to the backing file at the given
// GPA offset using the pre-opened fd.
func (s *Server) writePage(gpa uint64, page [defaultPageSize]byte) error {
	if _, err := s.f.WriteAt(page[:], int64(gpa)); err != nil {
		return fmt.Errorf("pwrite at %#x: %w", gpa, err)
	}
	return nil
}

// --------------------------------------------------------------------------
// Binary wire protocol helpers (S13-001)
// --------------------------------------------------------------------------

// readBinReq reads one binary request frame from r.
// Read request body:  [1 op=0x01][8 LE gpa]          (9 bytes)
// Write request body: [1 op=0x02][8 LE gpa][4096 data] (4105 bytes)
func readBinReq(r io.Reader) (op byte, gpa uint64, data [defaultPageSize]byte, err error) {
	var hdr [4]byte
	if _, err = io.ReadFull(r, hdr[:]); err != nil {
		return
	}
	n := binary.LittleEndian.Uint32(hdr[:])
	switch n {
	case 9: // read request
		var body [9]byte
		if _, err = io.ReadFull(r, body[:]); err != nil {
			return
		}
		op = body[0]
		gpa = binary.LittleEndian.Uint64(body[1:])
	case 4105: // write request
		var body [4105]byte
		if _, err = io.ReadFull(r, body[:]); err != nil {
			return
		}
		op = body[0]
		gpa = binary.LittleEndian.Uint64(body[1:9])
		copy(data[:], body[9:])
	default:
		err = fmt.Errorf("unexpected frame body size %d", n)
	}
	return
}

// writeOKRead sends a successful read response: [4 LE 4097][0x01][4096 data].
func writeOKRead(w io.Writer, page [defaultPageSize]byte) error {
	var buf [4 + 1 + defaultPageSize]byte
	binary.LittleEndian.PutUint32(buf[:4], 1+defaultPageSize)
	buf[4] = 0x01
	copy(buf[5:], page[:])
	_, err := w.Write(buf[:])
	return err
}

// writeOKWrite sends a successful write response: [4 LE 1][0x01].
func writeOKWrite(w io.Writer) error {
	_, err := w.Write([]byte{1, 0, 0, 0, 0x01})
	return err
}

// writeErrResp sends an error response: [4 LE 1+len(msg)][0x00][msg...].
func writeErrResp(w io.Writer, msg string) error {
	b := []byte(msg)
	buf := make([]byte, 4+1+len(b))
	binary.LittleEndian.PutUint32(buf[:4], uint32(1+len(b)))
	buf[4] = 0x00
	copy(buf[5:], b)
	_, err := w.Write(buf)
	return err
}
