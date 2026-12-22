# Contributing to ION Server

Before writing a single line of code, read `docs/development/16_Development_Onboarding.md` and `docs/pmo/memory/constitution.md`.

## Hard rules
1. **Spec-first (P4/P7):** no feature is implemented without its `spec.md` in `ACCEPTED` status.
2. **Gate-driven:** there is no product implementation before passing **Gate 0** (`docs/pmo/01_requirements/sprints/sprint_02/`).
3. **Test-First (P3):** tests precede the implementation; they are part of the DoD.
4. **Mandatory human review (P8):** every PR is reviewed; unreviewed PRs are WIP that slows the sprint.
5. **Coherence gate:** changes in `code/dataplane/dsm` or `code/dataplane/vcpu` require x86-TSO litmus green (criterion C3) — blocking.
6. **Dependency rule (INV-1):** `code/dataplane/` does not import `code/control-plane/` (`make deps-check` in CI).
7. **Traceability:** every PR references its story (`US-XXX`) and its `spec.md`; every new technical decision adds an ADR.

## PR workflow
1. `make validate && make deps-check` locally.
2. Meet the DoR before starting, the DoD before closing (`docs/pmo/03_development/`).
3. Branch and push to **`main`** (repo convention). Commit messages in technical English.

## Definition of Done (summary)
Code review ✓ · Test-First ✓ · unit ≥80% ✓ · integration ✓ · AC verified ✓ · docs ✓ · ISO evidence (9001/25010/27001/42001 as applicable) ✓ · spec↔implementation fidelity ✓.
