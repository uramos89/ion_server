# ION Server — Development Onboarding (getting started)

> Minimal guide so that a developer (human or agent) can start contributing. The repository is already structured and governance is complete; here is the "where do I start".

## 1. Mental map in 30 seconds
- **`docs/pmo/`** = governance (what/why/when): constitution, backlog, epics, SDD specs, sprints, risks, ISO. **Start here.**
- **`docs/architecture/`** = technical decisions (ADRs, C4, verified research).
- **`docs/development/`** = how to build (plan, repo, API, tests, spike, backlog, this onboarding).
- **`code/dataplane/` · `code/control-plane/` · `code/console/`** = code skeleton (empty, by design).
- **`code/deploy/` · `code/test/` · `code/tools/`** = lab, tests, utilities.

## 2. Golden rule (non-negotiable)
**No code is written for a feature without its `spec.md` in `ACCEPTED` status** (constitution.md P4/P7), and the project is **gate-driven**: there is no product implementation before passing **Gate 0**. Today only `docs/pmo/specs/001-dsm-derisk-spike/` is ACCEPTED; the 21 PoC specs are `PROPOSED` (they are approved when their sprint is committed, post-gate).

## 3. Story workflow
1. Verify the **DoR** (`docs/pmo/03_development/definition_of_ready.yaml`) → status `READY`.
2. Confirm `spec.md` is `ACCEPTED` (P7). Write/update `plan.md` + `tasks.md`.
3. Implement in its subsystem (`code/dataplane/…` or `code/control-plane/…`), **Test-First** (P3).
4. Open a PR → **mandatory human review** (gate, P8). For `code/dataplane/dsm` or `vcpu`: the **coherence gate** (x86-TSO litmus) is blocking.
5. Verify the **DoD** (`definition_of_done.yaml`, includes ISO evidence) → status `DONE`.

## 4. Commands
```bash
make validate     # validates the governance artifacts (contract suite) — already operational
make deps-check   # invariant INV-1: code/dataplane/ does not import code/control-plane/
make proto        # (post-bootstrap) generates stubs from code/control-plane/proto
make build test   # (post-bootstrap) per subsystem, against code/tools/versions.env
```

## 5. What to do NOW (first 2 sprints)
- **Sprint 1 — Foundation** (`docs/pmo/01_requirements/sprints/sprint_01/`): set up the lab (US-003), finalize `code/tools/versions.env` (US-004, **pre-seeded**), issue the legal opinion (US-002). The repo skeleton and base CI **are already** in this commit.
- **Sprint 2 — Gate 0** (`sprint_02/`): run the DSM spike (US-001, spec ACCEPTED, tasks T1-T8) and deliver the **go/no-go** verdict.

## 6. Conventions
- Project working branch: **`main`** (team decision for this repo).
- Docs in English; identifiers and commits in technical English.
- SP ∈ Fibonacci; MoSCoW priority; AC in Gherkin. Every new technical decision → ADR in `docs/pmo/02_design/architecture/adr/`.
