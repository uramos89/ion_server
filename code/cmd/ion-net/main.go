// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command ion-net is the vhost-user backend for virtio-net (US-062, RF-11).
// It connects the guest's virtual NIC to the owning node through a Unix socket
// and a host TAP device.
//
// Usage with QEMU:
//
//	-netdev type=vhost-user,id=net0,chardev=vhu0,queues=1
//	-chardev socket,id=vhu0,path=/run/ion-net.sock
//	-device virtio-net-pci,netdev=net0,mq=on
//
// And start beforehand:
//
//	ion-net --socket /run/ion-net.sock --tap ion-vm0
//	ip link set ion-vm0 up
//	# (optional) ip link add br0 type bridge; ip link set ion-vm0 master br0
//go:build linux

package main

import (
	"flag"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/uramos89/ion_server/code/dataplane/io/vhostuser"
)

func main() {
	socket := flag.String("socket", "/run/ion-net.sock", "path to the Unix socket for QEMU")
	tapName := flag.String("tap", "ion-vm0", "TAP device name (created if it does not exist)")
	flag.Parse()

	// Open (or create) the TAP device.
	tap, err := vhostuser.OpenTAP(*tapName, true)
	if err != nil {
		slog.Error("could not open TAP", "tap", *tapName, "err", err)
		os.Exit(1)
	}
	defer tap.Close()

	if err := vhostuser.SetTAPUp(*tapName); err != nil {
		slog.Warn("could not bring up TAP interface (continuing)", "err", err)
	}
	slog.Info("TAP listo", "name", *tapName)

	// Unix socket for QEMU.
	_ = os.Remove(*socket)
	ln, err := net.Listen("unix", *socket)
	if err != nil {
		slog.Error("error opening vhu socket", "socket", *socket, "err", err)
		os.Exit(1)
	}
	slog.Info("vhost-user listening", "socket", *socket)

	srv := vhostuser.NewServer(ln, tap)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sigCh
		slog.Info("signal received; closing ion-net")
		_ = srv.Close()
	}()

	if err := srv.Serve(); err != nil {
		slog.Info("ion-net terminated", "reason", err)
	}
}
