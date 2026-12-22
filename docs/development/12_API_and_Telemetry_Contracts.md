# ION Server — API Contracts and Telemetry Catalog

> Development enablement. Defines the **stable contracts** between planes (RF-28) and the **metrics catalog** for DSM observability (RF-24). These are **contract drafts** so the team can get started; the source of truth will be `code/control-plane/proto/`.

---

## 1. API Topology (RF-28, ADR-008)

```mermaid
graph LR
    UI["React console"] -->|"REST/JSON (TLS)"| GW["Gateway REST + SSE"]
    UI -->|"SSE (TLS) live metrics"| GW
    GW --> BE["Backend (Go)"]
    BE -->|"gRPC (HTTP/2, mTLS)"| AG["Per-node agent (Go)"]
    PROM["Prometheus"] -->|"scrape /metrics"| AG
    BE -->|"OIDC authz"| IDP["IdP OIDC"]
```

- **Browser ↔ backend:** REST/JSON + SSE (the browser never speaks native gRPC).
- **Backend ↔ agent:** gRPC with mTLS over the segregated management network.
- **Prometheus ↔ agent:** HTTP pull scrape of `/metrics`.

---

## 2. gRPC Contract (draft `proto/ion/v1/control.proto`)

> Version `v1`. Backward compatibility is mandatory once published.

```proto
syntax = "proto3";
package ion.v1;

// ===== Node control service (backend -> agent) =====
service NodeAgent {
  rpc GetInventory(NodeRef) returns (NodeInventory);          // RF-22
  rpc DrainNode(DrainRequest) returns (OpStatus);             // RF-16/RF-17: orderly drain
  rpc EvictNode(NodeRef) returns (OpStatus);                  // RF-17: hot-swap
  rpc SetRole(SetRoleRequest) returns (OpStatus);             // primary/worker/spare
  rpc StreamHealth(NodeRef) returns (stream HealthSample);    // RF-25: predictive health
}

// ===== Cluster/guest lifecycle service (backend) =====
service Cluster {
  rpc ComposeMachine(Composition) returns (MachineRef);      // RF-13/RF-22: compose aggregated VM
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
  string nic = 5;                  // NIC/interconnect model
  bool virt_ext = 6;              // VT-x/EPT present
  string agent_version = 7;
  string state = 8;              // discovered|registered|active|draining|spare|evicted|failed
}

message Composition {             // RF-13/RF-30
  repeated NodeContribution nodes = 1;
  string profile = 2;            // reusable template (RF-30)
}
message NodeContribution { string node_id = 1; uint32 vcpus = 2; uint64 ram_bytes = 3; string role = 4; }

message AggregateView {           // RF-21: unified resources
  uint32 total_vcpus = 1;
  uint64 ram_total = 2; uint64 ram_used = 3; uint64 ram_free = 4;
  repeated NodeContribution per_node = 5;  // breakdown per node
  double locality_hit_rate = 6;            // RF-24
}

message DrainRequest { string node_id = 1; bool to_spare = 2; }
message SetRoleRequest { string node_id = 1; string role = 2; }
message OpStatus { bool ok = 1; string message = 2; string audit_id = 3; }  // RF-27 audit
message MachineRef { string machine_id = 1; }

message HealthSample {            // RF-25
  string node_id = 1;
  double ecc_ce_rate = 2;        // correctable errors/s (MCE/EDAC)
  double temperature_c = 3;
  double failure_risk = 4;       // predictor output [0..1]
  double warning_window_s = 5;   // estimated warning window
}
```

> **Security note:** every mutation (`Drain`, `Evict`, `Start/Stop/Reboot`, `Compose`) requires RBAC authorization and emits an audit record (`audit_id`), in accordance with RF-27.

---

## 3. REST/SSE Endpoints (browser ↔ backend)

| Method | Route | Purpose | RF | PoC |
|---|---|---|---|---|
| GET | `/api/v1/cluster/nodes` | Node inventory and status | RF-22 | ✅ implemented |
| POST | `/api/v1/cluster/compose` | Compose aggregated machine | RF-13/RF-30 | ✅ stub (audits) |
| GET | `/api/v1/guest/aggregate` | Unified resource view | RF-21 | ✅ implemented |
| POST | `/api/v1/guest/start` · `/stop` · `/reboot` | Guest lifecycle (PoC: single guest, no `{id}`) | RF-23 | ✅ stub (audits) |
| POST | `/api/v1/nodes/{id}/drain` · `/evict` · `/role` | Drain / hot-swap / role | RF-16/RF-17 | ✅ stub (audits) |
| GET | `/api/v1/stream/metrics` (SSE) | Live DSM metrics | RF-21/RF-24 | ✅ implemented |
| GET | `/api/v1/stream/events` (SSE) | Cluster status (alerts/timeline) | RF-25 | ✅ implemented |
| GET | `/api/v1/audit` | Action history | RF-27 | ✅ implemented |

Authentication: `Authorization: Bearer <JWT OIDC>`; authorization by role *claims* (RBAC). TLS is mandatory in production.

> **PoC status (`code/control-plane/backend/`):** these routes are served over
> **HTTP+JSON** (not gRPC yet). The gRPC contract in §2 is the **post-Gate-0
> target**: there are no generated stubs yet (protoc/buf not available in the
> environment), and `proto/ion/v1/types.go` contains hand-written Go structs
> equivalent to it. REST routes (`/nodes/{id}/drain`) are used instead of custom verbs (`:drain`)
> because Go's `ServeMux` does not route the `:verb` suffix. The **mutations**
> (compose/lifecycle/drain/evict/role) are **PoC stubs**: they record audit entries
> (RF-27, see `GET /api/v1/audit`) but do NOT touch the datapath (which does not exist yet).

---

## 4. DSM Metrics Catalog (Prometheus, RF-24)

Proposed names (prefix `ion_`). Exporter: `code/control-plane/dsm-exporter/`. **Minimal overhead on the data plane** (RNF-08): efficient sampling, without blocking the datapath.

| Metric | Type | Labels | Meaning | RF/RNF |
|---|---|---|---|---|
| `ion_dsm_access_total` | counter | `node`, `result=local\|remote` | Accesses served locally vs. remotely → **locality rate** | RF-24, RNF-03 |
| `ion_dsm_remote_latency_seconds` | histogram | `node` | Remote page-fault latency (→ p50/p95/p99 via `histogram_quantile`). **Post-lab target**; the PoC emits the *placeholder* gauge `ion_dsm_remote_latency_p99_seconds`=0 until it is measured over **wired Ethernet** (ADR-009) | RF-24, RNF-01 |
| `ion_dsm_page_migration_total` | counter | `src_node`, `dst_node` | Page migrations between nodes | RF-03, RF-24 |
| `ion_dsm_page_replica_total` | counter | `node` | Read-only page replicas | RF-03 |
| `ion_dsm_vcpu_migration_total` | counter | `src_node`, `dst_node` | vCPU migrations | RF-08, RF-24 |
| `ion_dsm_false_sharing_events_total` | counter | `node` | Detected *false sharing*/thrashing events | RF-05 |
| `ion_dsm_invalidations_total` | counter | `node` | Invalidations (write-invalidate) | RF-02 |
| `ion_dsm_tlb_shootdown_total` | counter | `node` | Cross-node TLB shootdowns | RF-10 |
| `ion_transport_inflight` | gauge | `node` | In-flight transport operations (datapath saturation) | RNF-01, ADR-009 |
| `ion_transport_retransmits_total` | counter | `node` | Transport retransmissions (congestion; TCP tail signal) | ADR-009, R-12 |
| `ion_iface_bandwidth_bytes` | counter | `node`, `dir` | Interconnect bandwidth | RF-24 |
| `ion_node_ecc_ce_total` | counter | `node` | Correctable ECC errors (failure prediction) | RF-17, RF-25 |
| `ion_node_failure_risk` | gauge | `node` | Estimated failure risk [0..1] | RF-17, RF-25 |
| `ion_agg_vcpus` / `ion_agg_ram_bytes` | gauge | `machine` | Aggregated resources presented to the guest | RF-14, RF-21 |
| `ion_control_plane_up` | gauge | `component` | Control plane health (does NOT affect the datapath) | §2.4-g |

> **PoC exporter status (`code/control-plane/dsm-exporter/`):** it already emits the
> 17 series in the catalog, but those that come from the **real datapath** (latency,
> migrations, replicas, false sharing, TLB, RDMA, bandwidth) are
> **placeholders at 0** until the datapath and lab exist; only `ion_dsm_access_total`,
> `ion_dsm_locality_hit_rate`, `ion_node_failure_risk`, `ion_agg_*` and
> `ion_control_plane_up` carry real data in the PoC. In the PoC the series are
> labeled by `node` (the `src_node`/`dst_node`/`machine`/`dir` labels of the
> catalog arrive with the datapath).

**Example queries (PromQL):**
- Locality rate: `sum(rate(ion_dsm_access_total{result="local"}[1m])) / sum(rate(ion_dsm_access_total[1m]))`
- p99 remote latency (post-lab, once the histogram exists): `histogram_quantile(0.99, sum(rate(ion_dsm_remote_latency_seconds_bucket[5m])) by (le))`

**Heat map (RF-24):** fed by `ion_dsm_page_migration_total` and by a per-node block location series, rendered with Grafana's *heatmap* panel or a React component over the same series.

---

## 5. Initial Alert Rules (RF-25)

| Alert | Condition (indicative) | Severity |
|---|---|---|
| Node down | `up{job="ion-agent"} == 0` | critical |
| High DSM latency | p99 `ion_dsm_remote_latency_seconds` > threshold per load | high |
| Thrashing | `rate(ion_dsm_false_sharing_events_total[5m])` > threshold | high |
| Network saturation | `rate(ion_iface_bandwidth_bytes[1m])` near the limit / high PFC pauses | medium |
| Node failure risk | `ion_node_failure_risk` > threshold (triggers drain) | high |
| Aggregated memory exhausted | `ion_agg_ram_free / ion_agg_ram_bytes` < threshold | critical |
