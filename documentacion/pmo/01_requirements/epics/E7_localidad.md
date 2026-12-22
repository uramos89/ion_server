# Épica E7 Localidad

> **Fase:** PoC->F2 · **Story Points totales:** 18 · **Historias:** 2

## Objetivo
Localidad como metrica de primera clase: heuristica primero, ML despues.

## Métricas de éxito
- Mejora A/B de la tasa de localidad con el planificador
- (F2) ML supera a heuristica sin amplificar thrashing

## Riesgo clave
ML en ruta caliente puede amplificar thrashing; fallback heuristico obligatorio (ISO 42001).

## Historias

| ID | Título | Prioridad | SP | Estado | Atribución |
|---|---|---|---|---|---|
| US-070 | Planificador de localidad heurístico (LaS / lado-hipervisor) | MUST | 5 | PENDING | AI_ASSIST |
| US-071 | ML de ubicación adaptativa (página ⇄ vCPU) con fallback | COULD | 13 | PENDING | AI |

> Criterios de aceptación (Gherkin) y dependencias por historia: ver `../product_backlog.json`.