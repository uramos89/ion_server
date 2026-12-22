# Código fuente — ION Server

Esqueleto del monorepo. Estructura **listo para arrancar**; la implementación se realiza dentro de cada `spec.md` ACCEPTED (ver [`../documentacion/pmo/specs/`](../documentacion/pmo/specs/)) y es **gate-driven** (sin código de producto antes del Gate 0).

## Estructura
| Carpeta | Subsistema | Trazabilidad |
|---|---|---|
| [`dataplane/`](dataplane/) | Plano de datos: `dsm`, `vcpu`, `time`, `io`, `boot`, `ft`, `kmod`, `qemu` | RF-01..17; E1-E8 |
| [`control-plane/`](control-plane/) | Plano de control: `agent`, `backend`, `dsm-exporter`, **`proto`** | RF-18,22-28; E9-E10 |
| [`console/`](console/) | Consola web (React+TS) | RF-20,21,30; E11 |
| [`deploy/`](deploy/) | `lab`, `observability`, `identity` | §7.2; E10, E12 |
| [`test/`](test/) | `correctness`, `perf`, `chaos`, `e2e` | C1-C7, INV-1/2/3 |
| [`tools/`](tools/) | Utilidades y `versions.env` (kernel/QEMU/Go pinneados) | US-004 |

## Reglas (ver `../CONTRIBUTING.md` y `../documentacion/pmo/03_development/`)
- **Regla de dependencia (INV-1):** `dataplane/` no importa `control-plane/` (`make deps-check`).
- **Gate de coherencia:** cambios en `dataplane/dsm` o `dataplane/vcpu` requieren litmus x86-TSO (C3) — bloqueante.
- **Spec-first / Test-First / revisión humana** según la constitución.

## Estado (v0.2.0-poc)
Implementado y probado (sin lab): `control-plane/{agent,backend,dsm-exporter,proto}`, `internal/serve/`, la simulación en memoria `dataplane/dsm/sim/` y la **DSM distribuida real** `dataplane/dsm/{protocol,transport,directory}` + `dsm.go` (transporte TCP). El resto del datapath, `console/`, `deploy/` y `test/*` son placeholders (post Gate 0). Detalle en [`../documentacion/desarrollo/18_Informe_Desarrollo.md`](../documentacion/desarrollo/18_Informe_Desarrollo.md).

## Build
Desde la raíz del repo: `make help` · `make deps-check` · `make proto` · `make build` · `make test` · `make race` · `make lint` · `make spike` · `make cluster`. (Los targets de build/test del datapath por subsistema se habilitan cuando exista código, post Gate 0.)
