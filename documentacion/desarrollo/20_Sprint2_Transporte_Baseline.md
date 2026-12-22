# Sprint 2 (Gate 0) — Arranque sobre WiFi: transporte afinado + baseline

> **Fecha:** 2026-06-28 · **Story:** US-001 (T1 transporte, T7 instrumentación) · **Decisión PO:** arrancar Sprint 2 sobre WiFi para el alcance implementable (ADR-009/FR-003a).
> **Estado del Gate 0:** ABIERTO, NO cerrable sobre WiFi (el número de viabilidad RNF-01 se mide sobre cable).

## 1. Qué se entregó (US-001-T1 / T7)

- **Transporte TCP afinado y agnóstico al medio** (`codigo/dataplane/dsm/transport/transport.go`):
  - Conexiones **persistentes pooled** por peer (elimina el `DialTimeout` + slow-start por operación).
  - **Framing binario len-prefixed** (sustituye JSON+base64; quita ~33% de inflación de la página de 4 KiB y presión de GC).
  - `TCP_NODELAY` + `sync.Pool` de buffers + `bufio` de lectura.
  - **Retry-once** ante conexión pooled en mal estado (reaped por idle del peer).
  - Timeouts generosos (10 s I/O): válidos para WiFi (RTT alto/variable) **y** cable, sin reconfiguración (FR-003a).
- **Harness de medición** (`codigo/cmd/dsm-latency`): modo `-listen` (servidor) / `-peer` (cliente), reporta **p50/p90/p99/p999/min/max/avg + throughput** del page-fetch.
- **Tests** (`transport_test.go`): round-trip binario con página 4 KiB, mensajes sin Data, concurrencia (32×50), codec en aislamiento (límites int64), y `Mem`.

## 2. Verificación

| Check | Dónde | Resultado |
|---|---|---|
| `gofmt -l` | Windows | limpio |
| `go build ./...` + `go vet` | Windows | exit 0 |
| `go test ./dataplane/dsm/...` | Windows | ok |
| **`go test -race ./dataplane/dsm/...`** | **lab-node-0 (Linux real, go 1.24.4)** | **ok** (transporte incluido) |
| build `dsm-latency` | lab-node-0 + Windows | ok |

## 3. Baseline medido — loopback en lab-node-0 (suelo de software del transporte)

50 000 page-fetch de 4 KiB, 3 000 de calentamiento, sobre `127.0.0.1` (sin red):

| Métrica | Valor |
|---|---|
| p50 | **22.3 µs** |
| p90 | 31.8 µs |
| p99 | **45.0 µs** |
| p99.9 | 99.4 µs |
| min | 18.8 µs |
| max | 237.9 µs |
| avg | 24.3 µs |
| throughput | ~41 000 fetch/s |

**Interpretación:** es el **coste del transporte en sí** (pooling + framing binario + copia de la página), aislado de la red, en hardware de consumo. Está **por debajo de la referencia p50 ≤ 60 µs** *antes* de sumar el RTT del medio. Sobre cable, sumando el RTT del enlace (~decenas de µs), un p50 ~40–60 µs es plausible y consistente con la estimación de ADR-009. **NO es el número del Gate 0** (eso exige cable y carga con contención).

## 4. Cross-node WiFi — BLOQUEADO (honestidad)

No fue posible medir un page-fetch real entre los 2 nodos:

- **lab-node-0 (lab-node-0):** en la red inalámbrica del laboratorio (`192.0.2.12`), operativo.
- **node1 (lab-node-1):** **ya no está en la red inalámbrica del laboratorio** — se movió a otra red (`192.0.2.11`) y solo es alcanzable por **VPN overlay** (overlay WireGuard: ~9 ms directo / ~74 ms vía DERP), con el enlace **inestable** (la sincronización de código se cortó con *connection reset* y luego *timeout*). Se suma la inestabilidad eléctrica conocida de ese equipo.

Por tanto **no hay un par WiFi-LAN disponible**. El número WiFi-LAN queda pendiente de que un segundo equipo vuelva a la red inalámbrica del laboratorio (o, mejor, del cableado de US-003-T1).

### 4b. Cross-host SÍ probado sobre overlay (VPN overlay / túnel) — los 2 nodos reales

Para validar el transporte máquina-a-máquina (no solo loopback), se midió sobre los enlaces overlay disponibles, 500 page-fetch de 4 KiB:

| Escenario | Camino (RTT) | p50 | p99 | p99.9 | avg | throughput |
|---|---|---|---|---|---|---|
| **node1 ↔ lab-node-0** | **VPN overlay directo (~5 ms)** | **3.44 ms** | 7.68 ms | 9.01 ms | 3.70 ms | 270 fetch/s |
| este PC dev ↔ lab-node-0 | túnel WireGuard casero (~16 ms) | 18.1 ms | 38.0 ms | 91.3 ms | 19.4 ms | 51 fetch/s |

**Interpretación (descomposición limpia):** el transporte cuesta ~22 µs (§3); el resto es **puramente el medio**. El mejor cross-host real (los 2 nodos del lab por VPN overlay directo) da **p50 3.44 ms** — ~150× el suelo del transporte y ~57× la referencia de 60 µs de cable. Prueba que el transporte afinado (pooling + framing binario + retry-once) funciona entre dos máquinas físicas. **VPN overlay NO es válido para el Gate 0 / RNF-01** (es un overlay WireGuard cifrado entre redes distintas; el spec exige Ethernet cableado). Confirma la tesis de ADR-009: la latencia la domina el medio, no el transporte → el win está en reducir la FRECUENCIA de accesos remotos. *(Nota: 3.44 ms por VPN overlay directo ya está en el rango de una WiFi-LAN real ~1-5 ms, útil como proxy aproximado mientras llega el cable.)*

## 5. Lectura honesta: loopback ≠ WiFi ≠ cable

- **Loopback** (medido): suelo del transporte, sin red.
- **WiFi-LAN** (no disponible): añadiría RTT ms-escala con jitter → **no cumple RNF-01** (es la razón de ADR-009 de exigir cable para el gate).
- **Cable** (pendiente, US-003-T1): el medio de referencia del Gate 0.

El **mismo binario** produjo el baseline y correría sobre WiFi/cable sin cambios (FR-003a): cablear será una mejora **transparente**.

## 6. Siguiente paso

1. **HUMANO:** devolver node1 a la red inalámbrica del laboratorio (o cablear ambos a un switch, US-003-T1) y estabilizar su energía (ACT-04, UPS).
2. Repetir `dsm-latency` cross-node (server en un nodo, client en el otro) para el baseline WiFi-LAN y, con cable, el número candidato del Gate 0.
3. Continuar US-001-T6 (suite de coherencia cross-host) y la instrumentación de tasa local/remota (ya existe la base en el DSM).
