# Sprint 4 — Sprint Goal (PoC: observability/operability + visualization)

**Complete the AI-doable scope of the PoC control-plane/console**, bringing to DONE: locality (US-070), node health + drain (US-080) and topology/heatmap visualization (US-111).

Second POST-GATE sprint (Gate 0 = conditional GO). The RNF-01 feasibility number remains conditional on the **cable** (ACT-S2-01); this sprint does NOT depend on it.

- **Type:** poc · **Duration:** 1 week (nominal window 2026-07-20 → 07-24, continuous delivery mode) · **Commitment:** 15 SP
- **Stories:** US-070 (locality, 5) · US-080 (health/drain, 5) · US-111 (console topology/heatmap, 5).
- **Non-goals:** kernel datapath (US-010/030/050/051 = HUMAN), OIDC/TLS (full US-120), >2 nodes.

## Candid focus (critical path)
**PRODUCT progress** (the real hypervisor) depends on **HUMAN kernel work** (EPT hooks, aggregated vCPU, boot) and on the **cable** for the Gate 0 number. This sprint is the **last large AI-doable block** of the control plane: after it, progress depends on those two human/hardware actions.

## Definition of Done
Each story: ACCEPTED spec + tests (≥80 % + `-race`) + verified criteria + **review** (MoE or human audit) + ISO evidence. US-080 delivers the **control-plane** part (health + drain orchestration); the actual drain of pages/vCPU depends on the datapath (kernel) and is out of scope.
