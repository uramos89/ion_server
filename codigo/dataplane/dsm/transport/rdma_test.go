// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build rdma

package transport

import (
	"os"
	"testing"

	"github.com/uramos89/ion_server/codigo/dataplane/dsm/protocol"
)

// TestRDMALoopback verifica el transporte RDMA (rsockets) sobre un dispositivo
// RDMA real: un request/reply de protocol.Msg ida y vuelta. Requiere la IP del
// dispositivo RDMA (p. ej. la del netdev de rxe0) en ION_RDMA_IP; se SALTA si no
// está definida (no rompe el build/CI por defecto, que ni siquiera compila este
// archivo sin la etiqueta `rdma`).
//
//	ION_RDMA_IP=192.0.2.12 CGO_ENABLED=1 go test -tags rdma ./dataplane/dsm/transport/
func TestRDMALoopback(t *testing.T) {
	ip := os.Getenv("ION_RDMA_IP")
	if ip == "" {
		t.Skip("ION_RDMA_IP no definido; el test RDMA requiere la IP de un dispositivo RDMA")
	}

	srv, err := ListenRDMA(ip, 18515, func(m protocol.Msg) protocol.Msg {
		return protocol.Msg{Kind: protocol.Resp, Value: m.Value + 1, From: 9}
	})
	if err != nil {
		t.Fatalf("ListenRDMA server: %v", err)
	}
	defer srv.Close()

	cli, err := ListenRDMA(ip, 18516, func(m protocol.Msg) protocol.Msg { return m })
	if err != nil {
		t.Fatalf("ListenRDMA client: %v", err)
	}
	defer cli.Close()
	cli.SetPeers([]string{"", ip + ":18515"}) // node 1 = el servidor

	resp, err := cli.Send(1, protocol.Msg{Kind: protocol.ReadReq, Value: 41, From: 0})
	if err != nil {
		t.Fatalf("Send RDMA: %v", err)
	}
	if resp.Value != 42 {
		t.Fatalf("RDMA round-trip: got=%d want=42", resp.Value)
	}
}
