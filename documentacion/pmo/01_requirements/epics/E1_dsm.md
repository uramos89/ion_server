# Épica E1 DSM

> **Fase:** PoC->F1 · **Story Points totales:** 68 · **Historias:** 7

## Objetivo
Memoria compartida distribuida COHERENTE por red (corazon y cuello de botella del producto).

## Métricas de éxito
- C3: cero corrupcion bajo concurrencia
- Tasa de localidad medible (RNF-03)
- Reduccion medible de false sharing (sub-pagina, F1)

## Riesgo clave
DSM = cuello de botella historico (GiantVM). Riesgo critico de rendimiento y correctitud x86-TSO.

## Historias

| ID | Título | Prioridad | SP | Estado | Atribución |
|---|---|---|---|---|---|
| US-010 | Intercepción de accesos vía EPT/NPT (hooks TDP MMU) | MUST | 8 | PENDING | HUMAN |
| US-011 | Protocolo Ivy/MSI write-invalidate por página 4 KiB | MUST | 13 | PENDING | HUMAN |
| US-012 | Migración/réplica de página y transferencia de propiedad | MUST | 8 | PENDING | HUMAN |
| US-013 | Modelo de consistencia ≥ x86-TSO (atómicas/barreras) | MUST | 13 | PENDING | HUMAN |
| US-014 | Directorio distribuido (dynamic distributed manager) | SHOULD | 8 | PENDING | HUMAN |
| US-015 | Detección de false sharing + twin/diff sub-página | SHOULD | 13 | PENDING | HUMAN |
| US-016 | Batching/fusión de invalidaciones sobre RDMA | SHOULD | 5 | PENDING | AI_ASSIST |

> Criterios de aceptación (Gherkin) y dependencias por historia: ver `../product_backlog.json`.