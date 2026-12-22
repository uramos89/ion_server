# Sprint 3 — Evidencia: control-plane operativo en 2 nodos reales

> **Fecha:** 2026-06-28 · **Historias:** US-090 (agente) + US-100 (exporter `ion_*`) · **Sprint 3 (PoC).**
> Verificación de los criterios de aceptación sobre **hardware real** (no loopback, no mocks).

## Qué se ejecutó
El binario `cmd/agent` (descubrimiento real de hardware vía `/proc`) corriendo simultáneamente en los **2 nodos del laboratorio**, cada uno exponiendo su API JSON (`/v1/inventory`, `/v1/health`, `/healthz`) y `/metrics` (catálogo `ion_*`).

## Resultado — inventario real descubierto

| Nodo | CPU | Cores | RAM | virt_ext | NIC | estado |
|---|---|---|---|---|---|---|
| **lab-node-0** (192.0.2.12) | CPU x86-64 de escritorio | 12 | 16.06 GB | sí | ethernet | active |
| **lab-node-1** (192.0.2.22) | CPU x86-64 de escritorio | 6 | 7.15 GB | sí | ethernet | active |

`/healthz` → `ok` en ambos. El campo `nic` reporta **`ethernet`** (fix US-090-T1 conforme ADR-009; antes decía `rdma`).

## Catálogo `ion_*` expuesto por cada agente (US-100)
```
ion_dsm_access_total{node,result=local|remote}
ion_dsm_locality_hit_rate{node}
ion_dsm_remote_latency_p99_seconds{node}
ion_dsm_page_migration_total{node}
ion_dsm_page_replica_total{node}
ion_dsm_vcpu_migration_total{node}
ion_dsm_false_sharing_events_total{node}
ion_dsm_invalidations_total{node}
ion_dsm_tlb_shootdown_total{node}
ion_transport_inflight{node}             # ADR-009: datapath Ethernet/TCP (antes ion_rdma_inflight)
ion_transport_retransmits_total{node}    # ADR-009: retransmisiones TCP (antes ion_rdma_pfc_pause_total)
```
(En reposo todos a 0; se poblarían con tráfico DSM real.)

## Criterios de aceptación verificados
- **US-090** — "Dado un nodo con el agente, Cuando se solicita inventario/ciclo de vida, Entonces responde y expone /metrics": ✅ verificado en 2 nodos reales con hardware distinto.
- **US-100** — "Cuando se consulta Prometheus, Entonces existen tasa de localidad, latencia remota y `ion_dsm_*`": ✅ catálogo presente y etiquetado por nodo.

## Honestidad / alcance
- Cada agente se consultó **en su propio host** (`127.0.0.1:9101`); la agregación por el backend (US-091, SW_PARTIAL) NO está en el alcance del Sprint 3.
- El catálogo en reposo está a 0 (sin carga DSM activa); la integración agente↔DSM real para poblar las métricas es trabajo posterior.
- Esto verifica los **criterios de aceptación**; el **DONE formal** sigue requiriendo el **code review humano (P8)**.
