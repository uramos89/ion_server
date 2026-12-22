# ION Server — Implementation Plan and Roadmap

> Document for **enabling the development team**. It translates the architecture (`../arquitectura/00_ION_Server_Architecture.md`) into an executable plan by phases, with epics, de-risk sequence, team profile and exit criteria.
> Guiding principle: **de-risk the right problem first (the coherent DSM), deliver demonstrable value early, and do not build fault tolerance or ML before validating the core.**

---

## 1. Execution strategy

The architecture is a **clean-room Type II hypervisor** on modern Linux+KVM/QEMU, with a coherent DSM with an x86-TSO floor and RDMA. The biggest risk is the **viability of the DSM**, not peripheral functionality. Therefore the order of work is:

1. **DSM de-risk spike** (before committing to the roadmap) — see `14_Spike_DSM_PoC_Runbook.md`.
2. **Freedom-to-operate legal review** of patent US 10,853,119 in parallel with the spike (blocking for production, not for the internal research spike).
3. **Functional PoC** (2-4 nodes): success criteria C1-C3 of the ERS.
4. **Phase 1** (4-8 nodes): performance and availability (C4-C6, anti *false-sharing*, predictive FT).
5. **Phase 2** (8-16 nodes): locality ML, hot add/remove, replication/checkpoint.

> **Gate 0 (go/no-go decision):** if the spike does not reach a remote page latency within the RNF-01 budget and correct coherence at 2 nodes, the project is re-evaluated (including the Type I option or licensing the IP) **before** investing in the rest.

---

## 2. Epics → components → requirements map

| Epic | Component (see `11_Repository_Structure_and_Environment.md`) | RF/RNF | Phase |
|---|---|---|---|
| **E1. Coherent DSM** | `dsm/` (KVM module + Ivy/MSI protocol + distributed directory) | RF-02, RF-03, RF-04, RF-05, RNF-01, RNF-03 | PoC → F1 |
| **E2. RDMA transport** | `dsm/transport/` (verbs, QPs, two-sided + one-sided READ) | RF-02, RNF-01 | PoC |
| **E3. CPU/IPI virtualization** | `vcpu/` (aggregated vCPU, IPI/IRQ forwarding, TLB shootdown, atomics/barriers) | RF-06, RF-07, RF-08, RF-10 | PoC → F1 |
| **E4. Time synchronization** | `time/` (virtual TSC + PTP) | RF-12 | PoC |
| **E5. Presentation and bootstrap** | `boot/` (synthetic ACPI/SMBIOS, NUMA-over-fabric, cluster formation) | RF-13, RF-14, RF-15, RNF-06 | PoC |
| **E6. I/O virtualization** | `io/` (PIO/MMIO forwarding, virtio/vhost, storage+network) | RF-11 | F1 |
| **E7. Locality** | `dsm/locality/` (heuristic LaS/hypervisor-side → ML) | RF-08, RF-09, RNF-03 | PoC(heur.) → F2(ML) |
| **E8. Fault tolerance** | `ft/` (health telemetry, drain/evict, hot-spare, replication) | RF-16, RF-17, RNF-07 | hooks PoC → F1 → F2 |
| **E9. Control plane (backend+agent)** | `code/control-plane/agent/`, `code/control-plane/backend/` (Go) | RF-18, RF-22, RF-23, RF-28 | PoC |
| **E10. DSM observability** | `code/control-plane/dsm-exporter/` + Prometheus/Grafana | RF-24, RF-25, RF-29 | PoC |
| **E11. Web console** | `code/console/` (React+TS) | RF-20, RF-21, RF-30 | PoC(MVP) → F1 |
| **E12. Security** | cross-cutting (OIDC/RBAC/TLS/audit; inter-node encryption) | RF-19, RF-27 | PoC(console) → F1(inter-node) |

---

## 3. Roadmap by phases

### Phase 0 — De-risk (pre-PoC)
- **F0.1** DSM spike: 2 nodes, remote page-fault over RDMA on a modern kernel, correct coherence, p99 latency measurement. (E1, E2)
- **F0.2** Freedom-to-operate legal review (US 10,853,119). *(external to engineering)*
- **F0.3** HW lab setup (homogeneous x86-64 nodes with VT-x/EPT + RDMA NICs + dedicated InfiniBand fabric) and base CI.
- **Exit criterion (Gate 0):** correct coherence at 2 nodes + latency within RNF-01 + legal opinion → **go/no-go**.

### PoC Phase — Functional core (2-4 nodes)
- E1 (sequential per-page DSM of 4 KiB, write-invalidate Ivy/MSI, directory — centralized is acceptable at 2-4 nodes), E2, E3 (aggregated vCPU + IPI forwarding + TLB shootdown), E4 (time), E5 (aggregated presentation + bootstrap), E7 (heuristic locality), E9, E10, E11 (console MVP), E12 (console security).
- **Exit criterion:** **C1, C2, C3** of the ERS + INV-1/INV-2 (control/data plane independence).

### Phase 1 — Performance and availability (4-8 nodes)
- E1+ (sub-page granularity + twin/diff; **distributed** directory), E6 (I/O forwarding: boot + network), E8 (predictive detection + hot-spare), E12 (inter-node encryption), full console.
- **Exit criterion:** **C4** (overhead within RNF-02 for the target load), **C5** (locality rate above threshold), **C6** (survival of a node failure).

### Phase 2 — Scale and product (8-16 nodes)
- E7 (adaptive placement ML with heuristic fallback), E8+ (read-mostly replication / checkpoint — R&D), RF-16 (hot add/remove), operational hardening.
- **Exit criterion:** RNF-04 target (8-16 nodes) + product-level availability + RF-30 (templates).

---

## 4. Critical dependencies (technical order)

```mermaid
graph TD
    F01["F0.1 Spike DSM (E1+E2)"] --> POC_DSM["PoC: DSM per page"]
    F03["F0.3 Lab HW + CI"] --> F01
    POC_DSM --> VCPU["E3 vCPU + IPI/TLB forwarding"]
    VCPU --> TIME["E4 Time sync"]
    TIME --> BOOT["E5 Presentation + bootstrap"]
    BOOT --> C1["C1/C2/C3: functional aggregated guest"]
    POC_DSM --> LOC["E7 Heuristic locality"]
    C1 --> SUBP["F1: sub-page + distributed directory"]
    C1 --> IO["E6 I/O forwarding"]
    C1 --> FT["E8 predictive FT + hot-spare"]
    SUBP --> PERF["C4/C5: performance and locality"]
    FT --> AVAIL["C6: survival of failure"]
    PERF --> ML["F2: locality ML"]
    AVAIL --> REPL["F2: replication/checkpoint"]
```

---

## 5. Recommended team profile

| Role | Specialty | Phase of highest load |
|---|---|---|
| Kernel / KVM engineer(s) | MMU/EPT, KVM internals, x86 low-level, coherence debugging | E1, E3, E4 (PoC) |
| RDMA network engineer | verbs, InfiniBand/RoCE, QPs, latency tuning | E2 (PoC) |
| Distributed systems engineer | coherence protocols, distributed directory, fault tolerance | E1, E8 |
| Platform engineer (Go) | agent/backend, gRPC, Prometheus, K8s-style control plane | E9, E10 |
| Frontend (React/TS) | console, visualization, heatmap, SSE | E11 |
| SRE / lab | homogeneous HW, fabric, CI/CD, chaos | F0.3, tests |
| (External) Patent attorney | freedom-to-operate US 10,853,119 | F0.2 |

> **Scale note (reference, not a contractual estimate):** the commercial prior art (TidalScale) took years and tens of M$ and still narrowed its product to narrow workloads. Treat this project as a multi-year senior systems engineering effort; per-epic estimates should be made by the implementers after spike F0.1, not before.

---

## 6. Definition of "Done" (DoD) per epic

An epic is *Done* when: (1) it meets its associated RF with automated tests (see `13_Test_and_Acceptance_Plan.md`); (2) it exposes its telemetry in the metrics catalog (`12_API_and_Telemetry_Contracts.md`); (3) it does not violate control/data plane independence (INV-1/INV-2); (4) it documents its decisions as ADRs if it deviates from the base architecture; (5) it passes the low-level correctness review (for E1/E3: concurrency stress + cross-node TLB-shootdown without corruption).
