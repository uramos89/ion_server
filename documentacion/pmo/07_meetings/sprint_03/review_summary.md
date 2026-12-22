# Sprint 3 — Review (PoC control-plane)

- **Fecha:** 2026-06-29 · **Tipo:** poc (primer sprint post-Gate-0) · **Estado:** CERRADO.
- **Comprometido:** 13 SP (US-090, US-100, US-021). **Entregado:** lo comprometido **+ stretch** (US-091, US-120 slice RBAC, US-110) **+ lanzador** del PoC.

## Incremento entregado (todo en `main`, `-race` verde, P8 cerrado por auditoría MoE)
| Historia | SP | Resultado |
|---|---|---|
| US-090 Agente | 5 | DONE — inventario real, /metrics, gRPC-lifecycle; cobertura 100%/85.5% |
| US-100 Exporter | 5 | DONE — catálogo `ion_*` (RDMA→transport por ADR-009); 100% |
| US-021 Transporte | 3 | DONE — TCP afinado PRIMARIO (ADR-009); 95.8% + guardas/retry testeados |
| US-091 Backend *(stretch)* | 5 | DONE — endurecido (ctx SSE, MaxBytes, cap audit, fail-closed); 90.1% |
| US-120 slice RBAC *(stretch)* | 5 | DONE (slice) — roles viewer/operator/admin (JWT), sujeto en auditoría |
| US-110 Consola *(stretch)* | 8 | DONE — UI + reverse-proxy, end-to-end con RBAC en vivo; 93.3% |

- **Demo:** control-plane en 2 nodos reales (lab-node-0 12c/16GB, lab-node-1 6c/7GB) + lanzador `run-poc.sh` (1 comando).
- **Calidad:** auditoría MoE (6 expertos) → 5 must-fix reales corregidos (XSS, panic, tests, pureza, INV) + should-fix; ver `22_Sprint3_Auditoria_MoE_P8.md`.

## No entregado / fuera de alcance (honesto)
- **Camino crítico del producto (HUMANO/hardware):** hooks EPT en kernel (US-010), vCPU agregada (US-030), boot/ACPI (US-050/051) — NO son AI-doable; pendientes.
- **Número de viabilidad RNF-01:** pendiente del **cable** (US-003-T1, ACT-S2-01).
- **US-120 completo:** OIDC real (RS256/JWKS) + TLS — deuda registrada.

## Veredicto
El **plano de control del PoC está completo y endurecido**. El alcance AI-doable del PoC se acerca a su límite; el avance del producto pasa ahora por trabajo de **kernel (humano)** y el **cable**.
