// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

//go:build linux

package agent

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// discoverHost reads the node's real hardware from /proc (Linux).
func discoverHost() HostInfo {
	h := HostInfo{Cores: uint32(runtime.NumCPU()), NIC: "ethernet", Discovered: true}

	if f, err := os.Open("/proc/cpuinfo"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := sc.Text()
			if h.CPUModel == "" && strings.HasPrefix(line, "model name") {
				if i := strings.IndexByte(line, ':'); i >= 0 {
					h.CPUModel = strings.TrimSpace(line[i+1:])
				}
			}
			if !h.VirtExt && strings.HasPrefix(line, "flags") {
				if strings.Contains(line, " vmx") || strings.Contains(line, " svm") {
					h.VirtExt = true // Intel VT-x (vmx) or AMD-V (svm)
				}
			}
		}
		f.Close()
	} else {
		h.Discovered = false
	}

	if mt, err := memTotalBytes(); err == nil {
		h.RAMBytes = mt
	} else {
		h.Discovered = false
	}

	if h.CPUModel == "" {
		h.CPUModel = "unknown-x86_64"
		h.Discovered = false
	}
	return h
}

func memTotalBytes() (uint64, error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[0] == "MemTotal:" {
			kb, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil {
				return 0, err
			}
			return kb * 1024, nil // /proc/meminfo reports kB
		}
	}
	return 0, os.ErrNotExist
}
