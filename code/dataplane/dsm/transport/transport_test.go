// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

package transport

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sync"
	"testing"

	"github.com/uramos89/ion_server/code/dataplane/dsm/protocol"
)

// echo returns a Resp with the +1/echo fields to verify the round-trip.
func echo(m protocol.Msg) protocol.Msg {
	return protocol.Msg{Kind: protocol.Resp, Page: m.Page, Value: m.Value + 1, From: 99, Data: m.Data}
}

// dialPair creates a server and a TCP client, with the client pointing at the server.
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

// TestTCPRoundTripBinary verifies the binary framing with 4 KiB pages and that
// connections are reused (50 sequential sends over the same pool).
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
			t.Fatalf("unexpected fields at %d: %+v", i, protocol.Msg{Kind: resp.Kind, Page: resp.Page, Value: resp.Value, From: resp.From})
		}
		if !bytes.Equal(resp.Data, page) {
			t.Fatalf("data mismatch at %d: len got=%d want=%d", i, len(resp.Data), len(page))
		}
	}
}

// TestTCPEmptyData verifies small messages without a page payload.
func TestTCPEmptyData(t *testing.T) {
	srv, cli := dialPair(t)
	defer srv.Close()
	defer cli.Close()

	resp, err := cli.Send(0, protocol.Msg{Kind: protocol.ReadReq, Page: 3, Value: 41, From: 1})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if resp.Value != 42 || len(resp.Data) != 0 {
		t.Fatalf("expected Value=42 without Data, got %+v (len data %d)", resp, len(resp.Data))
	}
}

// TestTCPConcurrent exercises the pool under concurrency (several live connections).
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

// TestFrameRoundTrip verifies the codec in isolation, including limits.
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

// TestMemRoundTrip covers the in-memory transport.
func TestMemRoundTrip(t *testing.T) {
	m := NewMem()
	m.Register(0, echo)
	resp, err := m.Send(0, protocol.Msg{Kind: protocol.ReadReq, Value: 10, From: 2})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if resp.Value != 11 {
		t.Fatalf("expected 11, got %d", resp.Value)
	}
	if _, err := m.Send(9, protocol.Msg{}); err == nil {
		t.Fatal("expected error for unregistered node")
	}
}

// readFrame must reject malformed frames (anti-DoS/corruption guards).
func TestReadFrameGuards(t *testing.T) {
	prefix := func(n uint32) []byte { b := make([]byte, hdrLen); binary.BigEndian.PutUint32(b, n); return b }

	// (a) length > maxFrame and (b) length < bodyFixed -> "invalid frame"
	for _, n := range []uint32{maxFrame + 1, bodyFixed - 1} {
		if _, err := readFrame(bytes.NewReader(prefix(n))); err == nil {
			t.Fatalf("frame with len=%d should have been rejected", n)
		}
	}
	// (c) declared DataLen greater than the actual bytes of the body
	body := make([]byte, bodyFixed)
	binary.BigEndian.PutUint32(body[1+8+8+8:], 1000) // DataLen=1000 without data
	if _, err := readFrame(bytes.NewReader(append(prefix(bodyFixed), body...))); err == nil {
		t.Fatal("DataLen > frame should have been rejected")
	}
	// (d) truncated body: declares bodyFixed but delivers less -> unexpected EOF
	if _, err := readFrame(bytes.NewReader(append(prefix(bodyFixed), make([]byte, 10)...))); err == nil {
		t.Fatal("truncated frame should have failed")
	}
}

// Send to a node without a configured address returns an error, NOT a panic (like Mem.Send).
func TestTCPSendUnconfiguredNode(t *testing.T) {
	srv, err := ListenTCP("127.0.0.1:0", echo)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	if _, err := srv.Send(5, protocol.Msg{Kind: protocol.ReadReq}); err == nil {
		t.Fatal("Send to an unconfigured node should return an error (no panic)")
	}
}

// If the reused pool connection is dead (reaped by the peer's idle timeout), Send
// must retry with a new connection and succeed.
func TestTCPRetryStalePooledConn(t *testing.T) {
	srv, cli := dialPair(t)
	defer srv.Close()
	defer cli.Close()

	// 1) successful send -> leaves a live connection in the pool
	if _, err := cli.Send(0, protocol.Msg{Kind: protocol.ReadReq, Value: 1}); err != nil {
		t.Fatal(err)
	}
	// 2) close the pool's connections LEAVING THEM in place (simulates a stale connection)
	cli.poolMu.Lock()
	for _, q := range cli.pool {
		for _, pc := range q {
			_ = pc.c.Close()
		}
	}
	cli.poolMu.Unlock()
	// 3) the next Send takes the dead connection, the write fails (not delivered)
	//    and retries with a new connection -> success
	resp, err := cli.Send(0, protocol.Msg{Kind: protocol.ReadReq, Value: 41})
	if err != nil {
		t.Fatalf("retry should have reconnected: %v", err)
	}
	if resp.Value != 42 {
		t.Fatalf("got %d, want 42", resp.Value)
	}
}
