# ADR-009 — Transporte del datapath sobre Ethernet convencional (deroga "RDMA obligatorio" de ADR-005)

- **Estado:** ACCEPTED · **Fecha:** 2026-06-28 · **Decisores:** Product Owner (+ pendiente firma ing. kernel)
- **Sustituye parcialmente:** ADR-005 (que fijaba RDMA InfiniBand como obligatorio en la ruta de datos)
- **Trazabilidad:** RNF-01, RNF-03, US-003, US-021, Gate 0; ver `documentacion/arquitectura/04_Memoria_Remota_sin_RDMA.md`

## Contexto
Las NICs RDMA (InfiniBand/RoCE) quedan **fuera de presupuesto y alcance**. ADR-005 las daba por obligatorias por su zero-copy, kernel-bypass y, sobre todo, **CPU-offload remota (one-sided READ)**. El lab disponible son 2 PCs de consumo con NICs Ethernet convencionales (hoy WiFi/VPN overlay). Hay que resolver el acceso a memoria remota coherente sin ese hardware.

## Decisión
1. **El datapath de la DSM usa Ethernet convencional**, no RDMA. La interfaz `Transport` pluggable (ya existente) lo absorbe sin tocar la coherencia Ivy/MSI.
2. **Transporte primario = TCP del kernel AFINADO** (Go puro): conexiones **persistentes pooled** por peer, **framing binario** len-prefixed (sin JSON/base64), `TCP_NODELAY`, `sync.Pool`. Captura ~70–80 % de la mejora alcanzable, drop-in, bajo riesgo. **Agnóstico al medio:** estos afinados son portables a cualquier enlace (cable o WiFi); el mismo binario corre **sin reconfiguración** y el cableado es una mejora de rendimiento **TRANSPARENTE** (cable ≥ WiFi), no un requisito de funcionamiento. Los aceleradores específicos de medio (AF_XDP/busy-poll) son **opcionales y auto-detectados, nunca asumidos**. El número de viabilidad RNF-01 se mide sobre el medio de referencia (cable); WiFi no lo cumple por su latencia ms/jitter, pero debe funcionar.
3. **El "win" de viabilidad está en la ARQUITECTURA, no en el cable:** maximizar el hit-rate de localidad (≥ 99.2 %) — migración de propiedad (ya implementada), **replicación read-mostly proactiva** (adelantar desde Fase 2), batching de invalidaciones fuera del lock, forwarding del manager (1-RTT), twin/diff.
4. **Fast-path de latencia opcional (Fase 2):** AF_XDP zero-copy, **solo** con Ethernet cableado + NIC de driver ZC y techo de syscall **medido**. **DPDK** descartado (busy-poll satura cores en un hipervisor que cede CPU al guest; sin offload remoto). **Soft-RoCE/SoftiWARP** solo como puente de portabilidad a RDMA futuro, **no** aporta latencia.
5. **RDMA por hardware** permanece como **contrato futuro** absorbible por la misma interfaz `Transport` si algún día hay presupuesto/carga que lo exija.

## Consecuencias
- (+) **Capex casi nulo:** reutiliza NICs existentes; basta un switch Ethernet barato (US-003 revisada).
- (+) Cero cambios en el motor de coherencia (probado con `-race`); Go puro, sin C/CGO.
- (−) `T_remoto` ~30–60 µs (TCP afinado) vs ~1–3 µs RDMA → la **viabilidad se acota a cargas particionables con sharing grueso** (ScaleMP/TidalScale); las write-shared de grano fino quedan **fuera de alcance**.
- (−) **Sin CPU-offload remota** (two-sided): el dueño gasta CPU sirviendo páginas; descontar busy-poll de la CPU ofertada.
- (−) **Latencia y coherencia no son ortogonales:** la escritura serializa bajo `anchorLock`; afinar el cable no paraleliza ese punto.
- (−) **Cola de TCP:** una pérdida dispara retransmisión (cientos de ms); el Gate 0 exige p99/p999/máx + política ante pérdida, no solo p50.

## Cumplimiento / cambios que dispara
- **US-003** se reescribe: lab Ethernet **cableado** convencional + red de gestión segregada (sin NICs RDMA ni fabric InfiniBand).
- **Gate 0 / RNF-01** se redefine a *slowdown amortizado con percentiles* medido sobre cable (WiFi prohibido) — ver doc 04 §7.
- **RNF-03** (hit-rate) sube de ~79 % a ≥ 99.2 %.
- **sim.go** `RemoteAccessNs` 2000 (RDMA) → ~30000–50000 (TCP cableado).
- **risk_register**: revisar R-05/R-08 (asumían RDMA); añadir riesgo de cola TCP, ownership-thrashing y CPU del datapath.
