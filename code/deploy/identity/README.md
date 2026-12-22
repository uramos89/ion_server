# `code/deploy/identity`

**Epic:** E12  ·  **Traceability:** RF-27; US-120

## Responsibility
OIDC IdP (Keycloak/Dex) for the console's RBAC/TLS.

## Status
🟡 **Skeleton.** No implementation yet (gate-driven: product code starts after the **Gate 0**, see `docs/pmo/01_requirements/sprints/sprint_02/`). This directory fixes the structure and the contract; the implementation is carried out within the corresponding approved spec(s) (`docs/pmo/specs/`).

## Rules
- Follows `docs/pmo/03_development/coding_standards.yaml`.
- `code/dataplane/` **does not** import `code/control-plane/` (rule verified in CI → invariant INV-1).
- Every implementation must trace to an ACCEPTED `spec.md` and meet the DoD (`docs/pmo/03_development/definition_of_done.yaml`).
