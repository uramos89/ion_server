# ION Server — Current Status (reconciliation of governance ↔ reality)

> Document of record on **where we stand**, honest about the gate-driven plan.
> It was generated because software development moved ahead of governance (see §3).

## 1. Sprint and gate

- **Documented plan:** Sprint 1 (foundation) → Sprint 2 = **Gate 0** (go/no-go for the DSM) → (conditional) PoC phase.
- **Reality (2026-06-28):** **Gate 0 = CONDITIONAL GO** (PO decision; see `pmo/07_meetings/sprint_02/retro_actions.json`). We are in **Sprint 3 (PoC)**. Gate 0 has two halves:
  - **Correctness (≥ x86-TSO, criterion C3):** ✅ **validated in software** with `-race` and **CROSS-HOST between 2 real machines**.
  - **Latency/viability (RNF-01, recalibrated by ADR-009):** 🟡 **open condition** — the datapath **NO LONGER uses RDMA** (ADR-009: tuned Ethernet/TCP); the gate number will be measured over **WIRED Ethernet** (slowdown ≤ 5×, p99/p999/max, hit-rate ≥ 99.2 %), pending the cable (ACT-S2-01). Measured so far: loopback transport p50 22 µs; cross-host node1↔104 over overlay VPN p50 3.4 ms (not valid for the gate, but the transport works).
- **Sprint 1 (partially closed):** US-004 ✅; US-003 🟡 (rewritten by ADR-009: wired Ethernet, the switch still needs to be cabled); US-002 (*freedom-to-operate* opinion) ⛔; confirmation from the kernel engineer ⛔.

## 2. What was built (software) vs. the plan

The plan reserved these stories as **conditional post-Gate-0**. Their **logic was implemented in software** (correctness de-risking) **before the gate**:

| Story | Plan | Reality (software, on `main`, `-race`) |
|---|---|---|
| US-011 (Ivy/MSI write-invalidate) | post-gate | ✅ implemented (`dataplane/dsm`) |
| US-012 (migration/ownership transfer) | post-gate | ✅ implemented (atomic Ivy handoff) |
| US-010 (access interception, EPT) | post-gate (kernel) | 🟡 **user-space analogue** via `userfaultfd` (`dataplane/uffd`); the EPT hook in the kernel is still pending |
| Coherent shared memory of byte-pages | (new) | ✅ `dataplane/bytedsm` + `uffd`: **coherent cross-host memory verified** (node1 reads `mem[0]` and sees the writes from node0, transparently). Transparent writes (WP) and RDMA latency: pending |
| US-020/US-021 (RDMA transport / fallback) | post-gate | ✅ RDMA verbs (`transport/rdma.go`, `-tags rdma`) + TCP/Mem |
| US-070 (LaS locality scheduler) | post-gate | ✅ implemented |
| US-080 (drain/evict hooks, health) | post-gate | 🟡 partial (telemetry/audit in the control plane) |
| US-090/091/100 (agent/backend/exporter) | post-gate (AI stream) | ✅ implemented (PoC) |

> **Process note (honest):** this was done **outside the gate-driven order**. The justification is that it validates *correctness* (which Gate 0 explicitly allows in software) and reduces risk; the *viability decision* still depends on the **real latency**, which has not been measured. It does not replace Gate 0.

## 3. Why this document exists

The **technical** documentation (README, 11, 12, 18) stayed consistent with the code. The **governance** layer (backlog, sprints, release plan) fell **out of date**: it marked stories as `PENDING` that are already implemented in software. This doc + the status update in `product_backlog.json` reconcile both views.

## 4. What comes next

1. **Software:** integrate the datapath (DSM/uffd) with the control plane to populate the real metrics; `kmod` prototype with EPT hooks in a nested VM → QEMU-KVM.
2. **Hardware (blocker for the Gate 0 number):** cable the 2 nodes to an Ethernet switch (US-003-T1) — under ADR-009 RDMA NICs are **NO** longer required. Measure p50/p99/p999/max + hit-rate over the cable.
3. **Human:** *freedom-to-operate* opinion (US-002); **code review (P8)** of the Sprint 3 stories; RBAC security review.

**Verdict:** DSM correctness strongly de-risked (validated in SW + real cross-host); *latency* viability recalibrated by ADR-009 (Ethernet, not RDMA) and **conditioned on the cable**.

## 5. Update 2026-06-28 (ADR-009 + conditional Gate 0 + Sprint 3)

- **ADR-009 (ACCEPTED):** the datapath uses **conventional Ethernet with tuned TCP** (persistent pool + binary framing + `TCP_NODELAY` + `sync.Pool`), **without RDMA**. RDMA = future contract. Spec 001 realigned and re-ACCEPTED. Transport **medium-agnostic** (FR-003a): same binary over WiFi/cable; the cable improves transparently.
- **Gate 0 = CONDITIONAL GO** (PO): Sprint 3 (PoC) was opened. Open condition: RNF-01 number over the cable.
- **Sprint 3 (control plane to DoD), all `-race` green on real Linux:**
  - US-090 agent (coverage 100% Win / 85.5% Linux), US-100 exporter (100%), US-021 transport (90.5%), US-091 backend (91.5%, hardened), US-120 **RBAC slice** (roles viewer/operator/admin via JWT, mutations ≥ operator, subject in the audit log).
  - **Demo on 2 real nodes:** agents on lab-node-0 (12c) and lab-node-1 (6c) reporting real hardware + the `ion_*` catalog.
- **Adversarial review (workflow):** the 2 findings were closed — SSE context leak, MaxBytesReader, audit cap, fail-closed without token; and `ion_rdma_*` metrics → `ion_transport_*` (ADR-009). Pending (flagged): real OIDC (RS256/JWKS) + TLS (rest of US-120).
- **Pending DONE for Sprint 3:** human code review (P8). **Pending Gate 0 number:** cable (US-003-T1).
