# Epic E2 RDMA

> **Phase:** PoC · **Total story points:** 14 · **Stories:** 3

## Objective
Low-latency transport for the DSM data plane.

## Success metrics
- 4 KiB transfer latency within RNF-01
- RDMA two-sided + one-sided READ operational

## Key risk
Operational cost of RoCE (PFC/deadlock) at scale; mitigate with InfiniBand in the PoC.

## Stories

| ID | Title | Priority | SP | Status | Attribution |
|---|---|---|---|---|---|
| US-020 | RDMA backend (verbs/QPs) two-sided + one-sided READ | MUST | 8 | PENDING | HUMAN |
| US-021 | TCP / Soft-RoCE fallback for bootstrap and development | MUST | 3 | PENDING | AI_ASSIST |
| US-022 | RDMA metrics (inflight, PFC/ECN) | SHOULD | 3 | PENDING | AI |

> Acceptance criteria (Gherkin) and per-story dependencies: see `../product_backlog.json`.
