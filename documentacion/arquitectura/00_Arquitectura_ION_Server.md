# ION Server — Arquitectura de Solución

> **Hipervisor de Agregación de Recursos ("Servidor Definido por Software")**
> Virtualización inversa *many-to-one*: N máquinas físicas → 1 máquina virtual única sobre la que arranca un SO huésped Linux **no modificado**.
>
> **Documento:** Arquitectura de referencia (ADR + C4).
> **Autoría:** Agente Consultor Arquitecto perfil FAANG — sistemas distribuidos / virtualización de bajo nivel.
> **Estado:** Propuesta para evaluación de viabilidad (PoC → producto).
> **Insumos:** ERS *Hipervisor de Agregación de Recursos*; investigación verificada de 7 dominios técnicos (ver `02_Dossier_de_Investigacion.md`); auditoría del proceso (ver `01_Auditoria_del_Proceso.md`).

---

### SECCIÓN 1 – RESUMEN EJECUTIVO

ION Server es un **hipervisor distribuido inverso (*many-to-one* / Single System Image)** que agrega CPU, RAM e I/O de varios nodos físicos en una única máquina virtual coherente, sobre la cual arranca un **Linux huésped no modificado** que percibe la *suma* de los recursos (`nproc`, `lscpu`, `free`, `/proc/meminfo`) — el requisito que define el producto (RF-14/RF-15). El concepto está validado por prior art real: el open source **GiantVM** (Tipo II, QEMU-KVM, DSM basada en el protocolo Ivy) y los productos comerciales **TidalScale (HPE)** y **ScaleMP vSMP** [Fuente: GiantVM — A Type-II Hypervisor Implementing Many-to-one Virtualization, VEE 2020, https://dl.acm.org/doi/abs/10.1145/3381052.3381324]. La decisión arquitectónica de consenso es construir un **hipervisor Tipo II (hosted sobre Linux+KVM/QEMU) en *clean-room* moderno**, no un fork directo de GiantVM, por dos razones convergentes: la **patente US 10,853,119** (asignada a SJTU, cubre la técnica nuclear de agregación) y la **deuda técnica** de la base original (QEMU 2.8.1.1 / kernel 4.9.76, de 2016-2017) [Fuente: U.S. Patent 10,853,119 — GiantVM for resource aggregation, 2020, https://patents.justia.com/patent/10853119].

El determinante absoluto de viabilidad es la **Memoria Compartida Distribuida coherente (DSM) por red**: el propio análisis *top-down* de GiantVM identificó la DSM como el cuello de botella, porque las cargas memoria-intensivas con páginas compartidas entre nodos sufren *performance collapse* [Fuente: GiantVM — A Novel Distributed Hypervisor for Resource Aggregation with DSM-aware Optimizations, ACM TACO, 2022, https://dl.acm.org/doi/10.1145/3505251]. Tres decisiones críticas se derivan de ello: **(1)** el modelo de consistencia tiene un **piso inviolable de x86-TSO** — un Linux no modificado asume coherencia de hardware y no expone API *acquire/release*, por lo que NO se puede relajar por debajo de TSO (esto invalida cualquier promesa de "release consistency" visible al SO); **(2)** la **localidad es métrica de primera clase** desde el día uno (RNF-03), no una optimización diferida, porque el gap RAM local ~100 ns vs página remota ~microsegundos (incluso con RDMA) es de 1-2 órdenes de magnitud y lo que hay que minimizar es la *frecuencia* de accesos remotos; **(3)** la interconexión **RDMA es obligatoria** (InfiniBand para el PoC) [Fuente: Memory Coherence in Shared Virtual Memory Systems, Li & Hudak, ACM TOCS 7(4), 1989, https://dl.acm.org/doi/10.1145/75104.75105].

La propuesta es un **plan por fases que de-risquea el problema correcto primero**: el PoC (2-4 nodos) entrega coherencia secuencial por página 4 KiB (paridad funcional con GiantVM, técnica conocida) con localidad heurística, observabilidad DSM completa y **tolerancia a fallos diferida pero con *hooks* de drenado y telemetría de salud desde el inicio**; la Fase 1 ataca el *false sharing* con granularidad sub-página (twin+diff estilo Munin/TreadMarks) y añade detección predictiva + hot-spare (estilo TidalGuard); la Fase 2 incorpora ubicación adaptativa por ML (estilo TidalScale) y escala a 8-16 nodos. El plano de control/consola se resuelve con la regla **"construir la gestión, integrar la telemetría"** sobre stack CNCF (Go, gRPC interno + REST/SSE, Prometheus/Grafana/OpenTelemetry, OIDC/RBAC/TLS), con **independencia dura entre plano de control y plano de datos**: la consola puede caer sin tumbar al huésped.

---

### SECCIÓN 2 – DECISIONES ARQUITECTÓNICAS (ADRs)

#### ADR-001: Hipervisor Tipo II (hosted Linux+KVM/QEMU) en lugar de Tipo I bare-metal

- **Contexto:** El ERS plantea la disyuntiva Tipo I (bare-metal, máximo rendimiento, estilo HyperKernel de TidalScale derivado de bhyve) vs Tipo II (hosted, base reutilizable, estilo GiantVM) (§4, §12.1). El objetivo inmediato es validar el riesgo principal (DSM) con un equipo y presupuesto realistas; el riesgo de programa es alto si el tiempo a primer resultado demostrable es largo (RNF-04: PoC 2-4 nodos).
- **Decisión:** Adoptar **Tipo II hosted** (una instancia de hipervisor por nodo, sobre Linux + KVM/QEMU, cooperando por la interconexión). Es el único enfoque con prior art *open source* de viabilidad demostrada y de esfuerzo acotado (GiantVM: ~5.8K LoC de extensión) [Fuente: GiantVM, VEE 2020, https://conf.researchr.org/details/vee-2020/vee-2020-papers/10/GiantVM-A-Type-II-Hypervisor-Implementing-Many-to-one-Virtualization].
- **Alternativas consideradas:**
  - *Tipo I bare-metal (Candidata B):* techo de rendimiento superior y es lo validado comercialmente por TidalScale/ScaleMP, pero esfuerzo **plurianual** y máxima complejidad (drivers, agente embebido en el hyperkernel, sin host Linux debajo). Inviable para un PoC rápido.
- **Consecuencias:**
  - (+) Time-to-PoC drásticamente menor; se reutiliza KVM para virtualización de memoria/CPU y QEMU para el modelo de dispositivos.
  - (+) El reenvío de IPI/interrupciones (RF-07) tiene overhead despreciable y escala a docenas de nodos según GiantVM: el plano de CPU no es el riesgo.
  - (−) Algo de overhead frente a bare-metal (RNF-02); se asume porque el factor dominante es la latencia DSM, no la capa host.
  - (−) Difiere (no descarta) la opción Tipo I como evolución de producto si el mercado lo exige.
- **Fuentes de validación:** [Fuente: GiantVM TACO 2022, https://dl.acm.org/doi/fullHtml/10.1145/3505251]; [Fuente: TidalScale reverse virtualization / HyperKernel ex-bhyve, Blocks & Files, 2022, https://blocksandfiles.com/2022/08/17/tidalscale-and-inverted-server-virtualization/].

#### ADR-002: Reconstrucción *clean-room* sobre QEMU-KVM moderno (no fork de GiantVM)

- **Contexto:** Decisión make-vs-extend (§12.2). GiantVM está anclado a QEMU 2.8.1.1 y kernel 4.9.76 (2016-2017) y su IP está protegida por la **patente US 10,853,119** (SJTU). Las APIs internas de KVM/MMU/EPT cambian sustancialmente entre versiones de kernel.
- **Decisión:** Re-implementar la DSM y el *forwarding* en **clean-room sobre una base QEMU-KVM y kernel LTS modernos**, usando GiantVM **solo como referencia conceptual** (protocolo Ivy/MSI, estructura de *forwarding*) y como *spike* de de-risk, sin copiar `ivy.c`/`Linux-DSM`. **Bloqueante:** revisión legal *freedom-to-operate* sobre US 10,853,119 antes de comprometer el roadmap.
- **Alternativas consideradas:**
  - *Make sobre GiantVM (Candidata A):* menor esfuerzo inicial, pero maximiza la exposición a la patente (replica las reivindicaciones) y hereda deuda técnica de kernel/QEMU obsoletos con CVEs sin soporte upstream.
- **Consecuencias:**
  - (+) Base mantenible, mejor soporte de HW RDMA actual, EPT/NPT y seguridad; mejor postura *freedom-to-operate*.
  - (−) Mayor coste en horas-ingeniero que portar; se mitiga con un *spike* previo que rebasa la DSM de GiantVM en un kernel reciente para validar viabilidad antes de comprometerse.
  - (−) El clean-room **no elimina** el riesgo de patente (las reivindicaciones cubren la técnica, no el código): exige opinión legal documentada reivindicación-por-reivindicación.
- **Fuentes de validación:** [Fuente: U.S. Patent 10,853,119, Justia, 2020, https://patents.justia.com/patent/10853119]; [Fuente: GiantVM/Linux-DSM Makefile (VERSION=4 PATCHLEVEL=9 SUBLEVEL=76), https://github.com/GiantVM/Linux-DSM/blob/master/Makefile]; [Fuente: TidalScale–ScaleMP patent license agreement, HPCwire, https://www.hpcwire.com/off-the-wire/tidalscale-scalemp-reach-license-agreement/].

#### ADR-003: Modelo de consistencia con piso inviolable x86-TSO (secuencial por página en PoC)

- **Contexto:** §12.3. El SO huésped Linux **no modificado** (RF-15/RNF-06) asume coherencia de hardware x86-TSO y emite instrucciones atómicas (LOCK/CAS), barreras de memoria y TLB-shootdowns **sin** una API *acquire/release* explícita. Los DSM clásicos relajados (Munin, TreadMarks, Scope) dependían exactamente de esa sincronización explícita del programador, que aquí **no existe**.
- **Decisión:** Fijar **x86-TSO como piso inviolable**; el modelo entregable es **consistencia secuencial a nivel de página** (no más débil que TSO), igual que GiantVM. La única "relajación" legítima es la que el propio x86-TSO ya tolera (store buffering) y el **batching/fusión de invalidaciones y *diffs*** sobre RDMA — nunca un cambio del contrato visible al SO.
- **Alternativas consideradas:**
  - *Release/Scope consistency visible al guest (Candidata C, literal):* **rechazada** — bajo RF-15 no hay puntos *acquire/release* donde delimitar épocas; relajar por debajo de TSO produce fallos no deterministas del guest (RF-10).
  - *Coherencia secuencial estricta global por directorio centralizado:* correcta pero más cara y peor escalable; se prefiere directorio distribuido (ver ADR-004).
- **Consecuencias:**
  - (+) Correctitud garantizada para Linux estándar sin parches (RF-02/RF-15).
  - (−) Es la opción más cara en red (confirma el *performance collapse* en cargas con *sharing* inter-nodo); el margen de mejora se traslada a **localidad** (ADR-006) y **granularidad** (ADR-004), no a debilitar el modelo.
- **Fuentes de validación:** [Fuente: GiantVM TACO 2022 (consistencia secuencial ≥ x86-TSO), https://dl.acm.org/doi/10.1145/3505251]; [Fuente: Consistency model (consistencia secuencial de Lamport), https://en.wikipedia.org/wiki/Consistency_model]; [Fuente: Implementation and Performance of Munin, SOSP '91, https://dl.acm.org/doi/10.1145/121133.121159].

#### ADR-004: Coherencia write-invalidate (Ivy/MSI) con directorio distribuido y evolución a granularidad sub-página

- **Contexto:** §12.4. El *false sharing* y el *page thrashing* a 4 KiB son el factor **dominante** de degradación en DSM por software; GiantVM lo sufre (múltiples *cliques* generan thrashing). El coste de coherencia crece con N (RNF-04).
- **Decisión:** Protocolo **write-invalidate estilo Ivy (MSI: Modified/Shared/Invalid por página con *copyset*)** sobre intercepción EPT/NPT (RF-04). Usar **directorio distribuido** (*dynamic distributed manager* de Li-Hudak) en lugar de manager centralizado para escalar a 8-16 nodos. **PoC:** página completa 4 KiB (técnica conocida). **Fase 1:** granularidad **sub-página/cache-line** con **multiple-writer twin+diff** (Munin/TreadMarks) para tolerar *false sharing* (RF-05) — diferenciador técnico legítimo frente a GiantVM.
- **Alternativas consideradas:**
  - *Write-update:* rechazada — propagar cada escritura del kernel generaría tráfico de red prohibitivo.
  - *Sub-página desde el PoC:* rechazada por riesgo — añade twin/diff, detección de *false sharing* y puntos de mezcla sintéticos antes de validar la DSM base.
- **Consecuencias:**
  - (+) Base correcta y conocida primero; el diferenciador (sub-página) llega cuando el riesgo base está controlado.
  - (−) Twin+diff a cache-line bajo SO no modificado carece de prior art directo: es territorio de I+D; se aísla en la Fase 1 con criterio de salida medible (RF-24).
- **Fuentes de validación:** [Fuente: Li & Hudak, ACM TOCS, 1989, https://dl.acm.org/doi/10.1145/75104.75105]; [Fuente: TreadMarks, USENIX Winter 1994, https://www.usenix.org/conference/usenix-winter-1994-technical-conference/tread-marks-distributed-shared-memory-standard]; [Fuente: GiantVM/Linux-DSM ivy.c, https://github.com/GiantVM/Linux-DSM/blob/master/arch/x86/kvm/ivy.c].

#### ADR-005: Interconexión RDMA obligatoria — InfiniBand para PoC; RoCEv2 opcional; iWARP descartado

- **Contexto:** §12.5. RAM local ~100 ns vs página remota en microsegundos incluso con RDMA (gap 10-100x). GiantVM reporta que RDMA es crítica y que TCP/IP degrada. La granularidad de 4 KiB cabe holgadamente en ancho de banda; el factor limitante es la **latencia por fallo de página**.
- **Decisión:** **RDMA obligatorio en la ruta de datos.** **InfiniBand (HDR/NDR)** para el PoC: mejor latencia end-to-end (ConnectX-6 HDR <600 ns; switch Quantum 130 ns puerto-a-puerto) y fabric llave-en-mano sin configurar Ethernet lossless. **RoCE v2** como opción si se reutiliza Ethernet, asumiendo el coste operativo de lossless (PFC+ECN+DCQCN). **iWARP descartado** para la ruta caliente (overhead TCP 10-15 µs). Diseño **two-sided** base (patrón request-reply de Ivy, como GiantVM), con **one-sided READ** solo para rutas de solo-lectura. TCP/IP únicamente como fallback de bootstrap (RF-13). Red de interconexión **dedicada/segregada**.
- **Alternativas consideradas:** RoCEv2 desde el PoC (Candidata A) — añade riesgo de head-of-line blocking, unfairness y *deadlock* de PFC justo al escalar N; se prefiere IB para aislar el riesgo de interconexión durante la validación de la DSM.
- **Consecuencias:** (+) Mejor presupuesto de latencia (RNF-01) con menos variables operativas. (−) Mayor coste de capital del fabric IB; aceptable para de-riskear el núcleo.
- **Fuentes de validación:** [Fuente: Introducing 200G HDR InfiniBand Solutions, NVIDIA/Mellanox, 2020, https://network.nvidia.com/files/doc-2020/wp-introducing-200g-hdr-infiniband-solutions.pdf]; [Fuente: Congestion Control for Large-Scale RDMA Deployments (DCQCN), SIGCOMM 2015, https://www.microsoft.com/en-us/research/publication/congestion-control-for-large-scale-rdma-deployments/]; [Fuente: FaRM: Fast Remote Memory, NSDI 2014, https://dl.acm.org/doi/10.5555/2616448.2616486].

#### ADR-006: Localidad como métrica de primera clase — heurística primero, ML adaptativo después

- **Contexto:** §12.6. La localidad es el principal predictor de rendimiento (RNF-03). GiantVM logra hasta 3.5x con su planificador consciente de DSM (DaS) en NAS Parallel Benchmarks; TidalScale apuesta toda su ventaja a un motor ML de ubicación adaptativa de páginas/vCPU.
- **Decisión:** Tratar RF-08 (movilidad de vCPU) y RF-09 (planificador consciente de localidad) como **núcleo**, no como SHOULD opcional. **PoC/Fase 1:** heurística determinista, depurable, priorizando **LaS** (script de usuario, ~200 LoC, no toca el kernel del guest) o un planificador del **lado del hipervisor**, para no tensionar RF-15 (DaS de GiantVM es un módulo de kernel del guest de ~1.4K LoC). **Fase 2:** capa de **ML adaptativo** (estilo TidalScale) que decida entre mover la página hacia la vCPU o migrar la vCPU hacia los datos, con *fallback* heurístico y comparación A/B medible vía RF-24.
- **Alternativas consideradas:** ML en la ruta caliente desde el inicio (Candidata B) — un modelo mal calibrado puede *amplificar* el thrashing y decidir en microsegundos sin ser él mismo overhead; riesgo de investigación no acotado para un PoC.
- **Consecuencias:** (+) ROI demostrado y determinismo primero; innovación cuando hay datos de telemetría reales para entrenar. (−) DaS del guest tensiona RF-15; se mitiga con LaS/lado-hipervisor a costa de posible menor efectividad.
- **Fuentes de validación:** [Fuente: GiantVM TACO 2022 (DaS hasta 3.5x en NPB), https://dl.acm.org/doi/fullHtml/10.1145/3505251]; [Fuente: Hyper Metal — Scaling AWS Instances Up with TidalScale (ML de ubicación), AWS HPC Blog, 2022, https://aws.amazon.com/blogs/hpc/hyper-metal-scaling-aws-instances-up-with-tidalscale/].

#### ADR-007: Tolerancia a fallos — detección predictiva + hot-spare primero; replicación/checkpoint diferidos

- **Contexto:** §8, §12.7. Una VM sobre N nodos cae si cae cualquier nodo: MTBF_agregado ≈ MTBF_nodo/N y la superficie de fallo crece ~N veces (RNF-07). El prior art open source (GiantVM) **no** resuelve la tolerancia a fallos.
- **Decisión:** Primera línea = **detección predictiva + drenado (drain) + hot-spare** (estilo **TidalGuard**): agente por nodo que recolecta MCE/EDAC (ECC corregibles), SMART y telemetría térmica/voltaje; ante umbral de riesgo, migra páginas+vCPU fuera del nodo a un *spare* y lo expulsa (hot-swap). **Predictores calibrados al hardware concreto** (no hay predictor universal). Diferir como SHOULD/COULD: **replicación de páginas read-mostly** (solo baja tasa de escritura) y **checkpoint global** (Remus/COLO asumen VM en un solo host; un snapshot distribuido coherente entre N nodos es un subproyecto). **Desde el día uno:** *hooks* de drain/evict y telemetría de salud por nodo (maquinaria común a FT predictiva, hot-swap y add/remove en caliente RF-16).
- **Alternativas consideradas:** FT en línea (replicación+checkpoint) temprana (Candidata C) — amplifica el coste sobre el presupuesto ya ajustado RNF-01/RNF-02; mirroring/RAIM por HW cubre fallos DRAM intra-nodo pero **no** el fallo de nodo completo.
- **Consecuencias:** (+) Mayor ROI y menor overhead en estado estable; disponibilidad como diferenciador comercializable (TidalGuard: >90% de fallos evitados, ~100x reducción de tasa de fallo, "dos nueves"). (−) Ventana de aviso y precisión limitadas; el PoC acepta caída total ante fallo de nodo, mitigada por los *hooks* tempranos.
- **Fuentes de validación:** [Fuente: TidalScale Adds Two 9's to System Uptime (TidalGuard), PR Newswire, 2022, https://www.prnewswire.com/news-releases/tidalscale-adds-two-9s-to-system-uptime-with-latest-release-of-software-defined-server-technology-301488096.html]; [Fuente: Remus — High Availability via Asynchronous VM Replication, NSDI 2008, https://www.usenix.org/conference/nsdi-08/remus-high-availability-asynchronous-virtual-machine-replication]; [Fuente: Predicting Uncorrectable Memory Errors… No Free Predictors in the Field, MEMSYS 2021, https://dl.acm.org/doi/10.1145/3488423.3519316].

#### ADR-008: Plano de control "construir gestión / integrar telemetría", desacoplado del plano de datos

- **Contexto:** §2.4, §12.10, RF-18/RF-20..RF-30. La consola administra infraestructura crítica y **no debe** convertirse en el vector que comprometa o tumbe el clúster (§2.4-g): independencia plano control/datos. El monitoreo debe tener overhead mínimo sobre el plano de datos (RNF-08).
- **Decisión:** Arquitectura en **tres planos desacoplados** (canónica CNCF): (1) plano de datos = hipervisor/DSM/vCPU, jamás depende de la consola; (2) plano de control = **backend + agente por nodo en Go** (binarios estáticos), `/metrics` Prometheus por *scrape pull* + **gRPC** para ciclo de vida (RF-22/RF-23); (3) presentación = **panel React + TypeScript** sobre **REST + SSE**. API dual (RF-28): gRPC interno backend↔agente + gateway REST/JSON al navegador (el navegador nunca habla gRPC nativo). **Integrar** la telemetría (Prometheus + Grafana + OpenTelemetry; `remote_write` a VictoriaMetrics para retención al escalar N) y **construir** solo lo específico de dominio: el *exporter* de métricas DSM (RF-24: tasa de localidad, latencia remota p50/p95/p99, migraciones/replicas, *false sharing*, mapa de calor páginas/vCPU). Seguridad: OIDC sobre OAuth 2.0 + RBAC por *claims*, TLS en todos los canales, *audit logging* (RF-27), sobre red de gestión segregada del RDMA (RF-19).
- **Alternativas consideradas:** Construir toda la observabilidad a medida — mayor coste y reinventa estándares maduros; se reserva para el *exporter* de dominio únicamente.
- **Consecuencias:** (+) Resiliencia (la consola/Prometheus pueden caer y el huésped sigue), bajo riesgo, ecosistema maduro. (−) Operar un stack CNCF añade piezas; aceptable por madurez y por el desacople de fallos.
- **Fuentes de validación:** [Fuente: Prometheus internal architecture (modelo pull), https://github.com/prometheus/prometheus/blob/main/documentation/internal_architecture.md]; [Fuente: gRPC Core Concepts, https://github.com/grpc/grpc/blob/master/CONCEPTS.md]; [Fuente: OpenID Connect Core 1.0, OpenID Foundation, https://openid.net/specs/openid-connect-core-1_0.html]; [Fuente: WebSocket vs SSE, WebSocket.org, https://websocket.org/comparisons/sse/].

---

### SECCIÓN 3 – DIAGRAMAS C4 (Niveles 1, 2, 3)

#### Nivel 1 — Contexto del sistema

El ION Server es operado por un administrador a través de la consola web; presenta una única máquina virtual a un SO huésped Linux **no modificado** (que corre las aplicaciones del usuario sin saber que es agregado); se sustenta sobre N nodos físicos enlazados por una red de interconexión RDMA dedicada; y opcionalmente exporta telemetría a un stack de observabilidad externo.

```mermaid
graph TD
    OP["Operador / SRE<br/>(administra el clúster)"]
    GUEST["SO Huésped Linux NO modificado<br/>+ Aplicación monolítica<br/>(ve CPU+RAM agregados)"]
    EXT["Stack de observabilidad externo<br/>(Grafana / TSDB) — opcional"]

    ION["ION SERVER<br/>Hipervisor distribuido inverso (many-to-one)<br/>Presenta 1 VM agregada coherente"]

    NODES["N Nodos físicos x86-64<br/>(VT-x/EPT, RAM, NIC RDMA)"]
    FABRIC["Red de interconexión RDMA dedicada<br/>(InfiniBand / RoCEv2)"]

    OP -->|"HTTPS / consola web"| ION
    ION -->|"presenta vCPU+RAM+I/O agregados<br/>(ACPI/SMBIOS sintéticos)"| GUEST
    ION -->|"corre sobre"| NODES
    NODES -->|"DSM, forwarding IPI/IO,<br/>sync de tiempo"| FABRIC
    ION -.->|"remote_write / métricas"| EXT
```

#### Nivel 2 — Contenedores

Cada nodo ejecuta una instancia del hipervisor (con sus subsistemas) y un agente de control en Go. Las instancias cooperan por RDMA (plano de datos). El backend de control y la consola viven en una red de gestión segregada (plano de control).

```mermaid
graph TD
    subgraph PD["PLANO DE DATOS (jamás depende de la consola)"]
      subgraph N1["Nodo 1 (primario)"]
        HV1["Instancia Hipervisor (QEMU-KVM mod.)<br/>· Módulo DSM coherente<br/>· Virtualización vCPU (VT-x)<br/>· Forwarding IPI/IRQ/I-O<br/>· Sincronización de tiempo"]
      end
      subgraph N2["Nodo 2..N (worker / spare)"]
        HV2["Instancia Hipervisor (QEMU-KVM mod.)<br/>· Módulo DSM coherente<br/>· vCPU / forwarding / time"]
      end
      RDMA["Interconexión RDMA<br/>(verbs, QPs) InfiniBand/RoCEv2"]
      HV1 <-->|"páginas, invalidaciones,<br/>IPIs, estado vCPU"| RDMA
      HV2 <-->|"páginas, invalidaciones,<br/>IPIs, estado vCPU"| RDMA
    end

    subgraph PC["PLANO DE CONTROL (red de gestión segregada)"]
      AG1["Agente nodo 1 (Go)<br/>/metrics + gRPC"]
      AG2["Agente nodo N (Go)<br/>/metrics + gRPC"]
      BE["Backend de control (Go)<br/>gRPC interno + gateway REST/SSE"]
      PROM["Prometheus (scrape pull, TSDB)"]
      VM["VictoriaMetrics (retención)"]
      GRAF["Grafana (dashboards)"]
      IDP["IdP OIDC/OAuth2<br/>(RBAC, TLS)"]
    end

    UI["Consola Web (React + TS)<br/>vista de recursos unificados,<br/>topología, mapa de calor"]

    HV1 -.->|"telemetría DSM<br/>(overhead mínimo)"| AG1
    HV2 -.->|"telemetría DSM"| AG2
    AG1 -->|"gRPC"| BE
    AG2 -->|"gRPC"| BE
    BE -->|"comandos ciclo de vida<br/>(arrancar/drain/hot-swap)"| AG1
    PROM -->|"scrape /metrics"| AG1
    PROM -->|"scrape /metrics"| AG2
    PROM -->|"remote_write"| VM
    GRAF -->|"PromQL"| PROM
    UI -->|"REST + SSE (TLS)"| BE
    BE -->|"authz"| IDP
```

#### Nivel 3 — Componentes internos del Módulo DSM coherente (contenedor crítico)

El corazón del sistema. Un fallo de página atrapado por EPT dispara el motor de protocolo, que consulta el directorio distribuido para localizar al propietario, transfiere/invalida vía RDMA, y alimenta al planificador de localidad y a la telemetría.

```mermaid
graph TD
    EPT["Interceptor EPT/NPT<br/>(trap R/W/X de páginas del huésped, RF-04)"]
    PFH["Manejador de fallo de página DSM<br/>(page-fault handler)"]
    PROTO["Motor de protocolo de coherencia<br/>Ivy/MSI (Modified/Shared/Invalid + copyset)"]
    DIR["Directorio distribuido de propiedad<br/>(dynamic distributed manager, Li-Hudak)"]
    FS["Detector de false sharing / thrashing<br/>(Fase 1: twin+diff sub-página)"]
    SCHED["Planificador consciente de localidad<br/>(heurística LaS → ML Fase 2)"]
    RT["Capa de transporte RDMA<br/>(verbs, two-sided + READ one-sided)"]
    TELE["Colector de métricas DSM<br/>(localidad, latencia p99, migraciones)"]

    EPT -->|"acceso no presente/protegido"| PFH
    PFH -->|"resolver estado de página"| PROTO
    PROTO -->|"¿quién es el propietario?"| DIR
    PROTO -->|"INVALIDATE / READ / WRITE"| RT
    PROTO -->|"patrón de rebote de página"| FS
    FS -->|"señal de mitigación"| SCHED
    SCHED -->|"migrar página ⇄ migrar vCPU"| PFH
    DIR <-->|"mensajes de directorio"| RT
    PROTO -.->|"eventos"| TELE
    SCHED -.->|"decisiones"| TELE
```

---

### SECCIÓN 4 – TABLA DE TECNOLOGÍAS SELECCIONADAS

| Componente | Tecnología (versión) | Justificación (incluye fuente) | Alternativa desechada |
|---|---|---|---|
| Sustrato de hipervisor | **KVM + QEMU** (rama moderna LTS) | Tipo II con virtualización HW madura; única base con prior art *open source* de viabilidad many-to-one [Fuente: GiantVM VEE 2020, https://dl.acm.org/doi/abs/10.1145/3381052.3381324] | bhyve / hyperkernel bare-metal (Tipo I) — esfuerzo plurianual |
| Intercepción de memoria | **EPT (Intel) / NPT-RVI (AMD)** | Two-dimensional paging; los bits R/W/X de EPT permiten atrapar accesos del huésped y disparar la DSM (RF-04) [Fuente: Intel SDM Vol. 3C — EPT] | Sombra de tablas de página (shadow paging) — obsoleto, mayor overhead |
| Protocolo de coherencia | **Write-invalidate Ivy/MSI + directorio distribuido** | Base correcta; write-update sería prohibitivo; directorio distribuido escala a 8-16 nodos [Fuente: Li & Hudak, ACM TOCS, 1989, https://dl.acm.org/doi/10.1145/75104.75105] | Write-update; manager centralizado |
| Anti–*false sharing* (Fase 1) | **Twin+diff sub-página (cache-line)** | Ataca el factor dominante de degradación (RF-05) [Fuente: TreadMarks, USENIX 1994, https://www.usenix.org/conference/usenix-winter-1994-technical-conference/tread-marks-distributed-shared-memory-standard] | Página completa 4 KiB fija (Ivy puro) — sufre ping-pong |
| Modelo de consistencia | **Secuencial por página ≥ x86-TSO** | Linux no modificado asume coherencia HW; no se puede relajar por debajo de TSO [Fuente: GiantVM TACO 2022, https://dl.acm.org/doi/10.1145/3505251] | Release/Scope visible al guest — rompe RF-15 |
| Interconexión (PoC) | **InfiniBand HDR/NDR (ConnectX-6+)** | Latencia end-to-end <600 ns, fabric llave-en-mano sin lossless [Fuente: NVIDIA 200G HDR WP, 2020, https://network.nvidia.com/files/doc-2020/wp-introducing-200g-hdr-infiniband-solutions.pdf] | iWARP (10-15 µs); Ethernet/Wi-Fi (sin RDMA) |
| Interconexión (alt.) | **RoCE v2 + PFC/ECN/DCQCN** | Reutiliza Ethernet; latencia ~1.3 µs [Fuente: DCQCN, SIGCOMM 2015, https://www.microsoft.com/en-us/research/publication/congestion-control-for-large-scale-rdma-deployments/] | — (riesgo de deadlock PFC a escala) |
| Transporte RDMA | **Verbs (two-sided + READ one-sided)** | Two-sided por el patrón request-reply de Ivy; one-sided para solo-lectura [Fuente: FaRM, NSDI 2014, https://dl.acm.org/doi/10.5555/2616448.2616486] | Solo one-sided (incompatible con transferencia de propiedad) |
| Virtualización CPU / IPI | **VT-x/AMD-V + APICv + forwarding** | Forwarding de IPI/IRQ con overhead despreciable; escala a docenas de nodos [Fuente: GiantVM TACO 2022, https://dl.acm.org/doi/fullHtml/10.1145/3505251] | Emulación pura de APIC — overhead alto |
| Sincronización de tiempo | **invariant TSC + PTP (IEEE 1588)** | El timekeeping del kernel huésped (TSC/timers) requiere relojes coherentes entre nodos; PTP da precisión sub-µs (RF-12) [Fuente: GiantVM patent US 10,853,119 — time synchronization, https://patents.justia.com/patent/10853119] | NTP (precisión insuficiente, ms) |
| Localidad | **Heurística LaS → ML adaptativo (Fase 2)** | LaS ~200 LoC sin tocar el guest; ML estilo TidalScale como evolución [Fuente: GiantVM TACO 2022; TidalScale AWS HPC Blog, 2022, https://aws.amazon.com/blogs/hpc/hyper-metal-scaling-aws-instances-up-with-tidalscale/] | ML en ruta caliente desde el inicio — riesgo de I+D |
| Tolerancia a fallos | **Detección predictiva + hot-spare (TidalGuard-like)** | Mayor ROI/menor overhead; MTBF_agregado≈MTBF_nodo/N [Fuente: TidalGuard, PR Newswire, 2022, https://www.prnewswire.com/news-releases/tidalscale-adds-two-9s-to-system-uptime-with-latest-release-of-software-defined-server-technology-301488096.html] | Checkpoint global Remus/COLO temprano — snapshot distribuido costoso |
| Agente de nodo / backend | **Go (binario estático)** | Goroutines ~4 KB, binarios sin dependencias, estándar CNCF, footprint mínimo [Fuente: Go for Cloud-Native, ITFS, 2025, https://itfs.com/blog/why-top-companies-choose-golang-for-cloud-infrastructure/] | JVM (footprint alto); Python (overhead) |
| API plano de control | **gRPC (HTTP/2+protobuf) + gateway REST/SSE** | gRPC interno (baja latencia, streaming); REST/SSE al navegador (RF-28) [Fuente: gRPC Core Concepts, https://github.com/grpc/grpc/blob/master/CONCEPTS.md] | gRPC directo al navegador (no atraviesa proxies) |
| Canal tiempo real | **Server-Sent Events (SSE)** | Unidireccional, reconecta solo, atraviesa proxies; cubre dashboards en vivo [Fuente: WebSocket vs SSE, websocket.org, https://websocket.org/comparisons/sse/] | WebSocket (full-duplex innecesario aquí) |
| Telemetría / TSDB | **Prometheus + Grafana + OpenTelemetry; VictoriaMetrics (retención)** | *Pull*, PromQL, alerting; Grafana nativo desde v2.5.0; VictoriaMetrics eficiente al escalar N [Fuente: Prometheus internal_architecture.md, https://github.com/prometheus/prometheus/blob/main/documentation/internal_architecture.md] | Telemetría 100% a medida — reinventa estándares |
| Consola (frontend) | **React + TypeScript** | Panel de recursos unificados, topología y mapa de calor (RF-20/RF-21) [Fuente: Grafana Prometheus data source, https://grafana.com/docs/grafana/latest/datasources/prometheus/] | — |
| Seguridad consola | **OIDC/OAuth2 + RBAC por claims + TLS + audit log** | Identidad federada y autorización por roles (RF-27) [Fuente: OpenID Connect Core 1.0, https://openid.net/specs/openid-connect-core-1_0.html] | Auth a medida — riesgo de seguridad |

---

### SECCIÓN 5 – ANÁLISIS DE TRADE-OFFS Y RIESGOS

- **Riesgo 1 — La DSM coherente por red es el cuello de botella (probabilidad: alta; impacto: crítico).** Confirmado *top-down* por GiantVM: las cargas memoria-intensivas con *sharing* inter-nodo sufren *performance collapse* [Fuente: GiantVM TACO 2022, https://dl.acm.org/doi/10.1145/3505251]. *Mitigación:* localidad como métrica de primera clase (ADR-006), granularidad sub-página (ADR-004), batching de invalidaciones sobre RDMA, y acotación dura de cargas objetivo particionables por localidad NUMA (§7.1). El *spike* de de-risk de la DSM precede al compromiso del roadmap (ADR-002).
- **Riesgo 2 — Superficie de fallo multiplicada (probabilidad: alta; impacto: crítico).** MTBF_agregado ≈ MTBF_nodo/N; perder un nodo = perder parte de la RAM = caída total sin mitigación (RNF-07). *Mitigación:* detección predictiva + drain + hot-spare (ADR-007), *hooks* de drenado y telemetría de salud desde el día uno; modelo cuantitativo de fiabilidad por N y SLO realista antes de fijar mecanismo [Fuente: Remus, NSDI 2008, https://www.usenix.org/conference/nsdi-08/remus-high-availability-asynchronous-virtual-machine-replication].
- **Riesgo 3 — *False sharing* / *page thrashing* a 4 KiB (probabilidad: alta; impacto: alto).** Factor dominante de degradación; el rebote de páginas entre nodos puede hundir el rendimiento (RF-05). *Mitigación:* detección en runtime + twin/diff sub-página (Fase 1), observabilidad de migraciones/heatmap (RF-24) [Fuente: TreadMarks, USENIX 1994, https://www.usenix.org/conference/usenix-winter-1994-technical-conference/tread-marks-distributed-shared-memory-standard].
- **Riesgo 4 — Correctitud de bajo nivel (probabilidad: media; impacto: crítico).** Atómicas, barreras, TLB-shootdowns, IPIs y sincronización de tiempo cruzando nodos son fuentes de errores sutiles y difíciles de reproducir (RF-10/RF-12). *Mitigación:* piso x86-TSO inviolable (ADR-003), *stress* de concurrencia y TLB-shootdown cross-nodo, *model checking* del protocolo de coherencia.
- **Riesgo 5 — Latencia de memoria remota (probabilidad: cierta; impacto: estructural).** RAM local ~100 ns vs página remota ~µs incluso con RDMA (RNF-01). *Mitigación:* minimizar la *frecuencia* de accesos remotos (localidad) por encima de acelerar cada acceso; RDMA obligatorio (ADR-005) [Fuente: Li & Hudak, ACM TOCS, 1989, https://dl.acm.org/doi/10.1145/75104.75105].
- **Riesgo 6 — Patente US 10,853,119 y campo IP denso (probabilidad: media; impacto: alto/legal).** La técnica nuclear (CPU distribuida + páginas con vista consistente + sync de tiempo + EPT/RDMA + forwarding) está reivindicada; el *cross-license* TidalScale–ScaleMP confirma densidad de IP. *Mitigación:* clean-room (ADR-002) **y** opinión legal *freedom-to-operate* reivindicación-por-reivindicación antes de comprometer recursos [Fuente: U.S. Patent 10,853,119, https://patents.justia.com/patent/10853119].
- **Riesgo 7 — Esfuerzo y perfil de equipo (probabilidad: media; impacto: alto).** Requiere experiencia profunda en kernel/KVM, RDMA y sistemas distribuidos; TidalScale tardó años y decenas de M$ y aun así acotó su producto (§8.5). *Mitigación:* fases con criterios de salida, *spike* de DSM temprano, alcance honesto (FT diferida en PoC).
- **Riesgo 8 — Overhead operativo de RoCE a escala (probabilidad: media si se elige RoCE; impacto: medio).** PFC introduce head-of-line blocking, unfairness y *deadlock* al crecer N. *Mitigación:* InfiniBand en el PoC; si RoCE, presupuestar tuning lossless y exponer contadores PFC/ECN en RF-24 [Fuente: DCQCN, SIGCOMM 2015, https://www.microsoft.com/en-us/research/publication/congestion-control-for-large-scale-rdma-deployments/].

**Trade-offs clave y lado elegido:**
- *Consistencia vs latencia:* se elige **correctitud (≥ x86-TSO)** sobre velocidad, porque RF-15 (SO no modificado) lo impone; la velocidad se recupera por localidad/granularidad, no por debilitar el modelo.
- *Tipo I vs Tipo II:* se elige **Tipo II** (time-to-PoC y reutilización) sobre el techo de rendimiento de Tipo I, difiriendo Tipo I a evolución de producto.
- *Heurística vs ML:* se elige **heurística primero** (determinismo/depurabilidad) y **ML después** (cuando hay datos y el riesgo base está controlado).
- *Granularidad página vs sub-página:* **página en PoC** (técnica conocida), **sub-página en Fase 1** (diferenciador contra *false sharing*).
- *Make (GiantVM) vs clean-room:* **clean-room moderno** (freedom-to-operate + mantenibilidad) sobre el menor esfuerzo inicial del fork.

---

### SECCIÓN 6 – PLAN DE VERIFICACIÓN DE LA ARQUITECTURA

La verificación mapea 1:1 a los criterios de aceptación del ERS (C1–C7) y a los RNF medibles. Regla operativa: **ejecutar la suite de validación automática tras cada entrega**; si falla, forzar regeneración/corrección antes de avanzar de fase.

| ID | Qué se prueba | Método / herramienta | Criterio de éxito |
|---|---|---|---|
| **C1** | Arranque del huésped sobre ≥2 nodos con CPU+RAM **agregados** (RF-14) | Boot del Linux huésped no modificado; inspección de `nproc`, `lscpu`, `free -h`, `/proc/meminfo`, ACPI/SMBIOS | El SO reporta la suma de vCPU+RAM de todos los nodos |
| **C2** | App monolítica que excede la RAM de un nodo (RF-01/RF-03) | Proceso que asigna y recorre más RAM de la que tiene un solo nodo; ejecución cross-node | Termina correctamente consumiendo memoria de varios nodos |
| **C3** | Coherencia de memoria bajo concurrencia (RF-02/RF-10) | *Stress* concurrente con atómicas/barreras/TLB-shootdowns; validadores de memoria; *model checking* del protocolo | Cero corrupción de datos; semántica ≥ x86-TSO preservada |
| **C4** | Overhead vs bare-metal para carga objetivo (RNF-02) | Microbenchmarks de latencia DSM + carga representativa (p. ej. in-memory DB / analítica batch) vs máquina física equivalente | Degradación dentro del presupuesto RNF-02 definido por carga |
| **C5** | Tasa de aciertos de localidad (RNF-03) | Telemetría DSM (RF-24): hits locales/remotos, latencia remota p50/p95/p99, heatmap páginas/vCPU | Tasa de localidad por encima del umbral definido bajo la carga objetivo |
| **C6** | Supervivencia a fallo de nodo (RF-17, si en alcance) | *Chaos engineering* / fault injection: marcar nodo en riesgo, drenar y hot-swap a *spare* | El huésped sobrevive al fallo simulado de un nodo no esencial |
| **C7** | Operación end-to-end desde la consola (RF-20/RF-21/RF-24) | Componer la máquina agregada, arrancar el huésped y ver en tiempo real recursos unificados y tasa de localidad, sin CLI por nodo | El operador completa el flujo solo desde la consola web |
| **INV-1** | Independencia plano control/datos (§2.4-g) | Matar backend + consola + Prometheus durante una ejecución | `nproc`/`free`/la app del huésped siguen intactos |
| **INV-2** | Aislamiento de fallo de agente | Matar un agente de nodo | Solo se degrada su observabilidad (gap de métricas); DSM y otros nodos intactos |

**Instrumentación transversal:** pruebas de carga sostenida, *fault injection* programada (memoria/red/nodo), microbenchmarks de latencia de página remota (p99), monitoreo continuo de SLA/SLO en la consola, y validación de que la presentación de recursos agregados (RF-14) coincide con la suma física por nodo. La precisión/recall de los predictores de fallo (ADR-007) se mide y expone como métrica de primera clase, calibrada al hardware concreto [Fuente: No Free Predictors in the Field, MEMSYS 2021, https://dl.acm.org/doi/10.1145/3488423.3519316].

---

#### Anexo — Plan por fases (resumen)

| Fase | Nodos | Alcance | Criterio de salida |
|---|---|---|---|
| **PoC** | 2-4 | DSM secuencial por página 4 KiB; localidad heurística (LaS); observabilidad DSM completa; FT con *hooks* de drain + telemetría (sin conmutación) | C1, C2, C3 cumplidos |
| **Fase 1** | 4-8 | Sub-página twin+diff (anti *false sharing*); detección predictiva + hot-spare; directorio distribuido | C5, C6 + RNF-02 por carga |
| **Fase 2** | 8-16 | ML de ubicación adaptativa; replicación read-mostly / checkpoint (I+D); add/remove en caliente (RF-16) | RNF-04 objetivo; disponibilidad de producto |

> **Preguntas abiertas que requieren decisión del cliente** (no bloquean el diseño, sí el roadmap): (1) **cargas objetivo concretas** contra las que medir C4/C5 (la viabilidad se evalúa *por carga*, no en abstracto, §12.9); (2) **presupuesto y plazo** (define alcance de FT y ML); (3) **InfiniBand vs reutilizar Ethernet (RoCEv2)**; (4) **resultado de la revisión legal *freedom-to-operate*** sobre US 10,853,119; (5) **x86-64 únicamente** (recomendado) vs contemplar ARM (RNF-09).
