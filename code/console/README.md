# `console`

**Epic:** E11  ·  **Traceability:** RF-20/21/30; US-110..112

## Responsibility
Unified resources, topology, heatmap, guest lifecycle. Consumes REST+SSE.

## Status
🟢 **MVP (US-110), Sprint 3.** Implemented as the Go package `console` (vanilla UI embedded with `go:embed` + `/api/` reverse-proxy to the backend, same origin → no CORS, SSE streaming, `Authorization` forwarded). Binary: `cmd/console` (`-addr`, `-backend`). UI: `web/index.html` (unified resources, nodes, live metrics via SSE, lifecycle, audit). Verified end-to-end with RBAC (US-120). Outside the MVP: topology/heatmap (US-111), OIDC login (full US-120).

Usage: `console -addr :9080 -backend http://<backend>:9090`, open `http://localhost:9080` and paste a Bearer JWT (`operator` role to mutate).

## Rules
- Follow `docs/pmo/03_development/coding_standards.yaml`.
- `code/dataplane/` does **not** import `code/control-plane/` (rule verified in CI → invariant INV-1).
- Every implementation must trace to an ACCEPTED `spec.md` and meet the DoD (`docs/pmo/03_development/definition_of_done.yaml`).
