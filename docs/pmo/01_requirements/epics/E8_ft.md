# Epic E8 FT

> **Phase:** PoC-hooks->F1->F2 · **Total story points:** 34 · **Stories:** 4

## Objective
Fault tolerance: predictive detection + hot-spare; deferred replication.

## Success metrics
- C6: guest survives node failure
- Per-node health telemetry exposed

## Key risk
Failure surface ~N x; there is no universal predictor (calibrate to the HW).

## Stories

| ID | Title | Priority | SP | Status | Attribution |
|---|---|---|---|---|---|
| US-080 | Drain/evict hooks + per-node health telemetry | MUST | 5 | PENDING | AI_ASSIST |
| US-081 | Predictive detection + hot-spare (TidalGuard style) | SHOULD | 8 | PENDING | HUMAN |
| US-082 | Read-mostly page replication | COULD | 13 | PENDING | HUMAN |
| US-083 | Hot add/remove of nodes | COULD | 8 | PENDING | HUMAN |

> Acceptance criteria (Gherkin) and per-story dependencies: see `../product_backlog.json`.
