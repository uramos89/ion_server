# ION Server — Informe de Desarrollo (estado del código)

> Qué se ha implementado de verdad (compila y pasa pruebas en CI) y qué queda
> bloqueado por el entorno/gate, con cómo ejecutarlo. Honesto y verificable.

## 1. Qué se construyó (ejecutable y probado)

### a) Plano de control (`codigo/control-plane/`, v0.2.0-poc) — conforme a las specs US-090/091/100
- **`proto/ion/v1/types.go`** — tipos del contrato (RF-28), con paridad con `control.proto` (incl. `DrainRequest`/`SetRoleRequest`). En producción se generan con protoc/buf (gRPC); aquí escritos a mano (protoc no disponible) y serializables a JSON para el PoC REST/SSE.
- **`dsm-exporter/`** — render del catálogo **completo** de métricas `ion_*` (17 series, RF-24). Las series del datapath real (latencia, migraciones, replicas, false sharing, TLB, RDMA, ancho de banda) son *placeholders* a 0 hasta el lab; llevan datos reales `ion_dsm_access_total`, `ion_dsm_locality_hit_rate`, `ion_node_failure_risk`, `ion_agg_*`, `ion_control_plane_up`.
- **`agent/`** — agente por nodo: `/metrics` + `/v1/inventory` + `/v1/health` + `/v1/stats` (RF-22/24/25/28). **Descubre el hardware real** del nodo en Linux (`/proc`: cores, RAM, VT-x/AMD-V) con `Discover`; en SO sin sonda cae a valores parciales y lo marca en el estado.
- **`backend/`** — agrega N agentes en la **vista unificada** (RF-21) con **localidad agregada** real; API REST `/api/v1/*` (nodes, compose, guest lifecycle, drain/evict/role, audit) + **SSE** de métricas y eventos (stream periódico real, respeta cancelación); **RBAC por token** en tiempo constante (`crypto/subtle`), token por `$ION_BACKEND_TOKEN`, aviso si arranca sin auth (RF-27, ISO 27001). La degradación se reporta explícita (nodos no alcanzables, INV-2); las mutaciones registran **auditoría** (`GET /api/v1/audit`). Tolera agentes caídos.
- Binarios: `cmd/agent`, `cmd/backend` (ambos con timeouts HTTP y **apagado grácil** vía `internal/serve`, validación de flags). Demo: `make demo`.

### b) Spike del Gate 0 (`codigo/dataplane/dsm/sim/`) — simulación del protocolo DSM (spec 001)
- Modelo del protocolo **Ivy/MSI** (Modified/Shared/Invalid + copyset) con directorio, write-invalidate, transferencia de propiedad y **RMW atómica** (modela `lock`/CAS exigiendo propiedad exclusiva).
- **Suite de coherencia (criterio C3-subset, FR-006):** sin pérdida de actualizaciones bajo concurrencia, invalidación de lecturas obsoletas, productor-consumidor, y mejora de localidad.
- `cmd/dsm-spike` ejecuta la carga sintética (FR-005/T7) y emite el **informe** (T8): tasa de localidad, mensajes, invalidaciones, latencia *simulada*.

### c) DSM distribuida REAL por red (`codigo/dataplane/dsm/{protocol,transport,directory}` + `dsm.go`) — spec US-011/US-020/US-021
- Coherencia **Ivy/MSI write-invalidate con directorio distribuido por *home*** (home = página mod N): el home guarda el valor autoritativo y el *copyset*, y **serializa por página** (punto de orden ⇒ coherencia ≥ secuencial). Operaciones `Read`/`Write`/`RMWAdd` (suma atómica en el home, sin pérdida de actualizaciones).
- **Transporte pluggable** (interfaz `Transport`, spec US-021): la coherencia es agnóstica al transporte. Implementaciones: **TCP** (bootstrap/desarrollo) y **Mem** (en proceso, pruebas deterministas) en el build por defecto; y **RDMA real** (verbs vía `librdmacm`/rsockets, ADR-005) tras la etiqueta de build `rdma` (`transport/rdma.go`, cgo). A diferencia del modelo en memoria de (b), los nodos intercambian mensajes reales — coherencia bajo concurrencia real (`-race`).
- **Intercepción de accesos por fallo de página (`userfaultfd`)** — `dataplane/uffd` (cgo, tag `uffd`): prototipo en ESPACIO DE USUARIO del hook EPT/TDP MMU (FR-001). Registra una región con `userfaultfd`; al acceder a una página no materializada, el fallo se resuelve trayendo la página (callback `Fetch`). `Region.Invalidate(page)` (MADV_DONTNEED) des-materializa una página para forzar un re-fault. Verificado en el lab sin privilegios (`UFFD_USER_MODE_ONLY`).
- **DSM coherente de páginas-byte (`dataplane/bytedsm`)**: write-invalidate de páginas de 4 KiB con home fijo (home=page mod N), sobre el transporte (TCP/Mem/RDMA). `-race` verde (Mem + en el lab).
- **Memoria compartida COHERENTE entre máquinas — verificado cross-host** (`cmd/bytedsm-demo`, tag `uffd`): un nodo "mem" mapea una región `userfaultfd` respaldada por `bytedsm`; cuando el "home" reescribe la página, la copia remota se invalida (write-invalidate → `madvise` → re-fault → re-fetch) y la **siguiente lectura de memoria normal ve el dato nuevo, transparente**. En el lab (node0 home ↔ node1 mem, VPN overlay): `mem[0]` siguió la secuencia 2..12 que escribió el home (11 valores distintos, OK COHERENTE). Es el primitivo *single-system-image* de memoria (lectura) entre hosts reales; la coherencia de ESCRITURA transparente (WP mode) y la latencia RDMA (RNF-01) son los pasos siguientes.
- **DSM entre MÁQUINAS reales (cross-host)** — `cmd/dsm-node`: cada host arranca un nodo (`-id/-n/-listen/-peers`) y se une por la red. Verificado en el lab de **2 nodos** (node0 12c/14GB ↔ node1 6c/7GB, sobre VPN overlay): 100 RMW atómicas por nodo → contador compartido **200 = 2×100, sin pérdidas** (coherencia Ivy/MSI cross-host, no loopback). Es el primitivo de *single system image* funcionando entre hardware real; la latencia (RNF-01) sigue pendiente de NICs RDMA.
- **DSM sobre RDMA verbs — verificado en el lab**: la coherencia completa (Ivy/MSI + RMW atómica + migración) corre sobre **RDMA real** (`NewRDMACluster`, `dsm_rdma.go`). En el servidor de laboratorio (Ubuntu 26.04 + **Soft-RoCE `rxe0`**), `go test -tags rdma -race` pasa (`TestRDMALoopback` y `TestRDMAClusterNoLostUpdates`: 3 nodos × 100 RMW concurrentes, sin pérdidas). El build por defecto y el CI **no** compilan `-tags rdma` (sin cgo/RDMA), así que `main` sigue limpio sin hardware. La latencia p99 real (RNF-01) requiere NICs RDMA cableadas + 2.º nodo; aquí se valida la **correctitud** sobre verbs.
- **Detección de false sharing / thrashing** (RF-05, `dataplane/dsm/falsesharing`): el *home* observa el ping-pong de escritores por página (ventana/umbral) y contabiliza el thrashing (métrica `FalseSharing`, alimenta `ion_dsm_false_sharing_events_total`).
- **Planificador de localidad LaS** (RF-08/09, ADR-006, `dataplane/dsm/locality`): el *home* agrega los accesos por página y, si un nodo remoto domina, recomienda re-homear la página a ese nodo (`Node.LocalityAdvice()`).
- **Migración de propiedad estilo Ivy (fixed-manager)** (RF-08, `dsm.go`+`directory`): el ancla (`page mod N`) es un **manager fijo** que rastrea al dueño; `Node.RebalanceLocality()` ejecuta las recomendaciones del LaS traspasando la **propiedad** (value+copyset) al accesor dominante con un **handoff atómico** (locks separados por rol ancla/dueño, *owner* fijado como último paso). Tras migrar, el nuevo dueño sirve la página **localmente** (ganancia de localidad real, no solo advisory). La migración es una operación de control *gobernada* (no por escritura): un **gobernador anti-thrashing** NO migra páginas en contención (marcadas por el detector de false-sharing → se quedan home-based) y aplica un **cooldown** anti-flapping tras migrar (métrica `MigrationsSkipped`). Esto cierra la última clase de hazard (Regla 11) del **pre-mortem adversarial** (4 revisores → 9 clases de hazard → disciplina de locking) con que se validó el diseño antes de implementar; verificado con `-race` (incl. RMW concurrente sobre página migrada y página contendida no migrada).
- Pruebas multinodo en loopback: sin pérdida de updates con RMW concurrentes cross-nodo, write-invalidate de copias obsoletas, localidad, mismo protocolo sobre transporte Mem, y detección de false sharing. `cmd/dsm-cluster` levanta N nodos reales y emite el informe (`make cluster`).
- **Puente telemetría DSM → plano de control**: `cmd/dsm-cluster -metrics` mapea las métricas REALES de la DSM (`dsm.Metrics`) al exporter Prometheus del control-plane (`dsmexporter`), emitiendo el catálogo `ion_*` con números medidos (accesos local/remoto, tasa de localidad, migraciones, false sharing) en vez de placeholders. INV-1 OK: el control-plane puede importar el dataplane (no al revés); aquí los une el binario.
- **INV-1** respetado: el plano de datos no importa el plano de control.

## 2. Cómo ejecutarlo
```bash
make validate    # gobierno SDD/ISO (suite del contrato) -> overall_success sobre LAS 22 specs
make deps-check  # INV-1: dataplane no importa control-plane
make build       # go vet + build de todo el código Go
make test        # pruebas: coherencia DSM + plano de control (todas verdes)
make race        # pruebas con detector de carreras (-race) — correctitud bajo concurrencia (C3)
make spike       # informe del spike de DSM (Gate 0, simulación)
make demo        # 2 agentes + backend: vista agregada (48 vCPUs) + drain + auditoría, con RBAC
```
CI (`.github/workflows/ci.yml`) ejecuta `validate`, `deps-check`, `build`, `test` y **`race`** en cada push/PR. Nota: `-race` requiere cgo (presente en el runner Linux de CI); en un Windows sin compilador C se omite localmente.

## 3. Qué NO se implementó aquí (y por qué) — sin maquillaje
Estos componentes son el **datapath real** y **no son construibles ni verificables en este sandbox** (no hay kernel-build, ni NICs RDMA, ni laboratorio multinodo). Además la documentación es **gate-driven**: su implementación se autoriza tras el **Gate 0**.

| Componente | Por qué está bloqueado | Dónde vive |
|---|---|---|
| `dataplane/kmod` (hooks EPT/TDP MMU) | Requiere compilar contra un kernel LTS y un nodo con VT-x/EPT | spec 001 FR-001 |
| `dataplane/qemu` (overlay de parches) | Requiere build de QEMU + integración KVM | ADR-002 |
| Transporte **RDMA real** (verbs/IB) | Requiere NICs RDMA y fabric (lab). El *fallback* TCP de software ya existe (`dsm/transport`); RDMA es la ruta de producción | spec 001 FR-003 / US-021 |
| Latencia real p99 (RNF-01) | Solo medible sobre RDMA real, no simulada | criterio C4 |
| `dataplane/{vcpu,time,io,boot,ft}` | Dependen del kernel/QEMU/lab | E3-E8 |
| `console/` (React) | No aporta valor verificable sin backend desplegado; PoC cubierto por SSE/REST del backend | E11 |

> La **simulación** de `dataplane/dsm/sim` valida la parte de **mayor riesgo y verificable sin hardware: la lógica de coherencia**. La latencia simulada NO sustituye la medición de RNF-01 del Gate 0.

## 4. Disciplina respecto a la documentación
- Se implementó el **stream IA del plano de control** (autorizado por el dueño del producto) y el **spike de coherencia** (spec 001 ACCEPTED, que permite explícitamente transporte de software "para correctitud").
- Se respetó **INV-1** (dataplane no importa control-plane, verificado en CI) y la separación de planos.
- **No** se implementó datapath de producto que la documentación reserva tras el Gate 0; eso queda para el equipo con el lab.

## 5. Estado de historias afectadas
- **US-001** (spike DSM): *IN_PROGRESS* — lógica de coherencia validada en software (C3-subset); pendiente medición real en lab (RNF-01) para cerrar el Gate 0.
- **US-011 / US-020 / US-021** (protocolo MSI / transporte / fallback): *IN_PROGRESS* — coherencia write-invalidate con directorio por home implementada y probada sobre **transporte TCP de software** (correctitud); pendiente el transporte **RDMA** real (lab) para cerrar latencia (RNF-01).
- **US-090 / US-091 / US-100** (agente/backend/exporter): *IN_PROGRESS* — PoC funcional con pruebas (incl. descubrimiento de HW, API REST completa, SSE real, RBAC en tiempo constante, auditoría, catálogo de métricas completo, apagado grácil y `-race` en CI). Pendiente para cerrarlas: migrar el transporte a **gRPC real** (stubs con protoc/buf), TLS/OIDC en vez de bearer simple, y desplegar contra nodos reales.

> **Deuda técnica saldada (2026-06, rama `dev/poc-hardening`):** `-race` en CI; paridad proto↔Go; `versions.env` alineado a Go 1.24; `overall_success` ahora valida las 22 specs; rutas REST conformes al doc 12; catálogo de métricas completo; descubrimiento de HW real; SSE como stream real; RBAC en tiempo constante + token por entorno; timeouts y apagado grácil; validación de flags; cobertura de pruebas ampliada (ops, SSE, bypass de RBAC, degradación total). ISO 42001 marcada como PLANIFICADO (sus specs aún no existen).
