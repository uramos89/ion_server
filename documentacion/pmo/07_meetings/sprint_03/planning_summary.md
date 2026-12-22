# Sprint 3 — Planning Summary (PoC: control-plane a DONE)

- **Contexto:** primer sprint POST-GATE. Gate 0 cerrado el 2026-06-28 con **GO condicional** (ver `07_meetings/sprint_02/retro_actions.json`). Condición abierta: medición RNF-01 sobre cable (ACT-S2-01).
- **Objetivo:** regularizar bajo spec ACCEPTED y llevar a **DONE** el control-plane ya de-riskeado, a 2 nodos. Cierra **ACT-03** (deuda P4 del Sprint 1).
- **Capacidad / compromiso:** ~13 SP.
- **Comprometido (13 SP):**
  - **US-090** — Agente por nodo (gRPC + /metrics) · 5 SP · AI · spec ACCEPTED.
  - **US-100** — Exporter de métricas DSM (catálogo `ion_*`) · 5 SP · AI · spec ACCEPTED.
  - **US-021** — Transporte TCP afinado del datapath (ADR-009) · 3 SP · AI_ASSIST · spec ACCEPTED.
- **Stream paralelo HUMANO (fuera de este backlog):** datapath de kernel (US-010 EPT hook, US-030 vCPU agregada, US-050 ACPI/SMBIOS, US-051 bootstrap).
- **Definition of Done:** spec ACCEPTED (hecho) + tests ≥80 % + `-race` verde + criterios verificados + **code review humano (P8, gate)** + evidencia ISO 9001/25010 + `spec_fidelity`.
- **No-objetivo:** features nuevas de kernel, sub-página, FT, >2 nodos, ML.
- **Riesgo arrastrado:** GO condicional — si RNF-01 sobre cable no cumple, se re-evalúa el alcance del PoC (no afecta el valor del control-plane).
