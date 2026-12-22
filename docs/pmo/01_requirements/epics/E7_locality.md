# Epic E7 Locality

> **Phase:** PoC->F2 · **Total story points:** 18 · **Stories:** 2

## Objective
Locality as a first-class metric: heuristic first, ML later.

## Success metrics
- A/B improvement of the locality rate with the scheduler
- (F2) ML outperforms the heuristic without amplifying thrashing

## Key risk
ML on the hot path can amplify thrashing; a heuristic fallback is mandatory (ISO 42001).

## Stories

| ID | Title | Priority | SP | Status | Attribution |
|---|---|---|---|---|---|
| US-070 | Heuristic locality scheduler (LaS / hypervisor-side) | MUST | 5 | PENDING | AI_ASSIST |
| US-071 | Adaptive placement ML (page ⇄ vCPU) with fallback | COULD | 13 | PENDING | AI |

> Acceptance criteria (Gherkin) and per-story dependencies: see `../product_backlog.json`.
