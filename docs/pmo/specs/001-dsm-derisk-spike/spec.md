# spec.md — 001 DSM De-risk Spike

> **Feature / Branch:** `001-dsm-derisk-spike`
> **Status:** `ACCEPTED` ✅ — approved on 2026-06-25 and **re-approved on 2026-06-28** after **ADR-009** (datapath transport without RDMA, see §12). Enables `plan.md` and the execution of Sprint 2.
> **Master story:** US-001 · **Priority:** MUST · **Story Points:** 13 · **Sprint:** 2 (Gate 0)
> **Traceability:** RF-02, RF-04, RNF-01, RNF-03, RNF-06 (ERS) · `docs/architecture/00_ION_Server_Architecture.md` (ADR-002/003/004; ADR-005 partially superseded by **ADR-009**) · `docs/architecture/04_Remote_Memory_without_RDMA.md` · `docs/development/14_Spike_DSM_PoC_Runbook.md`
>
> **SDD focus:** this document describes the **WHAT** and the **WHY**. The **HOW** lives in `plan.md`.

---

## 1. Business context (BRS — ISO/IEC 29148)

The business objective of ION Server is to aggregate N physical machines into a single coherent VM. The **determinant of the viability of the entire product** is coherent distributed shared memory (DSM) over the network; the prior art (GiantVM) demonstrated that it is its bottleneck. **Before committing the implementation budget, the business needs a verifiable answer to a single question:** can we maintain correct coherence (≥ x86-TSO) between 2 nodes with a remote page latency within budget, over a modern kernel/QEMU? This feature is the **Gate 0 (go/no-go)** of the project.

**Why first:** GiantVM identified the DSM as the bottleneck *after* building the complete system. ION inverts the order so as not to discover the infeasibility after spending the budget.

## 2. Stakeholder requirements (StRS — ISO/IEC 29148)

- **Sponsor / PO:** wants an evidence-based go/no-go decision, not an opinion.
- **Engineering (senior kernel engineer):** wants to validate the TDP MMU hooks and the correctness of coherence.
- **Legal:** requires that the freedom-to-operate opinion (US-002) accompany the gate.
- **Governance constraint:** this is *de-risk* work, not product work; its code lives isolated and is not promised as the basis of the PoC.

## 3. User scenarios (prioritized)

> Each user story is **independently verifiable**.

- **P1 — Correct coherence.** As a systems engineer, I want to run a concurrent cross-node load over the DSM to confirm there is no corruption and that x86-TSO is respected.
- **P2 — Latency within budget.** As PO, I want to measure the p99 latency of remote page faults to confirm that it is within RNF-01.
- **P3 — Viability on a modern base.** As architect, I want to confirm that the TDP MMU hooks sustain the protocol without an unfeasible rewrite.

## 4. Acceptance scenarios (Given / When / Then)

- **AS-1 (P1):** Given that two nodes with **conventional wired Ethernet** (ADR-009, no RDMA) are linked and share a DSM space, When multiple threads on both nodes execute atomic and producer-consumer operations over shared pages, Then no corruption is observed and all x86-TSO *litmus tests* pass.
- **AS-2 (P1):** Given a `lock cmpxchg` over a shared page, When it is executed from the non-owner node, Then the page acquires **exclusive Modified** state before completing and the result is sequentially consistent.
- **AS-3 (P2):** Given the spike deployed with the **same tuned TCP transport** running over WiFi and over **wired Ethernet** (ADR-009), When the remote page-fault latency is measured under load **with contention** on both media, Then the wired medium improves latency **transparently** (wire ≥ WiFi, without changing code) and the **RNF-01 viability figure is taken over the WIRED REFERENCE medium**: **p50/p99/p999/max** are recorded (reference p50 ≤ 60 µs) and the **composite viability** of Gate 0 is met (average slowdown ≤ 5× and bounded p99; hit-rate ≥ 99.2%, RNF-03 recalibrated). *(WiFi/VPN overlay is not valid for the viability figure due to its ms latency and jitter, but the transport must work correctly over it.)*
- **AS-4 (P3):** Given the target LTS kernel with TDP MMU, When the DSM client is hooked into `direct_page_fault`/`kvm_faultin_pfn`, Then the protocol is triggered on every relevant EPT violation without corrupting the MMU.

## 5. Functional requirements

- **FR-001** — The system must intercept guest accesses to non-local pages via **EPT violation** and trigger the DSM client before resolving GPA→HPA.
- **FR-002** — The system must implement the **Ivy/MSI** protocol (Modified/Shared/Invalid + copyset) per 4 KiB page with ownership transfer and invalidation.
- **FR-003** — The system must transport requests/transfers over **conventional Ethernet with the tuned kernel TCP** (ADR-009): persistent connections *pooled* per peer, binary len-prefixed framing, `TCP_NODELAY` and `sync.Pool`; two-sided model (no remote offload).
- **FR-003a (medium-agnostic)** — The transport must work over **any medium (wire and/or WiFi) with the same binary and without reconfiguration**, and a better medium (wired) must **reduce latency transparently** (wire ≥ WiFi). The primary tunings (pooling, binary framing, `TCP_NODELAY`, `sync.Pool`, timeouts/retransmission adaptive to RTT) are **portable to any link**; the NIC/medium-specific accelerators (AF_XDP, `SO_BUSY_POLL`) are **optional, auto-detected and NEVER an operating requirement**. RDMA remains a **future contract** absorbable by the same `Transport` interface, outside the scope/budget of this spike.
- **FR-004** — The system must guarantee consistency **no weaker than x86-TSO**; a page subject to RMW (`lock`) must be in exclusive Modified state before the operation completes.
- **FR-005** — The system must **measure and record** the remote page-fault latency (p50/p99) and the local/remote rate under a synthetic load with parameterizable locality.
- **FR-006** — The system must run a **coherence suite** (atomics, producer-consumer, x86-TSO litmus) that fails observably upon any corruption.
- **FR-007** — The spike must produce a **go/no-go report** with the evidence of FR-005 and FR-006 against the budgets.

## 6. Edge cases

- Concurrent write access from both nodes to the **same page** (ping-pong / false sharing) — must maintain coherence even though performance degrades.
- **Loss/retransmission** of a TCP segment during an ownership transfer — must not leave the page in an inconsistent state; report the tail impact (fast-retransmit/RTO ~200 ms) on p99/p999/max and the policy upon loss.
- **Concurrent** `lock cmpxchg` on the same address from both nodes — exactly one operation wins; no lost update.
- **TLB shootdown** affecting a page resident on the other node — remote invalidation with ACK before continuing.
- Measurement over **WiFi/VPN overlay** instead of cable — coherence remains correct but the latency is **NOT valid for RNF-01**; Gate 0 requires wired Ethernet. (Soft-RoCE/verbs are only kept as a portability bridge to future RDMA, they do not provide latency.)

## 7. Success criteria (measurable, technology-agnostic — ISO/IEC 25010)

1. **Correctness (reliability):** 0 corruption incidents in ≥ 1 hour of concurrent *stress*; 100 % of x86-TSO litmus tests green. *(criterion C3-subset)*
2. **Performance/viability (efficiency):** over wired Ethernet with tuned TCP (ADR-009), 4 KiB page-fetch with reference **p50 ≤ 60 µs** reporting **p99/p999/max**; and **composite viability** that decides Gate 0: **average slowdown ≤ 5×** and bounded p99 under load **with contention**, with **hit-rate ≥ 99.2%** (RNF-03 recalibrated, T_remote ≈ 50 µs), measured over ≥ 1 M remote faults.
3. **Viability (maintainability):** the TDP MMU hooks sustain the protocol with a **bounded** estimated integration effort (without rewriting the MMU), documented in the report.
4. **Decision:** a signed **go/no-go** verdict is delivered, with the evidence of 1-3 and the legal opinion (US-002).

> The criteria are technology-agnostic: they fix *what* to measure (corruption, percentiles, viability), not *how* (the concrete transport — tuned TCP per ADR-009 — is a decision of `plan.md`).

## 8. Key entities (conceptual model)

- **DSM page** — 4 KiB unit with MSI state, owner and *copyset*.
- **Directory** — maps page → owner/copies (centralized for 2 nodes in the spike).
- **Node** — instance with its local EPT and its transport layer (Ethernet/tuned TCP, pluggable `Transport` interface).
- **DSM message** — `REQ_READ` / `REQ_WRITE` / `REQ_INVALIDATE` / ownership transfer.
- **Spike report** — metrics + coherence result + verdict.

## 9. Out of scope (explicit)

Full aggregated vCPU, I/O forwarding, console, fault tolerance, sub-page granularity, ML, >2 nodes. (That is PoC/Phase 1, not the gate.)

## 10. Verification (CoVe-RAG) — anti-hallucination

Verification questions answered **only** with `constitution.md` and the ERS/architecture:

| Verification question | Answer (source) | OK |
|---|---|---|
| Is the consistency floor correct? | Yes: ≥ x86-TSO is a mandate of ADR-003 (unmodified OS, RF-15). | ✅ |
| Is the EPT interception aligned with the architecture? | Yes: RF-04 + ADR-004; TDP MMU hooks in `03_Complementary_Research.md` §B. | ✅ |
| Does the latency budget exist? | Yes: RNF-01 (RAM ~100 ns vs remote ~µs). | ✅ |
| Is it legitimate to isolate the spike code? | Yes: constitution.md §2 (gate-driven; de-risk is not product). | ✅ |
| Are there measurable quality criteria (ISO 25010)? | Yes: §7 (reliability, efficiency, maintainability). | ✅ |

## 11. ISO map of this feature

| Standard | Control in this spec |
|---|---|
| ISO 9001 | This spec is the record of design requirements; it moves to ACCEPTED with a human reviewer. |
| ISO 25010 | §7 defines measurable reliability, efficiency and maintainability. |
| ISO 29148 | §1-§2 separate BRS/StRS from the technical requirements (§5). |
| ISO 27001 | N/A in the spike (no sensitive data); inter-node encryption is evaluated in US-121. |

---

### 12. Approval (P7)
- [x] **Product Owner** — approved on **2026-06-25**. Recorded by `Scrum agent` on behalf of the PO (`desarrollo.ia@sistemascontino.com.mx`) at the explicit request of the user.
- [x] **Product Owner** — **re-approved on 2026-06-28** after **ADR-009** (datapath transport without RDMA → conventional Ethernet with tuned TCP). Normative changes: FR-003, AS-1, AS-3, edge cases, success criteria §7.2 and key entities §8. Enables coding US-001-T1/US-003-T3 without violating P4 (the code is now derived from a spec coherent with the current ADR). Closes the retro action **ACT-05**.
- [ ] Senior kernel engineer (human): _______________  Date: _______  *(technical confirmation pending; recommended before starting the low-level T2/T5)*

> **Traceability note (honesty):** both approvals are recorded at the request of the user (PO) to unblock Sprint 2. The technical confirmation from the kernel engineer remains pending as a second control and **does not by itself** authorize writing low-level datapath code without that review (constitution.md P7/P8).
