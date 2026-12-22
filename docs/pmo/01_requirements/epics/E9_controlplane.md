# Epic E9 ControlPlane

> **Phase:** PoC · **Total story points:** 10 · **Stories:** 2

## Objective
Decoupled control plane: per-node agent + backend (Go), gRPC/REST API.

## Success metrics
- API operational according to the contracts
- INV-1: control-plane failure does not affect the guest

## Key risk
Maintaining control/data plane independence as a testable invariant.

## Stories

| ID | Title | Priority | SP | Status | Attribution |
|---|---|---|---|---|---|
| US-090 | Per-node agent (Go): /metrics + gRPC lifecycle | MUST | 5 | PENDING | AI |
| US-091 | Backend (Go): internal gRPC + REST/SSE gateway | MUST | 5 | PENDING | AI |

> Acceptance criteria (Gherkin) and per-story dependencies: see `../product_backlog.json`.
