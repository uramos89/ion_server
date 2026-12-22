# Épica E3 CPU

> **Fase:** PoC->F1 · **Story Points totales:** 32 · **Historias:** 4

## Objetivo
vCPU agregada y reenvio de interrupciones/IPI/TLB entre nodos.

## Métricas de éxito
- nproc = N x C (C1)
- IPIs inter-nodo correctas
- TLB shootdown remoto coherente (C3)

## Riesgo clave
APICv/AVIC deben deshabilitarse inter-nodo; correctitud de TLB bajo carga.

## Historias

| ID | Título | Prioridad | SP | Estado | Atribución |
|---|---|---|---|---|---|
| US-030 | vCPU agregada presentada al huésped | MUST | 8 | PENDING | HUMAN |
| US-031 | Reenvío de IPIs e interrupciones inter-nodo | MUST | 8 | PENDING | HUMAN |
| US-032 | TLB shootdown remoto con ACK | MUST | 8 | PENDING | HUMAN |
| US-033 | Movilidad de vCPU entre nodos | SHOULD | 8 | PENDING | HUMAN |

> Criterios de aceptación (Gherkin) y dependencias por historia: ver `../product_backlog.json`.