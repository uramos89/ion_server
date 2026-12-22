# spec.md — US-111: Visual topology + page/vCPU heat map (console)

> **Feature:** `US-111` · **Epic:** E11 Console · **Priority:** SHOULD · **SP:** 5
> **Status:** `ACCEPTED` ✅ — approved on 2026-06-29 (PO, when committing Sprint 4). Spec created in Sprint 4 (US-111 lacked a spec; P4 requires an ACCEPTED spec before coding).
> **Traceability:** RF-21, RF-24 · backlog `US`=US-111 · depends on US-110 (console MVP).
> **SDD focus:** the WHAT and the WHY. The HOW lives in `plan.md`/tasks.

## 1. Business context (BRS — ISO 29148)
The MVP console (US-110) already shows unified resources and live metrics. US-111 adds a **topology view** of the cluster and a **heat map** of the location/activity of pages and vCPUs per node, so the operator can see at a glance where the load and locality are (RF-21/RF-24). It is part of the functional PoC (criterion C7: operate without a per-node CLI).

## 2. User scenario (StRS)
As an operator I want to see the **topology** of nodes and a **heatmap** of pages/vCPUs in real time, in order to diagnose locality and relocation without a per-node CLI.

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Given control-plane telemetry data, When I open the topology view, Then the cluster (nodes + roles) and a heat map of locality/accesses per node are rendered, updated in real time via **SSE**.
- **AS-2:** Given active RBAC (US-120), When I load the view without a token or with an invalid one, Then no data is shown (the API responds 401) and the view indicates it.

## 4. Functional requirements
- **FR-001** — The console must render a cluster **topology** (nodes, roles, status) from the aggregated view (RF-21).
- **FR-002** — The console must display a **heat map** per node of activity/locality (e.g. local/remote rate, accesses) fed by the `ion_*` telemetry (RF-24), updated via **SSE**.
- **FR-003** — The view must be **self-contained** (no external dependencies/CDN: vanilla SVG/canvas) and reuse the console proxy + RBAC (US-110/US-120).

## 5. Edge cases
- Unreachable node: it is represented as degraded (it does not break the view; INV-2).
- Zero telemetry (idle): neutral heat map, without false positives.
- Client without permissions: 401/403 handled by the UI without exposing data.

## 6. Success criteria (measurable — ISO/IEC 25010)
1. Functional suitability: AS-1/AS-2 verified (topology + heat map via SSE).
2. Usability: the operator locates the load per node without a CLI.
3. Portability/security: zero external dependencies; respects RBAC (US-120).

## 7. Key entities
- **Topology view** (nodes + roles, derived from `AggregateView.PerNode`).
- **Heat map cell** per node (intensity = locality/accesses from the `ion_*` catalog).

## 8. Verification (CoVe-RAG)
| Question | Source | OK |
|---|---|---|
| Does the feature trace to an RF of the ERS? | RF-21, RF-24 | ✅ |
| Does it respect control/data plane independence? | §2.4-g / ADR-008 (console = presentation) | ✅ |
| Does it have measurable quality criteria? | §6 (ISO 25010) | ✅ |
| Does it reuse the existing contract? | US-110 (proxy) + US-120 (RBAC) | ✅ |

## 9. ISO map
- **ISO 9001:** this spec is a design record (ACCEPTED with reviewer).
- **ISO 25010:** §6 (functional_suitability, usability).
- **ISO 29148:** §1-§2 (BRS/StRS) separated from §4 (technical FRs).

### Approval (P7)
- [x] **Product Owner — ACCEPTED 2026-06-29** (when committing Sprint 4). Technical/security review via MoE audit or human at closure (DoD).
