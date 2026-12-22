# ION Server — Initial Backlog (epics → stories)

> Enablement for development. Prioritized backlog traceable to the RF/RNF of the ERS. **Starting point** for the team to load it into their tracker (Jira/Linear/GitHub Projects) and to estimate it after spike F0.1. Priority: P0 (gate/blocking), P1 (PoC), P2 (Phase 1), P3 (Phase 2).

Acceptance criterion convention: each story is "Done" according to the DoD of `10_Implementation_Plan_and_Roadmap.md` §6 and verified by `13_Test_and_Acceptance_Plan.md`.

---

## E0 — De-risk and governance (Phase 0)

| ID | Story | Priority | RF/RNF | Acceptance |
|---|---|---|---|---|
| H0.1 | As a team, I run the 2-node DSM spike to validate coherence+latency | P0 | RF-02, RNF-01 | Gate 0 (see `14_Spike_DSM_PoC_Runbook.md`) |
| H0.2 | As an organization, I obtain a freedom-to-operate opinion on US 10,853,119 | P0 | §12.2 | Legal opinion documented |
| H0.3 | As an SRE, I set up the homogeneous lab (VT-x/EPT + RDMA + dedicated fabric + management network) | P0 | §7.2, RF-19 | Lab operational; CI connected |
| H0.4 | As a team, I fix the LTS kernel and QEMU versions and the repo structure | P0 | ADR-002 | `code/tools/versions.env` + layout `11` |

## E1 — Coherent DSM (PoC → F1 phase)

| ID | Story | Priority | RF/RNF | Acceptance |
|---|---|---|---|---|
| H1.1 | Guest access interception via EPT/NPT (TDP MMU hooks) | P1 | RF-04 | EPT violation triggers the DSM client |
| H1.2 | Ivy/MSI write-invalidate protocol per 4 KiB page with copyset | P1 | RF-02 | Correct coherence (C3) |
| H1.3 | Page migration/replication and ownership transfer | P1 | RF-03 | Multi-node app (C2) |
| H1.4 | Consistency model ≥ x86-TSO (correct atomics/barriers) | P1 | RF-10, RNF-06 | x86-TSO litmus ✓ |
| H1.5 | Distributed directory (dynamic distributed manager) | P2 | RNF-04 | Scales to 8 nodes without a central manager |
| H1.6 | False sharing detection + sub-page twin/diff | P2 | RF-05 | Measurable reduction of thrashing |
| H1.7 | Batching/merging of invalidations over RDMA | P2 | RNF-01 | Fewer round-trips per epoch |

## E2 — RDMA transport (PoC phase)

| ID | Story | Priority | RF/RNF | Acceptance |
|---|---|---|---|---|
| H2.1 | RDMA backend (verbs/QPs) two-sided + one-sided READ | P1 | RF-02, RNF-01 | Latency within RNF-01 |
| H2.2 | TCP/Soft-RoCE fallback for bootstrap/development | P1 | RF-13 | Functional (not for measuring RNF-01) |
| H2.3 | RDMA metrics (inflight, PFC/ECN if RoCE) | P2 | RF-24 | Series in Prometheus |

## E3 — CPU / IPI (PoC → F1 phase)

| ID | Story | Priority | RF/RNF | Acceptance |
|---|---|---|---|---|
| H3.1 | Aggregated vCPU presented to the guest | P1 | RF-06 | nproc = sum (C1) |
| H3.2 | Forwarding of inter-node IPIs and interrupts (software LAPIC; APICv/AVIC off inter-node) | P1 | RF-07 | Correct inter-node IPIs |
| H3.3 | Remote TLB shootdown with ACK | P1 | RF-10 | TLB coherence (C3) |
| H3.4 | vCPU mobility between nodes | P2 | RF-08 | Measurable vCPU migration |

## E4 — Time synchronization (PoC phase)

| ID | Story | Priority | RF/RNF | Acceptance |
|---|---|---|---|---|
| H4.1 | Master-anchored virtual TSC (offset/scale per node) | P1 | RF-12 | Cross-node monotonic guest clock |
| H4.2 | kvmclock propagation from the master node | P1 | RF-12 | No "clocksource tsc unstable" in normal operation |
| H4.3 | PTP (linuxptp) to align physical clocks to a common reference | P2 | RF-12 | Sub-µs PHC offset on the fabric |

## E5 — Presentation and bootstrap (PoC phase)

| ID | Story | Priority | RF/RNF | Acceptance |
|---|---|---|---|---|
| H5.1 | Synthetic ACPI/SMBIOS tables with the aggregate (MADT/SRAT/SLIT, NUMA-over-fabric) | P1 | RF-14 | free/lscpu/numactl = aggregate (C1) |
| H5.2 | Cluster formation: discovery, roles, coordinated boot | P1 | RF-13, RF-22 | Composed and booted VM |
| H5.3 | Support for unmodified Linux guests (certify 1-2 distros) | P1 | RF-15 | RHEL-like + Ubuntu boot |

## E6 — Distributed I/O (Phase 1)

| ID | Story | Priority | RF/RNF | Acceptance |
|---|---|---|---|---|
| H6.1 | PIO/MMIO forwarding to the owner node | P2 | RF-11 | Remote I/O functional |
| H6.2 | Boot storage via the owner node | P2 | RF-11 | Guest boots from remote disk |
| H6.3 | Unified network (virtio/vhost-user) | P2 | RF-11 | Network traffic via the owner node |

## E7 — Locality (heuristic PoC → F2 ML)

| ID | Story | Priority | RF/RNF | Acceptance |
|---|---|---|---|---|
| H7.1 | Heuristic locality scheduler (LaS / hypervisor side) | P1 | RF-09, RNF-03 | Measurable improvement of locality rate |
| H7.2 | Adaptive placement ML (page ⇄ vCPU) with heuristic fallback | P3 | RF-09 | A/B beats the heuristic without amplifying thrashing |

## E8 — Fault tolerance (PoC hooks → F1 → F2)

| ID | Story | Priority | RF/RNF | Acceptance |
|---|---|---|---|---|
| H8.1 | Drain/evict hooks + per-node health telemetry (MCE/EDAC, SMART, thermal) | P1 | RF-17, RF-25 | Telemetry in console; manual drain |
| H8.2 | Predictive detection + hot-spare (TidalGuard style, calibrated predictor) | P2 | RF-17 | Survival of drain (C6) |
| H8.3 | Replication of read-mostly pages | P3 | RF-03, RF-17 | Survival of replicated node death |
| H8.4 | Hot add/remove of nodes | P3 | RF-16 | Resource adjustment without restart |

## E9-E12 — Control plane, observability, console, security

| ID | Story | Priority | RF/RNF | Acceptance |
|---|---|---|---|---|
| H9.1 | Per-node agent (Go): /metrics + lifecycle gRPC | P1 | RF-28, RF-22 | Inventory and commands |
| H9.2 | Backend (Go): internal gRPC + REST/SSE gateway | P1 | RF-28 | API `12` operational |
| H10.1 | DSM metrics exporter (`ion_*` catalog) | P1 | RF-24 | Locality rate, p99, heatmap |
| H10.2 | Prometheus+Grafana+OTel integrated; remote_write to VictoriaMetrics | P2 | RF-24, RF-29 | Dashboards + retention |
| H10.3 | Alerting engine (node down, thrashing, latency, exhaustion) | P2 | RF-25 | Alerts with history |
| H11.1 | MVP console: unified resource view + guest lifecycle | P1 | RF-20, RF-21, RF-23 | Flow C7 |
| H11.2 | Visual topology + pages/vCPU heat map | P2 | RF-21, RF-24 | Real-time render (SSE) |
| H11.3 | Templates/profiles of aggregated machine | P3 | RF-30 | Reusable composition |
| H12.1 | OIDC + RBAC + TLS + audit logging (console) | P1 | RF-27 | Actions authorized and audited |
| H12.2 | Encryption of inter-node traffic + node authentication on join | P2 | RF-19 | Datapath traffic encrypted |

---

### Quick reverse traceability (Must RF → story)
RF-01→H1.3/H5.1 · RF-02→H1.2/H2.1 · RF-03→H1.3 · RF-04→H1.1 · RF-06→H3.1 · RF-07→H3.2 · RF-10→H1.4/H3.3 · RF-12→H4.1/H4.2 · RF-13→H5.2 · RF-14→H5.1 · RF-15→H5.3 · RF-18→H9.1/H9.2 · RF-20→H11.1 · RF-21→H11.1/H11.2 · RF-22→H9.1 · RF-23→H11.1 · RF-24→H10.1 · RF-27→H12.1.
