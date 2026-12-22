# ION Server — Backlog Inicial (épicas → historias)

> Habilitación para desarrollo. Backlog priorizado y trazable a RF/RNF del ERS. **Punto de partida** para que el equipo lo cargue en su gestor (Jira/Linear/GitHub Projects) y lo estime tras el spike F0.1. Prioridad: P0 (gate/bloqueante), P1 (PoC), P2 (Fase 1), P3 (Fase 2).

Convención de criterio de aceptación: cada historia "Hecha" según la DoD de `10_Plan_de_Implementacion_y_Roadmap.md` §6 y verificada por `13_Plan_de_Pruebas_y_Aceptacion.md`.

---

## E0 — De-risk y gobierno (Fase 0)

| ID | Historia | Prioridad | RF/RNF | Aceptación |
|---|---|---|---|---|
| H0.1 | Como equipo, ejecuto el spike de DSM a 2 nodos para validar coherencia+latencia | P0 | RF-02, RNF-01 | Gate 0 (ver `14_Spike_DSM_PoC_Runbook.md`) |
| H0.2 | Como organización, obtengo dictamen freedom-to-operate de US 10,853,119 | P0 | §12.2 | Dictamen legal documentado |
| H0.3 | Como SRE, monto el lab homogéneo (VT-x/EPT + RDMA + fabric dedicado + red de gestión) | P0 | §7.2, RF-19 | Lab operativo; CI conectado |
| H0.4 | Como equipo, fijo versiones de kernel LTS y QEMU y la estructura del repo | P0 | ADR-002 | `codigo/tools/versions.env` + layout `11` |

## E1 — DSM coherente (Fase PoC → F1)

| ID | Historia | Prioridad | RF/RNF | Aceptación |
|---|---|---|---|---|
| H1.1 | Intercepción de accesos del huésped vía EPT/NPT (hooks TDP MMU) | P1 | RF-04 | EPT violation dispara el cliente DSM |
| H1.2 | Protocolo Ivy/MSI write-invalidate por página 4 KiB con copyset | P1 | RF-02 | Coherencia correcta (C3) |
| H1.3 | Migración/réplica de página y transferencia de propiedad | P1 | RF-03 | App multi-nodo (C2) |
| H1.4 | Modelo de consistencia ≥ x86-TSO (atómicas/barreras correctas) | P1 | RF-10, RNF-06 | Litmus x86-TSO ✓ |
| H1.5 | Directorio distribuido (dynamic distributed manager) | P2 | RNF-04 | Escala a 8 nodos sin manager central |
| H1.6 | Detección de false sharing + twin/diff sub-página | P2 | RF-05 | Reducción medible de thrashing |
| H1.7 | Batching/fusión de invalidaciones sobre RDMA | P2 | RNF-01 | Menos round-trips por época |

## E2 — Transporte RDMA (Fase PoC)

| ID | Historia | Prioridad | RF/RNF | Aceptación |
|---|---|---|---|---|
| H2.1 | Backend RDMA (verbs/QPs) two-sided + READ one-sided | P1 | RF-02, RNF-01 | Latencia dentro de RNF-01 |
| H2.2 | Fallback TCP/Soft-RoCE para bootstrap/desarrollo | P1 | RF-13 | Funcional (no para medir RNF-01) |
| H2.3 | Métricas RDMA (inflight, PFC/ECN si RoCE) | P2 | RF-24 | Series en Prometheus |

## E3 — CPU / IPI (Fase PoC → F1)

| ID | Historia | Prioridad | RF/RNF | Aceptación |
|---|---|---|---|---|
| H3.1 | vCPU agregada presentada al huésped | P1 | RF-06 | nproc = suma (C1) |
| H3.2 | Reenvío de IPIs e interrupciones inter-nodo (LAPIC software; APICv/AVIC off inter-nodo) | P1 | RF-07 | IPIs entre nodos correctas |
| H3.3 | TLB shootdown remoto con ACK | P1 | RF-10 | Coherencia de TLB (C3) |
| H3.4 | Movilidad de vCPU entre nodos | P2 | RF-08 | Migración de vCPU medible |

## E4 — Sincronización de tiempo (Fase PoC)

| ID | Historia | Prioridad | RF/RNF | Aceptación |
|---|---|---|---|---|
| H4.1 | TSC virtual maestro-anclado (offset/scale por nodo) | P1 | RF-12 | Reloj monotónico del huésped cross-nodo |
| H4.2 | Propagación de kvmclock desde el nodo maestro | P1 | RF-12 | Sin "clocksource tsc unstable" en operación normal |
| H4.3 | PTP (linuxptp) para alinear relojes físicos a referencia común | P2 | RF-12 | Offset PHC sub-µs en el fabric |

## E5 — Presentación y bootstrap (Fase PoC)

| ID | Historia | Prioridad | RF/RNF | Aceptación |
|---|---|---|---|---|
| H5.1 | Tablas ACPI/SMBIOS sintéticas con el agregado (MADT/SRAT/SLIT, NUMA-over-fabric) | P1 | RF-14 | free/lscpu/numactl = agregado (C1) |
| H5.2 | Formación del clúster: descubrimiento, roles, arranque coordinado | P1 | RF-13, RF-22 | VM compuesta y arrancada |
| H5.3 | Soporte de huésped Linux no modificado (certificar 1-2 distros) | P1 | RF-15 | RHEL-like + Ubuntu arrancan |

## E6 — I/O distribuida (Fase 1)

| ID | Historia | Prioridad | RF/RNF | Aceptación |
|---|---|---|---|---|
| H6.1 | Forwarding PIO/MMIO al nodo dueño | P2 | RF-11 | I/O remota funcional |
| H6.2 | Almacenamiento de arranque vía nodo dueño | P2 | RF-11 | Huésped arranca desde disco remoto |
| H6.3 | Red unificada (virtio/vhost-user) | P2 | RF-11 | Tráfico de red por nodo dueño |

## E7 — Localidad (PoC heurística → F2 ML)

| ID | Historia | Prioridad | RF/RNF | Aceptación |
|---|---|---|---|---|
| H7.1 | Planificador de localidad heurístico (LaS / lado-hipervisor) | P1 | RF-09, RNF-03 | Mejora medible de tasa de localidad |
| H7.2 | ML de ubicación adaptativa (página ⇄ vCPU) con fallback heurístico | P3 | RF-09 | A/B supera a heurística sin amplificar thrashing |

## E8 — Tolerancia a fallos (hooks PoC → F1 → F2)

| ID | Historia | Prioridad | RF/RNF | Aceptación |
|---|---|---|---|---|
| H8.1 | Hooks de drain/evict + telemetría de salud por nodo (MCE/EDAC, SMART, térmica) | P1 | RF-17, RF-25 | Telemetría en consola; drain manual |
| H8.2 | Detección predictiva + hot-spare (estilo TidalGuard, predictor calibrado) | P2 | RF-17 | Supervivencia a drenado (C6) |
| H8.3 | Replicación de páginas read-mostly | P3 | RF-03, RF-17 | Supervivencia a muerte de nodo replicado |
| H8.4 | Add/remove de nodos en caliente | P3 | RF-16 | Ajuste de recursos sin reiniciar |

## E9-E12 — Plano de control, observabilidad, consola, seguridad

| ID | Historia | Prioridad | RF/RNF | Aceptación |
|---|---|---|---|---|
| H9.1 | Agente por nodo (Go): /metrics + gRPC ciclo de vida | P1 | RF-28, RF-22 | Inventario y comandos |
| H9.2 | Backend (Go): gRPC interno + gateway REST/SSE | P1 | RF-28 | API `12` operativa |
| H10.1 | Exporter de métricas DSM (catálogo `ion_*`) | P1 | RF-24 | Tasa de localidad, p99, heatmap |
| H10.2 | Prometheus+Grafana+OTel integrados; remote_write a VictoriaMetrics | P2 | RF-24, RF-29 | Dashboards + retención |
| H10.3 | Motor de alertas (nodo caído, thrashing, latencia, agotamiento) | P2 | RF-25 | Alertas con historial |
| H11.1 | Consola MVP: vista de recursos unificados + ciclo de vida huésped | P1 | RF-20, RF-21, RF-23 | Flujo C7 |
| H11.2 | Topología visual + mapa de calor páginas/vCPU | P2 | RF-21, RF-24 | Render en tiempo real (SSE) |
| H11.3 | Plantillas/perfiles de máquina agregada | P3 | RF-30 | Composición reutilizable |
| H12.1 | OIDC + RBAC + TLS + audit logging (consola) | P1 | RF-27 | Acciones autorizadas y auditadas |
| H12.2 | Cifrado del tráfico inter-nodo + autenticación de nodos al unirse | P2 | RF-19 | Tráfico de datapath cifrado |

---

### Trazabilidad inversa rápida (RF Must → historia)
RF-01→H1.3/H5.1 · RF-02→H1.2/H2.1 · RF-03→H1.3 · RF-04→H1.1 · RF-06→H3.1 · RF-07→H3.2 · RF-10→H1.4/H3.3 · RF-12→H4.1/H4.2 · RF-13→H5.2 · RF-14→H5.1 · RF-15→H5.3 · RF-18→H9.1/H9.2 · RF-20→H11.1 · RF-21→H11.1/H11.2 · RF-22→H9.1 · RF-23→H11.1 · RF-24→H10.1 · RF-27→H12.1.
