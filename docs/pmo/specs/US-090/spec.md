# spec.md — US-090: Per-node agent (Go): /metrics + gRPC lifecycle

> **Feature:** `US-090` · **Epic:** E9 ControlPlane · **Priority:** MUST · **SP:** 5
> **Status:** `PROPOSED` — approved (P7) when its sprint is committed, **after passing Gate 0**.
> **Traceability:** RF-22, RF-28 · backlog `US`=US-090 · `docs/pmo/01_requirements/epics/`
> **SDD focus:** the WHAT and the WHY. The HOW is written in `plan.md` when the sprint is planned.

## 1. Business context (BRS — ISO 29148)
Per-node agent: telemetry + commands. It is part of the ION Server functional PoC (criteria C1-C3) and derives from the approved architecture (`docs/architecture/00_ION_Server_Architecture.md`).

## 2. User scenario (StRS)
As the control plane I want a lightweight agent per node that reports telemetry and executes orders (RF-28, RF-22).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Given a node with the agent, When the backend requests inventory or a lifecycle command, Then the agent responds via gRPC and exposes /metrics.

## 4. Functional requirements
- **FR-001** — The system must manage the lifecycle of the nodes (RF-22).
- **FR-002** — The system must expose a stable control-plane API (RF-28).

## 5. Edge cases
- Cross-node concurrency on the same resource (ping-pong / contention).
- Degradation of the transport to TCP/Soft-RoCE (correctness holds, RNF-01 does not).
- Failure or restart of a participating node during the operation (see risk_register.yaml).

## 6. Success criteria (measurable — ISO/IEC 25010)
1. Maintainability: test coverage and a maintainable clean-room design.
2. Traceability verified to RF-22, RF-28 and automated acceptance criteria.
3. Meets the DoD (docs/pmo/03_development/definition_of_done.yaml) with ISO evidence.

> The concrete numeric thresholds (p99, % locality, coverage) are set in `plan.md`/`test_strategy.yaml` per target load; here it is specified WHAT attribute is measured.

## 7. Key entities
See the conceptual model of the architecture; the entities relevant to this feature are detailed in `plan.md`.

## 8. Verification (CoVe-RAG)
| Question | Source | OK |
|---|---|---|
| Does the feature trace to an RF of the ERS? | RF-22, RF-28 | ✅ |
| Does it respect the x86-TSO floor if it touches memory? | ADR-003 | ✅ |
| Does it have measurable quality criteria? | §6 (ISO 25010) | ✅ |
| Does it respect control/data plane independence? | §2.4-g / ADR-008 | ✅ |

## 9. ISO map
- **ISO 9001:** this spec is a design record (status → ACCEPTED with reviewer).
- **ISO 25010:** §6 measurable attributes (maintainability).
- **ISO 29148:** §1-§2 (BRS/StRS) separated from §4 (technical FRs).


### Approval (P7)
- [x] **Product Owner — ACCEPTED 2026-06-28** (when committing Sprint 3, with Gate 0 = CONDITIONAL GO). The code is already implemented and verified with `-race` on `main`; Sprint 3 takes it to DONE under the DoD (human review + tests + ISO evidence). Technical confirmation from the kernel engineer = 2nd P7/P8 control for anything touching low-level datapath.
