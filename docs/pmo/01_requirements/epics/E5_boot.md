# Epic E5 Boot

> **Phase:** PoC · **Total story points:** 21 · **Stories:** 3

## Objective
Presentation of aggregated resources (NUMA-over-fabric) and cluster bootstrap. DEFINES THE PRODUCT.

## Success metrics
- C1: free/lscpu/numactl report the aggregate
- Unmodified Linux guest boots (RHEL-like + Ubuntu)

## Key risk
Bootstrap membership/roles have no public prior art: ION must design them with fault tolerance.

## Stories

| ID | Title | Priority | SP | Status | Attribution |
|---|---|---|---|---|---|
| US-050 | Synthetic ACPI/SMBIOS tables (MADT/SRAT/SLIT, NUMA-over-fabric) | MUST | 8 | PENDING | HUMAN |
| US-051 | Cluster formation and coordinated startup | MUST | 8 | PENDING | HUMAN |
| US-052 | Unmodified Linux guest support (certify 1-2 distros) | MUST | 5 | PENDING | AI_ASSIST |

> Acceptance criteria (Gherkin) and per-story dependencies: see `../product_backlog.json`.
