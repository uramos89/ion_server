# ION Server — Development Report (code status)

> What has actually been implemented (it compiles and passes tests in CI) and what
> remains blocked by the environment/gate, with how to run it. Honest and verifiable.

## 1. What was built (executable and tested)

### a) Control plane (`code/control-plane/`, v0.2.0-poc) — conforming to specs US-090/091/100
- **`proto/ion/v1/types.go`** — contract types (RF-28), with parity with `control.proto` (incl. `DrainRequest`/`SetRoleRequest`). In production they are generated with protoc/buf (gRPC); here they are written by hand (protoc not available) and serializable to JSON for the REST/SSE PoC.
- **`dsm-exporter/`** — rendering of the **complete** catalog of `ion_*` metrics (17 series, RF-24). The real datapath series (latency, migrations, replicas, false sharing, TLB, RDMA, bandwidth) are *placeholders* at 0 until the lab; they carry real data `ion_dsm_access_total`, `ion_dsm_locality_hit_rate`, `ion_node_failure_risk`, `ion_agg_*`, `ion_control_plane_up`.
- **`agent/`** — per-node agent: `/metrics` + `/v1/inventory` + `/v1/health` + `/v1/stats` (RF-22/24/25/28). **Discovers the node's real hardware** on Linux (`/proc`: cores, RAM, VT-x/AMD-V) with `Discover`; on an OS without a probe it falls back to partial values and marks this in the state.
- **`backend/`** — aggregates N agents into the **unified view** (RF-21) with real **aggregated locality**; REST API `/api/v1/*` (nodes, compose, guest lifecycle, drain/evict/role, audit) + **SSE** for metrics and events (real periodic stream, respects cancellation); **token-based RBAC** in constant time (`crypto/subtle`), token via `$ION_BACKEND_TOKEN`, warning if it starts without auth (RF-27, ISO 27001). Degradation is reported explicitly (unreachable nodes, INV-2); mutations record **audit** entries (`GET /api/v1/audit`). Tolerates failed agents.
- Binaries: `cmd/agent`, `cmd/backend` (both with HTTP timeouts and **graceful shutdown** via `internal/serve`, flag validation). Demo: `make demo`.

### b) Gate 0 spike (`code/dataplane/dsm/sim/`) — simulation of the DSM protocol (spec 001)
- Model of the **Ivy/MSI** protocol (Modified/Shared/Invalid + copyset) with directory, write-invalidate, ownership transfer and **atomic RMW** (models `lock`/CAS requiring exclusive ownership).
- **Coherence suite (criterion C3-subset, FR-006):** no lost updates under concurrency, invalidation of stale reads, producer-consumer, and locality improvement.
- `cmd/dsm-spike` runs the synthetic load (FR-005/T7) and emits the **report** (T8): locality rate, messages, invalidations, *simulated* latency.

### c) REAL distributed DSM over the network (`code/dataplane/dsm/{protocol,transport,directory}` + `dsm.go`) — spec US-011/US-020/US-021
- **Ivy/MSI write-invalidate coherence with a distributed directory per *home*** (home = page mod N): the home stores the authoritative value and the *copyset*, and **serializes per page** (ordering point ⇒ coherence ≥ sequential). Operations `Read`/`Write`/`RMWAdd` (atomic addition at the home, without lost updates).
- **Pluggable transport** (`Transport` interface, spec US-021): coherence is transport-agnostic. Implementations: **TCP** (bootstrap/development) and **Mem** (in-process, deterministic tests) in the default build; and **real RDMA** (verbs via `librdmacm`/rsockets, ADR-005) behind the build tag `rdma` (`transport/rdma.go`, cgo). Unlike the in-memory model in (b), nodes exchange real messages — coherence under real concurrency (`-race`).
- **Access interception by page fault (`userfaultfd`)** — `dataplane/uffd` (cgo, tag `uffd`): a *user-space* prototype of the EPT/TDP MMU hook (FR-001). Registers a region with `userfaultfd`; on access to a non-materialized page, the fault is resolved by fetching the page (`Fetch` callback). `Region.Invalidate(page)` (MADV_DONTNEED) dematerializes a page to force a re-fault. Verified in the lab without privileges (`UFFD_USER_MODE_ONLY`).
- **Coherent byte-page DSM (`dataplane/bytedsm`)**: write-invalidate of 4 KiB pages with fixed home (home=page mod N), over the transport (TCP/Mem/RDMA). `-race` green (Mem + in the lab).
- **COHERENT shared memory between machines — verified cross-host** (`cmd/bytedsm-demo`, tag `uffd`): a "mem" node maps a `userfaultfd` region backed by `bytedsm`; when the "home" rewrites the page, the remote copy is invalidated (write-invalidate → `madvise` → re-fault → re-fetch) and the **next normal memory read sees the new data, transparently**. In the lab (node0 home ↔ node1 mem, VPN overlay): `mem[0]` followed the sequence 2..12 written by the home (11 distinct values, OK COHERENT). It is the read-side memory *single-system-image* primitive between real hosts; transparent WRITE coherence (WP mode) and RDMA latency (RNF-01) are the next steps.
- **DSM between REAL MACHINES (cross-host)** — `cmd/dsm-node`: each host starts a node (`-id/-n/-listen/-peers`) and joins over the network. Verified in the **2-node** lab (node0 12c/14GB ↔ node1 6c/7GB, over VPN overlay): 100 atomic RMWs per node → shared counter **200 = 2×100, no losses** (Ivy/MSI cross-host coherence, not loopback). It is the *single system image* primitive working across real hardware; latency (RNF-01) is still pending RDMA NICs.
- **DSM over RDMA verbs — verified in the lab**: full coherence (Ivy/MSI + atomic RMW + migration) runs over **real RDMA** (`NewRDMACluster`, `dsm_rdma.go`). On the lab server (Ubuntu 26.04 + **Soft-RoCE `rxe0`**), `go test -tags rdma -race` passes (`TestRDMALoopback` and `TestRDMAClusterNoLostUpdates`: 3 nodes × 100 concurrent RMWs, no losses). The default build and CI do **not** compile `-tags rdma` (no cgo/RDMA), so `main` stays clean without hardware. Real p99 latency (RNF-01) requires wired RDMA NICs + a 2nd node; here **correctness** over verbs is validated.
- **False sharing / thrashing detection** (RF-05, `dataplane/dsm/falsesharing`): the *home* observes per-page writer ping-pong (window/threshold) and counts thrashing (metric `FalseSharing`, feeds `ion_dsm_false_sharing_events_total`).
- **LaS locality scheduler** (RF-08/09, ADR-006, `dataplane/dsm/locality`): the *home* aggregates accesses per page and, if a remote node dominates, recommends re-homing the page to that node (`Node.LocalityAdvice()`).
- **Ivy-style ownership migration (fixed-manager)** (RF-08, `dsm.go`+`directory`): the anchor (`page mod N`) is a **fixed manager** that tracks the owner; `Node.RebalanceLocality()` executes the LaS recommendations by transferring **ownership** (value+copyset) to the dominant accessor with an **atomic handoff** (separate locks by anchor/owner role, *owner* set as the last step). After migration, the new owner serves the page **locally** (real locality gain, not just advisory). Migration is a *governed* control operation (not triggered by writes): an **anti-thrashing governor** does NOT migrate pages under contention (marked by the false-sharing detector → they remain home-based) and applies an anti-flapping **cooldown** after migrating (metric `MigrationsSkipped`). This closes the last hazard class (Rule 11) of the **adversarial pre-mortem** (4 reviewers → 9 hazard classes → locking discipline) with which the design was validated before implementation; verified with `-race` (including concurrent RMW on a migrated page and an uncontended non-migrated page).
- Multinode tests on loopback: no lost updates with concurrent cross-node RMWs, write-invalidate of stale copies, locality, same protocol over the Mem transport, and false sharing detection. `cmd/dsm-cluster` brings up N real nodes and emits the report (`make cluster`).
- **Bridge from DSM telemetry to the control plane**: `cmd/dsm-cluster -metrics` maps the REAL DSM metrics (`dsm.Metrics`) to the control-plane Prometheus exporter (`dsmexporter`), emitting the `ion_*` catalog with measured numbers (local/remote accesses, locality rate, migrations, false sharing) instead of placeholders. INV-1 OK: the control plane may import the dataplane (not the other way around); the binary is what joins them here.
- **INV-1** respected: the data plane does not import the control plane.

## 2. How to run it
```bash
make validate    # SDD/ISO governance (contract suite) -> overall_success over ALL 22 specs
make deps-check  # INV-1: dataplane does not import control-plane
make build       # go vet + build of all Go code
make test        # tests: DSM coherence + control plane (all green)
make race        # tests with race detector (-race) — correctness under concurrency (C3)
make spike       # DSM spike report (Gate 0, simulation)
make demo        # 2 agents + backend: aggregated view (48 vCPUs) + drain + audit, with RBAC
```
CI (`.github/workflows/ci.yml`) runs `validate`, `deps-check`, `build`, `test` and **`race`** on every push/PR. Note: `-race` requires cgo (present on the Linux CI runner); on a Windows machine without a C compiler it is skipped locally.

## 3. What was NOT implemented here (and why) — no cosmetics
These components are the **real datapath** and **are not buildable or verifiable in this sandbox** (no kernel build, no RDMA NICs, no multinode lab). Moreover the documentation is **gate-driven**: their implementation is authorized after **Gate 0**.

| Component | Why it is blocked | Where it lives |
|---|---|---|
| `dataplane/kmod` (EPT/TDP MMU hooks) | Requires building against an LTS kernel and a node with VT-x/EPT | spec 001 FR-001 |
| `dataplane/qemu` (patch overlay) | Requires a QEMU build + KVM integration | ADR-002 |
| **Real RDMA** transport (verbs/IB) | Requires RDMA NICs and fabric (lab). The software TCP *fallback* already exists (`dsm/transport`); RDMA is the production path | spec 001 FR-003 / US-021 |
| Real p99 latency (RNF-01) | Measurable only over real RDMA, not simulated | criterion C4 |
| `dataplane/{vcpu,time,io,boot,ft}` | Depend on the kernel/QEMU/lab | E3-E8 |
| `console/` (React) | Provides no verifiable value without a deployed backend; the PoC is covered by the backend SSE/REST | E11 |

> The **simulation** in `dataplane/dsm/sim` validates the **highest-risk part that is verifiable without hardware: the coherence logic**. The simulated latency does NOT substitute for the RNF-01 measurement of Gate 0.

## 4. Discipline with respect to the documentation
- The **AI stream of the control plane** (authorized by the product owner) and the **coherence spike** (spec 001 ACCEPTED, which explicitly allows software transport "for correctness") were implemented.
- **INV-1** was respected (data plane does not import control plane, verified in CI) and the separation of planes.
- **No** product datapath that the documentation reserves for after Gate 0 was implemented; that is left for the team with the lab.

## 5. Status of affected stories
- **US-001** (DSM spike): *IN_PROGRESS* — coherence logic validated in software (C3-subset); pending real measurement in the lab (RNF-01) to close Gate 0.
- **US-011 / US-020 / US-021** (MSI protocol / transport / fallback): *IN_PROGRESS* — write-invalidate coherence with a per-home directory implemented and tested over the **software TCP transport** (correctness); pending the real **RDMA** transport (lab) to close latency (RNF-01).
- **US-090 / US-091 / US-100** (agent/backend/exporter): *IN_PROGRESS* — functional PoC with tests (including hardware discovery, complete REST API, real SSE, constant-time RBAC, audit, complete metrics catalog, graceful shutdown and `-race` in CI). Pending to close them: migrate the transport to **real gRPC** (stubs with protoc/buf), TLS/OIDC instead of simple bearer tokens, and deploy against real nodes.

> **Technical debt settled (2026-06, branch `dev/poc-hardening`):** `-race` in CI; proto↔Go parity; `versions.env` aligned to Go 1.24; `overall_success` now validates the 22 specs; REST routes conforming to doc 12; complete metrics catalog; real hardware discovery; SSE as a real stream; constant-time RBAC + token per environment; timeouts and graceful shutdown; flag validation; expanded test coverage (ops, SSE, RBAC bypass, total degradation). ISO 42001 marked as PLANNED (its specs do not yet exist).
