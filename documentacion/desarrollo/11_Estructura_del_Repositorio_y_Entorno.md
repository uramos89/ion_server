# ION Server — Estructura del Repositorio y Entorno de Desarrollo

> Habilitación para desarrollo: layout propuesto del monorepo, sistema de build, entorno de desarrollo, laboratorio de hardware y CI/CD. **Propuesta** — el equipo puede ajustar nombres, pero la separación **plano de datos / plano de control / presentación** y el aislamiento del código de bajo nivel son invariantes de la arquitectura.

---

## 1. Layout del monorepo

```
ION_Server/
├── README.md
├── documentacion/               # (la carpeta real se llama documentacion/, no docs/)
│   ├── arquitectura/            # 00 arquitectura, 01 auditoría, 02 dossier, 03 investigación complementaria
│   ├── desarrollo/              # 10 plan, 11 repo, 12 API, 13 pruebas, 14 spike, 15 backlog, 16-18
│   └── pmo/                     # gobierno Scrum+SDD+ISO (constitución, specs, backlog, release plan)
│
├── codigo/dataplane/                   # PLANO DE DATOS — nunca depende del plano de control
│   ├── dsm/                     # E1: DSM coherente
│   │   ├── protocol/            #   Ivy/MSI: estados, copyset, mensajes (REQ_READ/WRITE/INVALIDATE)
│   │   ├── directory/           #   directorio distribuido (dynamic distributed manager)
│   │   ├── transport/           # E2: backend RDMA (verbs/QPs) + fallback TCP de bootstrap
│   │   ├── falsesharing/        #   F1: detección + twin/diff sub-página
│   │   └── locality/            # E7: planificador de localidad (heurística → ML)
│   ├── vcpu/                    # E3: vCPU agregada, forwarding IPI/IRQ, TLB shootdown, atómicas/barreras
│   ├── time/                    # E4: TSC virtual + PTP
│   ├── io/                      # E6: forwarding PIO/MMIO, virtio/vhost
│   ├── boot/                    # E5: ACPI/SMBIOS sintéticos, NUMA-over-fabric, formación de clúster
│   ├── ft/                      # E8: telemetría salud, drain/evict, hot-spare, replicación
│   ├── kmod/                    # módulo(s) de kernel (extensión KVM) — clean-room
│   └── qemu/                    # fork/patches de QEMU moderno (submódulo o overlay de parches)
│
├── codigo/control-plane/              # PLANO DE CONTROL (Go) — red de gestión segregada
│   ├── agent/                   # E9: agente por nodo (binario estático): /metrics + gRPC
│   ├── backend/                 # E9: backend (gRPC interno + gateway REST/SSE)
│   ├── dsm-exporter/            # E10: exporter de métricas DSM (Prometheus)
│   └── proto/                   # contratos protobuf (fuente de verdad de la API)
│
├── codigo/console/                    # PRESENTACIÓN — React + TypeScript (E11)
│   ├── src/
│   └── ...
│
├── codigo/deploy/                     # despliegue del lab y del stack
│   ├── lab/                     # inventario de nodos, fabric, redes (datapath vs gestión)
│   ├── observability/           # Prometheus + Grafana + VictoriaMetrics + OTel Collector
│   └── identity/                # IdP OIDC (Keycloak/Dex)
│
├── codigo/test/                       # ver 13_Plan_de_Pruebas
│   ├── correctness/             # stress de coherencia, atómicas, TLB shootdown
│   ├── perf/                    # microbenchmarks latencia DSM, cargas objetivo
│   ├── chaos/                   # fault injection, fallo de nodo
│   └── e2e/                     # criterios C1–C7 + INV
│
└── codigo/tools/                      # scripts de build, lint, generación de proto
```

> **Estado real del árbol (2026-06):** este layout es el OBJETIVO. Hoy están
> implementados: `codigo/control-plane/{agent,backend,dsm-exporter,proto}`,
> `codigo/internal/serve/`, la simulación en memoria `codigo/dataplane/dsm/sim/`
> y la **DSM distribuida real** `codigo/dataplane/dsm/{protocol,transport,directory,falsesharing,locality}`
> + `dsm.go` (transporte pluggable TCP/Mem; coherencia Ivy/MSI con directorio por
> home; detección de false sharing RF-05; planificador de localidad LaS RF-08/09).
> Siguen como **placeholder** (esqueleto): el resto del datapath
> (`vcpu,time,io,boot,ft,kmod,qemu`), `console/`, `deploy/` y `test/*`,
> habilitados post Gate 0. Ver
> `documentacion/desarrollo/18_Informe_Desarrollo.md`.

> **Sobre `codigo/dataplane/qemu/` y `codigo/dataplane/kmod/`:** decisión clean-room (ADR-002). NO copiar `ivy.c`/`Linux-DSM` de GiantVM; mantener los parches de QEMU como overlay versionado contra una etiqueta concreta de QEMU upstream para facilitar rebases. El módulo de kernel se desarrolla contra un kernel LTS pinneado.

---

## 2. Sistema de build por subsistema

| Subsistema | Lenguaje/herramienta | Notas |
|---|---|---|
| `codigo/dataplane/kmod/` | C, `make` + headers del kernel pinneado (DKMS para empaquetar) | Compilar contra kernel LTS fijo; CI con ese kernel exacto |
| `codigo/dataplane/qemu/` | C, build system de QEMU (`configure`/`meson`) | Overlay de parches sobre tag upstream; script de aplicación de parches en `codigo/tools/` |
| `codigo/control-plane/*` | Go (módulos), `go build` → binarios estáticos | `CGO_ENABLED=0` salvo para verbs RDMA en el agente si aplica |
| `codigo/control-plane/proto/` | Protocol Buffers, `protoc` + `buf` | Genera stubs Go y TS; contrato versionado |
| `codigo/console/` | TypeScript, Vite/Node, `npm`/`pnpm` | Consume REST+SSE; genera tipos desde proto |
| `codigo/deploy/` | YAML/IaC (compose o K8s para el stack de observabilidad) | El stack de observabilidad NO corre en los nodos del datapath |

---

## 3. Entorno de desarrollo

- **Reproducibilidad:** kernel y QEMU **pinneados** a versiones exactas; documentar en `codigo/tools/versions.env`. El éxito del clean-room depende de un objetivo estable.
- **Desarrollo sin hardware RDMA:** el `transport/` debe ofrecer un **backend TCP/IP de bootstrap** (más lento) y soporte de **Soft-RoCE (rxe)** / **SoftiWARP (siw)** para desarrollar verbs sin NIC RDMA física. La ruta de datos de producción es siempre RDMA real (ADR-005).
- **Virtualización anidada para pruebas tempranas:** parte de E3/E5 puede iterarse en VMs anidadas (nested virt) antes de tocar el lab físico; la DSM real (E1/E2) requiere el lab por latencia.

---

## 4. Laboratorio de hardware (requisito duro)

| Recurso | Requisito | Fuente / RF |
|---|---|---|
| Nodos | ≥2 (PoC), homogéneos x86-64 con **VT-x+EPT** (o AMD-V+NPT) | §7.2, RF-04/RF-06 |
| RAM por nodo | Suficiente para que la suma exceda un nodo (validar C2) | RF-01, C2 |
| NIC | RDMA homogéneas mismo vendor/generación (**InfiniBand** HDR/NDR en PoC) | ADR-005, §7.2 |
| Fabric | InfiniBand **dedicado/segregado** del tráfico general | §7.2 |
| Red de gestión | **Separada** del fabric RDMA (plano de control) | RF-19, §2.4-g |
| Nodo *spare* | 1 reserva en caliente (a partir de F1) | RF-17 |

---

## 5. CI/CD

1. **Lint + build** de todos los subsistemas en cada PR (incluye compilar `kmod`/`qemu` contra las versiones pinneadas).
2. **Pruebas de correctitud** (`codigo/test/correctness/`) en runners con virtualización anidada o Soft-RoCE para lo que no requiera fabric.
3. **Pruebas en lab físico** (`codigo/test/perf`, `codigo/test/chaos`, `codigo/test/e2e`) en un *runner* conectado al lab: nightly o por release-candidate (no por PR, por coste).
4. **Generación de proto** verificada (los stubs Go/TS deben estar al día con `proto/`).
5. **Gate de coherencia:** ningún cambio en `codigo/dataplane/dsm` o `codigo/dataplane/vcpu` se mergea sin pasar el stress de coherencia (criterio C3).

---

## 6. Convenciones

- **Idioma:** documentación en español; identificadores de código y mensajes de commit en inglés técnico (estándar de la industria) salvo que el equipo decida lo contrario.
- **Cada desviación de la arquitectura base** se registra como nuevo ADR en `documentacion/arquitectura/`.
- **El plano de datos no importa paquetes del plano de control** (regla de dependencia verificable en CI): garantiza INV-1.
