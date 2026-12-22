# plan.md — 001 DSM De-risk Spike

> **The HOW.** It is generated **only once `spec.md` is ACCEPTED** by a human (constitution.md P7).
> Traceable to `spec.md` (FR-001…FR-007) and to `docs/architecture/03_Complementary_Research.md` §B (KVM hooks).

---

## 1. Research (technical unknowns to resolve)

| Unknown | Resolution approach | Status |
|---|---|---|
| Where to insert the DSM client in the TDP MMU of the target kernel? | Trace `handle_ept_violation → kvm_mmu_page_fault → kvm_tdp_page_fault → direct_page_fault → kvm_faultin_pfn` in the pinned kernel; prototype the hook. | open |
| Without RDMA (ADR-009), how is the loss of remote offload (one-sided READ) compensated? | Two-sided only (Ivy request-reply): the owner spends CPU serving pages. The compensation is NOT the cable but reducing the FREQUENCY of remote faults (locality ≥ 99.2%, read-mostly replication). | resolved by ADR-009 |
| Does the TDP MMU (RCU/fine-grained locks) complicate the hook compared to GiantVM's shadow MMU? | *Spike* of the hook with TDP enabled; measure integration effort (success criterion 3). | open |
| How to force exclusive Modified state on RMW without breaking performance? | Map `lock`-prefixed operations to exclusive ownership acquisition; validate with litmus tests. | open |

> If an unknown requires deep exploration, use a specialized research agent (the 2nd round already documented the hooks in `03` §B; refine with the exact kernel).

## 2. Technical stack and decisions (aligned with constitution.md and ADRs)

- **Substrate:** KVM + QEMU on a **pinned LTS kernel** (`code/tools/versions.env`), **TDP MMU** (default ≥ 5.15). *(ADR-001/002)*
- **Interception:** EPT violation; R/W/X permissions ↔ MSI state (Invalid=no permissions; Shared=R/X; Modified=R/W/X). *(ADR-004, FR-001)*
- **Protocol:** Ivy/MSI write-invalidate per 4 KiB page + centralized directory (sufficient for 2 nodes). *(ADR-004, FR-002)*
- **Transport:** **Conventional Ethernet with tuned kernel TCP** (pure Go): persistent connections *pooled* per peer + binary length-prefixed framing + `TCP_NODELAY` + `sync.Pool`; two-sided (no remote offload). RDMA = future contract through the same `Transport` interface. *(ADR-009 supersedes the "mandatory RDMA" of ADR-005; FR-003)*
- **Consistency:** x86-TSO floor; RMW ⇒ exclusive ownership. *(ADR-003, FR-004)*
- **Language:** C (module/kernel-space and instrumentation); measurement harness with textual output (P2 — CLI mandate).
- **Clean-room constraint:** copying `ivy.c`/`Linux-DSM` from GiantVM is prohibited; conceptual reference only. *(ADR-002)*

### ISO controls applicable (constitution.md §3)
- **ISO 9001:** this plan + the spike report are controlled records of the design process.
- **ISO 25010:** the metrics in §7 of the spec are instrumented here (p99 latency, locality rate, corruption).
- **ISO 27001:** N/A for the spike (no sensitive data); documented as not applicable.

## 3. Task breakdown (roadmap → `tasks.md`)

Decomposition into small, reviewable and isolated tasks (materialized in `tasks.md` and in the Sprint 2 `sprint_backlog.json`):

1. **T1** — **Tuned TCP** transport harness (ADR-009): persistent pool per peer + binary length-prefixed framing + `TCP_NODELAY` + `sync.Pool`; measure RTT and 4 KiB transfer over cable (p50/p99/p999/max). *(FR-003)*
2. **T2** — EPT violation hook in the TDP MMU of the pinned kernel. *(FR-001)*
3. **T3** — Ivy/MSI state machine + centralized directory + messages. *(FR-002)*
4. **T4** — Couple hook (T2) ↔ protocol (T3) ↔ transport (T1): remote fetch/invalidate on the page fault. *(FR-001/002/003)*
5. **T5** — RMW semantics: exclusive ownership for `lock`; barriers. *(FR-004)*
6. **T6** — Coherence suite: atomics, producer-consumer, x86-TSO litmus tests. *(FR-006)*
7. **T7** — Synthetic workload with parameterizable locality + p50/p99 latency and local/remote rate instrumentation. *(FR-005)*
8. **T8** — Go/no-go report with evidence against RNF-01 and C3-subset. *(FR-007)*

**Order / dependencies:** T1 ∥ T2 → T3 → T4 → {T5, T7} → T6 → T8.

## 4. Plan risks and mitigation

- **Integration with the TDP MMU costlier than expected** → time-box; if exceeded, document it as a data point for the gate (not a project failure).
- **Invalid latency over WiFi/overlay VPN** → measure RNF-01 **only** over WIRED Ethernet with tuned TCP (lab, US-003-T1). The TCP tail (retransmission/RTO) is bounded by reporting p99/p999/max plus a policy for packet loss.
- **Subtle x86-TSO correctness** → litmus tests before declaring green (P3 Test-First; blocking gate).

## 5. Definition of Done for this feature (in addition to the global DoD)
- T6 (coherence) green over the **real wired TCP datapath** (conventional Ethernet, ADR-009); T8 delivered with verdict and evidence (slowdown ≤ 5×, p99/p999/max, hit-rate ≥ 99.2%); `spec_fidelity_verified` (implementation = spec).
