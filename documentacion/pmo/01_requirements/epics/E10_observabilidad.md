# Épica E10 Observabilidad

> **Fase:** PoC->F1 · **Story Points totales:** 11 · **Historias:** 3

## Objetivo
Observabilidad DSM de primera clase (catalogo ion_*) + integracion CNCF.

## Métricas de éxito
- Tasa de localidad, latencia p99 y heatmap disponibles (RF-24)
- Dashboards Grafana + retencion al escalar N

## Riesgo clave
Overhead minimo sobre el plano de datos (RNF-08).

## Historias

| ID | Título | Prioridad | SP | Estado | Atribución |
|---|---|---|---|---|---|
| US-100 | Exporter de métricas DSM (catálogo ion_*) | MUST | 5 | PENDING | AI |
| US-101 | Integración Prometheus + Grafana + OTel; remote_write a VictoriaMetrics | SHOULD | 3 | PENDING | AI |
| US-102 | Motor de alertas (nodo caído, thrashing, latencia, agotamiento) | SHOULD | 3 | PENDING | AI |

> Criterios de aceptación (Gherkin) y dependencias por historia: ver `../product_backlog.json`.