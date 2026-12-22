# ISO Compliance Map — ION Server

> Conformance map for the 6 adopted standards. Human-readable version; the structured equivalent for the validation suite is in `iso_compliance_map.json`.
> Principle (constitution.md P6): without mapped ISO evidence, a story cannot be closed.

| Standard | What it requires | Evidence in this repo | Continuous verification |
|---|---|---|---|
| **ISO 9001** (Cl. 8.3) | Design/development process defined, documented and controlled. | `memory/constitution.md`; `spec.md` as requirements record with status ACCEPTED + reviewer (P7). | DoD: `iso9001_design_record_updated`. |
| **ISO/IEC 25000–25010** (SQuaRE) | Success criteria with measurable quality attributes. | `spec.md` §Success criteria (≥3, technology-agnostic); `04_testing/test_strategy.yaml` maps performance/reliability/security/maintainability; RNF-01/02/03. | DoD: `iso25010_quality_attributes_measured`. If metrics are missing, the agent creates an automatic task. |
| **ISO/IEC 27001** | Explicit security controls; security validation in the "Done". | `plan.md` (inter-node encryption RF-19, RBAC/TLS/audit RF-27); ADR-008; segregated management network. | DoD: `iso27001_security_validation_passed` (when applicable). |
| **ISO/IEC 42001** (AI management) | Risk governance, bias control, model metrics and *fallback* for AI features. | **PLANNED (Phase 2)** — the specs US-071 (locality ML) and US-081 (failure prediction) with risk governance, bias control, model metrics and deterministic *fallback* **do not yet exist**; they will be written when Phase 2 is committed. | DoD: `iso42001_ai_governance_checked` (Phase 2 gate). |
| **ISO 21500** (Project management) | Coverage of integration, scope, time, cost, quality, resources, communications, risks, procurement. | `project_charter.md`, `release_plan.yaml`, `capacity_calendar.yaml`, `team_agreement.yaml`. | Review per sprint (planning/review/retro). |
| **ISO/IEC 29148** (Requirements engineering) | Separate business (BRS) / stakeholder (StRS) / technical requirements; verifiable and unambiguous. | `spec.md` §1-§2 (BRS/StRS) vs §5 (technical FRs); numbered FR-XXX; RF/RNF traceability to the ERS. | DoR: `has_approved_spec_md`. |

## CoVe-RAG (anti-hallucination)
Each `spec.md` includes a *Verification (CoVe)* section whose questions are answered **exclusively** using `constitution.md` or the cited ISO standards, with cross-comparison before marking the spec as ACCEPTED.

## How to run the contract validation suite
The structure of `iso_compliance_map.json` complies with the schema expected by `ScrumSDDValidator.validate_iso_compliance` (each standard with non-empty `evidence`). The contract's Python suite can be run against an `agent_output` that references real `spec.md`/`plan.md` files from `specs/001-dsm-derisk-spike/`.
