// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package nbd_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"github.com/uramos89/ion_server/codigo/dataplane/io/nbd"
)

// diskRWS es un ReadWriteSeeker en memoria para los tests.
type diskRWS struct{ *bytes.Buffer }

func (d *diskRWS) Read(p []byte) (int, error)  { return d.Buffer.Read(p) }
func (d *diskRWS) Write(p []byte) (int, error) { return d.Buffer.Write(p) }
func (d *diskRWS) Seek(offset int64, whence int) (int64, error) {
	// bytes.Buffer no implementa Seek; usamos un slice directamente.
	panic("use seekDisk en su lugar")
}

// seekDisk es un ReadWriteSeeker sobre un slice.
type seekDisk struct {
	data []byte
	pos  int64
}

func newSeekDisk(size int) *seekDisk { return &seekDisk{data: make([]byte, size)} }

func (d *seekDisk) Read(p []byte) (int, error) {
	if d.pos >= int64(len(d.data)) {
		return 0, io.EOF
	}
	n := copy(p, d.data[d.pos:])
	d.pos += int64(n)
	return n, nil
}
func (d *seekDisk) Write(p []byte) (int, error) {
	end := d.pos + int64(len(p))
	if end > int64(len(d.data)) {
		d.data = append(d.data[:d.pos], p...)
	} else {
		copy(d.data[d.pos:], p)
	}
	d.pos += int64(len(p))
	return len(p), nil
}
func (d *seekDisk) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		d.pos = offset
	case io.SeekCurrent:
		d.pos += offset
	case io.SeekEnd:
		d.pos = int64(len(d.data)) + offset
	}
	return d.pos, nil
}

// startServer lanza un Server en un listener local y devuelve la conexión cliente.
func startServer(t *testing.T, disk io.ReadWriteSeeker, size uint64) net.Conn {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	srv := nbd.NewServer(ln, disk, size)
	go func() { _ = srv.Serve() }()
	t.Cleanup(func() { _ = srv.Close() })

	conn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// nbdHandshake realiza el handshake newstyle con el servidor.
func nbdHandshake(t *testing.T, conn net.Conn, diskSize uint64) {
	t.Helper()
	be := binary.BigEndian

	var magic, iHaveOpt uint64
	var hsFlags uint16
	_ = binary.Read(conn, be, &magic)
	_ = binary.Read(conn, be, &iHaveOpt)
	_ = binary.Read(conn, be, &hsFlags)

	if magic != 0x4E42444D41474943 {
		t.Fatalf("magic inesperado: %x", magic)
	}
	if iHaveOpt != 0x49484156454F5054 {
		t.Fatalf("ihaveopt inesperado: %x", iHaveOpt)
	}

	// Enviar flags del cliente: NBD_FLAG_C_FIXED_NEWSTYLE | NBD_FLAG_C_NO_ZEROES
	clientFlags := uint32(1 | 2)
	_ = binary.Write(conn, be, clientFlags)

	// Opción NBD_OPT_EXPORT_NAME con nombre vacío
	_ = binary.Write(conn, be, iHaveOpt) // IHAVEOPT magic de opts
	_ = binary.Write(conn, be, uint32(1)) // NBD_OPT_EXPORT_NAME
	_ = binary.Write(conn, be, uint32(0)) // name length = 0

	// Respuesta: size (u64) + flags (u16)
	var size uint64
	var exportFlags uint16
	_ = binary.Read(conn, be, &size)
	_ = binary.Read(conn, be, &exportFlags)

	if size != diskSize {
		t.Fatalf("size esperado %d got %d", diskSize, size)
	}
}

// sendRead envía NBD_CMD_READ y devuelve los datos.
func sendRead(t *testing.T, conn net.Conn, offset uint64, length uint32) []byte {
	t.Helper()
	be := binary.BigEndian
	_ = binary.Write(conn, be, uint32(0x25609513)) // request magic
	_ = binary.Write(conn, be, uint16(0))           // flags
	_ = binary.Write(conn, be, uint16(0))           // cmd READ
	_ = binary.Write(conn, be, uint64(0xAB))        // handle
	_ = binary.Write(conn, be, offset)
	_ = binary.Write(conn, be, length)

	var replyMagic uint32
	var errCode uint32
	var handle uint64
	_ = binary.Read(conn, be, &replyMagic)
	_ = binary.Read(conn, be, &errCode)
	_ = binary.Read(conn, be, &handle)

	if replyMagic != 0x67446698 {
		t.Fatalf("reply magic inesperado: %x", replyMagic)
	}
	if errCode != 0 {
		t.Fatalf("error en READ: %d", errCode)
	}

	buf := make([]byte, length)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("leyendo datos de READ: %v", err)
	}
	return buf
}

// sendWrite envía NBD_CMD_WRITE.
func sendWrite(t *testing.T, conn net.Conn, offset uint64, data []byte) {
	t.Helper()
	be := binary.BigEndian
	_ = binary.Write(conn, be, uint32(0x25609513)) // request magic
	_ = binary.Write(conn, be, uint16(0))           // flags
	_ = binary.Write(conn, be, uint16(1))           // cmd WRITE
	_ = binary.Write(conn, be, uint64(0xCD))        // handle
	_ = binary.Write(conn, be, offset)
	_ = binary.Write(conn, be, uint32(len(data)))
	_, _ = conn.Write(data)

	var replyMagic, errCode uint32
	var handle uint64
	_ = binary.Read(conn, be, &replyMagic)
	_ = binary.Read(conn, be, &errCode)
	_ = binary.Read(conn, be, &handle)

	if errCode != 0 {
		t.Fatalf("error en WRITE: %d", errCode)
	}
}

// TestNBDReadWrite verifica que el servidor sirve correctamente READ y WRITE.
func TestNBDReadWrite(t *testing.T) {
	const diskSize = 4096
	disk := newSeekDisk(diskSize)
	// Escribir un patrón conocido en el disco antes de arrancar el servidor
	copy(disk.data[512:], []byte("hola mundo NBD"))

	conn := startServer(t, disk, diskSize)
	nbdHandshake(t, conn, diskSize)

	// READ desde offset 512
	got := sendRead(t, conn, 512, 14)
	if !bytes.Equal(got, []byte("hola mundo NBD")) {
		t.Fatalf("READ: got %q want %q", got, "hola mundo NBD")
	}

	// WRITE en offset 0 y verificar
	sendWrite(t, conn, 0, []byte("ION"))
	if !bytes.Equal(disk.data[:3], []byte("ION")) {
		t.Fatalf("WRITE no se reflejó en el disco: got %q", disk.data[:3])
	}
}

// TestNBDHandshakeSize verifica que el handshake reporta el tamaño correcto.
func TestNBDHandshakeSize(t *testing.T) {
	const diskSize = 10 * 1024 * 1024 // 10 MiB
	disk := newSeekDisk(diskSize)
	conn := startServer(t, disk, diskSize)
	nbdHandshake(t, conn, diskSize) // falla si size != diskSize
}
