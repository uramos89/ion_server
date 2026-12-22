# Sprint 2 — Sprint Goal (GATE 0)

**Decide the project's feasibility.**

Run the DSM de-risk spike (US-001, spec `001-dsm-derisk-spike` **ACCEPTED**) and produce a **go/no-go** verdict with evidence: correct coherence (≥ x86-TSO) and a **feasibility criterion based on amortized slowdown** (ADR-009: datapath over **wired conventional Ethernet**, tuned TCP, **no RDMA**), on 2 nodes. Measurement over cable is mandatory (WiFi prohibited).

- **Type:** gate · **Duration:** 1 week (2026-07-06 → 2026-07-10) · **Commitment:** 13 SP
- **Depends on:** Sprint 1 (lab, versions, opinion) completed.
- **Tasks:** T1-T8 (see `sprint_backlog.json`).
- **Non-goals:** full vCPU, I/O, console, FT, sub-page, ML, >2 nodes.

## Gate 0 criteria (revised per ADR-009 — no RDMA)
1. C3-subset coherence green (x86-TSO litmus, 0 corruption), over the real datapath.
2. **Measurement over WIRED Ethernet** (WiFi/overlay VPN prohibited for RNF-01).
3. Transport latency: 4 KiB page-fetch with tuned TCP, reference p50 ≤ 60 µs; report **p99/p999/max** + policy on loss.
4. **Composite feasibility (decides):** mean slowdown ≤ 5× **and** bounded p99, under contention; hit-rate ≥ 99.2 % (RNF-03 recalibrated, T_remote≈50 µs).
5. CPU cost of the datapath deducted from the offered aggregated CPU.
6. Scope honesty: fine-grained write-shared remains **out of scope**.
7. Freedom-to-operate opinion (US-002) without blockers.

**go** → plan the PoC phase. **no-go** → re-evaluate (Type I, license IP, redefine workloads) with the evidence at hand.
