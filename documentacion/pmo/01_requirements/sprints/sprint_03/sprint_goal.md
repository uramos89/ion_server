# Sprint 3 — Sprint Goal (PoC: control-plane a DONE)

**Regularizar bajo spec ACCEPTED y llevar a DONE el control-plane ya de-riskeado, operativo a 2 nodos.** Cierra la deuda P4 (ACT-03 del Sprint 1).

Primer sprint **POST-GATE** (Gate 0 = **GO condicional**, Sprint 2). El número de viabilidad RNF-01 sobre cable sigue condicionado (ACT-S2-01); **este sprint NO depende de él** (es control-plane, software puro, sin kernel ni cable).

- **Tipo:** poc · **Duración:** 1 semana (ventana nominal 2026-07-13 → 07-17, modo entrega continua) · **Compromiso:** 13 SP
- **Historias:** US-090 (agente, 5 SP) · US-100 (exporter, 5 SP) · US-021 (transporte, 3 SP).
- **Stream paralelo HUMANO** (no en este backlog): datapath de kernel (US-010 EPT hook, US-030 vCPU agregada, …).
- **No-objetivo:** features nuevas de datapath de kernel, sub-página, FT, >2 nodos, ML.

## Definition of Done del sprint
Cada historia a DONE exige (DoD global): **spec ACCEPTED** (hecho 2026-06-28), tests (≥80 % + `-race` verde), criterios de aceptación verificados, **code review humano (P8, gate bloqueante)**, y evidencia ISO (9001/25010) + `spec_fidelity`.

## Riesgo arrastrado (honestidad)
Gate 0 es GO **condicional**: si la medición RNF-01 sobre Ethernet cableado (ACT-S2-01) no cumple (slowdown ≤ 5×, hit-rate ≥ 99.2 %), se re-evalúa el alcance del PoC. El control-plane de este sprint es valioso con independencia de esa medición.
