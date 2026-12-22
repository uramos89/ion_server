# ION Server — Estado Actual (reconciliación gobierno ↔ realidad)

> Documento de verdad sobre **dónde estamos**, honesto respecto al plan gate-driven.
> Se generó porque el desarrollo en software adelantó al gobierno (ver §3).

## 1. Sprint y gate

- **Plan documentado:** Sprint 1 (fundación) → Sprint 2 = **Gate 0** (go/no-go de la DSM) → (condicional) Fase PoC.
- **Realidad (2026-06-28):** **Gate 0 = GO CONDICIONAL** (decisión del PO; ver `pmo/07_meetings/sprint_02/retro_actions.json`). Estamos en el **Sprint 3 (PoC)**. El Gate 0 tiene dos mitades:
  - **Correctitud (≥ x86-TSO, criterio C3):** ✅ **validada en software** con `-race` y **CROSS-HOST entre 2 máquinas reales**.
  - **Latencia/viabilidad (RNF-01, recalibrado por ADR-009):** 🟡 **condición abierta** — el datapath ya **NO usa RDMA** (ADR-009: Ethernet/TCP afinado); el número del gate se mide sobre **Ethernet CABLEADO** (slowdown ≤ 5×, p99/p999/máx, hit-rate ≥ 99.2 %), pendiente del cable (ACT-S2-01). Medido hasta ahora: transporte loopback p50 22 µs; cross-host node1↔104 por VPN overlay p50 3.4 ms (no válido para el gate, pero el transporte funciona).
- **Sprint 1 (cerrado parcial):** US-004 ✅; US-003 🟡 (reescrita por ADR-009: Ethernet cableado, falta cablear el switch); US-002 (dictamen *freedom-to-operate*) ⛔; confirmación del ingeniero de kernel ⛔.

## 2. Qué se construyó (software) vs. el plan

El plan reservaba estas historias como **condicionales post-Gate-0**. Se implementó su **lógica en software** (de-risk de correctitud) **antes** del gate:

| Historia | Plan | Realidad (software, en `main`, `-race`) |
|---|---|---|
| US-011 (Ivy/MSI write-invalidate) | post-gate | ✅ implementado (`dataplane/dsm`) |
| US-012 (migración/transferencia de propiedad) | post-gate | ✅ implementado (handoff atómico Ivy) |
| US-010 (intercepción de accesos, EPT) | post-gate (kernel) | 🟡 **análogo en espacio de usuario** vía `userfaultfd` (`dataplane/uffd`); el hook EPT en kernel sigue pendiente |
| Memoria compartida coherente de páginas-byte | (nuevo) | ✅ `dataplane/bytedsm` + `uffd`: **memoria coherente cross-host verificada** (node1 lee `mem[0]` y ve las escrituras de node0, transparente). Escritura transparente (WP) y latencia RDMA: pendientes |
| US-020/US-021 (transporte RDMA / fallback) | post-gate | ✅ RDMA verbs (`transport/rdma.go`, `-tags rdma`) + TCP/Mem |
| US-070 (planificador de localidad LaS) | post-gate | ✅ implementado |
| US-080 (hooks drain/evict, salud) | post-gate | 🟡 parcial (telemetría/auditoría en plano de control) |
| US-090/091/100 (agente/backend/exporter) | post-gate (stream IA) | ✅ implementado (PoC) |

> **Nota de proceso (honesta):** esto se hizo **fuera del orden gate-driven**. La justificación es que valida la *correctitud* (lo que el Gate 0 permite explícitamente en software) y reduce riesgo; la *decisión de viabilidad* sigue dependiendo de la **latencia real**, que no se ha medido. No sustituye al Gate 0.

## 3. Por qué existe este documento

La documentación **técnica** (README, 11, 12, 18) se mantuvo coherente con el código. La capa de **gobierno** (backlog, sprints, release plan) quedó **desfasada**: marcaba historias como `PENDING` que ya están implementadas en software. Este doc + la actualización de estados en `product_backlog.json` reconcilian ambas vistas.

## 4. Qué sigue

1. **Software:** integrar el datapath (DSM/uffd) con el control-plane para poblar las métricas reales; prototipo `kmod` con hooks EPT en VM anidada → QEMU-KVM.
2. **Hardware (bloqueante del número del Gate 0):** cablear los 2 nodos a un switch Ethernet (US-003-T1) — por ADR-009 ya **NO** se requieren NICs RDMA. Medir p50/p99/p999/máx + hit-rate sobre cable.
3. **Humano:** dictamen *freedom-to-operate* (US-002); **code review (P8)** de las historias del Sprint 3; review de seguridad del RBAC.

**Veredicto:** correctitud de la DSM fuertemente reducida (validada en SW + cross-host real); viabilidad de *latencia* recalibrada por ADR-009 (Ethernet, no RDMA) y **condicionada al cable**.

## 5. Actualización 2026-06-28 (ADR-009 + Gate 0 condicional + Sprint 3)

- **ADR-009 (ACCEPTED):** el datapath usa **Ethernet convencional con TCP afinado** (pool persistente + framing binario + `TCP_NODELAY` + `sync.Pool`), **sin RDMA**. RDMA = contrato futuro. Spec 001 realineada y re-ACCEPTED. Transporte **agnóstico al medio** (FR-003a): mismo binario sobre WiFi/cable; cable mejora transparente.
- **Gate 0 = GO condicional** (PO): se abrió el Sprint 3 (PoC). Condición abierta: número RNF-01 sobre cable.
- **Sprint 3 (control-plane a DoD), todo `-race` verde en Linux real:**
  - US-090 agente (cobertura 100% Win / 85.5% Linux), US-100 exporter (100%), US-021 transporte (90.5%), US-091 backend (91.5%, endurecido), US-120 **slice RBAC** (roles viewer/operator/admin vía JWT, mutaciones ≥ operator, sujeto en auditoría).
  - **Demo en 2 nodos reales:** agentes en lab-node-0 (12c) e lab-node-1 (6c) reportando hardware real + catálogo `ion_*`.
- **Revisión adversarial (workflow):** cerrados los 2 hallazgos — fuga de contexto SSE, MaxBytesReader, cap de auditoría, fail-closed sin token; y métricas `ion_rdma_*` → `ion_transport_*` (ADR-009). Pendiente (flagueado): OIDC real (RS256/JWKS) + TLS (resto de US-120).
- **Pendiente DONE Sprint 3:** code review humano (P8). **Pendiente número Gate 0:** cable (US-003-T1).
