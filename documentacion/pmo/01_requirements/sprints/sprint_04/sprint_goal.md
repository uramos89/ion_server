# Sprint 4 — Sprint Goal (PoC: observabilidad/operabilidad + visualización)

**Completar el alcance AI-doable del control-plane/consola del PoC**, llevando a DONE: localidad (US-070), salud + drain de nodo (US-080) y la visualización de topología/heatmap (US-111).

Segundo sprint POST-GATE (Gate 0 = GO condicional). El número de viabilidad RNF-01 sigue condicionado al **cable** (ACT-S2-01); este sprint NO depende de él.

- **Tipo:** poc · **Duración:** 1 semana (ventana nominal 2026-07-20 → 07-24, modo entrega continua) · **Compromiso:** 15 SP
- **Historias:** US-070 (localidad, 5) · US-080 (salud/drain, 5) · US-111 (consola topología/heatmap, 5).
- **No-objetivo:** datapath de kernel (US-010/030/050/051 = HUMANO), OIDC/TLS (US-120 completo), >2 nodos.

## Atención honesta (critical path)
El **avance del PRODUCTO** (hipervisor real) pasa por **trabajo de kernel HUMANO** (hooks EPT, vCPU agregada, boot) y por el **cable** para el número del Gate 0. Este sprint es el **último gran bloque AI-doable** del plano de control: tras él, el progreso depende de esas dos acciones humanas/hardware.

## Definition of Done
Cada historia: spec ACCEPTED + tests (≥80 % + `-race`) + criterios verificados + **revisión** (auditoría MoE o humana) + evidencia ISO. US-080 entrega la parte **control-plane** (salud + orquestación de drain); el drain real de páginas/vCPU depende del datapath (kernel) y queda fuera.
