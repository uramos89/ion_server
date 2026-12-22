# tasks.md — 001 DSM De-risk Spike

> Verifiable checklist derived from `plan.md` §3. Each task is small, reviewable and isolated. These tasks feed the `sprint_backlog.json` of Sprint 2 (Gate 0).
> Attribution: low-level correctness is **led by a human** (constitution.md P7); instrumentation/measurement may be **AI_ASSIST** with human review.

- [ ] **T1 — Tuned TCP transport (FR-003, ADR-009)** · *AI* (pure Go, drop-in in the `Transport` interface)
  - [ ] Persistent *pooled* connections per peer (eliminate the ephemeral `DialTimeout` per operation)
  - [ ] Binary length-prefixed framing (no JSON/base64) + `TCP_NODELAY` + `sync.Pool` of buffers
  - [ ] Measure small-message RTT and 4 KiB transfer **over cable** (p50/p99/p999/max)
  - [ ] RDMA out of scope (future contract absorbable by the same `Transport` interface)
- [ ] **T2 — EPT violation hook in TDP MMU (FR-001)** · *HUMAN*
  - [ ] Trace the path `handle_ept_violation → … → kvm_faultin_pfn` in the pinned kernel
  - [ ] Insert the DSM client invocation point before resolving GPA→HPA
  - [ ] Map EPT R/W/X permissions ↔ MSI state
- [ ] **T3 — Ivy/MSI protocol + directory (FR-002)** · *HUMAN*
  - [ ] Modified/Shared/Invalid states + copyset per 4 KiB page
  - [ ] Centralized directory (2 nodes) + REQ_READ/WRITE/INVALIDATE messages
  - [ ] Ownership transfer
- [ ] **T4 — Hook↔protocol↔transport integration (FR-001/002/003)** · *HUMAN*
  - [ ] Remote fetch/invalidate triggered by the page fault
- [ ] **T5 — RMW / x86-TSO semantics (FR-004)** · *HUMAN*
  - [ ] `lock`-prefixed ⇒ exclusive ownership (Modified) before completing
  - [ ] Coherent `mfence/lfence/sfence` barriers
- [ ] **T6 — Coherence suite (FR-006)** · *AI_ASSIST → HUMAN review*
  - [ ] Cross-node shared atomic counters
  - [ ] Producer-consumer
  - [ ] x86-TSO litmus tests (blocking GATE)
- [ ] **T7 — Synthetic load + instrumentation (FR-005)** · *AI_ASSIST*
  - [ ] Load with a parameterizable % of remote accesses
  - [ ] Measure p50/p99 remote page latency and local/remote rate
- [ ] **T8 — Go/no-go report (FR-007)** · *HUMAN*
  - [ ] Consolidate evidence vs RNF-01 and C3-subset
  - [ ] Attach the freedom-to-operate opinion (US-002)
  - [ ] Signed verdict: **go / no-go**

**Feature closing criterion:** T6 green on the **real wired TCP datapath** (conventional Ethernet, ADR-009) + T8 delivered with verdict and evidence (slowdown ≤ 5×, p99/p999/max, hit-rate ≥ 99.2%).
