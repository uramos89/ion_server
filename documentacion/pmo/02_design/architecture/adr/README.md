# Architecture Decision Records — índice

Las decisiones arquitectónicas fundacionales de ION Server ya están registradas (formato ADR completo: contexto, decisión, alternativas, consecuencias, fuentes) en:

- [`../../../../arquitectura/00_Arquitectura_ION_Server.md`](../../../../arquitectura/00_Arquitectura_ION_Server.md) — **Sección 2 (ADR-001 … ADR-008)**:
  - ADR-001: Hipervisor Tipo II (hosted) vs Tipo I bare-metal
  - ADR-002: Reconstrucción clean-room sobre QEMU-KVM moderno
  - ADR-003: Modelo de consistencia con piso x86-TSO
  - ADR-004: Coherencia Ivy/MSI + directorio distribuido + sub-página
  - ADR-005: Interconexión RDMA (InfiniBand PoC)
  - ADR-006: Localidad heurística → ML
  - ADR-007: Tolerancia a fallos predictiva + hot-spare
  - ADR-008: Plano de control desacoplado

## Nuevos ADRs
Toda decisión arquitectónica **nueva** (no cubierta arriba) se registra aquí como `adr_{NNN}_{titulo}.md` usando la plantilla del contrato (date/status/deciders → Contexto / Decisión / Consecuencias), y se enlaza desde la `spec.md`/`plan.md` que la origina. La numeración continúa desde ADR-009.
