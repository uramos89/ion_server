# Source code — ION Server

Monorepo skeleton. Structure **ready to start**; implementation is carried out within each ACCEPTED `spec.md` (see [`../docs/pmo/specs/`](../docs/pmo/specs/)) and is **gate-driven** (no product code before Gate 0).

## Structure
| Folder | Subsystem | Traceability |
|---|---|---|
| [`dataplane/`](dataplane/) | Data plane: `dsm`, `vcpu`, `time`, `io`, `boot`, `ft`, `kmod`, `qemu` | RF-01..17; E1-E8 |
| [`control-plane/`](control-plane/) | Control plane: `agent`, `backend`, `dsm-exporter`, **`proto`** | RF-18,22-28; E9-E10 |
| [`console/`](console/) | Web console (React+TS) | RF-20,21,30; E11 |
| [`deploy/`](deploy/) | `lab`, `observability`, `identity` | §7.2; E10, E12 |
| [`test/`](test/) | `correctness`, `perf`, `chaos`, `e2e` | C1-C7, INV-1/2/3 |
| [`tools/`](tools/) | Utilities and `versions.env` (pinned kernel/QEMU/Go) | US-004 |

## Rules (see `../CONTRIBUTING.md` and `../docs/pmo/03_development/`)
- **Dependency rule (INV-1):** `dataplane/` does not import `control-plane/` (`make deps-check`).
- **Coherence gate:** changes in `dataplane/dsm` or `dataplane/vcpu` require x86-TSO litmus (C3) — blocking.
- **Spec-first / Test-First / human review** per the constitution.

## Status (v0.2.0-poc)
Implemented and tested (without the lab): `control-plane/{agent,backend,dsm-exporter,proto}`, `internal/serve/`, the in-memory simulation `dataplane/dsm/sim/` and the **real distributed DSM** `dataplane/dsm/{protocol,transport,directory}` + `dsm.go` (TCP transport). The rest of the datapath, `console/`, `deploy/` and `test/*` are placeholders (post Gate 0). Details in [`../docs/development/18_Development_Report.md`](../docs/development/18_Development_Report.md).

## Build
From the repo root: `make help` · `make deps-check` · `make proto` · `make build` · `make test` · `make race` · `make lint` · `make spike` · `make cluster`. (The datapath build/test targets per subsystem are enabled once code exists, post Gate 0.)
