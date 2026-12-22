# spec.md — US-110: Console MVP: unified resources + guest lifecycle

> **Feature:** `US-110` · **Epic:** E11 Console · **Priority:** MUST · **SP:** 8
> **Status:** `PROPOSED` — approved (P7) when its sprint is committed, **after passing Gate 0**.
> **Traceability:** RF-20, RF-21, RF-23 · backlog `US`=US-110 · `docs/pmo/01_requirements/epics/`
> **SDD focus:** the WHAT and the WHY. The HOW is written in `plan.md` when the sprint is planned.

## 1. Business context (BRS — ISO 29148)
Console MVP: unified resources + lifecycle. It is part of the ION Server functional PoC (criteria C1-C3) and derives from the approved architecture (`docs/architecture/00_ION_Server_Architecture.md`).

## 2. User scenario (StRS)
As an operator I want to compose the VM, boot the guest and view unified resources from the console (RF-20, RF-21, RF-23).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Given the control plane is active, When I operate from the console, Then I compose the machine, boot the guest and see unified resources in real time without a per-node CLI (criterion C7).

## 4. Functional requirements
- **FR-001** — The system must provide a single web administration console (RF-20).
- **FR-002** — The system must display the unified resources in real time (RF-21).
- **FR-003** — The system must control the guest lifecycle (RF-23).

## 5. Edge cases
- Cross-node concurrency on the same resource (ping-pong / contention).
- Transport degradation to standard TCP over Ethernet (ADR-009: no RDMA/Soft-RoCE): correctness holds, RNF-01 only over cable.
- Failure or restart of a participating node during the operation (see risk_register.yaml).

## 6. Success criteria (measurable — ISO/IEC 25010)
1. Functional suitability: the behavior meets the acceptance scenarios.
2. Usability: the operator completes the workflow without a per-node CLI.
3. Traceability verified to RF-20, RF-21, RF-23 and automated acceptance criteria.

> The concrete numeric thresholds (p99, % locality, coverage) are set in `plan.md`/`test_strategy.yaml` per target load; here it is specified WHAT attribute is measured.

## 7. Key entities
See the conceptual model of the architecture; the entities relevant to this feature are detailed in `plan.md`.

## 8. Verification (CoVe-RAG)
| Question | Source | OK |
|---|---|---|
| Does the feature trace to an RF of the ERS? | RF-20, RF-21, RF-23 | ✅ |
| Does it respect the x86-TSO floor if it touches memory? | ADR-003 | ✅ |
| Does it have measurable quality criteria? | §6 (ISO 25010) | ✅ |
| Does it respect control/data plane independence? | §2.4-g / ADR-008 | ✅ |

## 9. ISO map
- **ISO 9001:** this spec is a design record (status → ACCEPTED with reviewer).
- **ISO 25010:** §6 measurable attributes (functional_suitability, usability).
- **ISO 29148:** §1-§2 (BRS/StRS) separated from §4 (technical FRs).


### Approval (P7)
- [x] **Product Owner — ACCEPTED 2026-06-28** (added to Sprint 3, autonomous mode). MVP implemented: `code/console` (embedded vanilla UI + reverse proxy to the backend) + `cmd/console`. Verified end-to-end LIVE (lab-node-0): index served, proxy forwards Authorization, end-to-end RBAC (no token 401, viewer 403 on mutation, operator 200); package coverage 93.3%, `-race` green. Pending DONE: human code review (P8). Out of the MVP (US-111/112): topology/heat map, OIDC login.
