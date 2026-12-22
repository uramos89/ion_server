# ION Server

**Resource-aggregation hypervisor ("software-defined server")**

> **Status: research and proof of concept (PoC). Not a product and not ready for production.**
> The control plane, the distributed shared memory (DSM) coherence layer and its validation across lab machines exist today. The virtualization *datapath* (kernel module, QEMU/KVM integration) is **not implemented yet**.

ION Server explores **reverse, many-to-one virtualization**: instead of splitting one physical server into many virtual machines, it joins **N physical machines into a single virtual machine**. An **unmodified** Linux guest would see the *sum* of the CPU, RAM and I/O of all nodes (`nproc`, `lscpu`, `free`, `/proc/meminfo`).

```mermaid
graph LR
    subgraph T["Traditional virtualization (1 → N)"]
      H1["1 physical server"] --> V1["VM 1"]
      H1 --> V2["VM 2"]
      H1 --> V3["VM 3"]
    end
    subgraph I["Reverse virtualization — ION Server (N → 1)"]
      P1["Node 1"] --> G["1 aggregated VM<br/>(sum of CPU + RAM + I/O)"]
      P2["Node 2"] --> G
      P3["Node N"] --> G
    end
```

## What it is and what it is not

| It is | It is not |
|---|---|
| A research/engineering project with documented architecture (ADRs, C4), specifications and PoC code with tests. | A finished, supported product, or one with guaranteed performance. |
| An **original** implementation of distributed shared memory coherence (Ivy/MSI, write-invalidate) in Go, with no external dependencies in the default build. | A fork or derivative of the code of GiantVM, TidalScale or ScaleMP. |
| A place to study whether software aggregation is viable on commodity networks. | A demonstration that the technique performs well on real workloads: **this is not measured**. |

The determinant of viability is **network-coherent distributed shared memory**: a remote page costs microseconds versus ~100 ns for local RAM. The whole design is organized around that problem.

## What works today

- **Control plane** (`code/control-plane/`): per-node agent, backend that aggregates the resource view, REST/SSE API, token-based access control and a Prometheus `ion_*` metrics catalog.
- **DSM over the network** (`code/dataplane/dsm/`): write-invalidate coherence with a per-page *home* directory, atomic `Read`/`Write`/`RMWAdd` operations, locality-driven ownership migration and *false sharing* detection. TCP, in-memory and RDMA transports (RDMA only behind the `rdma` build tag).
- **Protocol simulation** and a coherence test suite (`make spike`).
- **Validated across real lab machines** (as recorded in the project's own reports): two nodes performing 100 atomic RMW operations each produce a counter of 200, with no lost updates.

## Known state of this snapshot (verified in GitHub CI, 2026-12-21)

- **Build and pass tests:** the DSM packages (`dataplane/dsm/...`, `bytedsm`, `pageserver`, `io/...`), the agent, the metrics exporter, the type contract and several demo binaries (`dsm-node`, `dsm-cluster`, `dsm-spike`, `dsm-latency`, `agent`, `console`).
- **Do not build yet:** `control-plane/backend` (and therefore `cmd/backend`) and `cmd/ion-vm`: they reference undefined fields and types (`NodeHealths`, `Topology`), and the backend tests also reference an undefined helper (`mintRS256`). These are defects in the original code and were not fixed in this snapshot.
- **`dataplane/uffd`:** its test fails in the CI environment (it requires `userfaultfd` and privileges).
- `ion-fuse-node` sits behind the `fuse` build tag and requires adding an external dependency.

## What does NOT exist yet

- Guest-memory interception at kernel/EPT level, IPI/interrupt forwarding, cross-node time synchronization, presentation of aggregated ACPI/SMBIOS tables and guest boot (`dataplane/{kmod,qemu,vcpu,time,io,boot,ft}` are skeletons).
- Performance measurements on real workloads. DSM latencies in the PoC are laboratory figures and do not represent a product.
- Fault tolerance beyond drain hooks and health telemetry.

## Architecture

### Context

```mermaid
graph TD
    OP["Operator / SRE"]
    GUEST["Unmodified Linux guest OS<br/>(sees aggregated CPU + RAM)"]
    EXT["External observability<br/>(Grafana / TSDB) — optional"]
    ION["ION SERVER<br/>reverse distributed hypervisor"]
    NODES["N physical x86-64 nodes<br/>(VT-x/EPT, RAM, NIC)"]
    FABRIC["Interconnect<br/>(RDMA target; TCP in the PoC)"]

    OP -->|"web console"| ION
    ION -->|"presents aggregated vCPU + RAM + I/O"| GUEST
    ION -->|"runs on"| NODES
    NODES -->|"DSM, forwarding, time sync"| FABRIC
    ION -.->|"metrics"| EXT
```

### Two independent planes

The **data plane** (memory, vCPU, I/O) never depends on the **control plane** (management, console, metrics). The code enforces this: the data plane does not import the control plane (`make deps-check`).

```mermaid
graph TD
    subgraph PD["DATA PLANE"]
      HV1["Node 1 — DSM + vCPU + forwarding"]
      HV2["Node 2..N — DSM + vCPU + forwarding"]
      NET["Interconnect<br/>pages, invalidations, IPIs"]
      HV1 <--> NET
      HV2 <--> NET
    end
    subgraph PC["CONTROL PLANE (management network)"]
      AG["Per-node agents (Go)<br/>/metrics · inventory · health"]
      BE["Backend (Go)<br/>REST + SSE · RBAC"]
      PROM["Prometheus"]
    end
    UI["Web console"]
    HV1 -.->|telemetry| AG
    HV2 -.->|telemetry| AG
    AG --> BE
    PROM -->|scrape| AG
    UI -->|"REST + SSE"| BE
```

### Memory coherence (DSM)

Every page has an **anchor** (`page mod N`) that serializes accesses and holds the *copyset*. The protocol is Ivy/MSI with *write-invalidate*:

```mermaid
sequenceDiagram
    participant A as Node A (writes)
    participant H as Anchor (home) of the page
    participant B as Node B (holds a Shared copy)
    A->>H: WriteReq(page)
    H->>B: Invalidate(page)
    B-->>H: ack (copy → Invalid)
    H-->>A: grant (A becomes Modified)
    Note over A,H: Later reads from B issue ReadReq<br/>and receive the new version
```

Among the protocol messages are `ReadReq`, `WriteReq`, `RMWAddReq`, `GrantReq` and `Invalidate` (the diagram is a simplified version). When a remote node dominates the accesses to a page, the locality scheduler recommends handing **ownership** over to that node through an atomic handoff.

### DSM components

```mermaid
graph TD
    EPT["Page-fault interceptor<br/>(EPT/NPT — target; userfaultfd in the PoC)"]
    PFH["Page-fault handler"]
    PROTO["Ivy/MSI coherence engine"]
    DIR["Ownership directory"]
    FS["False-sharing detector"]
    SCHED["Locality scheduler"]
    RT["Transport (TCP / RDMA / memory)"]
    TELE["DSM metrics"]

    EPT --> PFH --> PROTO
    PROTO --> DIR
    PROTO --> RT
    PROTO --> FS --> SCHED
    SCHED --> PFH
    PROTO -.-> TELE
    SCHED -.-> TELE
```

### Plan phases

```mermaid
graph LR
    G0["Gate 0<br/>DSM spike<br/>go / no-go"] --> PoC["PoC<br/>2–4 nodes"] --> F1["Phase 1<br/>sub-page,<br/>hot-spare"] --> F2["Phase 2<br/>ML-driven locality,<br/>8–16 nodes"]
```

## Repository layout

| Path | Contents |
|---|---|
| `code/control-plane/` | agent, backend, metrics exporter, type contract |
| `code/dataplane/dsm/` | protocol, directory, transport, locality, simulation |
| `code/dataplane/` (rest) | skeletons of the real datapath (kmod, qemu, vcpu, time, I/O, boot) |
| `code/cmd/` | demo binaries (`dsm-node`, `dsm-cluster`, `dsm-spike`, `agent`, `backend`) |
| `docs/architecture/` | architecture, ADRs, research and process audit |
| `docs/development/` | plan, API contracts, tests, status reports |
| `docs/pmo/` | project governance (stories, specifications, backlog) |

## Build and test

Requires Go 1.24 or later. The default build uses no external dependencies. The optional `ion-fuse-node` daemon does depend on [`hanwen/go-fuse`](https://github.com/hanwen/go-fuse) and is only built with the `fuse` tag (`go get github.com/hanwen/go-fuse/v2` and `go build -tags fuse ./cmd/ion-fuse-node`).

```bash
make build      # go vet + build
make test       # coherence and control-plane tests
make race       # tests with the race detector (requires cgo)
make spike      # DSM spike report (simulation)
make cluster    # N real DSM nodes on loopback
make demo       # 2 agents + backend with an aggregated view
```

## Inspiration and related work

ION Server is inspired by public ideas in the field. According to its design documentation it is an original (*clean-room*) implementation and does not reuse code from these projects:

- **GiantVM** — Type-II distributed hypervisor (VEE 2020; ACM TACO 2022).
- **TidalScale** (HPE) and **ScaleMP vSMP** — commercial aggregation products.
- **Ivy** (Li & Hudak, ACM TOCS, 1989) — shared virtual memory protocol.
- Munin / TreadMarks — sub-page granularity consistency.

The architecture was designed as *clean-room* on modern foundations and uses GiantVM only as a conceptual reference (see ADR-002).

## Patent notice

Patents exist in this field, for example **US 10,853,119** ("GiantVM for resource aggregation"). An open-source license **neither grants nor removes third-party rights**: whoever uses or deploys these ideas is responsible for assessing their own freedom to operate. The project documents this risk (ADR-002, risk 6) and **is not legal advice**.

## Paper

A short position-and-design paper on the thesis behind the project (software DSM without RDMA) is in [`paper/`](paper/) in English ([PDF](paper/main.pdf)) and Spanish ([PDF](paper/main_es.pdf)). It reports no performance measurements.

## License

[Apache License 2.0](LICENSE). See also [`NOTICE`](NOTICE).

## Warranty and use

The software is provided **"as is"**, without warranty of any kind. Do not use it in production or with data you cannot afford to lose.
