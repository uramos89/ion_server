# ION Server — Constitution (Project Governance)

> Root governance artifact (Phase 0 SDD). Combines the principles of **Spec-Driven Development** (GitHub Spec Kit) with the **Scrum Guide 2020** and conformance with the **ISO 9001, 25000, 27001, 42001, 21500, 29148** standards.
> Every specification (`spec.md`), plan (`plan.md`) and task (`tasks.md`) **must** be traceable to this constitution. Changes to this document are approved by a human at the Retrospective (Inspect and Adapt).
>
> **Version:** 1.0.0 · **Status:** ACCEPTED · **Ratified by:** Product Owner + Scrum Master (human) · **Last updated:** 2026-06-25

---

## 1. Foundational principles (non-negotiable)

### P1 — Library-First
Every functionality starts as an **independent library that is testable in isolation**, not as code coupled to the application. For ION Server this maps to the subsystems of `code/dataplane/` (dsm, vcpu, time, io, boot, ft) and to the Go modules of `code/control-plane/` (see `docs/development/11_Repository_Structure_and_Environment.md`).

### P2 — Command-Line Interface (CLI) Mandate
Every library **must** expose a text interface (CLI or verifiable API) that allows its validation by humans **and** by AI agents without a GUI. Operational justification: the team is AI-intensive with gates; agents verify through text. Examples: the DSM spike exposes a test binary with textual output of latencies/coherence; the node agent exposes `/metrics` and `gRPC`.

### P3 — Test-First Imperative
Tests **precede** implementation and are part of the *Definition of Done* (see `03_development/definition_of_done.yaml`). For low-level subsystems (DSM/vCPU), the *coherence gate* (x86-TSO litmus tests, criterion C3) is blocking: no implementation is accepted without its correctness test passing.

### P4 — Transparency (the specification is the central artifact)
`spec.md` is the atomic unit of communication, understandable by business and engineering. **Code is derived from the specification, not the other way around.** Writing implementation code outside the context of an approved spec is prohibited.

### P5 — Inspect and Adapt
After each Sprint, the specification, plans and this constitution may be refined based on the Sprint Review and the Retrospective. The cycle closes with a **Specification Fidelity Verification Report** (spec.md vs. implementation).

### P6 — Traceable Regulatory Compliance
Every architecture or process decision **must** be justified and traceable to a requirement of the adopted ISO standards (see §3 and `iso_compliance_map.md`). Without mapped ISO evidence, a story cannot be closed.

### P7 — Human-in-the-Loop on the "what" and the "why" *(negative constraint on the agent)*
The strategic reasoning — the **what** (spec scope) and the **why** (business objective) — **requires explicit human approval** before moving on to `plan.md`. AI agents execute the **how** within already-approved specs. A `spec.md` remains in status `PROPOSED` until a human marks it `ACCEPTED`.

### P8 — Human-in-the-Loop bottleneck (predictability)
The throughput of autonomous agents is limited by the **review capacity of the human team**. A backlog of unverified Pull Requests destroys sprint predictability; unreviewed PRs count as *undone* work.

---

## 2. How ION Server is governed (project-specific application)

- **Nature of the project:** very low-level systems engineering (hypervisor/kernel/DSM), not a conventional application. The dominant risk is **coherent DSM over the network** (see `docs/architecture/00_ION_Server_Architecture.md`).
- **Gate-driven governance:** the project is *gate-driven*. **No product implementation sprint is committed before passing Gate 0** (DSM de-risk spike + *freedom-to-operate* opinion on patent US 10,853,119). See `01_requirements/release_plan.yaml`.
- **Team model (AI-intensive + gates):** work attribution (Work Attribution) follows `06_project_management/team_agreement.yaml`. Hard rule: low-level correctness and consistency work (DSM, atomics, x86-TSO) is led by a senior human kernel engineer; AI agents produce the control plane, telemetry, tests and scaffolding, always subject to a human review gate.
- **Architecture decisions already made** live as ADRs in `docs/architecture/00_ION_Server_Architecture.md` (ADR-001…008); new ADRs are recorded in `02_design/architecture/adr/`.

---

## 3. ISO conformance framework (embedded quality baseline)

All six standards are mandatory for ION Server. Each one imposes verifiable controls on the spec/plan/DoD:

| Standard | What it requires in this project | Where it is evidenced |
|---|---|---|
| **ISO 9001** (Cl. 8.3 Design and development) | Development process defined, documented and controlled; `spec.md` as the record of design requirements with review/approval. | `spec.md` (status ACCEPTED + reviewer), `definition_of_done.yaml` |
| **ISO/IEC 25000–25010** (SQuaRE) | Success criteria with **measurable** quality attributes (reliability, performance efficiency, security, maintainability). If they are missing, the agent automatically creates a task to define them. | *Success criteria* section of each `spec.md`; `04_testing/test_strategy.yaml` |
| **ISO/IEC 27001** (Security) | Explicit security controls in `plan.md` (inter-node encryption RF-19, RBAC/TLS/audit RF-27); security validation in the DoD. | `plan.md`, `definition_of_done.yaml`, ADR-008 |
| **ISO/IEC 42001** (AI Management) | For Phase 2 (locality ML and failure prediction): risk governance, bias control, model performance metrics and a deterministic *fallback*. | `spec.md` of ML features, `iso_compliance_map.md` |
| **ISO 21500** (Project management) | The decomposition (`plan.md`/`tasks.md`) covers integration, scope, time, cost, quality, resources, communications, risks and procurement. | `release_plan.yaml`, `06_project_management/` |
| **ISO/IEC 29148** (Requirements engineering) | `spec.md` separates business requirements (BRS) from stakeholder (StRS) and technical requirements; requirements are verifiable and unambiguous. | Structure of `spec.md` (§ business vs. technical) |

**CoVe-RAG (anti-hallucination):** before delivering any `spec.md`, the agent generates a set of *verification questions* and answers them **exclusively** using this constitution or the cited ISO standards, cross-checking them. The *Verification (CoVe)* section of each spec documents this step.

---

## 4. Global formatting rules (mandatory)

- **Story Points:** strictly Fibonacci → `1, 2, 3, 5, 8, 13, 21`.
- **Priority:** MoSCoW → `MUST | SHOULD | COULD | WONT`.
- **Acceptance criteria:** Gherkin with 3 clauses (`Given… / When… / Then…`). Multiple scenarios separated by `---`.
- **Definition of Ready / Done:** a story moves to `READY` only if it meets `definition_of_ready.yaml`; it is marked `DONE` only after `definition_of_done.yaml` (which includes ISO evidence).
- **Story states:** `PENDING → READY → IN_PROGRESS → DONE`.

---

## 5. Amendments

This document is a living one. Amendments are proposed at the Retrospective, recorded with a semantic version increment, and require human approval (Product Owner + Scrum Master). The amendment history is noted at the foot of this file.

| Version | Date | Change | Approved by |
|---|---|---|---|
| 1.0.0 | 2026-06-25 | Initial ION Server constitution | PO + SM (human) |
