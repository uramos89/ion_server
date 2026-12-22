# Sprint 3 — Review (PoC control-plane)

- **Date:** 2026-06-29 · **Type:** poc (first sprint post-Gate-0) · **Status:** CLOSED.
- **Committed:** 13 SP (US-090, US-100, US-021). **Delivered:** the committed items **+ stretch** (US-091, US-120 slice RBAC, US-110) **+ launcher** of the PoC.

## Increment delivered (all in `main`, `-race` green, P8 closed by MoE audit)
| Story | SP | Result |
|---|---|---|
| US-090 Agent | 5 | DONE — real inventory, /metrics, gRPC lifecycle; coverage 100%/85.5% |
| US-100 Exporter | 5 | DONE — `ion_*` catalog (RDMA→transport per ADR-009); 100% |
| US-021 Transport | 3 | DONE — tuned TCP as PRIMARY (ADR-009); 95.8% + guards/retry tested |
| US-091 Backend *(stretch)* | 5 | DONE — hardened (SSE ctx, MaxBytes, audit cap, fail-closed); 90.1% |
| US-120 RBAC slice *(stretch)* | 5 | DONE (slice) — roles viewer/operator/admin (JWT), subject in audit |
| US-110 Console *(stretch)* | 8 | DONE — UI + reverse-proxy, end-to-end with live RBAC; 93.3% |

- **Demo:** control-plane on 2 real nodes (lab-node-0 12c/16GB, lab-node-1 6c/7GB) + launcher `run-poc.sh` (1 command).
- **Quality:** MoE audit (6 experts) → 5 real must-fix items fixed (XSS, panic, tests, purity, INV) + should-fix; see `22_Sprint3_MoE_P8_Audit.md`.

## Not delivered / out of scope (candid)
- **Product critical path (HUMAN/hardware):** EPT hooks in kernel (US-010), aggregated vCPU (US-030), boot/ACPI (US-050/051) — NOT AI-doable; pending.
- **RNF-01 feasibility number:** pending the **cable** (US-003-T1, ACT-S2-01).
- **Full US-120:** real OIDC (RS256/JWKS) + TLS — recorded debt.

## Verdict
The **PoC control plane is complete and hardened**. The AI-doable scope of the PoC is approaching its limit; product progress now depends on **kernel work (human)** and the **cable**.
