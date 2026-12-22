# ION Server — Plan de Implementación y Roadmap

> Documento de **habilitación para el equipo de desarrollo**. Traduce la arquitectura (`../arquitectura/00_Arquitectura_ION_Server.md`) en un plan ejecutable por fases, con épicas, secuencia de de-risk, perfil de equipo y criterios de salida.
> Principio rector: **de-riskear primero el problema correcto (la DSM coherente), entregar valor demostrable temprano, y no construir tolerancia a fallos ni ML antes de validar el núcleo.**

---

## 1. Estrategia de ejecución

La arquitectura es un **hipervisor Tipo II clean-room** sobre Linux+KVM/QEMU moderno, con DSM coherente de piso x86-TSO y RDMA. El mayor riesgo es de **viabilidad de la DSM**, no de funcionalidad periférica. Por tanto el orden de trabajo es:

1. **Spike de de-risk de la DSM** (antes de comprometer el roadmap) — ver `14_Spike_DSM_PoC_Runbook.md`.
2. **Revisión legal *freedom-to-operate*** de la patente US 10,853,119 en paralelo al spike (bloqueante para producción, no para el spike de investigación interna).
3. **PoC funcional** (2-4 nodos): criterio de éxito C1-C3 del ERS.
4. **Fase 1** (4-8 nodos): rendimiento y disponibilidad (C4-C6, anti *false-sharing*, FT predictiva).
5. **Fase 2** (8-16 nodos): ML de localidad, hot add/remove, replicación/checkpoint.

> **Gate 0 (decisión go/no-go):** si el spike no alcanza una latencia de página remota dentro del presupuesto RNF-01 y coherencia correcta a 2 nodos, se reevalúa el proyecto (incluida la opción Tipo I o licenciar IP) **antes** de invertir en el resto.

---

## 2. Mapa de épicas → componentes → requisitos

| Épica | Componente (ver `11_Estructura_del_Repositorio_y_Entorno.md`) | RF/RNF | Fase |
|---|---|---|---|
| **E1. DSM coherente** | `dsm/` (módulo KVM + protocolo Ivy/MSI + directorio distribuido) | RF-02, RF-03, RF-04, RF-05, RNF-01, RNF-03 | PoC → F1 |
| **E2. Transporte RDMA** | `dsm/transport/` (verbs, QPs, two-sided + READ one-sided) | RF-02, RNF-01 | PoC |
| **E3. Virtualización CPU/IPI** | `vcpu/` (vCPU agregada, forwarding IPI/IRQ, TLB shootdown, atómicas/barreras) | RF-06, RF-07, RF-08, RF-10 | PoC → F1 |
| **E4. Sincronización de tiempo** | `time/` (TSC virtual + PTP) | RF-12 | PoC |
| **E5. Presentación y bootstrap** | `boot/` (ACPI/SMBIOS sintéticos, NUMA-over-fabric, formación de clúster) | RF-13, RF-14, RF-15, RNF-06 | PoC |
| **E6. Virtualización de I/O** | `io/` (forwarding PIO/MMIO, virtio/vhost, almacenamiento+red) | RF-11 | F1 |
| **E7. Localidad** | `dsm/locality/` (heurística LaS/lado-hipervisor → ML) | RF-08, RF-09, RNF-03 | PoC(heur.) → F2(ML) |
| **E8. Tolerancia a fallos** | `ft/` (telemetría salud, drain/evict, hot-spare, replicación) | RF-16, RF-17, RNF-07 | hooks PoC → F1 → F2 |
| **E9. Plano de control (backend+agente)** | `codigo/control-plane/agent/`, `codigo/control-plane/backend/` (Go) | RF-18, RF-22, RF-23, RF-28 | PoC |
| **E10. Observabilidad DSM** | `codigo/control-plane/dsm-exporter/` + Prometheus/Grafana | RF-24, RF-25, RF-29 | PoC |
| **E11. Consola web** | `codigo/console/` (React+TS) | RF-20, RF-21, RF-30 | PoC(MVP) → F1 |
| **E12. Seguridad** | transversal (OIDC/RBAC/TLS/audit; cifrado inter-nodo) | RF-19, RF-27 | PoC(consola) → F1(inter-nodo) |

---

## 3. Roadmap por fases

### Fase 0 — De-risk (pre-PoC)
- **F0.1** Spike DSM: 2 nodos, page-fault remoto sobre RDMA en kernel moderno, coherencia correcta, medición de latencia p99. (E1, E2)
- **F0.2** Revisión legal freedom-to-operate (US 10,853,119). *(externo a ingeniería)*
- **F0.3** Montaje del laboratorio HW (nodos homogéneos x86-64 con VT-x/EPT + NICs RDMA + fabric InfiniBand dedicado) y CI base.
- **Criterio de salida (Gate 0):** coherencia correcta a 2 nodos + latencia dentro de RNF-01 + dictamen legal → **go/no-go**.

### Fase PoC — Núcleo funcional (2-4 nodos)
- E1 (DSM secuencial por página 4 KiB, write-invalidate Ivy/MSI, directorio — centralizado aceptable a 2-4 nodos), E2, E3 (vCPU agregada + forwarding IPI + TLB shootdown), E4 (tiempo), E5 (presentación agregada + bootstrap), E7 (localidad heurística), E9, E10, E11 (MVP consola), E12 (seguridad consola).
- **Criterio de salida:** **C1, C2, C3** del ERS + INV-1/INV-2 (independencia plano control/datos).

### Fase 1 — Rendimiento y disponibilidad (4-8 nodos)
- E1+ (granularidad sub-página + twin/diff; directorio **distribuido**), E6 (I/O forwarding: arranque + red), E8 (detección predictiva + hot-spare), E12 (cifrado inter-nodo), consola completa.
- **Criterio de salida:** **C4** (overhead dentro de RNF-02 para carga objetivo), **C5** (tasa de localidad sobre umbral), **C6** (supervivencia a fallo de nodo).

### Fase 2 — Escala y producto (8-16 nodos)
- E7 (ML de ubicación adaptativa con fallback heurístico), E8+ (replicación read-mostly / checkpoint — I+D), RF-16 (hot add/remove), endurecimiento operativo.
- **Criterio de salida:** RNF-04 objetivo (8-16 nodos) + disponibilidad de nivel producto + RF-30 (plantillas).

---

## 4. Dependencias críticas (orden técnico)

```mermaid
graph TD
    F01["F0.1 Spike DSM (E1+E2)"] --> POC_DSM["PoC: DSM por pagina"]
    F03["F0.3 Lab HW + CI"] --> F01
    POC_DSM --> VCPU["E3 vCPU + forwarding IPI/TLB"]
    VCPU --> TIME["E4 Sync de tiempo"]
    TIME --> BOOT["E5 Presentacion + bootstrap"]
    BOOT --> C1["C1/C2/C3: huesped agregado funcional"]
    POC_DSM --> LOC["E7 Localidad heuristica"]
    C1 --> SUBP["F1: sub-pagina + directorio distribuido"]
    C1 --> IO["E6 I/O forwarding"]
    C1 --> FT["E8 FT predictiva + hot-spare"]
    SUBP --> PERF["C4/C5: rendimiento y localidad"]
    FT --> AVAIL["C6: supervivencia a fallo"]
    PERF --> ML["F2: ML de localidad"]
    AVAIL --> REPL["F2: replicacion/checkpoint"]
```

---

## 5. Perfil de equipo recomendado

| Rol | Especialidad | Fase de mayor carga |
|---|---|---|
| Ingeniero(s) de kernel / KVM | MMU/EPT, KVM internals, x86 low-level, depuración de coherencia | E1, E3, E4 (PoC) |
| Ingeniero de redes RDMA | verbs, InfiniBand/RoCE, QPs, tuning de latencia | E2 (PoC) |
| Ingeniero de sistemas distribuidos | protocolos de coherencia, directorio distribuido, tolerancia a fallos | E1, E8 |
| Ingeniero de plataforma (Go) | agente/backend, gRPC, Prometheus, K8s-style control plane | E9, E10 |
| Frontend (React/TS) | consola, visualización, heatmap, SSE | E11 |
| SRE / lab | HW homogéneo, fabric, CI/CD, chaos | F0.3, pruebas |
| (Externo) Abogado de patentes | freedom-to-operate US 10,853,119 | F0.2 |

> **Nota de escala (referencia, no estimación contractual):** el prior art comercial (TidalScale) tardó años y decenas de M$ y aun así acotó su producto a cargas estrechas. Tratar este proyecto como un esfuerzo plurianual de ingeniería de sistemas senior; las estimaciones por épica deben hacerlas los implementadores tras el spike F0.1, no antes.

---

## 6. Definición de "Hecho" (DoD) por épica

Una épica está *Hecha* cuando: (1) cumple sus RF asociados con pruebas automatizadas (ver `13_Plan_de_Pruebas_y_Aceptacion.md`); (2) expone su telemetría en el catálogo de métricas (`12_Contratos_de_API_y_Telemetria.md`); (3) no viola la independencia plano control/datos (INV-1/INV-2); (4) documenta sus decisiones como ADR si se desvía de la arquitectura base; (5) pasa la revisión de correctitud de bajo nivel (para E1/E3: stress de concurrencia + TLB-shootdown cross-nodo sin corrupción).
