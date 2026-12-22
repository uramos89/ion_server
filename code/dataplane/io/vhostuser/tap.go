// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux

package vhostuser

import (
	"fmt"
	"net"
	"os"
	"syscall"
	"unsafe"
)

// TAP flags
const (
	iffTun       = 0x0001
	iffTap       = 0x0002
	iffNoPi      = 0x1000
	iffVnetHdr   = 0x4000
	tunSetIff    = 0x400454ca
	tunSetVnetHdrSz = 0x400454d8
)

type ifreq struct {
	name  [16]byte
	flags uint16
	_     [22]byte
}

// OpenTAP opens (or creates) the TAP device with the given name and returns
// an *os.File for reading/writing Ethernet frames.
// If vnetHdr is true, it enables the virtnet header (required for offloads).
func OpenTAP(name string, vnetHdr bool) (*os.File, error) {
	f, err := os.OpenFile("/dev/net/tun", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("tap: abriendo /dev/net/tun: %w", err)
	}

	req := ifreq{}
	copy(req.name[:], name)
	req.flags = iffTap | iffNoPi
	if vnetHdr {
		req.flags |= iffVnetHdr
	}

	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL,
		f.Fd(), uintptr(tunSetIff), uintptr(unsafe.Pointer(&req)))
	if errno != 0 {
		_ = f.Close()
		return nil, fmt.Errorf("tap: TUNSETIFF %s: %w", name, errno)
	}

	if vnetHdr {
		// Size of the vnet_hdr for virtio 1.0 (12 bytes).
		sz := uint32(12)
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL,
			f.Fd(), uintptr(tunSetVnetHdrSz), uintptr(unsafe.Pointer(&sz)))
		if errno != 0 {
			_ = f.Close()
			return nil, fmt.Errorf("tap: TUNSETVNETHDRSZ: %w", errno)
		}
	}
	return f, nil
}

// SetTAPUp brings the interface up (equivalent to `ip link set NAME up`).
func SetTAPUp(name string) error {
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return fmt.Errorf("tap: interfaz %q no encontrada: %w", name, err)
	}
	// Uses the network control socket for SIOCSIFFLAGS.
	sock, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, 0)
	if err != nil {
		return fmt.Errorf("tap: socket: %w", err)
	}
	defer syscall.Close(sock)

	type ifreqFlags struct {
		name  [16]byte
		flags uint16
		_     [22]byte
	}
	req := ifreqFlags{}
	copy(req.name[:], iface.Name)
	req.flags = uint16(iface.Flags) | syscall.IFF_UP

	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL,
		uintptr(sock), syscall.SIOCSIFFLAGS, uintptr(unsafe.Pointer(&req)))
	if errno != 0 {
		return fmt.Errorf("tap: SIOCSIFFLAGS: %w", errno)
	}
	return nil
}
