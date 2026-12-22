# ION Server

**Hipervisor de agregación de recursos ("servidor definido por software")**

> **Estado: investigación y prueba de concepto (PoC). No es un producto ni está listo para producción.**
> Hoy existen el plano de control, la lógica de coherencia de memoria distribuida (DSM) y su validación entre máquinas de laboratorio. El *datapath* de virtualización (módulo de kernel, integración con QEMU/KVM) **todavía no está implementado**.

ION Server explora la **virtualización inversa *many-to-one***: en lugar de dividir un servidor físico en muchas máquinas virtuales, junta **N máquinas físicas en una sola máquina virtual**. Un Linux huésped **sin modificar** vería la *suma* de CPU, RAM e I/O de todos los nodos (`nproc`, `lscpu`, `free`, `/proc/meminfo`).

```mermaid
graph LR
    subgraph T["Virtualización tradicional (1 → N)"]
      H1["1 servidor físico"] --> V1["VM 1"]
      H1 --> V2["VM 2"]
      H1 --> V3["VM 3"]
    end
    subgraph I["Virtualización inversa — ION Server (N → 1)"]
      P1["Nodo 1"] --> G["1 VM agregada<br/>(suma de CPU + RAM + I/O)"]
      P2["Nodo 2"] --> G
      P3["Nodo N"] --> G
    end
```

## Qué es y qué no es

| Es | No es |
|---|---|
| Un proyecto de investigación/ingeniería con arquitectura documentada (ADRs, C4), especificaciones y código de PoC con pruebas. | Un producto terminado, soportado o con garantía de rendimiento. |
| Una implementación **propia** de coherencia de memoria distribuida (Ivy/MSI, write-invalidate) en Go, sin dependencias externas. | Un fork ni un derivado del código de GiantVM, TidalScale ni ScaleMP. |
| Un lugar para estudiar si la agregación por software es viable con redes comunes. | Una demostración de que la técnica rinde bien con cargas reales: **no está medido**. |

El determinante de viabilidad es la **memoria compartida distribuida coherente por red**: una página remota cuesta microsegundos frente a ~100 ns de la RAM local. Todo el diseño se organiza alrededor de ese problema.

## Qué funciona hoy (verificado por las pruebas del repo)

- **Plano de control** (`codigo/control-plane/`): agente por nodo, backend que agrega la vista de recursos, API REST/SSE, control de acceso por token y catálogo de métricas Prometheus `ion_*`.
- **DSM por red** (`codigo/dataplane/dsm/`): coherencia write-invalidate con directorio por *home*, operaciones `Read`/`Write`/`RMWAdd` atómicas, migración de propiedad guiada por localidad y detección de *false sharing*. Transportes TCP, en memoria y RDMA (este último solo con etiqueta de build `rdma`).
- **Simulación del protocolo** y suite de coherencia (`make spike`).
- **Validado entre máquinas reales de laboratorio**: dos nodos con 100 RMW atómicas cada uno dan un contador de 200, sin actualizaciones perdidas.

## Estado conocido del snapshot (verificado en CI de GitHub, 2026-12-21)

- **Compilan y pasan pruebas:** los paquetes de la DSM (`dataplane/dsm/...`, `bytedsm`, `pageserver`, `io/...`), el agente, el exportador de métricas, el contrato de tipos y varios binarios de demostración (`dsm-node`, `dsm-cluster`, `dsm-spike`, `dsm-latency`, `agent`, `console`).
- **No compilan todavía:** `control-plane/backend` (y por tanto `cmd/backend`) y `cmd/ion-vm`: hay referencias a campos y tipos sin definir (`NodeHealths`, `Topology`). Son defectos del código original, no se corrigieron en este snapshot.
- **`dataplane/uffd`:** su prueba falla en el entorno de CI (requiere `userfaultfd` y privilegios).
- `ion-fuse-node` queda tras la etiqueta de build `fuse` y requiere añadir una dependencia externa.

## Qué NO existe todavía

- Interceptación de memoria del huésped a nivel kernel/EPT, reenvío de IPI/interrupciones, sincronización de tiempo entre nodos, presentación de ACPI/SMBIOS agregado y arranque del huésped (`dataplane/{kmod,qemu,vcpu,time,io,boot,ft}` son esqueletos).
- Mediciones de rendimiento en cargas reales. Las latencias de la DSM en el PoC son de laboratorio y no representan un producto.
- Tolerancia a fallos más allá de ganchos de drenado y telemetría de salud.

## Arquitectura

### Contexto

```mermaid
graph TD
    OP["Operador / SRE"]
    GUEST["SO huésped Linux NO modificado<br/>(ve CPU + RAM agregados)"]
    EXT["Observabilidad externa<br/>(Grafana / TSDB) — opcional"]
    ION["ION SERVER<br/>hipervisor distribuido inverso"]
    NODES["N nodos físicos x86-64<br/>(VT-x/EPT, RAM, NIC)"]
    FABRIC["Red de interconexión<br/>(RDMA objetivo; TCP en el PoC)"]

    OP -->|"consola web"| ION
    ION -->|"presenta vCPU + RAM + I/O agregados"| GUEST
    ION -->|"corre sobre"| NODES
    NODES -->|"DSM, forwarding, sync de tiempo"| FABRIC
    ION -.->|"métricas"| EXT
```

### Dos planos independientes

El **plano de datos** (memoria, vCPU, I/O) nunca depende del **plano de control** (gestión, consola, métricas). El código lo hace cumplir: el plano de datos no importa el plano de control (`make deps-check`).

```mermaid
graph TD
    subgraph PD["PLANO DE DATOS"]
      HV1["Nodo 1 — DSM + vCPU + forwarding"]
      HV2["Nodo 2..N — DSM + vCPU + forwarding"]
      NET["Interconexión<br/>páginas, invalidaciones, IPIs"]
      HV1 <--> NET
      HV2 <--> NET
    end
    subgraph PC["PLANO DE CONTROL (red de gestión)"]
      AG["Agentes por nodo (Go)<br/>/metrics · inventario · salud"]
      BE["Backend (Go)<br/>REST + SSE · RBAC"]
      PROM["Prometheus"]
    end
    UI["Consola web"]
    HV1 -.->|telemetría| AG
    HV2 -.->|telemetría| AG
    AG --> BE
    PROM -->|scrape| AG
    UI -->|"REST + SSE"| BE
```

### Coherencia de memoria (DSM)

Cada página tiene un **ancla** (`página mod N`) que serializa los accesos y guarda el *copyset*. El protocolo es Ivy/MSI con *write-invalidate*:

```mermaid
sequenceDiagram
    participant A as Nodo A (escribe)
    participant H as Ancla (home) de la página
    participant B as Nodo B (tiene copia Shared)
    A->>H: WriteReq(página)
    H->>B: Invalidate(página)
    B-->>H: ack (copia → Invalid)
    H-->>A: grant (A pasa a Modified)
    Note over A,H: Lecturas posteriores de B piden ReadReq<br/>y reciben la versión nueva
```

Entre los mensajes del protocolo están `ReadReq`, `WriteReq`, `RMWAddReq`, `GrantReq` e `Invalidate` (el diagrama es una versión simplificada). Cuando un nodo remoto domina los accesos a una página, el planificador de localidad recomienda traspasar la **propiedad** a ese nodo con un handoff atómico.

### Componentes de la DSM

```mermaid
graph TD
    EPT["Interceptor de fallos de página<br/>(EPT/NPT — objetivo; userfaultfd en el PoC)"]
    PFH["Manejador de fallo de página"]
    PROTO["Motor de coherencia Ivy/MSI"]
    DIR["Directorio de propiedad"]
    FS["Detector de false sharing"]
    SCHED["Planificador de localidad"]
    RT["Transporte (TCP / RDMA / memoria)"]
    TELE["Métricas DSM"]

    EPT --> PFH --> PROTO
    PROTO --> DIR
    PROTO --> RT
    PROTO --> FS --> SCHED
    SCHED --> PFH
    PROTO -.-> TELE
    SCHED -.-> TELE
```

### Fases del plan

```mermaid
graph LR
    G0["Gate 0<br/>spike de DSM<br/>go / no-go"] --> PoC["PoC<br/>2–4 nodos"] --> F1["Fase 1<br/>sub-página,<br/>hot-spare"] --> F2["Fase 2<br/>localidad con ML,<br/>8–16 nodos"]
```

## Estructura del repositorio

| Ruta | Contenido |
|---|---|
| `codigo/control-plane/` | agente, backend, exportador de métricas, contrato de tipos |
| `codigo/dataplane/dsm/` | protocolo, directorio, transporte, localidad, simulación |
| `codigo/dataplane/` (resto) | esqueletos del datapath real (kmod, qemu, vcpu, tiempo, I/O, arranque) |
| `codigo/cmd/` | binarios de demostración (`dsm-node`, `dsm-cluster`, `dsm-spike`, `agent`, `backend`) |
| `documentacion/arquitectura/` | arquitectura, ADRs, investigación y auditoría del proceso |
| `documentacion/desarrollo/` | plan, contratos de API, pruebas, informes de estado |
| `documentacion/pmo/` | gobierno del proyecto (historias, especificaciones, backlog) |

## Compilar y probar

Requiere Go 1.24 o superior. El build por defecto no usa dependencias externas. El demonio opcional `ion-fuse-node` sí depende de [`hanwen/go-fuse`](https://github.com/hanwen/go-fuse) y solo se compila con la etiqueta `fuse` (`go get github.com/hanwen/go-fuse/v2` y `go build -tags fuse ./cmd/ion-fuse-node`).

```bash
make build      # go vet + compilación
make test       # pruebas de coherencia y del plano de control
make race       # pruebas con detector de carreras (requiere cgo)
make spike      # informe del spike de DSM (simulación)
make cluster    # N nodos DSM reales en loopback
make demo       # 2 agentes + backend con vista agregada
```

## Inspiración y trabajos relacionados

ION Server se inspira en ideas públicas del área. Según su documentación de diseño, es una implementación propia (*clean-room*) y no reutiliza código de estos proyectos:

- **GiantVM** — hipervisor distribuido Tipo II (VEE 2020; ACM TACO 2022).
- **TidalScale** (HPE) y **ScaleMP vSMP** — productos comerciales de agregación.
- **Ivy** (Li & Hudak, ACM TOCS, 1989) — protocolo de memoria virtual compartida.
- Munin / TreadMarks — consistencia a granularidad sub-página.

La arquitectura se planteó como *clean-room* sobre bases modernas y usa a GiantVM solo como referencia conceptual (ver ADR-002).

## Aviso sobre patentes

En este campo existen patentes vigentes, por ejemplo la **US 10,853,119** ("GiantVM for resource aggregation"). Una licencia de código abierto **no otorga ni elimina derechos de terceros**: quien use o despliegue estas ideas es responsable de evaluar su libertad de operación. El proyecto documenta este riesgo (ADR-002, riesgo 6) y **no constituye opinión legal**.

## Licencia

[Apache License 2.0](LICENSE). Ver también [`NOTICE`](NOTICE).

## Garantía y uso

El software se ofrece **"tal cual"**, sin garantía de ningún tipo. No lo uses en producción ni con datos que no puedas perder.

---

### English summary

**ION Server** is a research / proof-of-concept *reverse hypervisor* (many-to-one virtualization): it aims to present N physical machines as a single virtual machine to an unmodified Linux guest. **Status: PoC.** The control plane and a distributed shared memory (DSM) coherence layer (Ivy/MSI write-invalidate, Go, stdlib-only) are implemented and tested; the kernel/QEMU datapath is **not** implemented and performance is **not** measured. It is inspired by public prior art (GiantVM, TidalScale, ScaleMP vSMP, Ivy) without reusing their code. Patents exist in this field (e.g. US 10,853,119); a software license does not grant or remove third-party patent rights. Provided "as is", without warranty.
