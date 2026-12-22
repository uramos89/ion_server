# Sprint 3 — Planning Summary (PoC: control-plane to DONE)

- **Context:** first POST-GATE sprint. Gate 0 closed 2026-06-28 with **conditional GO** (see `07_meetings/sprint_02/retro_actions.json`). Open condition: RNF-01 measurement over cable (ACT-S2-01).
- **Goal:** regularize under ACCEPTED spec and bring the already de-risked control plane to **DONE**, on 2 nodes. Closes **ACT-03** (P4 debt from Sprint 1).
- **Capacity / commitment:** ~13 SP.
- **Committed (13 SP):**
  - **US-090** — Per-node agent (gRPC + /metrics) · 5 SP · AI · spec ACCEPTED.
  - **US-100** — DSM metrics exporter (`ion_*` catalog) · 5 SP · AI · spec ACCEPTED.
  - **US-021** — Tuned TCP transport of the datapath (ADR-009) · 3 SP · AI_ASSIST · spec ACCEPTED.
- **Parallel HUMAN stream (outside this backlog):** kernel datapath (US-010 EPT hook, US-030 aggregated vCPU, US-050 ACPI/SMBIOS, US-051 bootstrap).
- **Definition of Done:** spec ACCEPTED (done) + tests ≥80 % + `-race` green + verified criteria + **human code review (P8, gate)** + ISO 9001/25010 evidence + `spec_fidelity`.
- **Non-goals:** new kernel features, sub-page, FT, >2 nodes, ML.
- **Carried-over risk:** conditional GO — if RNF-01 over cable is not met, the PoC scope is re-evaluated (this does not affect the control plane's value).
