# Épica E9 ControlPlane

> **Fase:** PoC · **Story Points totales:** 10 · **Historias:** 2

## Objetivo
Plano de control desacoplado: agente por nodo + backend (Go), API gRPC/REST.

## Métricas de éxito
- API operativa segun contratos
- INV-1: la caida del control-plane no afecta al huesped

## Riesgo clave
Mantener independencia plano control/datos como invariante de prueba.

## Historias

| ID | Título | Prioridad | SP | Estado | Atribución |
|---|---|---|---|---|---|
| US-090 | Agente por nodo (Go): /metrics + gRPC ciclo de vida | MUST | 5 | PENDING | AI |
| US-091 | Backend (Go): gRPC interno + gateway REST/SSE | MUST | 5 | PENDING | AI |

> Criterios de aceptación (Gherkin) y dependencias por historia: ver `../product_backlog.json`.