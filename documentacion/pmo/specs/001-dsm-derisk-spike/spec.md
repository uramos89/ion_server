# spec.md — 001 DSM De-risk Spike

> **Feature / Branch:** `001-dsm-derisk-spike`
> **Estado:** `ACCEPTED` ✅ — aprobada el 2026-06-25 y **re-aprobada el 2026-06-28** tras **ADR-009** (transporte del datapath sin RDMA, ver §12). Habilita `plan.md` y la ejecución del Sprint 2.
> **Historia maestra:** US-001 · **Prioridad:** MUST · **Story Points:** 13 · **Sprint:** 2 (Gate 0)
> **Trazabilidad:** RF-02, RF-04, RNF-01, RNF-03, RNF-06 (ERS) · `documentacion/arquitectura/00_Arquitectura_ION_Server.md` (ADR-002/003/004; ADR-005 derogado parcialmente por **ADR-009**) · `documentacion/arquitectura/04_Memoria_Remota_sin_RDMA.md` · `documentacion/desarrollo/14_Spike_DSM_PoC_Runbook.md`
>
> **Foco SDD:** este documento describe el **QUÉ** y el **PORQUÉ**. El **CÓMO** vive en `plan.md`.

---

## 1. Contexto de negocio (BRS — ISO/IEC 29148)

El objetivo de negocio de ION Server es agregar N máquinas físicas en una sola VM coherente. El **determinante de viabilidad de todo el producto** es la memoria compartida distribuida (DSM) coherente por red; el prior art (GiantVM) demostró que es su cuello de botella. **Antes de comprometer el presupuesto de implementación, el negocio necesita una respuesta verificable a una sola pregunta:** ¿podemos mantener coherencia correcta (≥ x86-TSO) entre 2 nodos con una latencia de página remota dentro del presupuesto, sobre un kernel/QEMU modernos? Esta feature es el **Gate 0 (go/no-go)** del proyecto.

**Por qué primero:** GiantVM identificó la DSM como cuello de botella *después* de construir el sistema completo. ION invierte el orden para no descubrir la inviabilidad tras gastar el presupuesto.

## 2. Requisitos de stakeholders (StRS — ISO/IEC 29148)

- **Patrocinador / PO:** quiere una decisión go/no-go basada en evidencia, no en opinión.
- **Ingeniería (humano senior de kernel):** quiere validar los hooks del TDP MMU y la correctitud de coherencia.
- **Legal:** requiere que el dictamen *freedom-to-operate* (US-002) acompañe al gate.
- **Restricción de gobierno:** es trabajo de *de-risk*, no de producto; su código vive aislado y no se promete como base del PoC.

## 3. User scenarios (priorizados)

> Cada historia de usuario es **independientemente comprobable**.

- **P1 — Coherencia correcta.** Como ingeniero de sistemas, quiero ejecutar una carga concurrente cross-nodo sobre la DSM para confirmar que no hay corrupción y que se respeta x86-TSO.
- **P2 — Latencia dentro de presupuesto.** Como PO, quiero medir la latencia p99 de fallo de página remota para confirmar que está dentro de RNF-01.
- **P3 — Viabilidad sobre base moderna.** Como arquitecto, quiero confirmar que los hooks del TDP MMU sostienen el protocolo sin una reescritura inviable.

## 4. Acceptance scenarios (Given / When / Then)

- **AS-1 (P1):** Dado que dos nodos con **Ethernet convencional cableado** (ADR-009, sin RDMA) están enlazados y comparten un espacio DSM, Cuando varios hilos en ambos nodos ejecutan operaciones atómicas y productor-consumidor sobre páginas compartidas, Entonces no se observa corrupción y todos los *litmus tests* de x86-TSO pasan.
- **AS-2 (P1):** Dado un `lock cmpxchg` sobre una página compartida, Cuando se ejecuta desde el nodo no-propietario, Entonces la página adquiere estado **Modified exclusivo** antes de completar y el resultado es secuencialmente consistente.
- **AS-3 (P2):** Dado el spike desplegado con el **mismo transporte TCP afinado** corriendo sobre WiFi y sobre **Ethernet cableado** (ADR-009), Cuando se mide la latencia de fallo de página remota bajo carga **con contención** en ambos medios, Entonces el cableado mejora la latencia de forma **transparente** (cable ≥ WiFi, sin cambiar código) y el **número de viabilidad RNF-01 se toma sobre el medio de referencia CABLEADO**: se registra **p50/p99/p999/máx** (referencia p50 ≤ 60 µs) y la **viabilidad compuesta** del Gate 0 se cumple (slowdown medio ≤ 5× y p99 acotado; hit-rate ≥ 99.2%, RNF-03 recalibrado). *(WiFi/VPN overlay no es válido para el número de viabilidad por su latencia ms y jitter, pero el transporte debe funcionar correctamente en él.)*
- **AS-4 (P3):** Dado el kernel LTS objetivo con TDP MMU, Cuando se engancha el cliente DSM en `direct_page_fault`/`kvm_faultin_pfn`, Entonces el protocolo se dispara en cada EPT violation pertinente sin corrupción del MMU.

## 5. Functional requirements

- **FR-001** — El sistema debe interceptar accesos del huésped a páginas no-locales vía **EPT violation** y disparar el cliente DSM antes de resolver GPA→HPA.
- **FR-002** — El sistema debe implementar el protocolo **Ivy/MSI** (Modified/Shared/Invalid + copyset) por página de 4 KiB con transferencia de propiedad e invalidación.
- **FR-003** — El sistema debe transportar peticiones/transferencias por **Ethernet convencional con TCP del kernel afinado** (ADR-009): conexiones persistentes *pooled* por peer, framing binario len-prefixed, `TCP_NODELAY` y `sync.Pool`; modelo two-sided (sin offload remoto).
- **FR-003a (agnóstico al medio)** — El transporte debe funcionar sobre **cualquier medio (cable y/o WiFi) con el mismo binario y sin reconfiguración**, y un medio mejor (cableado) debe **reducir la latencia de forma transparente** (cable ≥ WiFi). Los afinados primarios (pooling, framing binario, `TCP_NODELAY`, `sync.Pool`, timeouts/retransmisión adaptativos al RTT) son **portables a cualquier enlace**; los aceleradores específicos de NIC/medio (AF_XDP, `SO_BUSY_POLL`) son **opcionales, auto-detectados y NUNCA un requisito** de funcionamiento. RDMA queda como **contrato futuro** absorbible por la misma interfaz `Transport`, fuera del alcance/presupuesto de este spike.
- **FR-004** — El sistema debe garantizar consistencia **no más débil que x86-TSO**; una página objeto de RMW (`lock`) debe estar en estado Modified exclusivo antes de completar la operación.
- **FR-005** — El sistema debe **medir y registrar** la latencia de fallo de página remota (p50/p99) y la tasa local/remota bajo una carga sintética con localidad parametrizable.
- **FR-006** — El sistema debe ejecutar una **suite de coherencia** (atómicas, productor-consumidor, litmus x86-TSO) que falle de forma observable ante cualquier corrupción.
- **FR-007** — El spike debe producir un **informe go/no-go** con la evidencia de FR-005 y FR-006 frente a los presupuestos.

## 6. Edge cases

- Acceso concurrente de escritura desde ambos nodos a la **misma página** (ping-pong / false sharing) — debe mantener coherencia aunque el rendimiento se degrade.
- **Pérdida/retransmisión** de un segmento TCP durante una transferencia de propiedad — no debe dejar la página en estado inconsistente; reportar el impacto de cola (fast-retransmit/RTO ~200 ms) en p99/p999/máx y la política ante pérdida.
- `lock cmpxchg` **concurrente** sobre la misma dirección desde ambos nodos — exactamente una operación gana; sin pérdida de actualización.
- **TLB shootdown** que afecta una página residente en el otro nodo — invalidación remota con ACK antes de continuar.
- Medición sobre **WiFi/VPN overlay** en vez de cable — la coherencia sigue correcta pero la latencia **NO es válida para RNF-01**; el Gate 0 exige Ethernet cableado. (Soft-RoCE/verbs solo se conservan como puente de portabilidad a RDMA futuro, no aportan latencia.)

## 7. Success criteria (medibles, agnósticos a tecnología — ISO/IEC 25010)

1. **Correctitud (fiabilidad):** 0 incidencias de corrupción en ≥ 1 hora de *stress* concurrente; 100 % de litmus tests de x86-TSO en verde. *(criterio C3-subset)*
2. **Rendimiento/viabilidad (eficiencia):** sobre Ethernet cableado con TCP afinado (ADR-009), page-fetch 4 KiB con referencia **p50 ≤ 60 µs** reportando **p99/p999/máx**; y **viabilidad compuesta** que decide el Gate 0: **slowdown medio ≤ 5×** y p99 acotado bajo carga **con contención**, con **hit-rate ≥ 99.2%** (RNF-03 recalibrado, T_remoto ≈ 50 µs), medido sobre ≥ 1 M de fallos remotos.
3. **Viabilidad (mantenibilidad):** los hooks del TDP MMU sostienen el protocolo con un esfuerzo de integración estimado **acotado** (sin reescritura del MMU), documentado en el informe.
4. **Decisión:** se entrega un veredicto **go/no-go** firmado, con la evidencia 1-3 y el dictamen legal (US-002).

> Los criterios son agnósticos a tecnología: fijan *qué* medir (corrupción, percentiles, viabilidad), no *cómo* (el transporte concreto —TCP afinado por ADR-009— es decisión de `plan.md`).

## 8. Key entities (modelo conceptual)

- **Página DSM** — unidad de 4 KiB con estado MSI, propietario y *copyset*.
- **Directorio** — mapea página → propietario/copias (centralizado para 2 nodos en el spike).
- **Nodo** — instancia con su EPT local y su capa de transporte (Ethernet/TCP afinado, interfaz `Transport` pluggable).
- **Mensaje DSM** — `REQ_READ` / `REQ_WRITE` / `REQ_INVALIDATE` / transferencia de propiedad.
- **Informe del spike** — métricas + resultado de coherencia + veredicto.

## 9. Fuera de alcance (explícito)

vCPU agregada completa, I/O forwarding, consola, tolerancia a fallos, granularidad sub-página, ML, >2 nodos. (Eso es PoC/Fase 1, no el gate.)

## 10. Verificación (CoVe-RAG) — anti-alucinación

Preguntas de verificación respondidas **solo** con `constitution.md` y el ERS/arquitectura:

| Pregunta de verificación | Respuesta (fuente) | OK |
|---|---|---|
| ¿El piso de consistencia es correcto? | Sí: ≥ x86-TSO es mandato de ADR-003 (SO no modificado, RF-15). | ✅ |
| ¿La interceptación por EPT está alineada con la arquitectura? | Sí: RF-04 + ADR-004; hooks TDP MMU en `03_Investigacion_Complementaria.md` §B. | ✅ |
| ¿El presupuesto de latencia existe? | Sí: RNF-01 (RAM ~100 ns vs remoto ~µs). | ✅ |
| ¿Es legítimo aislar el código del spike? | Sí: constitution.md §2 (gate-driven; de-risk no es producto). | ✅ |
| ¿Hay criterios de calidad medibles (ISO 25010)? | Sí: §7 (fiabilidad, eficiencia, mantenibilidad). | ✅ |

## 11. Mapa ISO de esta feature

| Norma | Control en esta spec |
|---|---|
| ISO 9001 | Esta spec es el registro de requisitos de diseño; pasa a ACCEPTED con revisor humano. |
| ISO 25010 | §7 define fiabilidad, eficiencia y mantenibilidad medibles. |
| ISO 29148 | §1-§2 separan BRS/StRS de los requisitos técnicos (§5). |
| ISO 27001 | N/A en el spike (sin datos sensibles); el cifrado inter-nodo se evalúa en US-121. |

---

### 12. Aprobación (P7)
- [x] **Product Owner** — aprobada el **2026-06-25**. Registrada por `agente Scrum` en nombre del PO (`desarrollo.ia@sistemascontino.com.mx`) a solicitud explícita del usuario.
- [x] **Product Owner** — **re-aprobada el 2026-06-28** tras **ADR-009** (transporte del datapath sin RDMA → Ethernet convencional con TCP afinado). Cambios normativos: FR-003, AS-1, AS-3, edge cases, success criteria §7.2 y key entities §8. Habilita codificar US-001-T1/US-003-T3 sin violar P4 (el código se deriva ahora de una spec coherente con el ADR vigente). Cierra la acción retro **ACT-05**.
- [ ] Ingeniero senior de kernel (humano): _______________  Fecha: _______  *(confirmación técnica pendiente; recomendada antes de iniciar T2/T5 de bajo nivel)*

> **Nota de trazabilidad (honestidad):** ambas aprobaciones se registran a petición del usuario (PO) para desbloquear el Sprint 2. La confirmación técnica del ingeniero de kernel queda pendiente como segundo control y **no** habilita por sí sola escribir código de datapath de bajo nivel sin esa revisión (constitution.md P7/P8).
