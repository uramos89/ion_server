# Sprint 4 — Planning Summary (PoC: observabilidad/operabilidad + visualización)

- **Contexto:** segundo sprint post-Gate-0. Sprint 3 cerrado (control-plane completo, P8 vía auditoría MoE). Gate 0 = GO condicional (número RNF-01 pendiente del cable).
- **Objetivo:** completar el alcance **AI-doable** del control-plane/consola.
- **Capacidad / compromiso:** 15 SP.
- **Comprometido (15 SP):**
  - **US-070** — Planificador de localidad (LaS) · 5 SP · demostración A/B → DONE.
  - **US-080** — Salud por nodo + orquestación de drain/evict (parte control-plane) · 5 SP.
  - **US-111** — Consola: topología + heatmap de páginas/vCPU (SSE, vanilla) · 5 SP.
- **No-objetivo:** kernel datapath (US-010/030/050/051 = HUMANO), OIDC/TLS (US-120 completo), >2 nodos.
- **DoD:** spec ACCEPTED + tests ≥80 % + `-race` + revisión (auditoría MoE o humana) + evidencia ISO.

## Riesgo / honestidad
Tras Sprint 4 el **alcance AI-doable del PoC queda esencialmente agotado**. El avance del producto pasa a depender de **trabajo de kernel HUMANO** (hooks EPT, vCPU agregada, boot) y del **cable** (número del Gate 0). Conviene planificar con ingeniería de kernel (ACT-S3-02) y resolver el cableado (ACT-S2-01).
