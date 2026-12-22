# ION Server — Repository Structure and Development Environment

> Development enablement: proposed monorepo layout, build system, development environment, hardware lab and CI/CD. **Proposal** — the team may adjust names, but the separation **data plane / control plane / presentation** and the isolation of low-level code are invariants of the architecture.

---

## 1. Monorepo layout

```
ION_Server/
├── README.md
├── docs/               # (the actual folder is named docs/, not docs/)
│   ├── arquitectura/            # 00 architecture, 01 audit, 02 dossier, 03 complementary research
│   ├── desarrollo/              # 10 plan, 11 repo, 12 API, 13 tests, 14 spike, 15 backlog, 16-18
│   └── pmo/                     # Scrum+SDD+ISO governance (constitution, specs, backlog, release plan)
│
├── code/dataplane/                   # DATA PLANE — never depends on the control plane
│   ├── dsm/                     # E1: coherent DSM
│   │   ├── protocol/            #   Ivy/MSI: states, copyset, messages (REQ_READ/WRITE/INVALIDATE)
│   │   ├── directory/           #   distributed directory (dynamic distributed manager)
│   │   ├── transport/           # E2: RDMA backend (verbs/QPs) + bootstrap TCP fallback
│   │   ├── falsesharing/        #   F1: detection + sub-page twin/diff
│   │   └── locality/            # E7: locality scheduler (heuristic → ML)
│   ├── vcpu/                    # E3: aggregated vCPU, IPI/IRQ forwarding, TLB shootdown, atomics/barriers
│   ├── time/                    # E4: virtual TSC + PTP
│   ├── io/                      # E6: PIO/MMIO forwarding, virtio/vhost
│   ├── boot/                    # E5: synthetic ACPI/SMBIOS, NUMA-over-fabric, cluster formation
│   ├── ft/                      # E8: health telemetry, drain/evict, hot-spare, replication
│   ├── kmod/                    # kernel module(s) (KVM extension) — clean-room
│   └── qemu/                    # fork/patches of modern QEMU (submodule or patch overlay)
│
├── code/control-plane/              # CONTROL PLANE (Go) — segregated management network
│   ├── agent/                   # E9: per-node agent (static binary): /metrics + gRPC
│   ├── backend/                 # E9: backend (internal gRPC + REST/SSE gateway)
│   ├── dsm-exporter/            # E10: DSM metrics exporter (Prometheus)
│   └── proto/                   # protobuf contracts (API source of truth)
│
├── code/console/                    # PRESENTATION — React + TypeScript (E11)
│   ├── src/
│   └── ...
│
├── code/deploy/                     # lab and stack deployment
│   ├── lab/                     # node inventory, fabric, networks (datapath vs management)
│   ├── observability/           # Prometheus + Grafana + VictoriaMetrics + OTel Collector
│   └── identity/                # IdP OIDC (Keycloak/Dex)
│
├── code/test/                       # see 13_Plan_de_Pruebas
│   ├── correctness/             # coherence stress, atomics, TLB shootdown
│   ├── perf/                    # DSM latency microbenchmarks, target workloads
│   ├── chaos/                   # fault injection, node failure
│   └── e2e/                     # criteria C1–C7 + INV
│
└── code/tools/                      # build, lint, proto generation scripts
```

> **Actual state of the tree (2026-06):** this layout is the TARGET. Today the following are
> implemented: `code/control-plane/{agent,backend,dsm-exporter,proto}`,
> `code/internal/serve/`, the in-memory simulation `code/dataplane/dsm/sim/`
> and the **real distributed DSM** `code/dataplane/dsm/{protocol,transport,directory,falsesharing,locality}`
> + `dsm.go` (pluggable TCP/Mem transport; Ivy/MSI coherence with a home-based directory;
> false sharing detection RF-05; LaS locality scheduler RF-08/09).
> The rest remains a **placeholder** (skeleton): the rest of the datapath
> (`vcpu,time,io,boot,ft,kmod,qemu`), `console/`, `deploy/` and `test/*`,
> enabled after Gate 0. See
> `docs/development/18_Development_Report.md`.

> **About `code/dataplane/qemu/` and `code/dataplane/kmod/`:** clean-room decision (ADR-002). Do NOT copy `ivy.c`/`Linux-DSM` from GiantVM; keep the QEMU patches as a versioned overlay against a specific upstream QEMU tag to ease rebases. The kernel module is developed against a pinned LTS kernel.

---

## 2. Build system per subsystem

| Subsystem | Language/tool | Notes |
|---|---|---|
| `code/dataplane/kmod/` | C, `make` + headers of the pinned kernel (DKMS for packaging) | Compile against a fixed LTS kernel; CI with that exact kernel |
| `code/dataplane/qemu/` | C, QEMU build system (`configure`/`meson`) | Patch overlay on an upstream tag; patch application script in `code/tools/` |
| `code/control-plane/*` | Go (modules), `go build` → static binaries | `CGO_ENABLED=0` except for RDMA verbs in the agent if applicable |
| `code/control-plane/proto/` | Protocol Buffers, `protoc` + `buf` | Generates Go and TS stubs; versioned contract |
| `code/console/` | TypeScript, Vite/Node, `npm`/`pnpm` | Consumes REST+SSE; generates types from proto |
| `code/deploy/` | YAML/IaC (compose or K8s for the observability stack) | The observability stack does NOT run on the datapath nodes |

---

## 3. Development environment

- **Reproducibility:** kernel and QEMU **pinned** to exact versions; document in `code/tools/versions.env`. The success of the clean-room effort depends on a stable target.
- **Development without RDMA hardware:** `transport/` must offer a **bootstrap TCP/IP backend** (slower) and support for **Soft-RoCE (rxe)** / **SoftiWARP (siw)** to develop verbs without a physical RDMA NIC. The production data path is always real RDMA (ADR-005).
- **Nested virtualization for early testing:** part of E3/E5 can be iterated in nested VMs (nested virt) before touching the physical lab; the real DSM (E1/E2) requires the lab due to latency.

---

## 4. Hardware lab (hard requirement)

| Resource | Requirement | Source / RF |
|---|---|---|
| Nodes | ≥2 (PoC), homogeneous x86-64 with **VT-x+EPT** (or AMD-V+NPT) | §7.2, RF-04/RF-06 |
| RAM per node | Enough so that the sum exceeds one node (validate C2) | RF-01, C2 |
| NIC | Homogeneous RDMA, same vendor/generation (**InfiniBand** HDR/NDR in PoC) | ADR-005, §7.2 |
| Fabric | **Dedicated/segregated** InfiniBand, separate from general traffic | §7.2 |
| Management network | **Separate** from the RDMA fabric (control plane) | RF-19, §2.4-g |
| *Spare* node | 1 hot standby (from F1) | RF-17 |

---

## 5. CI/CD

1. **Lint + build** of all subsystems on every PR (includes compiling `kmod`/`qemu` against the pinned versions).
2. **Correctness tests** (`code/test/correctness/`) on runners with nested virtualization or Soft-RoCE for what does not require the fabric.
3. **Physical lab tests** (`code/test/perf`, `code/test/chaos`, `code/test/e2e`) on a *runner* connected to the lab: nightly or per release candidate (not per PR, due to cost).
4. **Verified proto generation** (Go/TS stubs must be up to date with `proto/`).
5. **Coherence gate:** no change to `code/dataplane/dsm` or `code/dataplane/vcpu` is merged without passing the coherence stress test (criterion C3).

---

## 6. Conventions

- **Language:** documentation in English; code identifiers and commit messages in technical English (industry standard) unless the team decides otherwise.
- **Each deviation from the base architecture** is recorded as a new ADR in `docs/architecture/`.
- **The data plane does not import control-plane packages** (dependency rule verifiable in CI): it guarantees INV-1.
