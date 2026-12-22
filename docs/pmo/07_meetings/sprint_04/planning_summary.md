# Sprint 4 — Planning Summary (PoC: observability/operability + visualization)

- **Context:** second post-Gate-0 sprint. Sprint 3 closed (control plane complete, P8 via MoE audit). Gate 0 = conditional GO (RNF-01 number pending the cable).
- **Goal:** complete the **AI-doable** scope of the control plane/console.
- **Capacity / commitment:** 15 SP.
- **Committed (15 SP):**
  - **US-070** — Locality planner (LaS) · 5 SP · A/B demonstration → DONE.
  - **US-080** — Per-node health + drain/evict orchestration (control-plane part) · 5 SP.
  - **US-111** — Console: topology + page/vCPU heatmap (SSE, vanilla) · 5 SP.
- **Non-goals:** kernel datapath (US-010/030/050/051 = HUMAN), OIDC/TLS (full US-120), >2 nodes.
- **DoD:** ACCEPTED spec + tests ≥80 % + `-race` + review (MoE or human audit) + ISO evidence.

## Risk / candor
After Sprint 4 the **AI-doable scope of the PoC is essentially exhausted**. Product progress now depends on **HUMAN kernel work** (EPT hooks, aggregated vCPU, boot) and on the **cable** (Gate 0 number). It is advisable to plan with kernel engineering (ACT-S3-02) and resolve the cabling (ACT-S2-01).
