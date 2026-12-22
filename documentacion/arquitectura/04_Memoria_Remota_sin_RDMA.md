# ION Server — Acceso a memoria remota SIN NICs RDMA (sobre Ethernet convencional)

> **Motivo:** las NICs RDMA (InfiniBand/RoCE) quedan **fuera de presupuesto y alcance**. El ADR‑005 las daba por *obligatorias*. Este documento expande la investigación, evalúa alternativas sobre **NICs Ethernet convencionales** y fija la solución para ION Server. Deriva el **ADR‑009** y la revisión de **US‑003** y del **Gate 0 (RNF‑01)**.
> **Estado:** ACEPTADO como base de trabajo (de‑risk en software). Resultado de una investigación multi‑agente (6 enfoques + síntesis + crítica adversarial).

---

## 1. El problema, bien planteado

RDMA daba tres cosas que un socket normal no: **zero‑copy**, **kernel‑bypass** y **CPU‑offload remota** (one‑sided READ: leer la memoria del peer **sin** gastar su CPU). Sin RDMA perdemos sobre todo el *offload remoto* (en Ethernet, el nodo dueño **siempre** gasta CPU sirviendo la página — modelo *two‑sided*) y bajamos un orden de magnitud en latencia.

**La clave (y el error a evitar):** confundir transporte con viabilidad. Son dos problemas:
- **Transporte** = cuánto cuesta *cada* fallo de página remoto.
- **Viabilidad (RNF‑01)** = la **latencia media** que ve la carga = `hit·(~100 ns local) + (1−hit)·(T_remoto)`. La domina la **frecuencia** de fallos remotos, no el coste unitario.

Como sin RDMA `T_remoto` es 100–1000× peor, **el único término que escala es subir el hit‑rate de localidad** (reducir fallos remotos). Ahí está la solución, no en perseguir microsegundos en el cable.

## 2. Alternativas evaluadas (NIC convencional)

| Enfoque | Latencia page‑fetch 4 KiB (LAN cableada) | CPU | NIC | Encaje ION | Veredicto |
|---|---|---|---|---|---|
| **TCP del kernel afinado** (conexiones persistentes + framing binario + `TCP_NODELAY`) | ~30–60 µs p50 (estimado, hierro de consumo) | bajo | **cualquiera** | **drop‑in** en la interfaz `Transport`, Go puro | ✅ **PRIMARIO** |
| **AF_XDP / XDP** (zero‑copy + busy‑poll) | ~15–40 µs | alto (quema 1 core) | NIC con driver ZC (Intel i40e/ice/ixgbe/igb, mlx5); Realtek de consumo → modo SKB sin ventaja | impl extra de `Transport` + reensamblado/fiabilidad propios sobre L2 | 🟡 **Fase 2** (si se mide techo de syscall) |
| **DPDK** (poll‑mode, kernel‑bypass) | ~10–30 µs | muy alto (busy‑poll satura cores) | NIC de servidor + vfio/IOMMU/HugePages + switch | reimplementar transporte fiable en C; CGO; rompe binario estático | ❌ descartado (datapath) |
| **io_uring** (regbuf + `SEND_ZC` + `SQPOLL`) | ahorra cientos de **ns**, no µs | medio | cualquiera | complejidad media | 🟡 menor prioridad |
| **Soft‑RoCE (rxe) / SoftiWARP (siw)** | = TCP (no hay bypass real; la API verbs corre por software) | = TCP | cualquiera | ya montado en el lab | ⚠️ solo **puente de portabilidad** a RDMA futuro, NO da latencia |
| **RDMA por hardware** | ~1–3 µs | mínimo (offload) | NIC RDMA (fuera de presupuesto) | la misma interfaz `Transport` lo absorbe el día que entre | ⏳ contrato futuro |

**Por qué TCP afinado y no kernel‑bypass como primario:** es *drop‑in* sobre el `Transport` que ya existe (mismo contrato, cero cambios en Ivy/MSI ni en el `directory` ya probados con `-race`), **Go puro** (sin C, alineado con el repo), corre en **cualquier NIC** (incluida la del lab), y captura ~70–80 % de la mejora alcanzable en 1–2 días de bajo riesgo. DPDK/AF_XDP/Soft‑RoCE **no recuperan el offload remoto** de RDMA y añaden coste/complejidad sin cambiar el orden de magnitud.

## 3. Modelo de viabilidad (la decisión real)

`latencia_media = hit·0.1µs + (1−hit)·T_remoto`. Con **T_remoto ≈ 50 µs** (TCP afinado cableado):

| hit‑rate | latencia media | slowdown vs RAM local |
|---|---|---|
| 95 % | ~2.5 µs | ~25× |
| 99 % | ~0.6 µs | ~6× |
| **99.2 %** | **~0.5 µs** | **~5×** ← umbral objetivo |
| 99.9 % | ~0.15 µs | ~1.5× |

**Conclusión:** sin RDMA el hit‑rate objetivo sube de ~79 % (RNF‑03 original, asumía RDMA) a **≥ 99.2 %**. Eso es viable **solo** para cargas **particionables por nodo** con *sharing grueso* (in‑memory analytics, HPC batch, datasets que no caben en un nodo) — el nicho de ScaleMP/TidalScale. **Quedan FUERA** las cargas *write‑shared de grano fino* (locks globales, contadores, OLTP, estructuras concurrentes, el propio scheduler del guest): cada acceso compartido es un round‑trip de decenas de µs y hunden el hit‑rate.

## 4. La solución para ION Server

### 4.1 Transporte (abaratar el fallo)
**TCP afinado** sobre la Ethernet existente. Cuatro cambios (hoy faltan en `transport/transport.go`):
1. **Conexiones persistentes *pooled* por peer** (la palanca grande): hoy cada `Send` hace `net.DialTimeout` → paga *handshake + slow‑start* por fallo. El pool elimina ese coste.
2. **Framing binario len‑prefixed** con la página de 4 KiB cruda (eliminar `json`/base64 de `protocol.Data`, que infla ~33 % + GC).
3. `SetNoDelay(true)` (quita Nagle/delayed‑ACK).
4. `sync.Pool` de buffers.

**Principio — agnóstico al medio (FR‑003a):** los cuatro afinados (más timeouts/retransmisión adaptativos al RTT, que el kernel ya hace) son **portables a cualquier enlace**; el mismo binario corre sobre **WiFi y cable sin reconfiguración** y el cableado mejora la latencia de forma **transparente** (cable ≥ WiFi). Los aceleradores específicos de medio (AF‑XDP/busy‑poll) son **opcionales y auto‑detectados, nunca un requisito**. El número de viabilidad RNF‑01 se mide sobre el medio de referencia (cable); WiFi funciona pero no cumple el presupuesto µs por su latencia ms/jitter.
*(Mismo afinado debe aplicarse a `rdma.go`/Soft‑RoCE si se conserva como baseline de portabilidad — hoy también usa conexión efímera + JSON.)*

### 4.2 Arquitectura (reducir la FRECUENCIA — el win dominante)
Priorizado, con estado real verificado en el código:
1. **Localidad ≥ 99.2 %** atacando la frecuencia de fallos. El **mecanismo de migración de propiedad ya existe** (`RebalanceLocality`→`migrate`→handoff atómico bajo `anchorLock`, cooldown anti‑flapping, gobernado por el detector de false‑sharing). *Pendiente real:* exponer vNUMA al guest y validar el handoff bajo latencia real.
2. **Replicación de páginas read‑mostly** (segundo win, el más barato en CPU): el estado `Shared`+copyset ya existe; **falta la política proactiva** de replicar y detectar read‑mostly → convierte lectura recurrente en **cero mensajes**. (ADR‑007 lo difería a Fase 2; **adelantarlo**.)
3. **Batching/coalescing de invalidaciones** — **fuera del `anchorLock` crítico** (si se serializa dentro, alarga el lock y *sube* la cola p99).
4. **Forwarding del manager** para 1‑RTT cuando `anchor≠owner` (hoy 2 RTT). El fast‑path 1‑RTT del dueño (`TryRead/TryWrite/TryRMWAdd`) **ya existe**.
5. **twin/diff sub‑página** contra false‑sharing (el detector ya existe; falta el *diff*). Bajo x86‑TSO sin API acquire/release, solo twin/diff como optimización de transporte es legítimo (no multi‑writer/LRC).
6. **Super‑páginas/regiones + prefetch** — doble filo (más false‑sharing); solo con (5).

## 5. Verdades incómodas (de la crítica adversarial, aceptadas)
- **Latencia y coherencia NO son ortogonales:** la ruta de escritura serializa bajo `anchorLock` con E/S de red **sostenida bajo el lock**. Afinar el cable no paraleliza ese punto de contención → minimizar el trabajo bajo el lock.
- **Sin multi‑writer**, toda página write‑shared es single‑writer forzado: cada alternancia de escritor es un *handoff completo*, y la migración puede inducir **ownership ping‑pong** (el `cooldown=3` mitiga, no elimina).
- **Cola de TCP:** una sola pérdida dispara fast‑retransmit (varios RTT) o RTO mínimo de Linux (~200 ms). Hay que **reportar p99/p999/máx**, no solo p50, y declarar la política ante pérdida.
- **CPU:** busy‑poll (AF_XDP) quema 1 core/nodo (−16 % en un nodo de 6c) → **descontarlo** de la CPU agregada ofertada (contradice en parte el many‑to‑one).
- **"NUMA" es un equívoco:** 2 PCs = sistema **distribuido**, no NUMA (no hay fabric de coherencia HW). vNUMA solo *sintetiza* topología; un guest no modificado puede ignorar la afinidad.
- **Seguridad:** las páginas viajan **en claro** por el segmento dedicado; tratar cifrado (relevante multi‑tenant).
- **Cifras optimistas:** el lab es hardware de consumo heterogéneo; p50 ~30–60 µs es *plausible, no garantizado*; ~25–30 µs con busy‑poll es *aspiracional*. **El número real lo da el cable.**

## 6. Plan de implementación (incremental)
- **Fase 0 (HUMANO, 1 día, capex mínimo):** cablear los 2 PCs a un **switch Ethernet barato dedicado**, segregar la red de gestión, afinidad IRQ/RSS. **Sin cable, todo número es ruido del WiFi.** → nueva **US‑003**.
- **Fase 1 (IA, 1–2 días, Go puro, ~70–80 % de la mejora):** TCP afinado (pooling + framing binario + NoDelay + buffers) en `transport.go`. Drop‑in, pasa `-race`.
- **Fase 2 (IA, días):** `SO_BUSY_POLL`, pinning, coalescing off; medir p50/p99/p999/máx contra el Gate 0 revisado.
- **Fase 3 (IA, motor DSM):** replicación read‑mostly, batching fuera del lock, forwarding del manager; validar el handoff existente bajo latencia real.
- **Fase 4 (condicional):** vNUMA al guest (EPT/MMU, riesgo alto), twin/diff, super‑páginas.
- **Fase 5 (opcional, solo si se mide techo de syscall):** AF_XDP zero‑copy como impl extra de `Transport`.

## 7. Gate 0 revisado (RNF‑01 sin RDMA) — ver ADR‑009
Deja de exigir "latencia estilo RDMA". Nuevo go/no‑go a **2 nodos CABLEADOS** (WiFi/VPN overlay **prohibido** para medir RNF‑01):
1. **Correctitud** Ivy/MSI cross‑host bajo concurrencia (ya verificada con `-race`).
2. **Latencia de transporte:** page‑fetch 4 KiB con TCP persistente+binario, referencia **p50 ≤ 60 µs**; reportar **p99/p999/máx** + política ante pérdida.
3. **Viabilidad compuesta (decide):** slowdown medio ≤ 5× **y** un percentil (p99) acotado, medido sobre carga **con contención** (no solo la feliz); hit‑rate sostenido **≥ 99.2 %** (T_remoto=50 µs).
4. **Coste CPU:** descontar el core de busy‑poll de la CPU ofertada.
5. **Honestidad de carga:** cargas write‑shared de grano fino quedan **fuera de alcance** sin RDMA.

Si no se cumplen (1)+(3) con una carga objetivo realista → reevaluar (Tipo I, licenciar IP, o exigir RDMA) **antes** de invertir en el resto.
