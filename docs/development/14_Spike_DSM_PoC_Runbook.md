# ION Server — DSM De-risk Spike Runbook

> **The first engineering work of the project** (Phase 0). Objective: validate — or refute — the viability of the core (a DSM that is coherent across the network) **before** committing to the full roadmap. It is a go/no-go *gate* (see `10_Implementation_Plan_and_Roadmap.md`).
> Technical basis: verified findings in `../arquitectura/03_Complementary_Research.md` (KVM hooks, GiantVM `interrupt-router.c`, TDP MMU).

---

## 1. Question the spike must answer

> **Can we maintain correct memory coherence (≥ x86-TSO) between 2 nodes with a remote page latency within the RNF-01 budget, on modern kernel/QEMU?**

If the answer is **no** (incorrect coherence or unacceptable latency), the project is re-evaluated (Type I, licensing IP, or cancellation) before spending the main budget.

---

## 2. Scope (minimum viable)

**In:** 2 nodes; 4 KiB page DSM, write-invalidate (Ivy/MSI) over EPT; RDMA transport (or Soft-RoCE to get started); measurement of remote page-fault latency and a coherence test.
**Out:** full aggregated vCPU, I/O forwarding, console, fault tolerance, sub-page, ML. (That belongs to PoC/F1, not to the spike.)

> It is legitimate for the spike to use a **synthetic workload** that touches remote pages directly, without needing a fully booted Linux guest, in order to isolate the DSM measurement.

---

## 3. Steps

### Step 0 — Environment
1. Pin the target **LTS kernel** and **QEMU** versions (`code/tools/versions.env`). Critical note: the TDP MMU is the *default* since Linux 5.15 — the hooks go on the TDP MMU, **not** on the shadow MMU of the GiantVM era (see the risk on internal APIs in `03`).
2. Lab: 2 homogeneous x86-64 nodes with VT-x+EPT and RDMA NICs (InfiniBand preferred). Alternative for starting without RDMA hardware: **Soft-RoCE (rxe)**/**SoftiWARP (siw)** — for correctness only, never to measure RNF-01.

### Step 1 — Transport (E2)
3. Implement `code/dataplane/dsm/transport/` with RDMA verbs: establish Queue Pairs between the 2 nodes; two-sided operations (request-reply, as GiantVM does following the Ivy pattern) and a test one-sided READ.
4. **Baseline metric:** measure the RTT of a small message and of a 4 KiB transfer. Compare against the references in the dossier (RDMA ~1-3 µs one-sided; ConnectX-6 HDR <600 ns end-to-end).

### Step 2 — EPT interception (E1, RF-04)
5. Hook the DSM client into the page-fault path of the TDP MMU. Hooks identified in the research: `handle_ept_violation` → `kvm_mmu_page_fault` → `kvm_tdp_page_fault` → `direct_page_fault`/`kvm_faultin_pfn`.
6. Map EPT permissions to the MSI state: **Invalid** = no permissions (traps everything), **Shared** = R/X without W (traps writes), **Modified** = local R/W/X.

### Step 3 — Coherence protocol (E1, RF-02)
7. Implement Ivy/MSI per 4 KiB page with `copyset` and a directory (a centralized directory is sufficient between 2 nodes for the spike). Messages: `REQ_READ`, `REQ_WRITE`, `REQ_INVALIDATE`, ownership transfer.
8. On an EPT violation for a GPA whose page is not in a valid local state: run the protocol (remote fetch/invalidate) **before** resolving GPA→HPA.

### Step 4 — Coherence (correctness gate)
9. Run test **C3** (subset): shared atomic counters across nodes, producer-consumer, x86-TSO *litmus tests* on shared pages. **Pages targeted by `lock cmpxchg` must acquire exclusive Modified state before completing** (equivalent to draining the store buffer) — this is the most subtle point.
10. Criterion: **zero corruption**, x86-TSO invariants respected.

### Step 5 — Latency (performance gate)
11. Synthetic workload: threads on both nodes accessing a set of pages with controlled locality (varying the % of remote accesses).
12. Measure: remote page-fault latency (p50/p99), pages/sec throughput, and the cost of an invalidation + ownership transfer.

---

## 4. Exit criteria (Gate 0)

| Criterion | Threshold (indicative, to be adjusted with the client) | Result |
|---|---|---|
| Correct coherence across 2 nodes | Zero corruption in C3-subset + x86-TSO litmus tests | ☐ |
| Remote page latency p99 | Within the RNF-01 budget (order of µs with RDMA) | ☐ |
| Viability on modern kernel/QEMU | The TDP MMU hooks sustain the protocol without an unfeasible rewrite | ☐ |
| Freedom-to-operate legal opinion (in parallel) | No blocking by US 10,853,119 (or a clear licensing/clean-room path) | ☐ |

**Go:** all four ✓ → proceed to the PoC phase.
**No-go / conditional:** document the cause (coherence, latency, kernel effort or IP) and re-evaluate alternatives (Type I, licensing, redefining workloads).

---

## 5. Spike deliverables
1. Spike code in an isolated branch/folder (it is not the product; it is a viability test).
2. Report with the measurements (latencies, coherence results) and comparison against the budgets.
3. Go/no-go recommendation with evidence.
4. List of technical surprises (especially regarding integration with the modern TDP MMU) that update the estimates for the PoC phase.

> **Why this spike comes first:** GiantVM identified the DSM as the bottleneck *after* building the complete system. ION Server reverses the order: it measures the dominant risk with the minimum engineering, so as not to discover the non-viability after investing the budget.
