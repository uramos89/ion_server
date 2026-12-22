# spec.md — US-040: Virtual master-anchored TSC (offset/scaling)

> **Feature:** `US-040` · **Epic:** E4 Time · **Priority:** MUST · **SP:** 8
> **Status:** `PROPOSED` — approved (P7) when its sprint is committed, **after passing Gate 0**.
> **Traceability:** RF-12 · backlog `US`=US-040 · `docs/pmo/01_requirements/epics/`
> **SDD focus:** the WHAT and the WHY. The HOW is written in `plan.md` when the sprint is planned.

## 1. Business context (BRS — ISO 29148)
Virtual master-anchored TSC, monotonic across nodes. It is part of the functional ION Server PoC (criteria C1-C3) and derives from the approved architecture (`docs/architecture/00_ION_Server_Architecture.md`).

## 2. User scenario (StRS)
As a guest OS, I want a monotonic and coherent TSC across vCPUs on different nodes (RF-12).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Given a primary master node, When each node applies its VT-x offset/multiplier, Then the TSC visible to the guest is monotonic across nodes.

## 4. Functional requirements
- **FR-001** — The system must synchronize the guest's time across nodes (RF-12).

## 5. Edge cases
- Cross-node concurrency on the same resource (ping-pong / contention).
- Transport degradation to TCP/Soft-RoCE (correctness yes, RNF-01 no).
- Failure or restart of a participating node during the operation (see risk_register.yaml).

## 6. Success criteria (measurable — ISO/IEC 25010)
1. Reliability: zero corruption/no regressions under concurrency and failure.
2. Traceability verified to RF-12 and automated acceptance criteria.
3. Meets the DoD (docs/pmo/03_development/definition_of_done.yaml) with ISO evidence.

> The concrete numerical thresholds (p99, % locality, coverage) are set in `plan.md`/`test_strategy.yaml` per target load; here we fix WHICH attribute is measured.

## 7. Key entities
See the conceptual model of the architecture; the entities relevant to this feature are detailed in `plan.md`.

## 8. Verification (CoVe-RAG)
| Question | Source | OK |
|---|---|---|
| Does the feature trace to an RF of the ERS? | RF-12 | ✅ |
| Does it respect the x86-TSO floor if it touches memory? | ADR-003 | ✅ |
| Does it have measurable quality criteria? | §6 (ISO 25010) | ✅ |
| Does it respect control/data plane independence? | §2.4-g / ADR-008 | ✅ |

## 9. ISO mapping
- **ISO 9001:** this spec is a design record (status → ACCEPTED with reviewer).
- **ISO 25010:** §6 measurable attributes (reliability).
- **ISO 29148:** §1-§2 (BRS/StRS) separated from §4 (technical FRs).


### Approval (P7)
- [ ] Product Owner: __________ Date: ______  (approved when the sprint is committed, after Gate 0)
