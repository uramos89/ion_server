// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux

package vhostuser

import (
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"syscall"
	"unsafe"
)

const (
	maxQueueNum = 2 // RX (0) and TX (1)
	queueSize   = 256
	vnetHdrSize = 12 // virtio_net_hdr_mrg_rxbuf
)

// Server is a vhost-user backend that connects the guest's virtio-net to a TAP.
// QEMU connects to its Unix socket, acting as the frontend.
type Server struct {
	ln  net.Listener
	tap *os.File
}

// NewServer creates a Server with the listener and the TAP already open.
func NewServer(ln net.Listener, tap *os.File) *Server {
	return &Server{ln: ln, tap: tap}
}

func (s *Server) Close() error { return s.ln.Close() }

// Serve accepts one connection at a time (the vhost-user protocol is 1:1 with QEMU).
func (s *Server) Serve() error {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return err
		}
		uc, ok := conn.(*net.UnixConn)
		if !ok {
			_ = conn.Close()
			continue
		}
		slog.Info("vhu: frontend conectado")
		if err := s.handleConn(uc); err != nil {
			slog.Warn("vhu: conexión cerrada", "err", err)
		}
		_ = uc.Close()
	}
}

// ─── Per-connection state─────────────────────────────────────────────────────

type connState struct {
	uc           *net.UnixConn
	tap          *os.File
	features     uint64
	protoFeats   uint64
	memRegions   []mappedRegion
	vrings       [maxQueueNum]vringState
}

type mappedRegion struct {
	MemRegion
	data []byte // slice over mmap
}

type vringState struct {
	num      uint32
	baseIdx  uint32
	addr     VringAddr
	kickFD   *os.File
	callFD   *os.File
	enabled  bool
}

// ─── Control loop─────────────────────────────────────────────────────────

func (s *Server) handleConn(uc *net.UnixConn) error {
	st := &connState{uc: uc, tap: s.tap}
	defer st.unmapAll()

	for {
		hdr, payload, fds, err := recvMsg(uc)
		if err != nil {
			return err
		}
		if err := st.dispatch(hdr, payload, fds); err != nil {
			return err
		}
	}
}

func (st *connState) dispatch(hdr MsgHdr, payload []byte, fds []*os.File) error {
	switch hdr.Request {
	case MsgGetFeatures:
		return st.sendU64Reply(hdr, SupportedFeatures)

	case MsgSetFeatures:
		st.features = binary.LittleEndian.Uint64(payload)
		slog.Debug("vhu: SET_FEATURES", "val", st.features)

	case MsgSetOwner:
		slog.Debug("vhu: SET_OWNER")

	case MsgGetProtocolFeatures:
		return st.sendU64Reply(hdr, SupportedProtoFeats)

	case MsgSetProtocolFeatures:
		st.protoFeats = binary.LittleEndian.Uint64(payload)

	case MsgGetQueueNum:
		return st.sendU64Reply(hdr, maxQueueNum)

	case MsgSetMemTable:
		return st.setMemTable(payload, fds)

	case MsgSetVringNum:
		var vs VringState
		if err := readPayload(payload, &vs); err != nil {
			return err
		}
		if vs.Index < maxQueueNum {
			st.vrings[vs.Index].num = vs.Num
		}

	case MsgSetVringBase:
		var vs VringState
		if err := readPayload(payload, &vs); err != nil {
			return err
		}
		if vs.Index < maxQueueNum {
			st.vrings[vs.Index].baseIdx = vs.Num
		}

	case MsgGetVringBase:
		var vs VringState
		if err := readPayload(payload, &vs); err != nil {
			return err
		}
		if vs.Index < maxQueueNum {
			vs.Num = st.vrings[vs.Index].baseIdx
		}
		return st.sendStructReply(hdr, vs)

	case MsgSetVringAddr:
		var va VringAddr
		if err := readPayload(payload, &va); err != nil {
			return err
		}
		if va.Index < maxQueueNum {
			st.vrings[va.Index].addr = va
		}

	case MsgSetVringKick:
		idx, fd := parseVringFile(payload, fds)
		if idx < maxQueueNum && fd != nil {
			st.vrings[idx].kickFD = fd
		}

	case MsgSetVringCall:
		idx, fd := parseVringFile(payload, fds)
		if idx < maxQueueNum && fd != nil {
			st.vrings[idx].callFD = fd
		}

	case MsgSetVringEnable:
		var vs VringState
		if err := readPayload(payload, &vs); err != nil {
			return err
		}
		if vs.Index < maxQueueNum {
			st.vrings[vs.Index].enabled = vs.Num != 0
			slog.Info("vhu: vring enable", "index", vs.Index, "enabled", vs.Num != 0)
			// Start the data loop once both vrings are enabled.
			if st.vrings[0].enabled && st.vrings[1].enabled && len(st.memRegions) > 0 {
				go st.dataLoop()
			}
		}

	default:
		slog.Warn("vhu: mensaje no soportado", "request", hdr.Request)
	}
	return nil
}

// ─── SET_MEM_TABLE ───────────────────────────────────────────────────────────

func (st *connState) setMemTable(payload []byte, fds []*os.File) error {
	st.unmapAll()

	var nregions uint32
	nregions = binary.LittleEndian.Uint32(payload[0:4])
	if nregions == 0 || nregions > 8 {
		return fmt.Errorf("vhu: mem_table: nregions=%d fuera de rango", nregions)
	}

	const regionSize = 32 // 4 * uint64
	for i := uint32(0); i < nregions; i++ {
		off := 8 + i*regionSize // 8 = nregions(4) + padding(4)
		r := MemRegion{
			GuestPhysAddr: binary.LittleEndian.Uint64(payload[off:]),
			MemorySize:    binary.LittleEndian.Uint64(payload[off+8:]),
			UserspaceAddr: binary.LittleEndian.Uint64(payload[off+16:]),
			MmapOffset:    binary.LittleEndian.Uint64(payload[off+24:]),
		}
		if int(i) >= len(fds) {
			return fmt.Errorf("vhu: mem_table: fd faltante para región %d", i)
		}
		data, err := syscall.Mmap(int(fds[i].Fd()),
			int64(r.MmapOffset), int(r.MemorySize),
			syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
		if err != nil {
			return fmt.Errorf("vhu: mmap región %d: %w", i, err)
		}
		st.memRegions = append(st.memRegions, mappedRegion{MemRegion: r, data: data})
		fds[i].Close()
	}
	slog.Info("vhu: SET_MEM_TABLE OK", "nregions", nregions)
	return nil
}

func (st *connState) unmapAll() {
	for _, r := range st.memRegions {
		_ = syscall.Munmap(r.data)
	}
	st.memRegions = nil
}

// guestToHost converts a guest physical address to a pointer in the backend
// process's address space, searching the mapped regions.
func (st *connState) guestToHost(gpa uint64) (unsafe.Pointer, bool) {
	for i := range st.memRegions {
		r := &st.memRegions[i]
		if gpa >= r.GuestPhysAddr && gpa < r.GuestPhysAddr+r.MemorySize {
			off := gpa - r.GuestPhysAddr
			return unsafe.Pointer(&r.data[off]), true
		}
	}
	return nil, false
}

// ─── Data loop (RX/TX) ───────────────────────────────────────────────────────
//
// The virtio-net protocol uses two vrings:
//   - vring 0: RX — the backend deposits packets here (toward the guest)
//   - vring 1: TX — the guest deposits packets here (toward the outside)
//
// For TX: read descriptors from vring[1].avail, send via TAP, write vring[1].used.
// For RX: read from TAP, write into vring[0].avail descriptors, update vring[0].used.

type virtqDesc struct {
	Addr  uint64
	Len   uint32
	Flags uint16
	Next  uint16
}

type virtqAvail struct {
	Flags uint16
	Idx   uint16
	// ring[queue_size] follows
}

type virtqUsedElem struct {
	ID  uint32
	Len uint32
}

type virtqUsed struct {
	Flags uint16
	Idx   uint16
	// ring[queue_size] follows
}

const (
	virtqDescFNext  uint16 = 1
	virtqDescFWrite uint16 = 2
)

func (st *connState) dataLoop() {
	slog.Info("vhu: data loop iniciado")
	go st.txLoop() // TAP ← guest (vring 1 TX)
	st.rxLoop()    // TAP → guest (vring 0 RX)
}

// txLoop reads packets from the guest via the TX vring and sends them to the TAP.
func (st *connState) txLoop() {
	tx := &st.vrings[1]
	if tx.kickFD == nil {
		slog.Warn("vhu: TX vring sin kickFD, txLoop deshabilitado")
		return
	}
	kick := tx.kickFD
	buf := make([]byte, 8)
	lastAvail := uint16(tx.baseIdx)

	for {
		// Wait for a kick from the guest (eventfd read = consume)
		if _, err := kick.Read(buf); err != nil {
			return
		}

		// Read avail.idx from shared memory
		availPtr, ok := st.guestToHost(tx.addr.AvailUAddr)
		if !ok {
			continue
		}
		avail := (*virtqAvail)(availPtr)
		availIdx := avail.Idx

		for lastAvail != availIdx {
			ringOff := 4 + uintptr(lastAvail%uint16(tx.num))*2
			ringPtr := (*uint16)(unsafe.Pointer(uintptr(availPtr) + ringOff))
			descIdx := *ringPtr

			// Read the descriptor chain
			packet := st.gatherDesc(tx.addr.DescUAddr, descIdx, tx.num, false)
			if len(packet) > vnetHdrSize {
				// Skip vnet_hdr (first 12 bytes)
				if _, err := st.tap.Write(packet[vnetHdrSize:]); err != nil {
					slog.Warn("vhu: escritura a TAP fallida", "err", err)
				}
			}

			// Update the used ring
			st.updateUsed(tx.addr.UsedUAddr, tx.num, uint16(lastAvail), uint32(descIdx), uint32(len(packet)))
			lastAvail++
		}

		// Notify the guest via callFD
		if tx.callFD != nil {
			_, _ = tx.callFD.Write([]byte{1, 0, 0, 0, 0, 0, 0, 0})
		}
	}
}

// rxLoop reads frames from the TAP and delivers them to the guest via the RX vring.
func (st *connState) rxLoop() {
	rx := &st.vrings[0]
	tapBuf := make([]byte, 1514+vnetHdrSize)
	lastAvail := uint16(rx.baseIdx)

	for {
		n, err := st.tap.Read(tapBuf[vnetHdrSize:])
		if err != nil {
			return
		}
		frame := tapBuf[:vnetHdrSize+n]
		// Fill vnet_hdr with zeros (no offloads).
		for i := 0; i < vnetHdrSize; i++ {
			frame[i] = 0
		}

		availPtr, ok := st.guestToHost(rx.addr.AvailUAddr)
		if !ok {
			continue
		}
		avail := (*virtqAvail)(availPtr)
		if avail.Idx == lastAvail {
			// No descriptors available; drop the packet.
			continue
		}

		ringOff := 4 + uintptr(lastAvail%uint16(rx.num))*2
		ringPtr := (*uint16)(unsafe.Pointer(uintptr(availPtr) + ringOff))
		descIdx := *ringPtr

		// Write into the descriptor's buffer
		descPtr, ok := st.guestToHost(rx.addr.DescUAddr + uint64(descIdx)*16)
		if !ok {
			lastAvail++
			continue
		}
		desc := (*virtqDesc)(descPtr)
		bufPtr, ok := st.guestToHost(desc.Addr)
		if !ok {
			lastAvail++
			continue
		}
		copyLen := int(desc.Len)
		if copyLen > len(frame) {
			copyLen = len(frame)
		}
		copy((*[1 << 20]byte)(bufPtr)[:copyLen], frame[:copyLen])

		st.updateUsed(rx.addr.UsedUAddr, rx.num, uint16(lastAvail), uint32(descIdx), uint32(copyLen))
		lastAvail++

		// Notify the guest
		if rx.callFD != nil {
			_, _ = rx.callFD.Write([]byte{1, 0, 0, 0, 0, 0, 0, 0})
		}
	}
}

// gatherDesc walks a descriptor chain and returns the combined buffer.
// If write=true it collects only device-writable descriptors; if false, device-readable ones.
func (st *connState) gatherDesc(descTableAddr uint64, startIdx uint16, qsize uint32, writeOnly bool) []byte {
	const descSz = 16 // sizeof(virtqDesc)
	var out []byte
	idx := startIdx
	for i := 0; i < int(qsize); i++ {
		ptr, ok := st.guestToHost(descTableAddr + uint64(idx)*descSz)
		if !ok {
			break
		}
		d := (*virtqDesc)(ptr)
		isWrite := d.Flags&virtqDescFWrite != 0
		if !writeOnly || isWrite {
			if bufPtr, ok := st.guestToHost(d.Addr); ok {
				chunk := (*[1 << 20]byte)(bufPtr)[:d.Len]
				out = append(out, chunk...)
			}
		}
		if d.Flags&virtqDescFNext == 0 {
			break
		}
		idx = d.Next
	}
	return out
}

func (st *connState) updateUsed(usedAddr uint64, qsize uint32, avail uint16, id, length uint32) {
	usedPtr, ok := st.guestToHost(usedAddr)
	if !ok {
		return
	}
	used := (*virtqUsed)(usedPtr)
	// The used ring is at offset 4 within virtqUsed.
	elemOff := uintptr(4) + uintptr(used.Idx%uint16(qsize))*8
	elem := (*virtqUsedElem)(unsafe.Pointer(uintptr(usedPtr) + elemOff))
	elem.ID = id
	elem.Len = length
	used.Idx++
}

// ─── Wire I/O ─────────────────────────────────────────────────────────────────

// recvMsg receives a vhost-user message with any attached file descriptors.
func recvMsg(uc *net.UnixConn) (MsgHdr, []byte, []*os.File, error) {
	hdrBuf := make([]byte, 12)
	oob := make([]byte, syscall.CmsgSpace(4*4)) // up to 4 fds

	n, oobn, _, _, err := uc.ReadMsgUnix(hdrBuf, oob)
	if err != nil {
		return MsgHdr{}, nil, nil, err
	}
	if n < 12 {
		return MsgHdr{}, nil, nil, io.ErrUnexpectedEOF
	}

	hdr := MsgHdr{
		Request: binary.LittleEndian.Uint32(hdrBuf[0:4]),
		Flags:   binary.LittleEndian.Uint32(hdrBuf[4:8]),
		Size:    binary.LittleEndian.Uint32(hdrBuf[8:12]),
	}

	var fds []*os.File
	if oobn > 0 {
		scms, err := syscall.ParseSocketControlMessage(oob[:oobn])
		if err == nil {
			for _, scm := range scms {
				rawFDs, err := syscall.ParseUnixRights(&scm)
				if err != nil {
					continue
				}
				for _, fd := range rawFDs {
					fds = append(fds, os.NewFile(uintptr(fd), "vhu-fd"))
				}
			}
		}
	}

	payload := make([]byte, hdr.Size)
	if hdr.Size > 0 {
		if _, err := io.ReadFull(uc, payload); err != nil {
			return hdr, nil, nil, err
		}
	}
	return hdr, payload, fds, nil
}

// sendU64Reply sends a reply containing a single uint64.
func (st *connState) sendU64Reply(req MsgHdr, val uint64) error {
	buf := make([]byte, 12+8)
	binary.LittleEndian.PutUint32(buf[0:], req.Request)
	binary.LittleEndian.PutUint32(buf[4:], FlagVersion|FlagReply)
	binary.LittleEndian.PutUint32(buf[8:], 8)
	binary.LittleEndian.PutUint64(buf[12:], val)
	_, err := st.uc.Write(buf)
	return err
}

// sendStructReply sends a reply with a struct serialized as little-endian.
func (st *connState) sendStructReply(req MsgHdr, v interface{}) error {
	var payload []byte
	switch val := v.(type) {
	case VringState:
		payload = make([]byte, 8)
		binary.LittleEndian.PutUint32(payload[0:], val.Index)
		binary.LittleEndian.PutUint32(payload[4:], val.Num)
	default:
		return fmt.Errorf("vhu: sendStructReply: tipo no soportado %T", v)
	}
	buf := make([]byte, 12+len(payload))
	binary.LittleEndian.PutUint32(buf[0:], req.Request)
	binary.LittleEndian.PutUint32(buf[4:], FlagVersion|FlagReply)
	binary.LittleEndian.PutUint32(buf[8:], uint32(len(payload)))
	copy(buf[12:], payload)
	_, err := st.uc.Write(buf)
	return err
}

// readPayload deserializes the little-endian payload into v.
func readPayload(payload []byte, v interface{}) error {
	switch val := v.(type) {
	case *VringState:
		if len(payload) < 8 {
			return fmt.Errorf("vhu: payload too short for VringState")
		}
		val.Index = binary.LittleEndian.Uint32(payload[0:])
		val.Num = binary.LittleEndian.Uint32(payload[4:])
	case *VringAddr:
		if len(payload) < 40 {
			return fmt.Errorf("vhu: payload too short for VringAddr")
		}
		val.Index = binary.LittleEndian.Uint32(payload[0:])
		val.Flags = binary.LittleEndian.Uint32(payload[4:])
		val.DescUAddr = binary.LittleEndian.Uint64(payload[8:])
		val.UsedUAddr = binary.LittleEndian.Uint64(payload[16:])
		val.AvailUAddr = binary.LittleEndian.Uint64(payload[24:])
		val.LogGAddr = binary.LittleEndian.Uint64(payload[32:])
	default:
		return fmt.Errorf("vhu: readPayload: tipo no soportado %T", v)
	}
	return nil
}

// parseVringFile parses the SET_VRING_KICK/CALL payload and returns index + fd.
func parseVringFile(payload []byte, fds []*os.File) (uint32, *os.File) {
	if len(payload) < 8 {
		return 0, nil
	}
	index := binary.LittleEndian.Uint32(payload[0:])
	fdIdx := binary.LittleEndian.Uint32(payload[4:])
	if fdIdx == 0xFFFFFFFF {
		return index, nil // invalid fd
	}
	if int(fdIdx) < len(fds) {
		return index, fds[fdIdx]
	}
	// If there is at least one fd and fdIdx is not an index into fds, use the first one.
	if len(fds) > 0 {
		return index, fds[0]
	}
	return index, nil
}
