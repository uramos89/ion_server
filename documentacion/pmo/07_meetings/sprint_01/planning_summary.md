# Sprint 1 — Planning Summary

> Generado por agente Scrum. Solo objetivo del sprint y decisiones clave (no conversaciones literales).

## Objetivo del Sprint
**Fundación lista para el Gate 0:** laboratorio HW operativo, versiones (kernel LTS/QEMU) pinneadas + estructura de repo, y dictamen *freedom-to-operate* de la patente US 10,853,119.

## Datos del Sprint
- **Tipo:** foundation (gate-driven) · **Duración:** 1 semana (2026-06-29 → 2026-07-03)
- **Capacidad:** 15 SP × 0.85 ≈ 13 SP · **Comprometido:** 13 SP
- **Historias:** US-004 (3), US-003 (8), US-002 (2)

## Decisiones clave
1. **No se compromete trabajo de implementación de producto** antes del Gate 0 (constitution.md §2). El stream de IA del plano de control arranca **post-gate**.
2. La revisión legal (US-002) corre en paralelo y es **condición del gate**, no de la implementación.
3. El kernel/QEMU se **pinnean** (clean-room, ADR-002): el éxito depende de un objetivo de build estable.

## Salida esperada al cierre
- Lab verificado (VT-x/EPT + RDMA homogéneas + fabric dedicado).
- `codigo/tools/versions.env` + layout del monorepo + CI base verde.
- Dictamen legal escrito.
- **Sprint 2** queda listo para ejecutar el **spike del Gate 0** (spec `001-dsm-derisk-spike` ACCEPTED).

## Riesgos señalados
- Aprovisionamiento del lab puede exceder la semana (HW). Mitigación: iniciar compras/reservas el día 1; US-003 puede continuar en Sprint 2 si el HW se retrasa, sin bloquear US-004.
