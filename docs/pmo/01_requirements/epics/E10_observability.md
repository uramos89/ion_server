# Epic E10 Observability

> **Phase:** PoC->F1 · **Total story points:** 11 · **Stories:** 3

## Objective
First-class DSM observability (ion_* catalog) + CNCF integration.

## Success metrics
- Locality rate, p99 latency and heatmap available (RF-24)
- Grafana dashboards + retention when scaling N

## Key risk
Minimal overhead on the data plane (RNF-08).

## Stories

| ID | Title | Priority | SP | Status | Attribution |
|---|---|---|---|---|---|
| US-100 | DSM metrics exporter (ion_* catalog) | MUST | 5 | PENDING | AI |
| US-101 | Prometheus + Grafana + OTel integration; remote_write to VictoriaMetrics | SHOULD | 3 | PENDING | AI |
| US-102 | Alerting engine (node down, thrashing, latency, exhaustion) | SHOULD | 3 | PENDING | AI |

> Acceptance criteria (Gherkin) and per-story dependencies: see `../product_backlog.json`.
