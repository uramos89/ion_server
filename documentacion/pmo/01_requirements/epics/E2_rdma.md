# Épica E2 RDMA

> **Fase:** PoC · **Story Points totales:** 14 · **Historias:** 3

## Objetivo
Transporte de baja latencia para el plano de datos de la DSM.

## Métricas de éxito
- Latencia de transferencia de 4 KiB dentro de RNF-01
- RDMA two-sided + READ one-sided operativos

## Riesgo clave
Coste operativo de RoCE (PFC/deadlock) a escala; mitigar con InfiniBand en PoC.

## Historias

| ID | Título | Prioridad | SP | Estado | Atribución |
|---|---|---|---|---|---|
| US-020 | Backend RDMA (verbs/QPs) two-sided + READ one-sided | MUST | 8 | PENDING | HUMAN |
| US-021 | Fallback TCP / Soft-RoCE para bootstrap y desarrollo | MUST | 3 | PENDING | AI_ASSIST |
| US-022 | Métricas RDMA (inflight, PFC/ECN) | SHOULD | 3 | PENDING | AI |

> Criterios de aceptación (Gherkin) y dependencias por historia: ver `../product_backlog.json`.