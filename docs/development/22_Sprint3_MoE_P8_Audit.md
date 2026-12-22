# Sprint 3 — MoE compliance audit (closure of the code-review P8 gate)

> **Date:** 2026-06-28 · **Authorized by:** Product Owner (replaces the Sprint 3 P8 human review with a multi-expert audit).
> **Method:** workflow `wlg2x46ee` — **MoE** panel of 6 specialized experts in parallel → *gating*/synthesis → **adversarial verification** of each must-fix. 13 agents, ~866k tokens.

## Verdict
**P8 GATE = GO (after applying the fixes).** The Sprint 3 increment (control plane: agent, backend+RBAC, exporter, console, transport) is of good quality; the RBAC/JWT is well hardened, plane independence is respected and degradation is reported. **1 real security defect (XSS)** and several robustness/correctness issues were detected, all fixed.

## Panel experts (MoE)
security (RBAC/JWT/proxy/TLS) · Go concurrency · contract/API · test quality · governance/ISO/SDD · architecture/invariants.

## must-fix — 6 detected, adversarially verified
| # | Finding | Sev | Verif. | Action |
|---|---|---|---|---|
| 1 | **XSS** via `innerHTML` with server data in the console (JWT token in localStorage → exfiltratable) | high | CONFIRMED | ✅ fixed: rendering via `textContent`/`createElement` (`console/web/index.html`) |
| 2 | `transport.peer()` indexes without bounds checks → **panic** on an unconfigured node (asymmetric with `Mem.Send`) | medium | CONFIRMED | ✅ fixed: returns an error; +test `TestTCPSendUnconfiguredNode` |
| 3 | Anti-DoS guards of `readFrame` and retry-once of `Send` **without tests** (primary datapath) | medium | CONFIRMED | ✅ +tests `TestReadFrameGuards`, `TestTCPRetryStalePooledConn` (transport 90.5→95.8%) |
| 4 | `Render()` **mutates** the caller's slice (`sort.Slice` in-place) | low | CONFIRMED | ✅ fixed: defensive copy; +purity test |
| 5 | Drift of the telemetry catalog §4 ("17 series doesn't add up") | low | **FALSE+** | ⏭️ refuted by verification (the 17 does add up; p99 already documented) — no action |
| 6 | Label `INV-1` of the static check (canonically **INV-3**); hid that the runtime INV-1 is not in CI | low | CONFIRMED | ✅ fixed: Makefile/ci.yml renamed to INV-3 + note that the runtime e2e is left for post-Gate-0 |

## should-fix applied (correctness/security)
- **SSE total degradation**: the handlers emitted a zero view indistinguishable from a healthy cluster → now `handleStream` emits `event: error` on total degradation (honors INV-2 in the stream).
- **Idempotent retry-once**: `Send` only retries if the request **was not delivered** (the write failed) → avoids duplicating non-idempotent mutations (at-most-once).
- **Mandatory JWT `exp`**: tokens without expiration (`exp=0`) are rejected; +test.
- **RDMA comments** (`rdma.go`, `dsm_rdma.go`, Makefile): "production path, ADR-005" → future contract under ADR-009.
- **`run-poc.sh`**: tokens with 1 h expiration (not permanent) + *fail-closed* if the dev secret is used with the console outside loopback.

## Deferred debt (out of scope for the slice; recorded, NOT defects of the increment)
- **TLS** for the console↔backend↔agent channel (flags `-tls-cert/-tls-key`) → full closure of **US-120**.
- **Real OIDC** (RS256 + JWKS, `iss`/`aud` validation) instead of single-issuer HS256 → **full US-120**.
- **Agent auth** (mTLS/token) — today tied to loopback by `run-poc.sh`; document that it MUST be in the management network.
- **plan.md/tasks.md** of the Sprint 3 stories and process deviations (test-after, over-commitment) → **Sprint Review/Retro**, not this technical gate.

## Verified final state
`gofmt`/`build`/`vet` clean · `go test -race ./...` **green** on real Linux (lab-node-0): agent 85.5%, backend 90.1%, exporter 100%, transport 95.8%, console 93.3% · governance 22/22.

**Conclusion:** the Sprint 3 P8 gate is **closed** by this audit (with fixes applied and verified). Stories US-090/US-100/US-021/US-091/US-110 move to DONE; **US-120 = RBAC slice DONE**, the rest (OIDC/TLS) remains as US-120 debt.
