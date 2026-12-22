# Épica E8 FT

> **Fase:** PoC-hooks->F1->F2 · **Story Points totales:** 34 · **Historias:** 4

## Objetivo
Tolerancia a fallos: deteccion predictiva + hot-spare; replicacion diferida.

## Métricas de éxito
- C6: huesped sobrevive a fallo de nodo
- Telemetria de salud por nodo expuesta

## Riesgo clave
Superficie de fallo ~N x; no hay predictor universal (calibrar al HW).

## Historias

| ID | Título | Prioridad | SP | Estado | Atribución |
|---|---|---|---|---|---|
| US-080 | Hooks de drain/evict + telemetría de salud por nodo | MUST | 5 | PENDING | AI_ASSIST |
| US-081 | Detección predictiva + hot-spare (estilo TidalGuard) | SHOULD | 8 | PENDING | HUMAN |
| US-082 | Replicación de páginas read-mostly | COULD | 13 | PENDING | HUMAN |
| US-083 | Add/remove de nodos en caliente | COULD | 8 | PENDING | HUMAN |

> Criterios de aceptación (Gherkin) y dependencias por historia: ver `../product_backlog.json`.