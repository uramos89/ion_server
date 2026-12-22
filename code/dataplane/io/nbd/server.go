// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Package nbd implements an NBD (Network Block Device) server, RFC-NYI /
// protocol at https://github.com/NetworkBlockDevice/nbd/blob/master/doc/proto.md,
// sufficient to serve a disk image to QEMU (US-061, RF-11).
//
// Protocol: newstyle handshake with NBD_OPT_EXPORT_NAME and
// NBD_FLAG_C_NO_ZEROES. Supported commands: READ, WRITE, FLUSH, DISCONNECT.
// Thread-safe: multiple connections share the same ReadWriteSeeker, guarded by a mutex.
package nbd

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync"
)

// NBD protocol constants (big-endian on the wire).
const (
	nbdMagic        uint64 = 0x4E42444D41474943 // "NBDMAGIC"
	nbdIHaveOpt     uint64 = 0x49484156454F5054 // "IHAVEOPT"
	nbdRequestMagic uint32 = 0x25609513
	nbdReplyMagic   uint32 = 0x67446698

	flagFixedNewstyle uint16 = 1
	flagNoZeroes      uint16 = 2

	flagClientFixedNewstyle uint32 = 1
	flagClientNoZeroes      uint32 = 2

	optExportName uint32 = 1
	optAbort      uint32 = 2
	optList       uint32 = 3

	repAck      uint32 = 1
	repServer   uint32 = 2
	repErrUnsup uint32 = 0x80000001

	exportFlagHasFlags  uint16 = 1
	exportFlagSendFlush uint16 = 4

	cmdRead       uint16 = 0
	cmdWrite      uint16 = 1
	cmdDisconnect uint16 = 2
	cmdFlush      uint16 = 3

	errEINVAL uint32 = 22
)

// Server serves a block of bytes (typically a disk image file) over NBD. It
// accepts multiple concurrent connections with serialized access to the disk.
// To start it, call Serve() in a goroutine.
type Server struct {
	ln   net.Listener
	disk io.ReadWriteSeeker
	size uint64
	mu   sync.Mutex // guards access to the disk
}

// NewServer creates a Server. disk must implement ReadWriteSeeker; size is the
// disk size in bytes (typically the file size).
func NewServer(ln net.Listener, disk io.ReadWriteSeeker, size uint64) *Server {
	return &Server{ln: ln, disk: disk, size: size}
}

// Serve accepts connections until the listener is closed.
func (s *Server) Serve() error {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return err
		}
		go s.handle(conn)
	}
}

// Close closes the listener (Serve returns with error net.ErrClosed).
func (s *Server) Close() error { return s.ln.Close() }

// ─── handshake + options ─────────────────────────────────────────────────────

func (s *Server) handle(conn net.Conn) {
	defer conn.Close()
	if err := s.handshake(conn); err != nil {
		return
	}
	s.transmit(conn)
}

func (s *Server) handshake(conn net.Conn) error {
	// Server → Client: magic + IHAVEOPT + flags
	if err := writeUint64(conn, nbdMagic); err != nil {
		return err
	}
	if err := writeUint64(conn, nbdIHaveOpt); err != nil {
		return err
	}
	if err := writeUint16(conn, flagFixedNewstyle|flagNoZeroes); err != nil {
		return err
	}

	// Client → Server: client flags
	var clientFlags uint32
	if err := binary.Read(conn, binary.BigEndian, &clientFlags); err != nil {
		return err
	}
	if clientFlags&flagClientFixedNewstyle == 0 {
		return fmt.Errorf("nbd: client does not support fixed newstyle")
	}
	noZeroes := clientFlags&flagClientNoZeroes != 0

	// Options phase
	return s.options(conn, noZeroes)
}

func (s *Server) options(conn net.Conn, noZeroes bool) error {
	for {
		// Client → Server: IHAVEOPT + opt + len + data
		var optMagic uint64
		if err := binary.Read(conn, binary.BigEndian, &optMagic); err != nil {
			return err
		}
		if optMagic != nbdIHaveOpt {
			return fmt.Errorf("nbd: incorrect opts magic %x", optMagic)
		}

		var optCode, dataLen uint32
		if err := binary.Read(conn, binary.BigEndian, &optCode); err != nil {
			return err
		}
		if err := binary.Read(conn, binary.BigEndian, &dataLen); err != nil {
			return err
		}
		data := make([]byte, dataLen)
		if _, err := io.ReadFull(conn, data); err != nil {
			return err
		}

		switch optCode {
		case optExportName:
			// The export name is ignored (single export).
			return s.sendExportInfo(conn, noZeroes)
		case optAbort:
			return fmt.Errorf("nbd: client aborted the negotiation")
		default:
			// Unknown option: reply with NBD_REP_ERR_UNSUP
			if err := s.sendOptReply(conn, optCode, repErrUnsup, nil); err != nil {
				return err
			}
		}
	}
}

func (s *Server) sendOptReply(conn net.Conn, opt, reply uint32, data []byte) error {
	// reply magic = 0x0003e889045565a9
	const replyMagic uint64 = 0x0003e889045565a9
	_ = writeUint64(conn, replyMagic)
	_ = writeUint32(conn, opt)
	_ = writeUint32(conn, reply)
	_ = writeUint32(conn, uint32(len(data)))
	if len(data) > 0 {
		_, _ = conn.Write(data)
	}
	return nil
}

func (s *Server) sendExportInfo(conn net.Conn, noZeroes bool) error {
	// Server → Client: size (u64) + flags (u16)
	if err := writeUint64(conn, s.size); err != nil {
		return err
	}
	flags := exportFlagHasFlags | exportFlagSendFlush
	if err := writeUint16(conn, flags); err != nil {
		return err
	}
	if !noZeroes {
		_, err := conn.Write(make([]byte, 124))
		return err
	}
	return nil
}

// ─── transmission phase ───────────────────────────────────────────────────────

type request struct {
	flags  uint16
	cmd    uint16
	handle uint64
	offset uint64
	length uint32
}

func (s *Server) transmit(conn net.Conn) {
	for {
		var req request
		var magic uint32
		if err := binary.Read(conn, binary.BigEndian, &magic); err != nil {
			return
		}
		if magic != nbdRequestMagic {
			return
		}
		if err := binary.Read(conn, binary.BigEndian, &req.flags); err != nil {
			return
		}
		if err := binary.Read(conn, binary.BigEndian, &req.cmd); err != nil {
			return
		}
		if err := binary.Read(conn, binary.BigEndian, &req.handle); err != nil {
			return
		}
		if err := binary.Read(conn, binary.BigEndian, &req.offset); err != nil {
			return
		}
		if err := binary.Read(conn, binary.BigEndian, &req.length); err != nil {
			return
		}

		switch req.cmd {
		case cmdRead:
			s.handleRead(conn, req)
		case cmdWrite:
			s.handleWrite(conn, req, conn)
		case cmdFlush:
			s.reply(conn, req.handle, 0)
		case cmdDisconnect:
			return
		default:
			s.reply(conn, req.handle, errEINVAL)
		}
	}
}

func (s *Server) handleRead(conn net.Conn, req request) {
	buf := make([]byte, req.length)

	s.mu.Lock()
	_, seekErr := s.disk.Seek(int64(req.offset), io.SeekStart)
	var readErr error
	if seekErr == nil {
		_, readErr = io.ReadFull(s.disk, buf)
	}
	s.mu.Unlock()

	if seekErr != nil || readErr != nil {
		s.reply(conn, req.handle, errEINVAL)
		return
	}

	// Reply header + data inline
	_ = writeUint32(conn, nbdReplyMagic)
	_ = writeUint32(conn, 0)
	_ = writeUint64(conn, req.handle)
	_, _ = conn.Write(buf)
}

func (s *Server) handleWrite(conn net.Conn, req request, r io.Reader) {
	buf := make([]byte, req.length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return
	}

	s.mu.Lock()
	_, seekErr := s.disk.Seek(int64(req.offset), io.SeekStart)
	var writeErr error
	if seekErr == nil {
		_, writeErr = s.disk.Write(buf)
	}
	s.mu.Unlock()

	if seekErr != nil || writeErr != nil {
		s.reply(conn, req.handle, errEINVAL)
		return
	}
	s.reply(conn, req.handle, 0)
}

func (s *Server) reply(conn net.Conn, handle uint64, errCode uint32) {
	_ = writeUint32(conn, nbdReplyMagic)
	_ = writeUint32(conn, errCode)
	_ = writeUint64(conn, handle)
}

// ─── write helpers─────────────────────────────────────────────────────

func writeUint16(w io.Writer, v uint16) error {
	return binary.Write(w, binary.BigEndian, v)
}
func writeUint32(w io.Writer, v uint32) error {
	return binary.Write(w, binary.BigEndian, v)
}
func writeUint64(w io.Writer, v uint64) error {
	return binary.Write(w, binary.BigEndian, v)
}
