// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 ION Server authors

// Command ion-vm arranca QEMU con el pool de recursos agregado de ION Server.
//
// Consulta al backend (RF-21) para obtener el total de vCPUs y RAM de todos
// los nodos, construye la topología NUMA por nodo y lanza QEMU-KVM con esos
// parámetros. Maneja SIGTERM de forma grácil terminando el proceso QEMU hijo.
//
// Uso mínimo:
//
//	ion-vm -backend http://127.0.0.1:9090
//
// Flags adicionales:
//
//	-image       ruta a la imagen de disco del huésped (default /var/lib/ion/guest.img)
//	-vnc         display VNC (default :0)
//	-serial      rediección de serie (default stdio)
//	-token       Bearer token de autenticación del backend (o $ION_BACKEND_TOKEN)
//	-ept-handler cuando true, exporta ION_EPT_NODES al entorno de QEMU para que
//	             el handler EPT sepa qué nodos están mapeados como remotos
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

// aggregateView espeja ionv1.AggregateView: solo los campos que ion-vm necesita.
// No importamos el paquete interno para mantener el binario libre de dependencias
// del plano de control; el contrato JSON es estable (RF-28).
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

	// Resolver token: flag > env.
	tok := *token
	if tok == "" {
		tok = os.Getenv("ION_BACKEND_TOKEN")
	}

	// --- Obtener recursos agregados del backend ---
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

	// --- Calcular topología vCPU ---
	topo := ComputeTopology(view.PerNode)
	slog.Info("topología vCPU calculada",
		"smp", topo.SMPArg(),
		"sockets", topo.Sockets,
		"cores_per_socket", topo.CoresPerSocket,
		"threads", topo.Threads,
	)

	// --- Construir comando QEMU ---
	args := buildQEMUArgs(topo, view, *image, *vnc, *serial, *nbdAddr)
	slog.Info("lanzando QEMU", "args", args)

	cmd := exec.Command("qemu-system-x86_64", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Propagar el entorno actual al proceso hijo y, si -ept-handler está activo,
	// añadir ION_EPT_NODES con los IDs de los nodos remotos (todos excepto el 0).
	cmd.Env = os.Environ()
	if *eptHandler && len(view.PerNode) > 1 {
		var remoteIDs []string
		for i, n := range view.PerNode {
			if i == 0 {
				continue // nodo 0 es local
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

	// --- Gestión grácil de SIGTERM / SIGINT ---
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
		// Dar 10 s para que QEMU haga clean shutdown; si no, SIGKILL.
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

// fetchAggregate consulta GET /api/v1/guest/aggregate y decodifica AggregateView.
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

// buildQEMUArgs construye la lista de argumentos para qemu-system-x86_64.
//
// Topología de CPU:
//
//	-machine q35,accel=kvm,kernel-irqchip=split
//	-cpu host,+x2apic
//	-smp cpus=N,maxcpus=N,sockets=S,cores=C,threads=T
//	-m MiB
//
// Por cada nodo físico se añade una región de memoria NUMA:
//
//	-object memory-backend-file,id=ramN,size=SiB,mem-path=/dev/shm/ion-nodeN,share=on
//	-numa node,nodeid=N,memdev=ramN
//
// También se pasan -acpitable para MADT/SRAT/SLIT generados externamente por
// ion-acpi, y los flags de dispositivos mínimos para arranque.
func buildQEMUArgs(topo Topology, view aggregateView, image, vnc, serial, nbdAddr string) []string {
	ramMiB := view.RAMTotal / (1024 * 1024)
	if ramMiB == 0 {
		ramMiB = 512 // fallback conservador
	}

	args := []string{
		// Habilitación de KVM.
		"-enable-kvm",
		// Tipo de máquina: Q35 + KVM con split IRQCHIP (necesario para x2APIC
		// con múltiples nodos NUMA y el modelo de interrupciones distribuido).
		"-machine", "q35,accel=kvm,kernel-irqchip=split",
		// CPU: exponer el modelo del host más x2APIC para el espacio de APIC
		// extendido que necesita una topología con muchos núcleos.
		"-cpu", "host,+x2apic",
		// Topología SMP agregada.
		"-smp", topo.SMPArg(),
		// Memoria total en MiB.
		"-m", fmt.Sprintf("%d", ramMiB),
	}

	// Regiones de memoria NUMA por nodo físico.
	// La región local (nodo 0, primary) se mapa vía /dev/shm (acceso directo);
	// los nodos remotos (workers) también usan /dev/shm porque ion_ept los
	// registra como regiones de fetch remoto; los tamaños son los que reportó
	// el backend para cada nodo.
	nodes := view.PerNode
	if len(nodes) == 0 {
		// Si el backend no desglosa por nodo, creamos un único nodo NUMA con
		// toda la RAM (modo de degradación controlada).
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

	// Distancias NUMA (SLIT): si hay más de un nodo se pasan distancias
	// asimétricas (local=10, remoto=40 como aproximación Ethernet 25GbE).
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

	// Tablas ACPI generadas por ion-acpi (MADT, SRAT, SLIT).
	// ion-acpi escribe los binarios antes de que se llame a ion-vm;
	// si no existen, QEMU usa su propia ACPI (degradación aceptable en PoC).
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

	// Imagen de disco del huésped. Si --nbd-addr se especifica el disco
	// se sirve desde el nodo dueño vía NBD (US-061).
	if nbdAddr != "" {
		if host, port, err := net.SplitHostPort(nbdAddr); err == nil {
			args = append(args, "-drive",
				fmt.Sprintf("driver=nbd,host=%s,port=%s,if=virtio,cache=none", host, port))
		} else {
			// Tratar como socket Unix
			args = append(args, "-drive",
				fmt.Sprintf("driver=nbd,path=%s,if=virtio,cache=none", nbdAddr))
		}
	} else {
		args = append(args,
			"-drive", fmt.Sprintf("file=%s,format=qcow2,if=virtio,cache=none", image),
		)
	}

	// VirtIO-Net: TAP por interfaz simplificado (PoC: la red se configura
	// en el setup script; aquí solo cableamos el modelo de dispositivo).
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

	// Puerto serie.
	if serial != "" {
		args = append(args, "-serial", serial)
	}

	// QMP para control en caliente (socket Unix).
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
