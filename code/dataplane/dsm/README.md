# `code/dataplane/dsm`

**Epic:** E1  ·  **Traceability:** RF-02/03/04/05; specs 001 (spike), US-010..016

## Responsibility
Coherent distributed shared memory over the network (Ivy/MSI). Core and bottleneck of the product.

## Status
🟡 **Skeleton.** No implementation yet (gate-driven: product code starts after the **Gate 0**, see `docs/pmo/01_requirements/sprints/sprint_02/`). This directory fixes the structure and the contract; the implementation is carried out within the corresponding approved spec(s) (`docs/pmo/specs/`).

## Rules
- Follows `docs/pmo/03_development/coding_standards.yaml`.
- `code/dataplane/` **does not** import `code/control-plane/` (rule verified in CI → invariant INV-1).
- Every implementation must trace to an ACCEPTED `spec.md` and meet the DoD (`docs/pmo/03_development/definition_of_done.yaml`).
