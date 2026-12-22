# `code/dataplane/kmod`

**Epic:** E1  ·  **Traceability:** ADR-002; RF-04

## Responsibility
Clean-room KVM extension (TDP MMU hooks). Do NOT copy GiantVM (ADR-002).

## Status
🟡 **Skeleton.** No implementation yet (gate-driven: product code starts after the **Gate 0**, see `docs/pmo/01_requirements/sprints/sprint_02/`). This directory fixes the structure and the contract; the implementation is carried out within the corresponding approved spec(s) (`docs/pmo/specs/`).

## Rules
- Follows `docs/pmo/03_development/coding_standards.yaml`.
- `code/dataplane/` **does not** import `code/control-plane/` (rule verified in CI → invariant INV-1).
- Every implementation must trace to an ACCEPTED `spec.md` and meet the DoD (`docs/pmo/03_development/definition_of_done.yaml`).
