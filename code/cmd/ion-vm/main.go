// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command ion-vm starts QEMU with the aggregated resource pool of ION Server.
//
// It queries the backend (RF-21) to obtain the total vCPUs and RAM of all nodes,
// builds the per-node NUMA topology and launches QEMU-KVM with those parameters.
// It handles SIGTERM gracefully by terminating the child QEMU process.
//
// Minimal usage:
//
//	ion-vm -backend http://127.0.0.1:9090
//
// Additional flags:
//
//	-image       path to the guest disk image (default /var/lib/ion/guest.img)
//	-vnc         VNC display (default :0)
//	-serial      serial redirection (default stdio)
//	-token       Bearer authentication token for the backend (or $ION_BACKEND_TOKEN)
//	-ept-handler when true, exports ION_EPT_NODES to the QEMU environment so that
//	             the EPT handler knows which nodes are mapped as remote
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// aggregateView mirrors ionv1.AggregateView: only the fields ion-vm needs.
// We do not import the internal package so that the binary stays free of
// control-plane dependencies; the JSON contract is stable (RF-28).
type aggregateView struct {
	TotalVCPUs uint32          `json:"total_vcpus"`
	RAMTotal   uint64          `json:"ram_total"`
	PerNode    []nodeContrib   `json:"per_node"`
}

type nodeContrib struct {
	NodeID   string `json:"node_id"`
	VCPUs    uint32 `json:"vcpus"`
	RAMBytes uint64 `json:"ram_bytes"`
	Role     string `json:"role"`
}

func main() {
	backend    := flag.String("backend", "http://127.0.0.1:9090", "URL base del backend ION")
	image      := flag.String("image",   "/var/lib/ion/guest.img", "imagen de disco del huésped")
	vnc        := flag.String("vnc",     ":0",   "display VNC (vacío para desactivar)")
	serial     := flag.String("serial",  "stdio", "redirección de puerto serie")
	token      := flag.String("token",   "",     "Bearer token para el backend (o $ION_BACKEND_TOKEN)")
	eptHandler := flag.Bool("ept-handler", false, "exportar ION_EPT_NODES al entorno de QEMU")
	nbdAddr   := flag.String("nbd-addr", "", "host:port del servidor NBD (US-061); si vacío usa imagen local")
	flag.Parse()

	// Resolve token: flag > env.
	tok := *token
	if tok == "" {
		tok = os.Getenv("ION_BACKEND_TOKEN")
	}

	// --- Fetch aggregated resources from the backend ---
	view, err := fetchAggregate(*backend, tok)
	if err != nil {
		slog.Error("no se pudo obtener el agregado del backend", "err", err)
		os.Exit(1)
	}
	slog.Info("recursos agregados obtenidos del backend",
		"total_vcpus", view.TotalVCPUs,
		"ram_total_gib", view.RAMTotal>>30,
		"nodes", len(view.PerNode),
	)

	if view.TotalVCPUs == 0 {
		slog.Error("el backend reportó 0 vCPUs; imposible lanzar QEMU")
		os.Exit(1)
	}

	// --- Compute vCPU topology ---
	topo := ComputeTopology(view.PerNode)
	slog.Info("topología vCPU calculada",
		"smp", topo.SMPArg(),
		"sockets", topo.Sockets,
		"cores_per_socket", topo.CoresPerSocket,
		"threads", topo.Threads,
	)

	// --- Build QEMU command ---
	args := buildQEMUArgs(topo, view, *image, *vnc, *serial, *nbdAddr)
	slog.Info("lanzando QEMU", "args", args)

	cmd := exec.Command("qemu-system-x86_64", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Propagate the current environment to the child process and, if -ept-handler
	// is active, add ION_EPT_NODES with the IDs of the remote nodes (all except 0).
	cmd.Env = os.Environ()
	if *eptHandler && len(view.PerNode) > 1 {
		var remoteIDs []string
		for i, n := range view.PerNode {
			if i == 0 {
				continue // node 0 is local
			}
			remoteIDs = append(remoteIDs, n.NodeID)
		}
		cmd.Env = append(cmd.Env, "ION_EPT_NODES="+strings.Join(remoteIDs, ","))
		slog.Info("ION_EPT_NODES configurado para el handler EPT",
			"remote_nodes", remoteIDs)
	}

	if err := cmd.Start(); err != nil {
		slog.Error("error arrancando QEMU", "err", err)
		os.Exit(1)
	}
	slog.Info("QEMU iniciado", "pid", cmd.Process.Pid)

	// --- Graceful handling of SIGTERM / SIGINT ---
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case sig := <-sigCh:
		slog.Info("señal recibida; enviando SIGTERM a QEMU", "signal", sig)
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			slog.Warn("error enviando SIGTERM a QEMU", "err", err)
		}
		// Give QEMU 10 s to shut down cleanly; otherwise, SIGKILL.
		select {
		case err := <-done:
			logQEMUExit(err)
		case <-time.After(10 * time.Second):
			slog.Warn("QEMU no terminó en 10 s; enviando SIGKILL")
			_ = cmd.Process.Kill()
			logQEMUExit(<-done)
		}
	case err := <-done:
		logQEMUExit(err)
	}
}

// fetchAggregate queries GET /api/v1/guest/aggregate and decodes AggregateView.
func fetchAggregate(backendURL, token string) (aggregateView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		backendURL+"/api/v1/guest/aggregate", nil)
	if err != nil {
		return aggregateView{}, fmt.Errorf("construyendo request: %w", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return aggregateView{}, fmt.Errorf("GET aggregate: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return aggregateView{}, fmt.Errorf("backend devolvió status %d", resp.StatusCode)
	}

	var view aggregateView
	if err := json.NewDecoder(resp.Body).Decode(&view); err != nil {
		return aggregateView{}, fmt.Errorf("decodificando AggregateView: %w", err)
	}
	return view, nil
}

// buildQEMUArgs builds the argument list for qemu-system-x86_64.
//
// CPU topology:
//
//	-machine q35,accel=kvm,kernel-irqchip=split
//	-cpu host,+x2apic
//	-smp cpus=N,maxcpus=N,sockets=S,cores=C,threads=T
//	-m MiB
//
// For each physical node, a NUMA memory region is added:
//
//	-object memory-backend-file,id=ramN,size=SiB,mem-path=/dev/shm/ion-nodeN,share=on
//	-numa node,nodeid=N,memdev=ramN
//
// The -acpitable options for MADT/SRAT/SLIT generated externally by ion-acpi are
// also passed, along with the minimal device flags needed for boot.
func buildQEMUArgs(topo Topology, view aggregateView, image, vnc, serial, nbdAddr string) []string {
	ramMiB := view.RAMTotal / (1024 * 1024)
	if ramMiB == 0 {
		ramMiB = 512 // conservative fallback
	}

	args := []string{
		// Enable KVM.
		"-enable-kvm",
		// Machine type: Q35 + KVM with split IRQCHIP (required for x2APIC with
		// multiple NUMA nodes and the distributed interrupt model).
		"-machine", "q35,accel=kvm,kernel-irqchip=split",
		// CPU: expose the host model plus x2APIC for the extended APIC space that
		// a topology with many cores requires.
		"-cpu", "host,+x2apic",
		// Aggregated SMP topology.
		"-smp", topo.SMPArg(),
		// Total memory in MiB.
		"-m", fmt.Sprintf("%d", ramMiB),
	}

	// NUMA memory regions per physical node.
	// The local region (node 0, primary) is mapped via /dev/shm (direct access);
	// remote nodes (workers) also use /dev/shm because ion_ept registers them as
	// remote fetch regions; the sizes are those reported by the backend for each node.
	nodes := view.PerNode
	if len(nodes) == 0 {
		// If the backend does not break the data down by node, we create a single
		// NUMA node with all the RAM (controlled degradation mode).
		nodes = []nodeContrib{{
			NodeID:   "node0",
			VCPUs:    view.TotalVCPUs,
			RAMBytes: view.RAMTotal,
			Role:     "primary",
		}}
	}

	// Pre-compute per-node MiB sizes.
	// Nodes 1..N-1 use the size reported by the backend (rounded to MiB).
	// Node 0 (primary / local) absorbs the remainder so that the sum exactly
	// equals ramMiB, avoiding the 1 MiB rounding error that caused QEMU to
	// refuse: "sum of memory regions does not equal -m size".
	nodeSizesMiB := make([]uint64, len(nodes))
	var sumRemotesMiB uint64
	for i, n := range nodes {
		if i == 0 {
			continue // handled below
		}
		sz := n.RAMBytes / (1024 * 1024)
		if sz == 0 {
			sz = ramMiB / uint64(len(nodes))
		}
		nodeSizesMiB[i] = sz
		sumRemotesMiB += sz
	}
	// Node 0 gets exactly what is left over.
	if ramMiB > sumRemotesMiB {
		nodeSizesMiB[0] = ramMiB - sumRemotesMiB
	} else {
		// Fallback: give node 0 at least the backend-reported share.
		nodeSizesMiB[0] = nodes[0].RAMBytes / (1024 * 1024)
		if nodeSizesMiB[0] == 0 {
			nodeSizesMiB[0] = ramMiB / uint64(len(nodes))
		}
	}
	slog.Info("NUMA memory allocation",
		"total_mib", ramMiB,
		"node0_mib", nodeSizesMiB[0],
		"sum_remotes_mib", sumRemotesMiB,
	)

	for i, n := range nodes {
		nodeRAMMiB := nodeSizesMiB[i]
		memID := fmt.Sprintf("ram%d", i)
		memPath := fmt.Sprintf("/dev/shm/ion-node%d", i)

		// All nodes use memory-backend-file on /dev/shm:
		//   - Node 0: local EPT-mapped region (direct access).
		//   - Nodes 1+: remote EPT-mapped regions; the EPT handler intercepts
		//     page faults and fetches pages from the owning remote node.
		// share=on is required so ion_ept can register the region.
		args = append(args,
			"-object",
			fmt.Sprintf("memory-backend-file,id=%s,size=%dM,mem-path=%s,share=on",
				memID, nodeRAMMiB, memPath),
		)

		// NUMA node associated with the memory region.
		// vCPU ranges are computed by ComputeTopology.
		numaArg := fmt.Sprintf("node,nodeid=%d,memdev=%s", i, memID)
		if cpuRange := topo.NumaCPURange(i); cpuRange != "" {
			numaArg += "," + cpuRange
		}
		_ = n // NodeID used in logs only; QEMU does not receive the name.
		args = append(args, "-numa", numaArg)
	}

	// NUMA distances (SLIT): if there is more than one node, asymmetric distances
	// are passed (local=10, remote=40 as an approximation of 25GbE Ethernet).
	if len(nodes) > 1 {
		for i := range nodes {
			for j := range nodes {
				dist := 40
				if i == j {
					dist = 10
				}
				args = append(args,
					"-numa",
					fmt.Sprintf("dist,src=%d,dst=%d,val=%d", i, j, dist),
				)
			}
		}
	}

	// ACPI tables generated by ion-acpi (MADT, SRAT, SLIT).
	// ion-acpi writes the binaries before ion-vm is called; if they do not exist,
	// QEMU uses its own ACPI (acceptable degradation in the PoC).
	acpiFiles := []string{
		"/var/lib/ion/acpi/madt.bin",
		"/var/lib/ion/acpi/srat.bin",
		"/var/lib/ion/acpi/slit.bin",
	}
	for _, f := range acpiFiles {
		if _, err := os.Stat(f); err == nil {
			args = append(args, "-acpitable", "file="+f)
		} else {
			slog.Warn("tabla ACPI no encontrada; QEMU usará la suya", "file", f)
		}
	}

	// Guest disk image. If --nbd-addr is specified, the disk is served from the
	// owning node via NBD (US-061).
	if nbdAddr != "" {
		if host, port, err := net.SplitHostPort(nbdAddr); err == nil {
			args = append(args, "-drive",
				fmt.Sprintf("driver=nbd,host=%s,port=%s,if=virtio,cache=none", host, port))
		} else {
			// Treat as a Unix socket
			args = append(args, "-drive",
				fmt.Sprintf("driver=nbd,path=%s,if=virtio,cache=none", nbdAddr))
		}
	} else {
		args = append(args,
			"-drive", fmt.Sprintf("file=%s,format=qcow2,if=virtio,cache=none", image),
		)
	}

	// VirtIO-Net: simplified per-interface TAP (PoC: networking is configured in
	// the setup script; here we only wire the device model).
	args = append(args,
		"-netdev", "tap,id=net0,ifname=ion-vm0,script=no,downscript=no",
		"-device", "virtio-net-pci,netdev=net0",
	)

	// VNC.
	if vnc != "" {
		args = append(args, "-vnc", vnc)
	} else {
		args = append(args, "-nographic")
	}

	// Serial port.
	if serial != "" {
		args = append(args, "-serial", serial)
	}

	// QMP for hot control (Unix socket).
	args = append(args,
		"-qmp", "unix:/var/run/ion-vm.sock,server=on,wait=off",
	)

	return args
}

func logQEMUExit(err error) {
	if err != nil {
		slog.Error("QEMU terminó con error", "err", err)
	} else {
		slog.Info("QEMU terminó correctamente")
	}
}
