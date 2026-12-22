# spec.md — US-020: RDMA backend (verbs/QPs) two-sided + READ one-sided

> **Feature:** `US-020` · **Epic:** E2 RDMA · **Priority:** MUST · **SP:** 8
> **Status:** `PROPOSED` — approved (P7) when its sprint is committed, **after passing Gate 0**.
> **Traceability:** RF-02, RNF-01 · backlog `US`=US-020 · `docs/pmo/01_requirements/epics/`
> **SDD focus:** the WHAT and the WHY. The HOW is written in `plan.md` when the sprint is planned.

## 1. Business context (BRS — ISO 29148)
Low-latency RDMA transport of the data plane. It is part of the functional PoC of ION Server (criteria C1-C3) and derives from the approved architecture (`docs/architecture/00_ION_Server_Architecture.md`).

## 2. User scenario (StRS)
As a DSM module, I want a low-latency RDMA transport for the data plane (RF-02, RNF-01).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Given two nodes with established QPs, When a 4 KiB page is transferred, Then the latency falls within the RNF-01 budget.

## 4. Functional requirements
- **FR-001** — The system must present coherent distributed shared memory across nodes (RF-02).
- **FR-002** — The system must meet the remote memory latency budget (RNF-01).

## 5. Edge cases
- Cross-node concurrency on the same resource (ping-pong / contention).
- Transport degradation to TCP/Soft-RoCE (correctness yes, RNF-01 no).
- Failure or restart of a participating node during the operation (see risk_register.yaml).

## 6. Success criteria (measurable — ISO/IEC 25010)
1. Performance efficiency: latency/throughput within budgets (RNF-01/02).
2. Traceability verified to RF-02, RNF-01 and automated acceptance criteria.
3. Meets the DoD (docs/pmo/03_development/definition_of_done.yaml) with ISO evidence.

> Concrete numeric thresholds (p99, % locality, coverage) are set in `plan.md`/`test_strategy.yaml` per target workload; here we set WHICH attribute is measured.

## 7. Key entities
See the architecture's conceptual model; the entities relevant to this feature are detailed in `plan.md`.

## 8. Verification (CoVe-RAG)
| Question | Source | OK |
|---|---|---|
| Does the feature trace to an RF in the ERS? | RF-02, RNF-01 | ✅ |
| Does it respect the x86-TSO floor if it touches memory? | ADR-003 | ✅ |
| Does it have measurable quality criteria? | §6 (ISO 25010) | ✅ |
| Does it respect control/data plane independence? | §2.4-g / ADR-008 | ✅ |

## 9. ISO map
- **ISO 9001:** this spec is a design record (status → ACCEPTED with reviewer).
- **ISO 25010:** §6 measurable attributes (performance_efficiency).
- **ISO 29148:** §1-§2 (BRS/StRS) separated from §4 (technical FRs).


### Approval (P7)
- [ ] Product Owner: __________ Date: ______  (approved when the sprint is committed, post Gate 0)
