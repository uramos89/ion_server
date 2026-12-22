# ADR-009 — Datapath transport over conventional Ethernet (supersedes the "mandatory RDMA" of ADR-005)

- **Status:** ACCEPTED · **Date:** 2026-06-28 · **Decision makers:** Product Owner (+ kernel engineer signature pending)
- **Partially supersedes:** ADR-005 (which set RDMA InfiniBand as mandatory on the data path)
- **Traceability:** RNF-01, RNF-03, US-003, US-021, Gate 0; see `docs/architecture/04_Remote_Memory_without_RDMA.md`

## Context
RDMA NICs (InfiniBand/RoCE) are **out of budget and scope**. ADR-005 made them mandatory because of their zero-copy, kernel-bypass and, above all, **remote CPU offload (one-sided READ)**. The available lab consists of 2 consumer PCs with conventional Ethernet NICs (today WiFi/overlay VPN). Coherent remote memory access must be solved without that hardware.

## Decision
1. **The DSM datapath uses conventional Ethernet**, not RDMA. The existing pluggable `Transport` interface absorbs this without touching the Ivy/MSI coherence.
2. **Primary transport = TUNED kernel TCP** (pure Go): **persistent pooled** connections per peer, len-prefixed **binary framing** (no JSON/base64), `TCP_NODELAY`, `sync.Pool`. It captures ~70–80 % of the achievable improvement, drop-in, low risk. **Medium-agnostic:** these tunings are portable to any link (cable or WiFi); the same binary runs **without reconfiguration**, and wiring is a **TRANSPARENT** performance improvement (cable ≥ WiFi), not an operating requirement. Medium-specific accelerators (AF_XDP/busy-poll) are **optional and auto-detected, never assumed**. The RNF-01 viability number is measured over the reference medium (cable); WiFi does not meet it because of its ms-level latency/jitter, but it must work.
3. **The viability "win" lies in the ARCHITECTURE, not in the cable:** maximize the locality hit-rate (≥ 99.2 %) — ownership migration (already implemented), **proactive read-mostly replication** (brought forward from Phase 2), batching of invalidations outside the lock, manager forwarding (1-RTT), twin/diff.
4. **Optional low-latency fast path (Phase 2):** AF_XDP zero-copy, **only** with wired Ethernet + a NIC with a ZC driver and a **measured** syscall ceiling. **DPDK** discarded (busy-poll saturates cores on a hypervisor that yields CPU to the guest; no remote offload). **Soft-RoCE/SoftiWARP** only as a portability bridge to future RDMA, it does **not** contribute latency.
5. **Hardware RDMA** remains a **future contract** absorbable by the same `Transport` interface if some day there is a budget or a load that requires it.

## Consequences
- (+) **Near-zero capex:** reuses existing NICs; a cheap Ethernet switch is enough (US-003 revised).
- (+) Zero changes in the coherence engine (tested with `-race`); pure Go, no C/CGO.
- (−) `T_remote` ~30–60 µs (tuned TCP) vs ~1–3 µs RDMA → viability is limited to **partitionable workloads with coarse sharing** (ScaleMP/TidalScale); fine-grained write-shared workloads are **out of scope**.
- (−) **No remote CPU offload** (two-sided): the owner spends CPU serving pages; deduct busy-poll from the CPU offered.
- (−) **Latency and coherence are not orthogonal:** the write serializes under `anchorLock`; tuning the cable does not parallelize that point.
- (−) **TCP tail:** a loss triggers retransmission (hundreds of ms); Gate 0 requires p99/p999/max + a policy for loss, not just p50.

## Compliance / changes it triggers
- **US-003** is rewritten: lab with **wired** conventional Ethernet + segregated management network (no RDMA NICs or InfiniBand fabric).
- **Gate 0 / RNF-01** is redefined as *amortized slowdown with percentiles* measured over cable (WiFi prohibited) — see doc 04 §7.
- **RNF-03** (hit-rate) rises from ~79 % to ≥ 99.2 %.
- **sim.go** `RemoteAccessNs` 2000 (RDMA) → ~30000–50000 (wired TCP).
- **risk_register**: review R-05/R-08 (they assumed RDMA); add risks for TCP tail, ownership thrashing and datapath CPU.
