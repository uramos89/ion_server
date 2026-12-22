# ION Server — Solution Architecture

> **Resource Aggregation Hypervisor ("Software-Defined Server")**
> Inverse *many-to-one* virtualization: N physical machines → 1 single virtual machine on which an **unmodified** Linux guest OS boots.
>
> **Document:** Reference architecture (ADR + C4).
> **Authorship:** Consulting Architect agent, FAANG profile — distributed systems / low-level virtualization.
> **Status:** Proposal for feasibility evaluation (PoC → product).
> **Inputs:** ERS *Resource Aggregation Hypervisor*; verified research on 7 technical domains (see `02_Research_Dossier.md`); process audit (see `01_Process_Audit.md`).

---

### SECTION 1 – EXECUTIVE SUMMARY

ION Server is a **distributed inverse hypervisor (*many-to-one* / Single System Image)** that aggregates CPU, RAM and I/O from several physical nodes into a single coherent virtual machine, on which an **unmodified Linux guest** boots and perceives the *sum* of the resources (`nproc`, `lscpu`, `free`, `/proc/meminfo`) — the requirement that defines the product (RF-14/RF-15). The concept is validated by real prior art: the open-source **GiantVM** (Type II, QEMU-KVM, DSM based on the Ivy protocol) and the commercial products **TidalScale (HPE)** and **ScaleMP vSMP** [Source: GiantVM — A Type-II Hypervisor Implementing Many-to-one Virtualization, VEE 2020, https://dl.acm.org/doi/abs/10.1145/3381052.3381324]. The consensus architectural decision is to build a **Type II hypervisor (hosted on Linux+KVM/QEMU) as a modern *clean-room* implementation, not a direct fork of GiantVM**, for two converging reasons: the **patent US 10,853,119** (assigned to SJTU, covering the core aggregation technique) and the **technical debt** of the original base (QEMU 2.8.1.1 / kernel 4.9.76, from 2016-2017) [Source: U.S. Patent 10,853,119 — GiantVM for resource aggregation, 2020, https://patents.justia.com/patent/10853119].

The absolute determinant of feasibility is the **coherent Distributed Shared Memory (DSM) over the network**: GiantVM's own *top-down* analysis identified DSM as the bottleneck, because memory-intensive workloads with pages shared between nodes suffer *performance collapse* [Source: GiantVM — A Novel Distributed Hypervisor for Resource Aggregation with DSM-aware Optimizations, ACM TACO, 2022, https://dl.acm.org/doi/10.1145/3505251]. Three critical decisions follow from it: **(1)** the consistency model has an **inviolable floor of x86-TSO** — an unmodified Linux assumes hardware coherence and exposes no *acquire/release* API, so it CANNOT be relaxed below TSO (this invalidates any promise of "release consistency" visible to the OS); **(2)** **locality is a first-class metric** from day one (RNF-03), not a deferred optimization, because the gap between local RAM at ~100 ns and a remote page at microseconds (even with RDMA) is 1–2 orders of magnitude, and what must be minimized is the *frequency* of remote accesses; **(3)** the **RDMA interconnect is mandatory** (InfiniBand for the PoC) [Source: Memory Coherence in Shared Virtual Memory Systems, Li & Hudak, ACM TOCS 7(4), 1989, https://dl.acm.org/doi/10.1145/75104.75105].

The proposal is a **phased plan that de-risks the right problem first**: the PoC (2–4 nodes) delivers per-page sequential coherence with 4 KiB pages (functional parity with GiantVM, a known technique) with heuristic locality, full DSM observability, and **fault tolerance deferred but with drain hooks and health telemetry from the start**; Phase 1 attacks *false sharing* with sub-page granularity (twin+diff in the style of Munin/TreadMarks) and adds predictive detection + hot-spare (in the style of TidalGuard); Phase 2 incorporates ML-based adaptive placement (in the style of TidalScale) and scales to 8–16 nodes. The control plane/console is resolved with the rule **"build the management, integrate the telemetry"** on a CNCF stack (Go, internal gRPC + REST/SSE, Prometheus/Grafana/OpenTelemetry, OIDC/RBAC/TLS), with **hard independence between the control plane and the data plane**: the console may go down without bringing down the guest.

---

### SECTION 2 – ARCHITECTURAL DECISIONS (ADRs)

#### ADR-001: Type II hypervisor (hosted Linux+KVM/QEMU) instead of Type I bare-metal

- **Context:** The ERS raises the Type I (bare-metal, maximum performance, in the style of TidalScale's HyperKernel derived from bhyve) vs Type II (hosted, reusable base, in the style of GiantVM) dilemma (§4, §12.1). The immediate goal is to validate the main risk (DSM) with a realistic team and budget; program risk is high if the time to a first demonstrable result is long (RNF-04: PoC 2–4 nodes).
- **Decision:** Adopt **hosted Type II** (one hypervisor instance per node, on Linux + KVM/QEMU, cooperating over the interconnect). It is the only approach with open-source prior art of demonstrated feasibility and bounded effort (GiantVM: ~5.8K LoC of extension) [Source: GiantVM, VEE 2020, https://conf.researchr.org/details/vee-2020/vee-2020-papers/10/GiantVM-A-Type-II-Hypervisor-Implementing-Many-to-one-Virtualization].
- **Alternatives considered:**
  - *Type I bare-metal (Candidate B):* higher performance ceiling and what TidalScale/ScaleMP have validated commercially, but **multi-year** effort and maximum complexity (drivers, agent embedded in the hyperkernel, no Linux host underneath). Not viable for a fast PoC.
- **Consequences:**
  - (+) Time-to-PoC drastically lower; KVM is reused for memory/CPU virtualization and QEMU for the device model.
  - (+) IPI/interrupt forwarding (RF-07) has negligible overhead and scales to dozens of nodes according to GiantVM: the CPU plane is not the risk.
  - (−) Some overhead versus bare-metal (RNF-02); accepted because the dominant factor is DSM latency, not the host layer.
  - (−) Defers (does not rule out) the Type I option as a product evolution if the market requires it.
- **Validation sources:** [Source: GiantVM TACO 2022, https://dl.acm.org/doi/fullHtml/10.1145/3505251]; [Source: TidalScale reverse virtualization / HyperKernel ex-bhyve, Blocks & Files, 2022, https://blocksandfiles.com/2022/08/17/tidalscale-and-inverted-server-virtualization/].

#### ADR-002: *Clean-room* reconstruction on modern QEMU-KVM (not a fork of GiantVM)

- **Context:** Make-vs-extend decision (§12.2). GiantVM is anchored to QEMU 2.8.1.1 and kernel 4.9.76 (2016–2017), and its IP is protected by **patent US 10,853,119** (SJTU). The internal KVM/MMU/EPT APIs change substantially between kernel versions.
- **Decision:** Re-implement the DSM and the *forwarding* as a **clean-room implementation on a modern QEMU-KVM base and LTS kernel**, using GiantVM **only as a conceptual reference** (Ivy/MSI protocol, *forwarding* structure) and as a *de-risking spike*, without copying `ivy.c`/`Linux-DSM`. **Blocker:** *freedom-to-operate* legal review of US 10,853,119 before committing the roadmap.
- **Alternatives considered:**
  - *Make on top of GiantVM (Candidate A):* lower initial effort, but maximizes exposure to the patent (it replicates the claims) and inherits technical debt from obsolete kernel/QEMU with CVEs without upstream support.
- **Consequences:**
  - (+) Maintainable base, better support for current RDMA hardware, EPT/NPT and security; better *freedom-to-operate* position.
  - (−) Higher cost in engineer-hours than porting; mitigated by a prior spike that surpasses GiantVM's DSM on a recent kernel to validate feasibility before committing.
  - (−) Clean-room **does not eliminate** the patent risk (the claims cover the technique, not the code): it requires a documented legal opinion claim-by-claim.
- **Validation sources:** [Source: U.S. Patent 10,853,119, Justia, 2020, https://patents.justia.com/patent/10853119]; [Source: GiantVM/Linux-DSM Makefile (VERSION=4 PATCHLEVEL=9 SUBLEVEL=76), https://github.com/GiantVM/Linux-DSM/blob/master/Makefile]; [Source: TidalScale–ScaleMP patent license agreement, HPCwire, https://www.hpcwire.com/off-the-wire/tidalscale-scalemp-reach-license-agreement/].

#### ADR-003: Consistency model with an inviolable x86-TSO floor (per-page sequential in the PoC)

- **Context:** §12.3. The unmodified Linux guest (RF-15/RNF-06) assumes x86-TSO hardware coherence and issues atomic instructions (LOCK/CAS), memory barriers and TLB shootdowns **without** an explicit *acquire/release* API. The classic relaxed DSMs (Munin, TreadMarks, Scope) depended precisely on that explicit synchronization by the programmer, which **does not exist** here.
- **Decision:** Fix **x86-TSO as the inviolable floor**; the deliverable model is **sequential consistency at page level** (no weaker than TSO), as GiantVM does. The only legitimate "relaxation" is the one x86-TSO already tolerates (store buffering) and the **batching/coalescing of invalidations and *diffs*** over RDMA — never a change to the contract visible to the OS.
- **Alternatives considered:**
  - *Release/Scope consistency visible to the guest (Candidate C, literal):* **rejected** — under RF-15 there are no *acquire/release* points where epochs could be delimited; relaxing below TSO produces non-deterministic guest failures (RF-10).
  - *Strict global sequential coherence with a centralized directory:* correct but more expensive and less scalable; a distributed directory is preferred (see ADR-004).
- **Consequences:**
  - (+) Guaranteed correctness for standard Linux without patches (RF-02/RF-15).
  - (−) It is the most expensive option on the network (confirms the *performance collapse* under inter-node *sharing*); the room for improvement shifts to **locality** (ADR-006) and **granularity** (ADR-004), not to weakening the model.
- **Validation sources:** [Source: GiantVM TACO 2022 (sequential consistency ≥ x86-TSO), https://dl.acm.org/doi/10.1145/3505251]; [Source: Consistency model (Lamport sequential consistency), https://en.wikipedia.org/wiki/Consistency_model]; [Source: Implementation and Performance of Munin, SOSP '91, https://dl.acm.org/doi/10.1145/121133.121159].

#### ADR-004: Write-invalidate coherence (Ivy/MSI) with a distributed directory and evolution to sub-page granularity

- **Context:** §12.4. *False sharing* and *page thrashing* at 4 KiB are the **dominant** degradation factor in software DSM; GiantVM suffers from it (multiple *cliques* cause thrashing). The cost of coherence grows with N (RNF-04).
- **Decision:** **Write-invalidate protocol in the style of Ivy (MSI: Modified/Shared/Invalid per page with *copyset*)** over EPT/NPT interception (RF-04). Use a **distributed directory** (Li-Hudak's *dynamic distributed manager*) instead of a centralized manager to scale to 8–16 nodes. **PoC:** full 4 KiB page (known technique). **Phase 1:** **sub-page/cache-line** granularity with **multiple-writer twin+diff** (Munin/TreadMarks) to tolerate *false sharing* (RF-05) — a legitimate technical differentiator versus GiantVM.
- **Alternatives considered:**
  - *Write-update:* rejected — propagating every kernel write would generate prohibitive network traffic.
  - *Sub-page from the PoC:* rejected due to risk — it adds twin/diff, *false sharing* detection and synthetic merge points before validating the base DSM.
- **Consequences:**
  - (+) A correct and well-known base first; the differentiator (sub-page) arrives once the base risk is under control.
  - (−) Cache-line twin+diff under an unmodified OS has no direct prior art: it is R&D territory; it is isolated in Phase 1 with a measurable exit criterion (RF-24).
- **Validation sources:** [Source: Li & Hudak, ACM TOCS, 1989, https://dl.acm.org/doi/10.1145/75104.75105]; [Source: TreadMarks, USENIX Winter 1994, https://www.usenix.org/conference/usenix-winter-1994-technical-conference/tread-marks-distributed-shared-memory-standard]; [Source: GiantVM/Linux-DSM ivy.c, https://github.com/GiantVM/Linux-DSM/blob/master/arch/x86/kvm/ivy.c].

#### ADR-005: Mandatory RDMA interconnect — InfiniBand for the PoC; RoCEv2 optional; iWARP discarded

- **Context:** §12.5. Local RAM at ~100 ns vs a remote page in microseconds even with RDMA (a 10–100x gap). GiantVM reports that RDMA is critical and that TCP/IP degrades. The 4 KiB granularity fits comfortably within bandwidth; the limiting factor is the **latency per page fault**.
- **Decision:** **RDMA mandatory on the data path.** **InfiniBand (HDR/NDR)** for the PoC: best end-to-end latency (ConnectX-6 HDR <600 ns; Quantum switch 130 ns port-to-port) and a turnkey fabric without configuring lossless Ethernet. **RoCE v2** as an option if Ethernet is reused, assuming the operational cost of lossless operation (PFC+ECN+DCQCN). **iWARP discarded** for the hot path (TCP overhead 10–15 µs). **Two-sided** base design (Ivy's request-reply pattern, as in GiantVM), with **one-sided READ** only for read-only paths. TCP/IP only as a bootstrap fallback (RF-13). **Dedicated/segregated** interconnect network.
- **Alternatives considered:** RoCEv2 from the PoC (Candidate A) — adds risk of head-of-line blocking, unfairness and PFC *deadlock* as N scales; IB is preferred to isolate interconnect risk during DSM validation.
- **Consequences:** (+) Better latency budget (RNF-01) with fewer operational variables. (−) Higher capital cost of the IB fabric; acceptable for de-risking the core.
- **Validation sources:** [Source: Introducing 200G HDR InfiniBand Solutions, NVIDIA/Mellanox, 2020, https://network.nvidia.com/files/doc-2020/wp-introducing-200g-hdr-infiniband-solutions.pdf]; [Source: Congestion Control for Large-Scale RDMA Deployments (DCQCN), SIGCOMM 2015, https://www.microsoft.com/en-us/research/publication/congestion-control-for-large-scale-rdma-deployments/]; [Source: FaRM: Fast Remote Memory, NSDI 2014, https://dl.acm.org/doi/10.5555/2616448.2616486].

#### ADR-006: Locality as a first-class metric — heuristic first, adaptive ML later

- **Context:** §12.6. Locality is the main predictor of performance (RNF-03). GiantVM achieves up to 3.5x with its DSM-aware scheduler (DaS) on the NAS Parallel Benchmarks; TidalScale bets its entire advantage on an ML engine for adaptive placement of pages/vCPUs.
- **Decision:** Treat RF-08 (vCPU mobility) and RF-09 (locality-aware scheduler) as **core**, not as an optional SHOULD. **PoC/Phase 1:** a deterministic, debuggable heuristic, prioritizing **LaS** (user script, ~200 LoC, does not touch the guest kernel) or a **hypervisor-side** scheduler, so as not to stress RF-15 (GiantVM's DaS is a ~1.4K LoC guest kernel module). **Phase 2:** an **adaptive ML** layer (in the style of TidalScale) that decides whether to move the page to the vCPU or migrate the vCPU to the data, with a heuristic *fallback* and measurable A/B comparison via RF-24.
- **Alternatives considered:** ML on the hot path from the start (Candidate B) — a poorly calibrated model can *amplify* thrashing and decide in microseconds without itself being overhead; unbounded research risk for a PoC.
- **Consequences:** (+) Proven ROI and determinism first; innovation when real telemetry data exists to train on. (−) The guest DaS stresses RF-15; mitigated by LaS/hypervisor-side at the cost of possibly lower effectiveness.
- **Validation sources:** [Source: GiantVM TACO 2022 (DaS up to 3.5x on NPB), https://dl.acm.org/doi/fullHtml/10.1145/3505251]; [Source: Hyper Metal — Scaling AWS Instances Up with TidalScale (placement ML), AWS HPC Blog, 2022, https://aws.amazon.com/blogs/hpc/hyper-metal-scaling-aws-instances-up-with-tidalscale/].

#### ADR-007: Fault tolerance — predictive detection + hot-spare first; replication/checkpoint deferred

- **Context:** §8, §12.7. A VM spanning N nodes goes down if any node fails: MTBF_aggregate ≈ MTBF_node/N and the failure surface grows roughly N-fold (RNF-07). The open-source prior art (GiantVM) does **not** solve fault tolerance.
- **Decision:** First line = **predictive detection + drain + hot-spare** (in the style of **TidalGuard**): an agent per node that collects MCE/EDAC (correctable ECC), SMART and thermal/voltage telemetry; upon reaching a risk threshold, it migrates pages+vCPUs off the node to a *spare* and ejects it (hot-swap). **Predictors calibrated to the specific hardware** (there is no universal predictor). Deferred as SHOULD/COULD: **replication of read-mostly pages** (low write rate only) and **global checkpoint** (Remus/COLO assume a VM on a single host; a coherent distributed snapshot across N nodes is a sub-project). **From day one:** drain/evict *hooks* and per-node health telemetry (common machinery for predictive FT, hot-swap and hot add/remove under RF-16).
- **Alternatives considered:** Early online FT (replication+checkpoint) (Candidate C) — amplifies cost over the already tight RNF-01/RNF-02 budget; HW mirroring/RAIM covers intra-node DRAM faults but **not** the failure of a complete node.
- **Consequences:** (+) Higher ROI and lower overhead in steady state; availability as a marketable differentiator (TidalGuard: >90% of failures avoided, ~100x reduction in failure rate, "two nines"). (−) Warning window and precision are limited; the PoC accepts total outage on node failure, mitigated by the early *hooks*.
- **Validation sources:** [Source: TidalScale Adds Two 9's to System Uptime (TidalGuard), PR Newswire, 2022, https://www.prnewswire.com/news-releases/tidalscale-adds-two-9s-to-system-uptime-with-latest-release-of-software-defined-server-technology-301488096.html]; [Source: Remus — High Availability via Asynchronous VM Replication, NSDI 2008, https://www.usenix.org/conference/nsdi-08/remus-high-availability-asynchronous-virtual-machine-replication]; [Source: Predicting Uncorrectable Memory Errors… No Free Predictors in the Field, MEMSYS 2021, https://dl.acm.org/doi/10.1145/3488423.3519316].

#### ADR-008: Control plane "build management / integrate telemetry", decoupled from the data plane

- **Context:** §2.4, §12.10, RF-18/RF-20..RF-30. The console manages critical infrastructure and **must not** become the vector that compromises or brings down the cluster (§2.4-g): control/data plane independence. Monitoring must have minimal overhead on the data plane (RNF-08).
- **Decision:** Architecture in **three decoupled planes** (canonical CNCF): (1) data plane = hypervisor/DSM/vCPU, never depends on the console; (2) control plane = **backend + per-node agent in Go** (static binaries), `/metrics` Prometheus via *pull scrape* + **gRPC** for lifecycle (RF-22/RF-23); (3) presentation = **React + TypeScript panel** over **REST + SSE**. Dual API (RF-28): internal gRPC backend↔agent + REST/JSON gateway to the browser (the browser never speaks native gRPC). **Integrate** telemetry (Prometheus + Grafana + OpenTelemetry; `remote_write` to VictoriaMetrics for retention as N scales) and **build** only the domain-specific parts: the DSM metrics *exporter* (RF-24: locality rate, remote latency p50/p95/p99, migrations/replicas, *false sharing*, page/vCPU heatmap). Security: OIDC over OAuth 2.0 + RBAC by *claims*, TLS on all channels, *audit logging* (RF-27), on a management network segregated from the RDMA network (RF-19).
- **Alternatives considered:** Building all observability in-house — higher cost and reinvents mature standards; reserved for the domain *exporter* only.
- **Consequences:** (+) Resilience (the console/Prometheus may go down and the guest keeps running), low risk, mature ecosystem. (−) Operating a CNCF stack adds components; acceptable for its maturity and for fault decoupling.
- **Validation sources:** [Source: Prometheus internal architecture (pull model), https://github.com/prometheus/prometheus/blob/main/documentation/internal_architecture.md]; [Source: gRPC Core Concepts, https://github.com/grpc/grpc/blob/master/CONCEPTS.md]; [Source: OpenID Connect Core 1.0, OpenID Foundation, https://openid.net/specs/openid-connect-core-1_0.html]; [Source: WebSocket vs SSE, WebSocket.org, https://websocket.org/comparisons/sse/].

---

### SECTION 3 – C4 DIAGRAMS (Levels 1, 2, 3)

#### Level 1 — System context

ION Server is operated by an administrator through the web console; it presents a single virtual machine to an **unmodified** Linux guest OS (which runs the user's applications without knowing it is aggregated); it rests on N physical nodes linked by a dedicated RDMA interconnect; and it optionally exports telemetry to an external observability stack.

```mermaid
graph TD
    OP["Operator / SRE<br/>(manages the cluster)"]
    GUEST["UNMODIFIED Linux guest OS<br/>+ Monolithic application<br/>(sees aggregated CPU+RAM)"]
    EXT["External observability stack<br/>(Grafana / TSDB) — optional"]

    ION["ION SERVER<br/>Distributed inverse hypervisor (many-to-one)<br/>Presents 1 coherent aggregated VM"]

    NODES["N x86-64 physical nodes<br/>(VT-x/EPT, RAM, RDMA NIC)"]
    FABRIC["Dedicated RDMA interconnect<br/>(InfiniBand / RoCEv2)"]

    OP -->|"HTTPS / web console"| ION
    ION -->|"presents aggregated vCPU+RAM+I/O<br/>(synthetic ACPI/SMBIOS)"| GUEST
    ION -->|"runs on"| NODES
    NODES -->|"DSM, IPI/IO forwarding,<br/>time sync"| FABRIC
    ION -.->|"remote_write / metrics"| EXT
```

#### Level 2 — Containers

Each node runs one hypervisor instance (with its subsystems) and a Go control agent. The instances cooperate over RDMA (data plane). The control backend and the console live on a segregated management network (control plane).

```mermaid
graph TD
    subgraph PD["DATA PLANE (never depends on the console)"]
      subgraph N1["Node 1 (primary)"]
        HV1["Hypervisor instance (QEMU-KVM mod.)<br/>· Coherent DSM module<br/>· vCPU virtualization (VT-x)<br/>· IPI/IRQ/I-O forwarding<br/>· Time synchronization"]
      end
      subgraph N2["Node 2..N (worker / spare)"]
        HV2["Hypervisor instance (QEMU-KVM mod.)<br/>· Coherent DSM module<br/>· vCPU / forwarding / time"]
      end
      RDMA["RDMA interconnect<br/>(verbs, QPs) InfiniBand/RoCEv2"]
      HV1 <-->|"pages, invalidations,<br/>IPIs, vCPU state"| RDMA
      HV2 <-->|"pages, invalidations,<br/>IPIs, vCPU state"| RDMA
    end

    subgraph PC["CONTROL PLANE (segregated management network)"]
      AG1["Node 1 agent (Go)<br/>/metrics + gRPC"]
      AG2["Node N agent (Go)<br/>/metrics + gRPC"]
      BE["Control backend (Go)<br/>internal gRPC + REST/SSE gateway"]
      PROM["Prometheus (pull scrape, TSDB)"]
      VM["VictoriaMetrics (retention)"]
      GRAF["Grafana (dashboards)"]
      IDP["OIDC/OAuth2 IdP<br/>(RBAC, TLS)"]
    end

    UI["Web Console (React + TS)<br/>unified resource view,<br/>topology, heatmap"]

    HV1 -.->|"DSM telemetry<br/>(minimal overhead)"| AG1
    HV2 -.->|"DSM telemetry"| AG2
    AG1 -->|"gRPC"| BE
    AG2 -->|"gRPC"| BE
    BE -->|"lifecycle commands<br/>(start/drain/hot-swap)"| AG1
    PROM -->|"scrape /metrics"| AG1
    PROM -->|"scrape /metrics"| AG2
    PROM -->|"remote_write"| VM
    GRAF -->|"PromQL"| PROM
    UI -->|"REST + SSE (TLS)"| BE
    BE -->|"authz"| IDP
```

#### Level 3 — Internal components of the coherent DSM Module (critical container)

The heart of the system. A page fault trapped by EPT triggers the protocol engine, which queries the distributed directory to locate the owner, transfers/invalidates via RDMA, and feeds the locality scheduler and the telemetry.

```mermaid
graph TD
    EPT["EPT/NPT Interceptor<br/>(R/W/X trap on guest pages, RF-04)"]
    PFH["DSM page-fault handler<br/>(page-fault handler)"]
    PROTO["Coherence protocol engine<br/>Ivy/MSI (Modified/Shared/Invalid + copyset)"]
    DIR["Distributed ownership directory<br/>(dynamic distributed manager, Li-Hudak)"]
    FS["False sharing / thrashing detector<br/>(Phase 1: sub-page twin+diff)"]
    SCHED["Locality-aware scheduler<br/>(LaS heuristic → ML Phase 2)"]
    RT["RDMA transport layer<br/>(verbs, two-sided + one-sided READ)"]
    TELE["DSM metrics collector<br/>(locality, p99 latency, migrations)"]

    EPT -->|"non-present/protected access"| PFH
    PFH -->|"resolve page state"| PROTO
    PROTO -->|"who is the owner?"| DIR
    PROTO -->|"INVALIDATE / READ / WRITE"| RT
    PROTO -->|"page bouncing pattern"| FS
    FS -->|"mitigation signal"| SCHED
    SCHED -->|"migrate page ⇄ migrate vCPU"| PFH
    DIR <-->|"directory messages"| RT
    PROTO -.->|"events"| TELE
    SCHED -.->|"decisions"| TELE
```

---

### SECTION 4 – SELECTED TECHNOLOGY TABLE

| Component | Technology (version) | Justification (includes source) | Discarded alternative |
|---|---|---|---|
| Hypervisor substrate | **KVM + QEMU** (modern LTS branch) | Type II with mature hardware virtualization; the only base with open-source prior art of many-to-one feasibility [Source: GiantVM VEE 2020, https://dl.acm.org/doi/abs/10.1145/3381052.3381324] | bhyve / bare-metal hyperkernel (Type I) — multi-year effort |
| Memory interception | **EPT (Intel) / NPT-RVI (AMD)** | Two-dimensional paging; EPT's R/W/X bits allow trapping guest accesses and triggering the DSM (RF-04) [Source: Intel SDM Vol. 3C — EPT] | Shadow page tables — obsolete, higher overhead |
| Coherence protocol | **Ivy/MSI write-invalidate + distributed directory** | Correct base; write-update would be prohibitive; the distributed directory scales to 8–16 nodes [Source: Li & Hudak, ACM TOCS, 1989, https://dl.acm.org/doi/10.1145/75104.75105] | Write-update; centralized manager |
| Anti–*false sharing* (Phase 1) | **Sub-page twin+diff (cache-line)** | Attacks the dominant degradation factor (RF-05) [Source: TreadMarks, USENIX 1994, https://www.usenix.org/conference/usenix-winter-1994-technical-conference/tread-marks-distributed-shared-memory-standard] | Fixed 4 KiB full page (pure Ivy) — suffers ping-pong |
| Consistency model | **Sequential per page ≥ x86-TSO** | Unmodified Linux assumes HW coherence; cannot be relaxed below TSO [Source: GiantVM TACO 2022, https://dl.acm.org/doi/10.1145/3505251] | Release/Scope visible to the guest — breaks RF-15 |
| Interconnect (PoC) | **InfiniBand HDR/NDR (ConnectX-6+)** | End-to-end latency <600 ns, turnkey fabric without lossless configuration [Source: NVIDIA 200G HDR WP, 2020, https://network.nvidia.com/files/doc-2020/wp-introducing-200g-hdr-infiniband-solutions.pdf] | iWARP (10–15 µs); Ethernet/Wi-Fi (no RDMA) |
| Interconnect (alt.) | **RoCE v2 + PFC/ECN/DCQCN** | Reuses Ethernet; latency ~1.3 µs [Source: DCQCN, SIGCOMM 2015, https://www.microsoft.com/en-us/research/publication/congestion-control-for-large-scale-rdma-deployments/] | — (PFC deadlock risk at scale) |
| RDMA transport | **Verbs (two-sided + one-sided READ)** | Two-sided for Ivy's request-reply pattern; one-sided for read-only [Source: FaRM, NSDI 2014, https://dl.acm.org/doi/10.5555/2616448.2616486] | One-sided only (incompatible with ownership transfer) |
| CPU virtualization / IPI | **VT-x/AMD-V + APICv + forwarding** | IPI/IRQ forwarding with negligible overhead; scales to dozens of nodes [Source: GiantVM TACO 2022, https://dl.acm.org/doi/fullHtml/10.1145/3505251] | Pure APIC emulation — high overhead |
| Time synchronization | **invariant TSC + PTP (IEEE 1588)** | The guest kernel's timekeeping (TSC/timers) requires coherent clocks across nodes; PTP gives sub-µs precision (RF-12) [Source: GiantVM patent US 10,853,119 — time synchronization, https://patents.justia.com/patent/10853119] | NTP (insufficient precision, ms) |
| Locality | **LaS heuristic → adaptive ML (Phase 2)** | LaS ~200 LoC without touching the guest; TidalScale-style ML as an evolution [Source: GiantVM TACO 2022; TidalScale AWS HPC Blog, 2022, https://aws.amazon.com/blogs/hpc/hyper-metal-scaling-aws-instances-up-with-tidalscale/] | ML on the hot path from the start — R&D risk |
| Fault tolerance | **Predictive detection + hot-spare (TidalGuard-like)** | Higher ROI / lower overhead; MTBF_aggregate≈MTBF_node/N [Source: TidalGuard, PR Newswire, 2022, https://www.prnewswire.com/news-releases/tidalscale-adds-two-9s-to-system-uptime-with-latest-release-of-software-defined-server-technology-301488096.html] | Early global checkpoint Remus/COLO — costly distributed snapshot |
| Node agent / backend | **Go (static binary)** | Goroutines ~4 KB, binaries without dependencies, CNCF standard, minimal footprint [Source: Go for Cloud-Native, ITFS, 2025, https://itfs.com/blog/why-top-companies-choose-golang-for-cloud-infrastructure/] | JVM (high footprint); Python (overhead) |
| Control plane API | **gRPC (HTTP/2+protobuf) + REST/SSE gateway** | Internal gRPC (low latency, streaming); REST/SSE to the browser (RF-28) [Source: gRPC Core Concepts, https://github.com/grpc/grpc/blob/master/CONCEPTS.md] | Direct gRPC to the browser (does not traverse proxies) |
| Real-time channel | **Server-Sent Events (SSE)** | Unidirectional, reconnects on its own, traverses proxies; covers live dashboards [Source: WebSocket vs SSE, websocket.org, https://websocket.org/comparisons/sse/] | WebSocket (full-duplex unnecessary here) |
| Telemetry / TSDB | **Prometheus + Grafana + OpenTelemetry; VictoriaMetrics (retention)** | *Pull*, PromQL, alerting; Grafana native since v2.5.0; VictoriaMetrics efficient as N scales [Source: Prometheus internal_architecture.md, https://github.com/prometheus/prometheus/blob/main/documentation/internal_architecture.md] | 100% custom telemetry — reinvents standards |
| Console (frontend) | **React + TypeScript** | Unified resource panel, topology and heatmap (RF-20/RF-21) [Source: Grafana Prometheus data source, https://grafana.com/docs/grafana/latest/datasources/prometheus/] | — |
| Console security | **OIDC/OAuth2 + RBAC by claims + TLS + audit log** | Federated identity and role-based authorization (RF-27) [Source: OpenID Connect Core 1.0, https://openid.net/specs/openid-connect-core-1_0.html] | Custom auth — security risk |

---

### SECTION 5 – TRADE-OFF AND RISK ANALYSIS

- **Risk 1 — Network-coherent DSM is the bottleneck (probability: high; impact: critical).** Confirmed *top-down* by GiantVM: memory-intensive workloads with inter-node *sharing* suffer *performance collapse* [Source: GiantVM TACO 2022, https://dl.acm.org/doi/10.1145/3505251]. *Mitigation:* locality as a first-class metric (ADR-006), sub-page granularity (ADR-004), batching of invalidations over RDMA, and a hard limit on target workloads partitionable by NUMA locality (§7.1). The DSM de-risking spike precedes the roadmap commitment (ADR-002).
- **Risk 2 — Multiplied failure surface (probability: high; impact: critical).** MTBF_aggregate ≈ MTBF_node/N; losing a node = losing part of the RAM = total outage without mitigation (RNF-07). *Mitigation:* predictive detection + drain + hot-spare (ADR-007), drain *hooks* and health telemetry from day one; a quantitative reliability model by N and a realistic SLO before fixing the mechanism [Source: Remus, NSDI 2008, https://www.usenix.org/conference/nsdi-08/remus-high-availability-asynchronous-virtual-machine-replication].
- **Risk 3 — *False sharing* / *page thrashing* at 4 KiB (probability: high; impact: high).** Dominant degradation factor; page bouncing between nodes can sink performance (RF-05). *Mitigation:* runtime detection + sub-page twin/diff (Phase 1), migration/heatmap observability (RF-24) [Source: TreadMarks, USENIX 1994, https://www.usenix.org/conference/usenix-winter-1994-technical-conference/tread-marks-distributed-shared-memory-standard].
- **Risk 4 — Low-level correctness (probability: medium; impact: critical).** Atomics, barriers, TLB shootdowns, IPIs and time synchronization crossing nodes are sources of subtle, hard-to-reproduce errors (RF-10/RF-12). *Mitigation:* inviolable x86-TSO floor (ADR-003), concurrency *stress* and cross-node TLB-shootdown testing, *model checking* of the coherence protocol.
- **Risk 5 — Remote memory latency (probability: certain; impact: structural).** Local RAM ~100 ns vs a remote page at ~µs even with RDMA (RNF-01). *Mitigation:* minimize the *frequency* of remote accesses (locality) rather than accelerate each access; RDMA mandatory (ADR-005) [Source: Li & Hudak, ACM TOCS, 1989, https://dl.acm.org/doi/10.1145/75104.75105].
- **Risk 6 — Patent US 10,853,119 and dense IP landscape (probability: medium; impact: high/legal).** The core technique (distributed CPU + pages with a consistent view + time sync + EPT/RDMA + forwarding) is claimed; the TidalScale–ScaleMP *cross-license* confirms IP density. *Mitigation:* clean-room (ADR-002) **and** a *freedom-to-operate* legal opinion claim-by-claim before committing resources [Source: U.S. Patent 10,853,119, https://patents.justia.com/patent/10853119].
- **Risk 7 — Effort and team profile (probability: medium; impact: high).** Requires deep experience in kernel/KVM, RDMA and distributed systems; TidalScale took years and tens of millions of dollars and still bounded its product (§8.5). *Mitigation:* phases with exit criteria, early DSM spike, honest scope (FT deferred in the PoC).
- **Risk 8 — Operational overhead of RoCE at scale (probability: medium if RoCE is chosen; impact: medium).** PFC introduces head-of-line blocking, unfairness and *deadlock* as N grows. *Mitigation:* InfiniBand in the PoC; if RoCE, budget for lossless tuning and expose PFC/ECN counters in RF-24 [Source: DCQCN, SIGCOMM 2015, https://www.microsoft.com/en-us/research/publication/congestion-control-for-large-scale-rdma-deployments/].

**Key trade-offs and chosen side:**
- *Consistency vs latency:* **correctness (≥ x86-TSO)** is chosen over speed, because RF-15 (unmodified OS) imposes it; speed is recovered through locality/granularity, not by weakening the model.
- *Type I vs Type II:* **Type II** is chosen (time-to-PoC and reuse) over the performance ceiling of Type I, deferring Type I to a product evolution.
- *Heuristic vs ML:* **heuristic first** (determinism/debuggability) and **ML afterwards** (when data exists and the base risk is under control).
- *Page vs sub-page granularity:* **page in the PoC** (known technique), **sub-page in Phase 1** (differentiator against *false sharing*).
- *Make (GiantVM) vs clean-room:* **modern clean-room** (freedom-to-operate + maintainability) over the lowest initial effort of the fork.

---

### SECTION 6 – ARCHITECTURE VERIFICATION PLAN

Verification maps 1:1 to the ERS acceptance criteria (C1–C7) and to the measurable RNFs. Operating rule: **run the automated validation suite after each delivery**; if it fails, force regeneration/correction before advancing to the next phase.

| ID | What is tested | Method / tool | Success criterion |
|---|---|---|---|
| **C1** | Guest boot over ≥2 nodes with **aggregated** CPU+RAM (RF-14) | Boot of the unmodified Linux guest; inspection of `nproc`, `lscpu`, `free -h`, `/proc/meminfo`, ACPI/SMBIOS | The OS reports the sum of vCPUs+RAM across all nodes |
| **C2** | Monolithic app exceeding one node's RAM (RF-01/RF-03) | Process that allocates and traverses more RAM than a single node has; cross-node execution | Terminates correctly while consuming memory from several nodes |
| **C3** | Memory coherence under concurrency (RF-02/RF-10) | Concurrent *stress* with atomics/barriers/TLB shootdowns; memory validators; *model checking* of the protocol | Zero data corruption; semantics ≥ x86-TSO preserved |
| **C4** | Overhead vs bare-metal for the target workload (RNF-02) | DSM latency microbenchmarks + representative workload (e.g., in-memory DB / batch analytics) vs equivalent physical machine | Degradation within the RNF-02 budget defined per workload |
| **C5** | Locality hit rate (RNF-03) | DSM telemetry (RF-24): local/remote hits, remote latency p50/p95/p99, page/vCPU heatmap | Locality rate above the threshold defined under the target workload |
| **C6** | Survival of node failure (RF-17, if in scope) | *Chaos engineering* / fault injection: flag node at risk, drain and hot-swap to *spare* | The guest survives the simulated failure of a non-essential node |
| **C7** | End-to-end operation from the console (RF-20/RF-21/RF-24) | Compose the aggregated machine, boot the guest and see unified resources and locality rate in real time, without per-node CLI | The operator completes the flow from the web console alone |
| **INV-1** | Control/data plane independence (§2.4-g) | Kill backend + console + Prometheus during an execution | `nproc`/`free`/the guest application remain intact |
| **INV-2** | Agent failure isolation | Kill a node agent | Only its observability degrades (metrics gap); DSM and other nodes intact |

**Cross-cutting instrumentation:** sustained load tests, scheduled *fault injection* (memory/network/node), remote page latency microbenchmarks (p99), continuous SLA/SLO monitoring in the console, and validation that the aggregated resource presentation (RF-14) matches the physical sum per node. The precision/recall of the failure predictors (ADR-007) is measured and exposed as a first-class metric, calibrated to the specific hardware [Source: No Free Predictors in the Field, MEMSYS 2021, https://dl.acm.org/doi/10.1145/3488423.3519316].

---

#### Annex — Phased plan (summary)

| Phase | Nodes | Scope | Exit criterion |
|---|---|---|---|
| **PoC** | 2–4 | Per-page sequential DSM with 4 KiB pages; heuristic locality (LaS); full DSM observability; FT with drain *hooks* + telemetry (no switchover) | C1, C2, C3 met |
| **Phase 1** | 4–8 | Sub-page twin+diff (anti *false sharing*); predictive detection + hot-spare; distributed directory | C5, C6 + RNF-02 per workload |
| **Phase 2** | 8–16 | Adaptive placement ML; read-mostly replication / checkpoint (R&D); hot add/remove (RF-16) | RNF-04 target; product availability |

> **Open questions requiring client decision** (they do not block the design, but they do block the roadmap): (1) **concrete target workloads** against which to measure C4/C5 (viability is assessed *per workload*, not in the abstract, §12.9); (2) **budget and timeline** (defines the scope of FT and ML); (3) **InfiniBand vs reusing Ethernet (RoCEv2)**; (4) **outcome of the *freedom-to-operate* legal review** of US 10,853,119; (5) **x86-64 only** (recommended) vs considering ARM (RNF-09).
