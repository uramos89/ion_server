# ION Server — Test and Acceptance Plan

> Development enablement. Details **how each criterion** of the ERS (C1-C7), low-level correctness, performance, chaos and plane independence is verified. Complements SECTION 6 of `../arquitectura/00_ION_Server_Architecture.md`.
> **Golden rule:** the acceptance suite runs after every delivery; the *coherence gate* (correctness) is blocking for any merge into `code/dataplane/dsm` or `code/dataplane/vcpu`.

---

## 1. Test levels

| Level | Location | Where it runs | Frequency |
|---|---|---|---|
| Unit / component | alongside the code | CI (normal runner) | every PR |
| Coherence correctness | `code/test/correctness/` | nested virt. / Soft-RoCE or lab | every PR (gate) + nightly in lab |
| Performance | `code/test/perf/` | **physical lab** (real RDMA) | nightly / release candidate |
| Chaos / fault tolerance | `code/test/chaos/` | **physical lab** | release candidate |
| End-to-end (C1-C7) | `code/test/e2e/` | **physical lab** | release candidate |

---

## 2. Acceptance matrix (ERS criteria)

### C1 — Aggregated boot (RF-14) · *PoC Phase*
- **Procedure:** boot the unmodified Linux guest over ≥2 nodes; run inside: `nproc`, `lscpu`, `free -h`, `cat /proc/meminfo`, `cat /proc/cpuinfo`, `numactl --hardware`.
- **Success:** reported vCPUs = sum of contributed cores; total RAM = sum (minus overhead) of contributed RAM; `numactl` shows the nodes as NUMA domains.
- **Evidence:** output captures + `ion_agg_vcpus`/`ion_agg_ram_bytes` metric matching the inventory.

### C2 — Multi-node monolithic app (RF-01/RF-03) · *PoC Phase*
- **Procedure:** run a process that allocates and touches more RAM than a single node has (e.g. `> RAM_node`), with sequential and random patterns.
- **Success:** it finishes without error, consuming memory from several nodes; remote migrations/fetches are observed in `ion_dsm_*`.

### C3 — Coherence under concurrency (RF-02/RF-10) · *PoC Phase* — **GATE**
- **Procedure:** concurrent cross-node *stress* with: shared atomic counters (LOCK/CAS), spinlocks, barriers, producer-consumer; x86-TSO *litmus tests*; load that forces TLB shootdowns between nodes.
- **Success:** **zero corruption**; the invariants of the litmus tests hold (no x86-TSO-forbidden reorderings are observed); no *deadlocks*.
- **Note:** this is the criterion that validates ADR-003 (x86-TSO floor). Its failure blocks phase progress.

### C4 — Overhead vs. bare-metal (RNF-02) · *Phase 1*
- **Procedure:** run the **concrete target workload(s)** (to be defined with the client, §12.9) on ION Server vs. on an equivalent physical machine; measure execution time / throughput.
- **Success:** degradation within the RNF-02 budget defined **per workload** (not universal).
- **Accompany with** remote page latency microbenchmarks (p99) via `ion_dsm_remote_latency_seconds`.

### C5 — Locality rate (RNF-03) · *Phase 1*
- **Procedure:** during C4, measure the locality hit rate and the page/vCPU heat map.
- **Success:** locality rate above the threshold defined under the target workload; the locality scheduler (RF-09) improves it in a measurable way (A/B with/without the scheduler).

### C6 — Node failure survival (RF-17) · *Phase 1*
- **Procedure:** *fault injection*: mark a non-essential node as at risk (synthetic ECC/thermal telemetry), trigger drain and hot-swap to a *spare*; then simulate the abrupt death of a replicated node.
- **Success:** the guest survives the planned drain; (with replication, Phase 2) it survives the death of a node whose pages were replicated.

### C7 — Operation from the console (RF-20/21/24) · *PoC Phase (MVP) → Phase 1*
- **Procedure:** from the web console, without per-node CLI: discover/register nodes, compose the aggregated machine, start the guest, view unified resources + locality rate in real time, view topology and heat map.
- **Success:** the operator completes the end-to-end flow solely from the console.

---

## 3. Plane independence invariants (§2.4-g)

### INV-1 — Control plane failure does NOT affect the guest
- **Procedure:** during a stable run, **kill** backend + console + Prometheus + (one) agent.
- **Success:** `nproc`/`free`/the guest application remain intact; the DSM is not interrupted. When the control plane is restarted, observability recovers (with a *gap* in metrics).

### INV-2 — Failure of one agent only degrades its observability
- **Procedure:** kill a node agent.
- **Success:** only that node's telemetry is lost (gap); DSM and the other nodes remain intact.

### INV-3 — Code dependency rule
- **Procedure:** static analysis in CI: `code/dataplane/*` does not import packages from `code/control-plane/*`.
- **Success:** no violations.

---

## 4. Tests specific to critical subsystems

| Subsystem | Key test | Source of risk |
|---|---|---|
| DSM (E1) | x86-TSO litmus tests + hot-page stress; thrashing measurement with/without anti-false-sharing | DSM = bottleneck; atomic correctness |
| Time (E4) | Verify the guest's monotonic clock with vCPUs on different nodes; detection of "TSC unstable"/clock backwards; stable `clocksource` | kvm-clock assumes a single host with a synchronized TSC |
| vCPU/IPI (E3) | IPI forwarding between vCPUs on different nodes; remote TLB-shootdown correctness with ACK | APICv/AVIC disabled inter-node |
| I/O (E6) | Boot from remote storage; network traffic via the owning node; throughput with vhost-user | I/O forwarding |
| FT (E8) | Precision/recall of the predictor calibrated to the HW; drain time; replication RPO | There is no universal predictor |

---

## 5. Exit criteria per phase (summary)

- **PoC:** C1 ✓, C2 ✓, C3 ✓ (gate), INV-1/2/3 ✓, C7 (MVP) ✓.
- **Phase 1:** C4 ✓ (per target workload), C5 ✓, C6 ✓ (drain), boot + network I/O ✓.
- **Phase 2:** RNF-04 (8-16 nodes) ✓, C6 ✓ (node death with replication), RF-16 (hot add/remove) ✓.

> Every performance/chaos/e2e test requires the **physical lab with real RDMA**; results over TCP/Soft-RoCE are only valid for functional correctness, never for validating RNF-01/RNF-02.
