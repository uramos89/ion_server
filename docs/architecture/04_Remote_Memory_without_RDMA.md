# ION Server — Remote memory access WITHOUT RDMA NICs (over conventional Ethernet)

> **Reason:** RDMA NICs (InfiniBand/RoCE) are **out of budget and scope**. ADR‑005 considered them *mandatory*. This document expands the research, evaluates alternatives over **conventional Ethernet NICs** and sets the solution for ION Server. It derives **ADR‑009** and the revision of **US‑003** and of **Gate 0 (RNF‑01)**.
> **Status:** ACCEPTED as a working basis (software de‑risking). Result of a multi‑agent investigation (6 approaches + synthesis + adversarial critique).

---

## 1. The problem, properly stated

RDMA provided three things that a normal socket does not: **zero‑copy**, **kernel‑bypass** and **remote CPU‑offload** (one‑sided READ: read the peer's memory **without** spending its CPU). Without RDMA we mainly lose the *remote offload* (on Ethernet, the owning node **always** spends CPU serving the page — *two‑sided* model) and we drop an order of magnitude in latency.

**The key (and the mistake to avoid):** confusing transport with viability. They are two problems:
- **Transport** = how much *each* remote page fault costs.
- **Viability (RNF‑01)** = the **average latency** seen by the load = `hit·(~100 ns local) + (1−hit)·(T_remote)`. It is dominated by the **frequency** of remote faults, not by the unit cost.

Since without RDMA `T_remote` is 100–1000× worse, **the only term that scales is raising the locality hit‑rate** (reducing remote faults). That is where the solution lies, not in chasing microseconds on the cable.

## 2. Alternatives evaluated (conventional NIC)

| Approach | Page‑fetch latency 4 KiB (wired LAN) | CPU | NIC | ION fit | Verdict |
|---|---|---|---|---|---|
| **Tuned kernel TCP** (persistent connections + binary framing + `TCP_NODELAY`) | ~30–60 µs p50 (estimated, consumer hardware) | low | **any** | **drop‑in** in the `Transport` interface, pure Go | ✅ **PRIMARY** |
| **AF_XDP / XDP** (zero‑copy + busy‑poll) | ~15–40 µs | high (burns 1 core) | NIC with ZC driver (Intel i40e/ice/ixgbe/igb, mlx5); consumer Realtek → SKB mode without advantage | extra `Transport` impl + own reassembly/reliability over L2 | 🟡 **Phase 2** (if the syscall ceiling is measured) |
| **DPDK** (poll‑mode, kernel‑bypass) | ~10–30 µs | very high (busy‑poll saturates cores) | server NIC + vfio/IOMMU/HugePages + switch | reimplement reliable transport in C; CGO; breaks static binary | ❌ discarded (datapath) |
| **io_uring** (regbuf + `SEND_ZC` + `SQPOLL`) | saves hundreds of **ns**, not µs | medium | any | medium complexity | 🟡 lower priority |
| **Soft‑RoCE (rxe) / SoftiWARP (siw)** | = TCP (no real bypass; the verbs API runs in software) | = TCP | any | already set up in the lab | ⚠️ only a **portability bridge** to future RDMA, does NOT give latency |
| **Hardware RDMA** | ~1–3 µs | minimal (offload) | RDMA NIC (out of budget) | the same `Transport` interface absorbs it the day it arrives | ⏳ future contract |

**Why tuned TCP and not kernel‑bypass as the primary:** it is *drop‑in* over the `Transport` that already exists (same contract, zero changes to Ivy/MSI or to the `directory` already tested with `-race`), **pure Go** (no C, aligned with the repo), runs on **any NIC** (including the lab's), and captures ~70–80 % of the achievable improvement in 1–2 days of low risk. DPDK/AF_XDP/Soft‑RoCE **do not recover the remote offload** of RDMA and add cost/complexity without changing the order of magnitude.

## 3. Viability model (the real decision)

`average_latency = hit·0.1µs + (1−hit)·T_remote`. With **T_remote ≈ 50 µs** (wired tuned TCP):

| hit‑rate | average latency | slowdown vs local RAM |
|---|---|---|
| 95 % | ~2.5 µs | ~25× |
| 99 % | ~0.6 µs | ~6× |
| **99.2 %** | **~0.5 µs** | **~5×** ← target threshold |
| 99.9 % | ~0.15 µs | ~1.5× |

**Conclusion:** without RDMA the target hit‑rate rises from ~79 % (original RNF‑03, which assumed RDMA) to **≥ 99.2 %**. That is viable **only** for loads **partitionable per node** with *coarse sharing* (in‑memory analytics, batch HPC, datasets that do not fit in one node) — the ScaleMP/TidalScale niche. **OUT of scope** are *fine‑grained write‑shared* loads (global locks, counters, OLTP, concurrent structures, the guest's own scheduler): each shared access is a round‑trip of tens of µs and sinks the hit‑rate.

## 4. The solution for ION Server

### 4.1 Transport (make the fault cheaper)
**Tuned TCP** over the existing Ethernet. Four changes (currently missing in `transport/transport.go`):
1. **Persistent connections *pooled* per peer** (the big lever): today each `Send` does `net.DialTimeout` → pays *handshake + slow‑start* per fault. The pool eliminates that cost.
2. **Binary len‑prefixed framing** with the raw 4 KiB page (remove `json`/base64 from `protocol.Data`, which inflates ~33 % + GC).
3. `SetNoDelay(true)` (removes Nagle/delayed‑ACK).
4. `sync.Pool` of buffers.

**Principle — medium‑agnostic (FR‑003a):** the four tunings (plus timeouts/retransmission adaptive to RTT, which the kernel already does) are **portable to any link**; the same binary runs over **WiFi and wire without reconfiguration** and the wired medium improves latency **transparently** (wire ≥ WiFi). Medium‑specific accelerators (AF‑XDP/busy‑poll) are **optional and auto‑detected, never a requirement**. The RNF‑01 viability figure is measured over the reference medium (cable); WiFi works but does not meet the µs budget due to its ms latency/jitter.
*(The same tuning must be applied to `rdma.go`/Soft‑RoCE if it is kept as a portability baseline — today it also uses an ephemeral connection + JSON.)*

### 4.2 Architecture (reduce the FREQUENCY — the dominant win)
Prioritized, with real state verified in the code:
1. **Locality ≥ 99.2 %** by attacking the fault frequency. The **page ownership migration mechanism already exists** (`RebalanceLocality`→`migrate`→atomic handoff under `anchorLock`, anti‑flapping cooldown, governed by the false‑sharing detector). *Real pending item:* expose vNUMA to the guest and validate the handoff under real latency.
2. **Replication of read‑mostly pages** (second win, the cheapest in CPU): the `Shared`+copyset state already exists; **the proactive policy to replicate and detect read‑mostly is missing** → turns recurring reads into **zero messages**. (ADR‑007 deferred it to Phase 2; **bring it forward**.)
3. **Batching/coalescing of invalidations** — **outside the critical `anchorLock`** (if serialized inside, it lengthens the lock and *raises* the p99 tail).
4. **Manager forwarding** for 1‑RTT when `anchor≠owner` (today 2 RTT). The owner's 1‑RTT fast‑path (`TryRead/TryWrite/TryRMWAdd`) **already exists**.
5. **Sub‑page twin/diff** against false sharing (the detector already exists; the *diff* is missing). Under x86‑TSO without acquire/release API, only twin/diff as a transport optimization is legitimate (not multi‑writer/LRC).
6. **Super‑pages/regions + prefetch** — double‑edged (more false sharing); only together with (5).

## 5. Uncomfortable truths (from the adversarial critique, accepted)
- **Latency and coherence are NOT orthogonal:** the write path serializes under `anchorLock` with network I/O **held under the lock**. Tuning the cable does not parallelize that contention point → minimize the work under the lock.
- **Without multi‑writer**, every write‑shared page is forced single‑writer: each writer alternation is a *complete handoff*, and migration can induce **ownership ping‑pong** (`cooldown=3` mitigates, does not eliminate).
- **TCP tail:** a single loss triggers fast‑retransmit (several RTTs) or Linux's minimum RTO (~200 ms). **p99/p999/max** must be reported, not just p50, and the policy upon loss must be declared.
- **CPU:** busy‑poll (AF_XDP) burns 1 core/node (−16 % on a 6‑core node) → **subtract it** from the offered aggregate CPU (partly contradicts the many‑to‑one).
- **"NUMA" is a misnomer:** 2 PCs = **distributed** system, not NUMA (there is no hardware coherence fabric). vNUMA only *synthesizes* topology; an unmodified guest may ignore the affinity.
- **Security:** pages travel **in clear** over the dedicated segment; encryption must be treated (relevant for multi‑tenant).
- **Optimistic figures:** the lab is heterogeneous consumer hardware; p50 ~30–60 µs is *plausible, not guaranteed*; ~25–30 µs with busy‑poll is *aspirational*. **The real number is given by the cable.**

## 6. Implementation plan (incremental)
- **Phase 0 (HUMAN, 1 day, minimal capex):** wire the 2 PCs to a **dedicated cheap Ethernet switch**, segregate the management network, IRQ/RSS affinity. **Without cable, every number is WiFi noise.** → new **US‑003**.
- **Phase 1 (AI, 1–2 days, pure Go, ~70–80 % of the improvement):** tuned TCP (pooling + binary framing + NoDelay + buffers) in `transport.go`. Drop‑in, passes `-race`.
- **Phase 2 (AI, days):** `SO_BUSY_POLL`, pinning, coalescing off; measure p50/p99/p999/max against the revised Gate 0.
- **Phase 3 (AI, DSM engine):** read‑mostly replication, batching outside the lock, manager forwarding; validate the existing handoff under real latency.
- **Phase 4 (conditional):** vNUMA to the guest (EPT/MMU, high risk), twin/diff, super‑pages.
- **Phase 5 (optional, only if the syscall ceiling is measured):** zero‑copy AF_XDP as an extra `Transport` implementation.

## 7. Revised Gate 0 (RNF‑01 without RDMA) — see ADR‑009
It stops demanding "RDMA‑style latency". New go/no‑go with **2 WIRED nodes** (WiFi/VPN overlay **prohibited** for measuring RNF‑01):
1. **Correctness** of Ivy/MSI cross‑host under concurrency (already verified with `-race`).
2. **Transport latency:** 4 KiB page‑fetch with persistent+binary TCP, reference **p50 ≤ 60 µs**; report **p99/p999/max** + policy upon loss.
3. **Composite viability (decides):** average slowdown ≤ 5× **and** a bounded percentile (p99), measured over load **with contention** (not only the happy path); sustained hit‑rate **≥ 99.2 %** (T_remote=50 µs).
4. **CPU cost:** subtract the busy‑poll core from the offered CPU.
5. **Load honesty:** fine‑grained write‑shared loads are **out of scope** without RDMA.

If (1)+(3) are not met with a realistic target load → reassess (Type I, license the IP, or require RDMA) **before** investing in the rest.
