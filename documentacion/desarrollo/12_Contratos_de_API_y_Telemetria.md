# ION Server — Contratos de API y Catálogo de Telemetría

> Habilitación para desarrollo. Define los **contratos estables** entre planos (RF-28) y el **catálogo de métricas** de observabilidad DSM (RF-24). Son **borradores de contrato** para que el equipo arranque; la fuente de verdad será `codigo/control-plane/proto/`.

---

## 1. Topología de API (RF-28, ADR-008)

```mermaid
graph LR
    UI["Consola React"] -->|"REST/JSON (TLS)"| GW["Gateway REST + SSE"]
    UI -->|"SSE (TLS) métricas en vivo"| GW
    GW --> BE["Backend (Go)"]
    BE -->|"gRPC (HTTP/2, mTLS)"| AG["Agente por nodo (Go)"]
    PROM["Prometheus"] -->|"scrape /metrics"| AG
    BE -->|"OIDC authz"| IDP["IdP OIDC"]
```

- **Navegador ↔ backend:** REST/JSON + SSE (el navegador nunca habla gRPC nativo).
- **Backend ↔ agente:** gRPC con mTLS sobre la red de gestión segregada.
- **Prometheus ↔ agente:** scrape pull HTTP de `/metrics`.

---

## 2. Contrato gRPC (boceto `proto/ion/v1/control.proto`)

> Versión `v1`. Compatibilidad hacia atrás obligatoria una vez publicada.

```proto
syntax = "proto3";
package ion.v1;

// ===== Servicio de control de nodos (backend -> agente) =====
service NodeAgent {
  rpc GetInventory(NodeRef) returns (NodeInventory);          // RF-22
  rpc DrainNode(DrainRequest) returns (OpStatus);             // RF-16/RF-17: drenado ordenado
  rpc EvictNode(NodeRef) returns (OpStatus);                  // RF-17: hot-swap
  rpc SetRole(SetRoleRequest) returns (OpStatus);             // primario/worker/spare
  rpc StreamHealth(NodeRef) returns (stream HealthSample);    // RF-25: salud predictiva
}

// ===== Servicio de ciclo de vida del clúster/huésped (backend) =====
service Cluster {
  rpc ComposeMachine(Composition) returns (MachineRef);      // RF-13/RF-22: componer VM agregada
  rpc StartGuest(MachineRef) returns (OpStatus);             // RF-23
  rpc StopGuest(MachineRef) returns (OpStatus);              // RF-23
  rpc RebootGuest(MachineRef) returns (OpStatus);            // RF-23
  rpc GetAggregateView(MachineRef) returns (AggregateView);  // RF-21
}

message NodeRef { string node_id = 1; }

message NodeInventory {            // RF-22
  string node_id = 1;
  string cpu_model = 2;
  uint32 cores = 3;
  uint64 ram_bytes = 4;
  string nic = 5;                  // modelo NIC/interconexión
  bool virt_ext = 6;              // VT-x/EPT presente
  string agent_version = 7;
  string state = 8;              // discovered|registered|active|draining|spare|evicted|failed
}

message Composition {             // RF-13/RF-30
  repeated NodeContribution nodes = 1;
  string profile = 2;            // plantilla reutilizable (RF-30)
}
message NodeContribution { string node_id = 1; uint32 vcpus = 2; uint64 ram_bytes = 3; string role = 4; }

message AggregateView {           // RF-21: recursos unificados
  uint32 total_vcpus = 1;
  uint64 ram_total = 2; uint64 ram_used = 3; uint64 ram_free = 4;
  repeated NodeContribution per_node = 5;  // desglose por nodo
  double locality_hit_rate = 6;            // RF-24
}

message DrainRequest { string node_id = 1; bool to_spare = 2; }
message SetRoleRequest { string node_id = 1; string role = 2; }
message OpStatus { bool ok = 1; string message = 2; string audit_id = 3; }  // RF-27 audit
message MachineRef { string machine_id = 1; }

message HealthSample {            // RF-25
  string node_id = 1;
  double ecc_ce_rate = 2;        // errores corregibles/seg (MCE/EDAC)
  double temperature_c = 3;
  double failure_risk = 4;       // salida del predictor [0..1]
  double warning_window_s = 5;   // ventana de aviso estimada
}
```

> **Nota de seguridad:** toda mutación (`Drain`, `Evict`, `Start/Stop/Reboot`, `Compose`) exige autorización RBAC y emite un registro de auditoría (`audit_id`), conforme a RF-27.

---

## 3. Endpoints REST/SSE (navegador ↔ backend)

| Método | Ruta | Propósito | RF | PoC |
|---|---|---|---|---|
| GET | `/api/v1/cluster/nodes` | Inventario y estado de nodos | RF-22 | ✅ implementado |
| POST | `/api/v1/cluster/compose` | Componer máquina agregada | RF-13/RF-30 | ✅ stub (audita) |
| GET | `/api/v1/guest/aggregate` | Vista de recursos unificados | RF-21 | ✅ implementado |
| POST | `/api/v1/guest/start` · `/stop` · `/reboot` | Ciclo de vida del huésped (PoC: huésped único, sin `{id}`) | RF-23 | ✅ stub (audita) |
| POST | `/api/v1/nodes/{id}/drain` · `/evict` · `/role` | Drenado / hot-swap / rol | RF-16/RF-17 | ✅ stub (audita) |
| GET | `/api/v1/stream/metrics` (SSE) | Métricas DSM en vivo | RF-21/RF-24 | ✅ implementado |
| GET | `/api/v1/stream/events` (SSE) | Estado del clúster (alertas/timeline) | RF-25 | ✅ implementado |
| GET | `/api/v1/audit` | Historial de acciones | RF-27 | ✅ implementado |

Autenticación: `Authorization: Bearer <JWT OIDC>`; autorización por *claims* de rol (RBAC). TLS obligatorio en producción.

> **Estado del PoC (`codigo/control-plane/backend/`):** estas rutas se sirven en
> **HTTP+JSON** (no gRPC todavía). El contrato gRPC de §2 es el **objetivo
> post-Gate-0**: aún no hay stubs generados (protoc/buf no disponibles en el
> entorno) y `proto/ion/v1/types.go` son structs Go escritos a mano equivalentes.
> Se usan rutas REST (`/nodes/{id}/drain`) en vez de verbos custom (`:drain`)
> porque el `ServeMux` de Go no enruta el sufijo `:verbo`. Las **mutaciones**
> (compose/lifecycle/drain/evict/role) son **stubs de PoC**: registran auditoría
> (RF-27, ver `GET /api/v1/audit`) pero NO tocan datapath (no existe aún).

---

## 4. Catálogo de métricas DSM (Prometheus, RF-24)

Nombres propuestos (prefijo `ion_`). Exporter: `codigo/control-plane/dsm-exporter/`. **Overhead mínimo sobre el plano de datos** (RNF-08): muestreo eficiente, sin bloquear el datapath.

| Métrica | Tipo | Labels | Significado | RF/RNF |
|---|---|---|---|---|
| `ion_dsm_access_total` | counter | `node`, `result=local\|remote` | Accesos servidos localmente vs remotamente → **tasa de localidad** | RF-24, RNF-03 |
| `ion_dsm_remote_latency_seconds` | histogram | `node` | Latencia de fallo de página remota (→ p50/p95/p99 vía `histogram_quantile`). **Objetivo post-lab**; el PoC emite el *placeholder* gauge `ion_dsm_remote_latency_p99_seconds`=0 hasta medir sobre **Ethernet cableado** (ADR-009) | RF-24, RNF-01 |
| `ion_dsm_page_migration_total` | counter | `src_node`, `dst_node` | Migraciones de página entre nodos | RF-03, RF-24 |
| `ion_dsm_page_replica_total` | counter | `node` | Réplicas de página de solo lectura | RF-03 |
| `ion_dsm_vcpu_migration_total` | counter | `src_node`, `dst_node` | Migraciones de vCPU | RF-08, RF-24 |
| `ion_dsm_false_sharing_events_total` | counter | `node` | Eventos de *false sharing*/thrashing detectados | RF-05 |
| `ion_dsm_invalidations_total` | counter | `node` | Invalidaciones (write-invalidate) | RF-02 |
| `ion_dsm_tlb_shootdown_total` | counter | `node` | TLB shootdowns cross-nodo | RF-10 |
| `ion_transport_inflight` | gauge | `node` | Operaciones de transporte en vuelo (saturación del datapath) | RNF-01, ADR-009 |
| `ion_transport_retransmits_total` | counter | `node` | Retransmisiones del transporte (congestión; señal de cola TCP) | ADR-009, R-12 |
| `ion_iface_bandwidth_bytes` | counter | `node`, `dir` | Ancho de banda de interconexión | RF-24 |
| `ion_node_ecc_ce_total` | counter | `node` | Errores ECC corregibles (predicción de fallo) | RF-17, RF-25 |
| `ion_node_failure_risk` | gauge | `node` | Riesgo de fallo estimado [0..1] | RF-17, RF-25 |
| `ion_agg_vcpus` / `ion_agg_ram_bytes` | gauge | `machine` | Recursos agregados presentados al huésped | RF-14, RF-21 |
| `ion_control_plane_up` | gauge | `component` | Salud del plano de control (NO afecta al datapath) | §2.4-g |

> **Estado del exporter PoC (`codigo/control-plane/dsm-exporter/`):** ya emite las
> 17 series del catálogo, pero las que provienen del **datapath real** (latencia,
> migraciones, replicas, false sharing, TLB, RDMA, ancho de banda) son
> **placeholders a 0** hasta que exista el datapath + lab; solo `ion_dsm_access_total`,
> `ion_dsm_locality_hit_rate`, `ion_node_failure_risk`, `ion_agg_*` y
> `ion_control_plane_up` llevan datos reales en el PoC. En el PoC las series se
> etiquetan por `node` (las labels `src_node`/`dst_node`/`machine`/`dir` del
> catálogo llegan con el datapath).

**Consultas de ejemplo (PromQL):**
- Tasa de localidad: `sum(rate(ion_dsm_access_total{result="local"}[1m])) / sum(rate(ion_dsm_access_total[1m]))`
- p99 latencia remota (post-lab, cuando el histograma exista): `histogram_quantile(0.99, sum(rate(ion_dsm_remote_latency_seconds_bucket[5m])) by (le))`

**Mapa de calor (RF-24):** se alimenta de `ion_dsm_page_migration_total` y de una serie de ubicación de bloques por nodo, renderizado con el panel *heatmap* de Grafana o un componente React sobre la misma serie.

---

## 5. Reglas de alerta iniciales (RF-25)

| Alerta | Condición (orientativa) | Severidad |
|---|---|---|
| Nodo caído | `up{job="ion-agent"} == 0` | crítica |
| Latencia DSM alta | p99 `ion_dsm_remote_latency_seconds` > umbral por carga | alta |
| Thrashing | `rate(ion_dsm_false_sharing_events_total[5m])` > umbral | alta |
| Saturación de red | `rate(ion_iface_bandwidth_bytes[1m])` cerca del límite / PFC pauses altas | media |
| Riesgo de fallo de nodo | `ion_node_failure_risk` > umbral (dispara drenado) | alta |
| Memoria agregada agotada | `ion_agg_ram_free / ion_agg_ram_bytes` < umbral | crítica |
