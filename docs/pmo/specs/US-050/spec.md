# spec.md — US-050: Synthetic ACPI/SMBIOS tables (MADT/SRAT/SLIT, NUMA-over-fabric)

> **Feature:** `US-050` · **Epic:** E5 Boot · **Priority:** MUST · **SP:** 8
> **Status:** `PROPOSED` — approved (P7) when its sprint is committed, **after passing Gate 0**.
> **Traceability:** RF-14, RF-15 · backlog `US`=US-050 · `docs/pmo/01_requirements/epics/`
> **SDD focus:** the WHAT and the WHY. The HOW is written in `plan.md` when the sprint is planned.

## 1. Business context (BRS — ISO 29148)
Aggregated presentation (NUMA-over-fabric) — defines the product. It is part of the functional PoC of ION Server (criteria C1-C3) and derives from the approved architecture (`docs/architecture/00_ION_Server_Architecture.md`).

## 2. User scenario (StRS)
As a guest OS, I want to see the aggregated CPU and RAM through standard interfaces (RF-14 — defines the product).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Given N nodes, When the guest boots, Then `free -h` shows ≈N×R, `lscpu` shows N NUMA nodes and `numactl --hardware` reproduces the SLIT (criterion C1).

## 4. Functional requirements
- **FR-001** — The system must present the aggregated CPU and RAM through standard OS interfaces (RF-14).
- **FR-002** — The system must support an unmodified Linux guest OS (RF-15).

## 5. Edge cases
- Cross-node concurrency on the same resource (ping-pong / contention).
- Transport degradation to TCP/Soft-RoCE (correctness yes, RNF-01 no).
- Failure or restart of a participating node during the operation (see risk_register.yaml).

## 6. Success criteria (measurable — ISO/IEC 25010)
1. Functional suitability: the behavior meets the acceptance scenarios.
2. Traceability verified to RF-14, RF-15 and automated acceptance criteria.
3. Meets the DoD (docs/pmo/03_development/definition_of_done.yaml) with ISO evidence.

> Concrete numeric thresholds (p99, % locality, coverage) are set in `plan.md`/`test_strategy.yaml` per target workload; here we set WHICH attribute is measured.

## 7. Key entities
See the architecture's conceptual model; the entities relevant to this feature are detailed in `plan.md`.

## 8. Verification (CoVe-RAG)
| Question | Source | OK |
|---|---|---|
| Does the feature trace to an RF in the ERS? | RF-14, RF-15 | ✅ |
| Does it respect the x86-TSO floor if it touches memory? | ADR-003 | ✅ |
| Does it have measurable quality criteria? | §6 (ISO 25010) | ✅ |
| Does it respect control/data plane independence? | §2.4-g / ADR-008 | ✅ |

## 9. ISO map
- **ISO 9001:** this spec is a design record (status → ACCEPTED with reviewer).
- **ISO 25010:** §6 measurable attributes (functional_suitability).
- **ISO 29148:** §1-§2 (BRS/StRS) separated from §4 (technical FRs).


### Approval (P7)
- [ ] Product Owner: __________ Date: ______  (approved when the sprint is committed, post Gate 0)
