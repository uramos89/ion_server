// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command ion-nbd serves a disk image via NBD (Network Block Device) from
// the node that owns the storage (US-061, RF-11). QEMU connects with:
//
//	-drive driver=nbd,host=HOST,port=PORT,if=virtio
//
// or (Unix socket):
//
//	-drive driver=nbd,path=/run/ion-nbd.sock,if=virtio
package main

import (
	"flag"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/uramos89/ion_server/code/dataplane/io/nbd"
)

func main() {
	addr   := flag.String("addr", ":10809", "dirección TCP de escucha (NBD puerto estándar 10809)")
	socket := flag.String("socket", "", "si no vacío, escuchar en este socket Unix en lugar de TCP (e.g. /run/ion-nbd.sock)")
	image  := flag.String("image", "/var/lib/ion/guest.img", "ruta a la imagen de disco (qcow2 raw, cualquier formato que sea un archivo regular)")
	flag.Parse()

	f, err := os.OpenFile(*image, os.O_RDWR, 0o600)
	if err != nil {
		slog.Error("no se pudo abrir la imagen de disco", "image", *image, "err", err)
		os.Exit(1)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		slog.Error("stat de imagen fallido", "err", err)
		os.Exit(1)
	}
	diskSize := uint64(info.Size())
	slog.Info("imagen de disco abierta", "path", *image, "size_gib", diskSize>>30)

	var ln net.Listener
	if *socket != "" {
		_ = os.Remove(*socket) // clean up any previous socket if it exists
		ln, err = net.Listen("unix", *socket)
		slog.Info("NBD escuchando en socket Unix", "socket", *socket)
	} else {
		ln, err = net.Listen("tcp", *addr)
		slog.Info("NBD escuchando en TCP", "addr", *addr)
	}
	if err != nil {
		slog.Error("error abriendo listener", "err", err)
		os.Exit(1)
	}

	srv := nbd.NewServer(ln, f, diskSize)

	// Graceful shutdown on SIGTERM/SIGINT.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-sigCh
		slog.Info("señal recibida; cerrando NBD server")
		_ = srv.Close()
	}()

	if err := srv.Serve(); err != nil {
		// net.ErrClosed is normal after a Close() induced by a signal.
		slog.Info("NBD server terminado", "reason", err)
	}
}
