# Sprint 3 — Evidence: operational control plane on 2 real nodes

> **Date:** 2026-06-28 · **Stories:** US-090 (agent) + US-100 (`ion_*` exporter) · **Sprint 3 (PoC).**
> Verification of the acceptance criteria on **real hardware** (not loopback, not mocks).

## What was executed
The `cmd/agent` binary (real hardware discovery via `/proc`) running simultaneously on the **2 lab nodes**, each one exposing its JSON API (`/v1/inventory`, `/v1/health`, `/healthz`) and `/metrics` (`ion_*` catalog).

## Result — real inventory discovered

| Node | CPU | Cores | RAM | virt_ext | NIC | status |
|---|---|---|---|---|---|---|
| **lab-node-0** (192.0.2.12) | Desktop x86-64 CPU | 12 | 16.06 GB | yes | ethernet | active |
| **lab-node-1** (192.0.2.22) | Desktop x86-64 CPU | 6 | 7.15 GB | yes | ethernet | active |

`/healthz` → `ok` on both. The `nic` field reports **`ethernet`** (fix US-090-T1 per ADR-009; it previously said `rdma`).

## `ion_*` catalog exposed by each agent (US-100)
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
ion_transport_inflight{node}             # ADR-009: datapath Ethernet/TCP (previously ion_rdma_inflight)
ion_transport_retransmits_total{node}    # ADR-009: TCP retransmissions (previously ion_rdma_pfc_pause_total)
```
(At rest all at 0; they would be populated with real DSM traffic.)

## Acceptance criteria verified
- **US-090** — "Given a node with the agent, When inventory/lifecycle is requested, Then it responds and exposes /metrics": ✅ verified on 2 real nodes with different hardware.
- **US-100** — "When Prometheus is queried, Then locality rate, remote latency and `ion_dsm_*` exist": ✅ catalog present and labeled per node.

## Honesty / scope
- Each agent was queried **on its own host** (`127.0.0.1:9101`); aggregation by the backend (US-091, SW_PARTIAL) is NOT in the Sprint 3 scope.
- The catalog at rest is at 0 (no active DSM load); real agent↔DSM integration to populate the metrics is future work.
- This verifies the **acceptance criteria**; the formal **DONE** still requires the **human code review (P8)**.
