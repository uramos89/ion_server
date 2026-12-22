# Sprint 3 — Sprint Goal (PoC: control plane to DONE)

**Bring the already de-risked control plane, operational at 2 nodes, under an ACCEPTED spec and to DONE.** Closes the P4 debt (ACT-03 from Sprint 1).

First **POST-GATE** sprint (Gate 0 = **conditional GO**, Sprint 2). The RNF-01 feasibility figure over the wire remains conditional (ACT-S2-01); **this sprint does NOT depend on it** (it is control plane, pure software, no kernel or cable).

- **Type:** poc · **Duration:** 1 week (nominal window 2026-07-13 → 07-17, continuous delivery mode) · **Commitment:** 13 SP
- **Stories:** US-090 (agent, 5 SP) · US-100 (exporter, 5 SP) · US-021 (transport, 3 SP).
- **Parallel HUMAN stream** (not in this backlog): kernel datapath (US-010 EPT hook, US-030 aggregated vCPU, …).
- **Non-goal:** new kernel datapath features, sub-page, FT, >2 nodes, ML.

## Sprint Definition of Done
Each story to DONE requires (global DoD): **spec ACCEPTED** (done 2026-06-28), tests (≥80 % + green `-race`), acceptance criteria verified, **human code review (P8, blocking gate)**, and ISO evidence (9001/25010) + `spec_fidelity`.

## Carried-over risk (honest disclosure)
Gate 0 is a **conditional** GO: if the RNF-01 measurement over wired Ethernet (ACT-S2-01) does not meet the criteria (slowdown ≤ 5×, hit-rate ≥ 99.2 %), the PoC scope is re-evaluated. The control plane in this sprint is valuable regardless of that measurement.
