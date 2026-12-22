# spec.md — US-091: Backend (Go): internal gRPC + REST/SSE gateway

> **Feature:** `US-091` · **Epic:** E9 ControlPlane · **Priority:** MUST · **SP:** 5
> **Status:** `PROPOSED` — approved (P7) when its sprint is committed, **after passing Gate 0**.
> **Traceability:** RF-28 · backlog `US`=US-091 · `docs/pmo/01_requirements/epics/`
> **SDD focus:** the WHAT and the WHY. The HOW is written in `plan.md` when the sprint is planned.

## 1. Business context (BRS — ISO 29148)
Control-plane backend (gRPC/REST/SSE). It is part of the ION Server functional PoC (criteria C1-C3) and derives from the approved architecture (`docs/architecture/00_ION_Server_Architecture.md`).

## 2. User scenario (StRS)
As the console I want a stable API toward the backend (RF-28).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Given the console, When it calls the REST/SSE API, Then the backend translates to gRPC toward the agents and responds according to the contracts in 12_Contratos_de_API.

## 4. Functional requirements
- **FR-001** — The system must expose a stable control-plane API (RF-28).

## 5. Edge cases
- Cross-node concurrency on the same resource (ping-pong / contention).
- Transport degradation to standard TCP over Ethernet (ADR-009: the datapath is already Ethernet/TCP, no RDMA/Soft-RoCE): correctness holds, RNF-01 (latency) only over cable.
- Failure or restart of a participating node during the operation (see risk_register.yaml).

## 6. Success criteria (measurable — ISO/IEC 25010)
1. Maintainability: test coverage and a maintainable clean-room design.
2. Security: access control, encryption and auditing where applicable (ISO 27001).
3. Traceability verified to RF-28 and automated acceptance criteria.

> The concrete numeric thresholds (p99, % locality, coverage) are set in `plan.md`/`test_strategy.yaml` per target load; here it is specified WHAT attribute is measured.

## 7. Key entities
See the conceptual model of the architecture; the entities relevant to this feature are detailed in `plan.md`.

## 8. Verification (CoVe-RAG)
| Question | Source | OK |
|---|---|---|
| Does the feature trace to an RF of the ERS? | RF-28 | ✅ |
| Does it respect the x86-TSO floor if it touches memory? | ADR-003 | ✅ |
| Does it have measurable quality criteria? | §6 (ISO 25010) | ✅ |
| Does it respect control/data plane independence? | §2.4-g / ADR-008 | ✅ |

## 9. ISO map
- **ISO 9001:** this spec is a design record (status → ACCEPTED with reviewer).
- **ISO 25010:** §6 measurable attributes (maintainability, security).
- **ISO 29148:** §1-§2 (BRS/StRS) separated from §4 (technical FRs).
- **ISO 27001:** applicable security controls (see plan.md).

### Approval (P7)
- [x] **Product Owner — ACCEPTED 2026-06-28** (added to Sprint 3 by PO decision, with Gate 0 = CONDITIONAL GO). The backend is implemented and hardened (coverage 91.3%, `-race` green on real Linux); Sprint 3 takes it to DONE under the DoD. Pending for production (outside US-091): role-based RBAC via OIDC claims → US-120.
