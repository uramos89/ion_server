// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux && amd64

// Command ion-page-server is the ION Server TCP page server daemon.
//
// It runs on each remote NUMA node (lab-node-1, lab-node-2) and serves 4 KiB
// pages to the EPT handler daemon (ion-ept-handler) running on lab-node-0.
//
// On startup it ensures the backing /dev/shm file exists as a 4 GiB sparse
// file, then listens for TCP connections from lab-node-0 and services read/write
// page requests using the ION page-server wire protocol (4-byte LE length +
// JSON body).
//
// Usage:
//
//	ion-page-server -addr :9096 -mem /dev/shm/ion-node1
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/uramos89/ion_server/codigo/dataplane/pageserver"
)

// nodeMemSize is the size of each NUMA node's backing file: 4 GiB.
const nodeMemSize = 4 * 1024 * 1024 * 1024

func main() {
	addr := flag.String("addr", ":9096", "TCP listen address")
	mem  := flag.String("mem", "/dev/shm/ion-node0", "path to node backing file in /dev/shm")
	flag.Parse()

	// Ensure the backing file exists as a 4 GiB sparse file.
	if err := ensureSparseFile(*mem, nodeMemSize); err != nil {
		slog.Error("failed to create backing file", "path", *mem, "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(),
		syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	slog.Info("ion-page-server starting", "addr", *addr, "mem", *mem)

	srv := pageserver.NewServer(*addr, *mem)
	if err := srv.ListenAndServe(ctx); err != nil {
		slog.Error("ListenAndServe failed", "err", err)
		os.Exit(1)
	}

	slog.Info("ion-page-server exiting")
}

// ensureSparseFile creates a sparse file at path of size bytes if it does not
// already exist.  Uses Truncate (which punches a hole on Linux tmpfs) so the
// file occupies no physical pages until they are written.
//
// If the file already exists and is at least size bytes, it is left untouched.
func ensureSparseFile(path string, size int64) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return fmt.Errorf("open/create %s: %w", path, err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}

	if info.Size() >= size {
		slog.Info("backing file already exists", "path", path, "size", info.Size())
		return nil
	}

	// Extend to the target size; on Linux tmpfs this is a sparse extension.
	if err := f.Truncate(size); err != nil {
		return fmt.Errorf("truncate %s to %d: %w", path, size, err)
	}

	slog.Info("created sparse backing file",
		"path", path,
		"size_gib", size>>30,
	)
	return nil
}
