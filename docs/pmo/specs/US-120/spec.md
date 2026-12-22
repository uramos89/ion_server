# spec.md — US-120: OIDC + RBAC + TLS + audit logging (console)

> **Feature:** `US-120` · **Epic:** E12 Security · **Priority:** MUST · **SP:** 5
> **Status:** `PROPOSED` — approved (P7) when its sprint is committed, **after passing Gate 0**.
> **Traceability:** RF-27 · backlog `US`=US-120 · `docs/pmo/01_requirements/epics/`
> **SDD focus:** the WHAT and the WHY. The HOW is written in `plan.md` when the sprint is planned.

## 1. Business context (BRS — ISO 29148)
OIDC/RBAC/TLS/audit in the console (ISO 27001). It is part of the ION Server functional PoC (criteria C1-C3) and derives from the approved architecture (`docs/architecture/00_ION_Server_Architecture.md`).

## 2. User scenario (StRS)
As an organization I want authentication/authorization and auditing in the console (RF-27, ISO 27001).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Given a user, When they perform a control action, Then a valid OIDC JWT is required, they are authorized by role (RBAC), and the action is recorded in the audit log with an audit_id.

## 4. Functional requirements
- **FR-001** — The system must secure the console (RBAC/TLS/audit) (RF-27).

## 5. Edge cases
- Cross-node concurrency on the same resource (ping-pong / contention).
- Transport degradation to standard TCP over Ethernet (ADR-009: no RDMA/Soft-RoCE): correctness holds, RNF-01 only over cable.
- Failure or restart of a participating node during the operation (see risk_register.yaml).

## 6. Success criteria (measurable — ISO/IEC 25010)
1. Security: access control, encryption and auditing where applicable (ISO 27001).
2. Traceability verified to RF-27 and automated acceptance criteria.
3. Meets the DoD (docs/pmo/03_development/definition_of_done.yaml) with ISO evidence.

> The concrete numeric thresholds (p99, % locality, coverage) are set in `plan.md`/`test_strategy.yaml` per target load; here it is specified WHAT attribute is measured.

## 7. Key entities
See the conceptual model of the architecture; the entities relevant to this feature are detailed in `plan.md`.

## 8. Verification (CoVe-RAG)
| Question | Source | OK |
|---|---|---|
| Does the feature trace to an RF of the ERS? | RF-27 | ✅ |
| Does it respect the x86-TSO floor if it touches memory? | ADR-003 | ✅ |
| Does it have measurable quality criteria? | §6 (ISO 25010) | ✅ |
| Does it respect control/data plane independence? | §2.4-g / ADR-008 | ✅ |

## 9. ISO map
- **ISO 9001:** this spec is a design record (status → ACCEPTED with reviewer).
- **ISO 25010:** §6 measurable attributes (security).
- **ISO 29148:** §1-§2 (BRS/StRS) separated from §4 (technical FRs).
- **ISO 27001:** applicable security controls (see plan.md).

### Approval (P7)
- [x] **Product Owner — ACCEPTED (partial) 2026-06-28** for the **role-based RBAC** slice (PO decision; closes the finding from the Sprint 3 adversarial review). Implemented: authorization by role claims (viewer/operator/admin) via **HS256** JWT in the backend, mutations require ≥ operator, subject recorded in the audit log; authz tests (viewer does not mutate → 403, operator does → 200, rejections 401); `-race` green, backend coverage 91.5%.
- [ ] **Pending for the rest of US-120** (not in this slice): **real OIDC** (RS256 + JWKS/IdP discovery, replaces HS256), **TLS** for the console↔backend channel, and durable auditing. They remain for when US-120 is planned in full.
- [ ] Senior kernel / security engineer (human): _______________ *(security review recommended before production)*
