// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package transport

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sync"
	"testing"

	"github.com/uramos89/ion_server/codigo/dataplane/dsm/protocol"
)

// echo devuelve un Resp con los campos +1/eco para verificar el round-trip.
func echo(m protocol.Msg) protocol.Msg {
	return protocol.Msg{Kind: protocol.Resp, Page: m.Page, Value: m.Value + 1, From: 99, Data: m.Data}
}

// dialPair crea un servidor y un cliente TCP con el cliente apuntando al servidor.
func dialPair(t *testing.T) (srv, cli *TCP) {
	t.Helper()
	srv, err := ListenTCP("127.0.0.1:0", echo)
	if err != nil {
		t.Fatalf("listen srv: %v", err)
	}
	cli, err = ListenTCP("127.0.0.1:0", echo)
	if err != nil {
		srv.Close()
		t.Fatalf("listen cli: %v", err)
	}
	cli.SetPeers([]string{srv.Addr()})
	return srv, cli
}

// TestTCPRoundTripBinary verifica el framing binario con páginas de 4 KiB y que
// las conexiones se reutilizan (50 envíos secuenciales sobre el mismo pool).
func TestTCPRoundTripBinary(t *testing.T) {
	srv, cli := dialPair(t)
	defer srv.Close()
	defer cli.Close()

	page := bytes.Repeat([]byte{0xAB, 0xCD}, 2048) // 4 KiB
	for i := 0; i < 50; i++ {
		resp, err := cli.Send(0, protocol.Msg{Kind: protocol.PageRead, Page: i, Value: int64(i), From: 7, Data: page})
		if err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
		if resp.Kind != protocol.Resp || resp.Page != i || resp.Value != int64(i)+1 || resp.From != 99 {
			t.Fatalf("campos inesperados en %d: %+v", i, protocol.Msg{Kind: resp.Kind, Page: resp.Page, Value: resp.Value, From: resp.From})
		}
		if !bytes.Equal(resp.Data, page) {
			t.Fatalf("data mismatch en %d: len got=%d want=%d", i, len(resp.Data), len(page))
		}
	}
}

// TestTCPEmptyData verifica mensajes pequeños sin payload de página.
func TestTCPEmptyData(t *testing.T) {
	srv, cli := dialPair(t)
	defer srv.Close()
	defer cli.Close()

	resp, err := cli.Send(0, protocol.Msg{Kind: protocol.ReadReq, Page: 3, Value: 41, From: 1})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if resp.Value != 42 || len(resp.Data) != 0 {
		t.Fatalf("esperaba Value=42 sin Data, got %+v (len data %d)", resp, len(resp.Data))
	}
}

// TestTCPConcurrent ejercita el pool bajo concurrencia (varias conexiones vivas).
func TestTCPConcurrent(t *testing.T) {
	srv, cli := dialPair(t)
	defer srv.Close()
	defer cli.Close()

	const goroutines, iters = 32, 50
	var wg sync.WaitGroup
	errc := make(chan error, goroutines)
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < iters; i++ {
				resp, err := cli.Send(0, protocol.Msg{Kind: protocol.ReadReq, Page: g, Value: int64(i), From: g})
				if err != nil {
					errc <- fmt.Errorf("g%d i%d: %w", g, i, err)
					return
				}
				if resp.Value != int64(i)+1 {
					errc <- fmt.Errorf("g%d i%d: Value=%d want %d", g, i, resp.Value, i+1)
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errc)
	for err := range errc {
		t.Fatal(err)
	}
}

// TestFrameRoundTrip verifica el codec en aislamiento, incl. límites.
func TestFrameRoundTrip(t *testing.T) {
	cases := []protocol.Msg{
		{Kind: protocol.PageRead, Page: 0, Value: 0, From: 0},
		{Kind: protocol.OwnerWrite, Page: -1, Value: -9223372036854775808, From: 123, Data: []byte("x")},
		{Kind: protocol.Resp, Page: 1 << 30, Value: 1 << 62, From: 7, Data: bytes.Repeat([]byte{1}, 4096)},
	}
	for i, in := range cases {
		var buf bytes.Buffer
		if err := writeFrame(&buf, in); err != nil {
			t.Fatalf("case %d write: %v", i, err)
		}
		out, err := readFrame(&buf)
		if err != nil {
			t.Fatalf("case %d read: %v", i, err)
		}
		if out.Kind != in.Kind || out.Page != in.Page || out.Value != in.Value || out.From != in.From || !bytes.Equal(out.Data, in.Data) {
			t.Fatalf("case %d round-trip mismatch: in=%+v out=%+v", i, in, out)
		}
	}
}

// TestMemRoundTrip cubre el transporte en memoria.
func TestMemRoundTrip(t *testing.T) {
	m := NewMem()
	m.Register(0, echo)
	resp, err := m.Send(0, protocol.Msg{Kind: protocol.ReadReq, Value: 10, From: 2})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if resp.Value != 11 {
		t.Fatalf("esperaba 11, got %d", resp.Value)
	}
	if _, err := m.Send(9, protocol.Msg{}); err == nil {
		t.Fatal("esperaba error para nodo no registrado")
	}
}

// readFrame debe rechazar marcos malformados (guardas anti-DoS/corrupción).
func TestReadFrameGuards(t *testing.T) {
	prefix := func(n uint32) []byte { b := make([]byte, hdrLen); binary.BigEndian.PutUint32(b, n); return b }

	// (a) longitud > maxFrame y (b) longitud < bodyFixed -> "marco inválido"
	for _, n := range []uint32{maxFrame + 1, bodyFixed - 1} {
		if _, err := readFrame(bytes.NewReader(prefix(n))); err == nil {
			t.Fatalf("marco con len=%d debió rechazarse", n)
		}
	}
	// (c) DataLen declarado mayor que los bytes reales del cuerpo
	body := make([]byte, bodyFixed)
	binary.BigEndian.PutUint32(body[1+8+8+8:], 1000) // DataLen=1000 sin datos
	if _, err := readFrame(bytes.NewReader(append(prefix(bodyFixed), body...))); err == nil {
		t.Fatal("DataLen > marco debió rechazarse")
	}
	// (d) cuerpo truncado: declara bodyFixed pero entrega menos -> EOF inesperado
	if _, err := readFrame(bytes.NewReader(append(prefix(bodyFixed), make([]byte, 10)...))); err == nil {
		t.Fatal("marco truncado debió fallar")
	}
}

// Send a un nodo sin dirección configurada devuelve error, NO panic (como Mem.Send).
func TestTCPSendUnconfiguredNode(t *testing.T) {
	srv, err := ListenTCP("127.0.0.1:0", echo)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	if _, err := srv.Send(5, protocol.Msg{Kind: protocol.ReadReq}); err == nil {
		t.Fatal("Send a un nodo no configurado debió devolver error (no panic)")
	}
}

// Si la conexión reutilizada del pool está muerta (reap por idle del peer), Send
// debe reintentar con una conexión nueva y tener éxito.
func TestTCPRetryStalePooledConn(t *testing.T) {
	srv, cli := dialPair(t)
	defer srv.Close()
	defer cli.Close()

	// 1) envío exitoso -> deja una conexión viva en el pool
	if _, err := cli.Send(0, protocol.Msg{Kind: protocol.ReadReq, Value: 1}); err != nil {
		t.Fatal(err)
	}
	// 2) cerrar las conexiones del pool DEJÁNDOLAS dentro (simula conexión stale)
	cli.poolMu.Lock()
	for _, q := range cli.pool {
		for _, pc := range q {
			_ = pc.c.Close()
		}
	}
	cli.poolMu.Unlock()
	// 3) el siguiente Send toma la conexión muerta, falla la escritura (no entregado)
	//    y reintenta con una conexión nueva -> éxito
	resp, err := cli.Send(0, protocol.Msg{Kind: protocol.ReadReq, Value: 41})
	if err != nil {
		t.Fatalf("el retry debió reconectar: %v", err)
	}
	if resp.Value != 42 {
		t.Fatalf("got %d, want 42", resp.Value)
	}
}
