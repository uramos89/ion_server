# spec.md — US-021: TCP / Soft-RoCE fallback for bootstrap and development

> **Feature:** `US-021` · **Epic:** E2 RDMA · **Priority:** MUST · **SP:** 3
> **Status:** `PROPOSED` — approved (P7) when its sprint is committed, **after passing Gate 0**.
> **Traceability:** RF-13 · backlog `US`=US-021 · `docs/pmo/01_requirements/epics/`
> **SDD focus:** the WHAT and the WHY. The HOW is written in `plan.md` when the sprint is planned.

## 1. Business context (BRS — ISO 29148)
Transport fallback for development and bootstrap. It is part of the functional PoC of ION Server (criteria C1-C3) and derives from the approved architecture (`docs/architecture/00_ION_Server_Architecture.md`).

## 2. User scenario (StRS)
As a developer, I want a backup transport to iterate without RDMA hardware, knowing that it cannot be used to measure RNF-01.

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Given an environment without an RDMA NIC, When Soft-RoCE/TCP is used, Then the DSM works for correctness tests (not performance).

## 4. Functional requirements
- **FR-001** — The system must discover nodes, assign roles and boot the aggregated VM (RF-13).

## 5. Edge cases
- Cross-node concurrency on the same resource (ping-pong / contention).
- Transport degradation to TCP/Soft-RoCE (correctness yes, RNF-01 no).
- Failure or restart of a participating node during the operation (see risk_register.yaml).

## 6. Success criteria (measurable — ISO/IEC 25010)
1. Maintainability: test coverage and a maintainable clean-room design.
2. Traceability verified to RF-13 and automated acceptance criteria.
3. Meets the DoD (docs/pmo/03_development/definition_of_done.yaml) with ISO evidence.

> Concrete numeric thresholds (p99, % locality, coverage) are set in `plan.md`/`test_strategy.yaml` per target workload; here we set WHICH attribute is measured.

## 7. Key entities
See the architecture's conceptual model; the entities relevant to this feature are detailed in `plan.md`.

## 8. Verification (CoVe-RAG)
| Question | Source | OK |
|---|---|---|
| Does the feature trace to an RF in the ERS? | RF-13 | ✅ |
| Does it respect the x86-TSO floor if it touches memory? | ADR-003 | ✅ |
| Does it have measurable quality criteria? | §6 (ISO 25010) | ✅ |
| Does it respect control/data plane independence? | §2.4-g / ADR-008 | ✅ |

## 9. ISO map
- **ISO 9001:** this spec is a design record (status → ACCEPTED with reviewer).
- **ISO 25010:** §6 measurable attributes (maintainability).
- **ISO 29148:** §1-§2 (BRS/StRS) separated from §4 (technical FRs).


### Approval (P7)
- [x] **Product Owner — ACCEPTED 2026-06-28** (when Sprint 3 was committed, with Gate 0 = conditional GO). ADR-009 note: the tuned TCP stopped being a "fallback" and is the PRIMARY transport of the datapath; the tuned version was implemented in US-001-T1 (`-race` green). Sprint 3 takes it to DONE under the DoD. RNF-01 measurement over the wire is pending (ACT-S2-01).
