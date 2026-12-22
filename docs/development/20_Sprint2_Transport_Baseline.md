# Sprint 2 (Gate 0) — Start over WiFi: tuned transport + baseline

> **Date:** 2026-06-28 · **Story:** US-001 (T1 transport, T7 instrumentation) · **PO decision:** start Sprint 2 over WiFi for the implementable scope (ADR-009/FR-003a).
> **Gate 0 status:** OPEN, NOT closable over WiFi (the RNF-01 viability figure is measured over cable).

## 1. What was delivered (US-001-T1 / T7)

- **Tuned, medium-agnostic TCP transport** (`code/dataplane/dsm/transport/transport.go`):
  - **Persistent pooled connections** per peer (eliminates the `DialTimeout` + slow-start per operation).
  - **Length-prefixed binary framing** (replaces JSON+base64; removes ~33% inflation of the 4 KiB page and GC pressure).
  - `TCP_NODELAY` + `sync.Pool` of buffers + read `bufio`.
  - **Retry-once** on a pooled connection in bad state (reaped by the peer's idle timeout).
  - Generous timeouts (10 s I/O): valid for WiFi (high/variable RTT) **and** cable, without reconfiguration (FR-003a).
- **Measurement harness** (`code/cmd/dsm-latency`): `-listen` (server) / `-peer` (client) mode, reports **p50/p90/p99/p999/min/max/avg + throughput** of the page fetch.
- **Tests** (`transport_test.go`): binary round-trip with a 4 KiB page, messages without Data, concurrency (32×50), codec in isolation (int64 limits), and `Mem`.

## 2. Verification

| Check | Where | Result |
|---|---|---|
| `gofmt -l` | Windows | clean |
| `go build ./...` + `go vet` | Windows | exit 0 |
| `go test ./dataplane/dsm/...` | Windows | ok |
| **`go test -race ./dataplane/dsm/...`** | **lab-node-0 (real Linux, go 1.24.4)** | **ok** (transport included) |
| build `dsm-latency` | lab-node-0 + Windows | ok |

## 3. Measured baseline — loopback on lab-node-0 (transport software floor)

50 000 page fetches of 4 KiB, 3 000 warm-up, over `127.0.0.1` (no network):

| Metric | Value |
|---|---|
| p50 | **22.3 µs** |
| p90 | 31.8 µs |
| p99 | **45.0 µs** |
| p99.9 | 99.4 µs |
| min | 18.8 µs |
| max | 237.9 µs |
| avg | 24.3 µs |
| throughput | ~41 000 fetch/s |

**Interpretation:** this is the **cost of the transport itself** (pooling + binary framing + page copy), isolated from the network, on consumer hardware. It is **below the reference p50 ≤ 60 µs** *before* adding the medium's RTT. Over cable, adding the link RTT (~tens of µs), a p50 of ~40–60 µs is plausible and consistent with the ADR-009 estimate. **It is NOT the Gate 0 number** (that requires cable and load with contention).

## 4. Cross-node WiFi — BLOCKED (transparency)

A real page fetch between the 2 nodes could not be measured:

- **lab-node-0 (lab-node-0):** on the lab's wireless network (`192.0.2.12`), operational.
- **node1 (lab-node-1):** **is no longer on the lab's wireless network** — it moved to another network (`192.0.2.11`) and is only reachable via **overlay VPN** (WireGuard overlay: ~9 ms direct / ~74 ms via DERP), with an **unstable** link (code synchronization was cut by *connection reset* and then *timeout*). The known electrical instability of that equipment adds to this.

Therefore **there is no WiFi-LAN pair available**. The WiFi-LAN figure is pending until a second machine returns to the lab's wireless network (or, better, to the cabling of US-003-T1).

### 4b. Cross-host IS verified over overlay (VPN overlay / tunnel) — the 2 real nodes

To validate machine-to-machine transport (not just loopback), 500 page fetches of 4 KiB were measured over the available overlay links:

| Scenario | Path (RTT) | p50 | p99 | p99.9 | avg | throughput |
|---|---|---|---|---|---|---|
| **node1 ↔ lab-node-0** | **direct VPN overlay (~5 ms)** | **3.44 ms** | 7.68 ms | 9.01 ms | 3.70 ms | 270 fetch/s |
| this dev PC ↔ lab-node-0 | home WireGuard tunnel (~16 ms) | 18.1 ms | 38.0 ms | 91.3 ms | 19.4 ms | 51 fetch/s |

**Interpretation (clean decomposition):** the transport costs ~22 µs (§3); the rest is **purely the medium**. The best real cross-host result (the 2 lab nodes over a direct VPN overlay) gives **p50 3.44 ms** — ~150× the transport floor and ~57× the 60 µs cable reference. It shows that the tuned transport (pooling + binary framing + retry-once) works between two physical machines. **VPN overlay is NOT valid for Gate 0 / RNF-01** (it is an encrypted WireGuard overlay between different networks; the spec requires wired Ethernet). It confirms the ADR-009 thesis: latency is dominated by the medium, not the transport → the win lies in reducing the FREQUENCY of remote accesses. *(Note: 3.44 ms over a direct VPN overlay is already within the range of a real WiFi-LAN, ~1-5 ms, useful as a rough proxy while cable arrives.)*

## 5. Honest reading: loopback ≠ WiFi ≠ cable

- **Loopback** (measured): transport floor, no network.
- **WiFi-LAN** (not available): would add millisecond-scale RTT with jitter → **does not meet RNF-01** (the reason ADR-009 requires cable for the gate).
- **Cable** (pending, US-003-T1): the reference medium for Gate 0.

The **same binary** produced the baseline and would run over WiFi/cable without changes (FR-003a): cabling will be a **transparent** improvement.

## 6. Next step

1. **HUMAN:** return node1 to the lab's wireless network (or cable both to a switch, US-003-T1) and stabilize its power (ACT-04, UPS).
2. Repeat `dsm-latency` cross-node (server on one node, client on the other) for the WiFi-LAN baseline and, with cable, the candidate Gate 0 number.
3. Continue US-001-T6 (cross-host coherence suite) and the local/remote access-rate instrumentation (the base already exists in the DSM).
