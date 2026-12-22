# spec.md — US-032: Remote TLB shootdown with ACK

> **Feature:** `US-032` · **Epic:** E3 CPU · **Priority:** MUST · **SP:** 8
> **Status:** `PROPOSED` — approved (P7) when its sprint is committed, **after passing Gate 0**.
> **Traceability:** RF-10 · backlog `US`=US-032 · `docs/pmo/01_requirements/epics/`
> **SDD focus:** the WHAT and the WHY. The HOW is written in `plan.md` when the sprint is planned.

## 1. Business context (BRS — ISO 29148)
Coherent remote TLB shootdown with ACK. It is part of the functional ION Server PoC (criteria C1-C3) and derives from the approved architecture (`docs/architecture/00_ION_Server_Architecture.md`).

## 2. User scenario (StRS)
As a system, I want coherent TLB invalidations across nodes (RF-10).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Given a guest TLB shootdown, When it affects pages on another node, Then the remote invalidation is sent and an ACK is awaited before continuing.

## 4. Functional requirements
- **FR-001** — The system must keep atomics, barriers and TLB shootdowns coherent across nodes (RF-10).

## 5. Edge cases
- Cross-node concurrency on the same resource (ping-pong / contention).
- Transport degradation to TCP/Soft-RoCE (correctness yes, RNF-01 no).
- Failure or restart of a participating node during the operation (see risk_register.yaml).

## 6. Success criteria (measurable — ISO/IEC 25010)
1. Reliability: zero corruption/no regressions under concurrency and failure.
2. Traceability verified to RF-10 and automated acceptance criteria.
3. Meets the DoD (docs/pmo/03_development/definition_of_done.yaml) with ISO evidence.

> The concrete numerical thresholds (p99, % locality, coverage) are set in `plan.md`/`test_strategy.yaml` per target load; here we fix WHICH attribute is measured.

## 7. Key entities
See the conceptual model of the architecture; the entities relevant to this feature are detailed in `plan.md`.

## 8. Verification (CoVe-RAG)
| Question | Source | OK |
|---|---|---|
| Does the feature trace to an RF of the ERS? | RF-10 | ✅ |
| Does it respect the x86-TSO floor if it touches memory? | ADR-003 | ✅ |
| Does it have measurable quality criteria? | §6 (ISO 25010) | ✅ |
| Does it respect control/data plane independence? | §2.4-g / ADR-008 | ✅ |

## 9. ISO mapping
- **ISO 9001:** this spec is a design record (status → ACCEPTED with reviewer).
- **ISO 25010:** §6 measurable attributes (reliability).
- **ISO 29148:** §1-§2 (BRS/StRS) separated from §4 (technical FRs).


### Approval (P7)
- [ ] Product Owner: __________ Date: ______  (approved when the sprint is committed, after Gate 0)
