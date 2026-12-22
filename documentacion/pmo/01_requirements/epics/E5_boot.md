# Épica E5 Boot

> **Fase:** PoC · **Story Points totales:** 21 · **Historias:** 3

## Objetivo
Presentacion de recursos agregados (NUMA-over-fabric) y bootstrap del cluster. DEFINE EL PRODUCTO.

## Métricas de éxito
- C1: free/lscpu/numactl reportan el agregado
- Huesped Linux NO modificado arranca (RHEL-like + Ubuntu)

## Riesgo clave
Membership/roles del bootstrap sin prior art publico: ION debe disenarlo con tolerancia a fallos.

## Historias

| ID | Título | Prioridad | SP | Estado | Atribución |
|---|---|---|---|---|---|
| US-050 | Tablas ACPI/SMBIOS sintéticas (MADT/SRAT/SLIT, NUMA-over-fabric) | MUST | 8 | PENDING | HUMAN |
| US-051 | Formación del clúster y arranque coordinado | MUST | 8 | PENDING | HUMAN |
| US-052 | Soporte de huésped Linux no modificado (certificar 1-2 distros) | MUST | 5 | PENDING | AI_ASSIST |

> Criterios de aceptación (Gherkin) y dependencias por historia: ver `../product_backlog.json`.