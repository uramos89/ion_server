# plan.md — 001 DSM De-risk Spike

> **El CÓMO.** Se genera **solo cuando `spec.md` está ACCEPTED** por un humano (constitution.md P7).
> Trazable a `spec.md` (FR-001…FR-007) y a `documentacion/arquitectura/03_Investigacion_Complementaria.md` §B (hooks de KVM).

---

## 1. Research (incógnitas técnicas a resolver)

| Incógnita | Enfoque de resolución | Estado |
|---|---|---|
| ¿Dónde insertar el cliente DSM en el TDP MMU del kernel objetivo? | Trazar `handle_ept_violation → kvm_mmu_page_fault → kvm_tdp_page_fault → direct_page_fault → kvm_faultin_pfn` en el kernel pinneado; prototipar el hook. | abierto |
| Sin RDMA (ADR-009), ¿cómo se compensa la pérdida del offload remoto (one-sided READ)? | Solo two-sided (request-reply de Ivy): el dueño gasta CPU sirviendo páginas. La compensación NO es el cable sino reducir la FRECUENCIA de fallos remotos (localidad ≥ 99.2%, replicación read-mostly). | resuelto por ADR-009 |
| ¿El TDP MMU (RCU/locks finos) complica el hook vs el shadow MMU de GiantVM? | *Spike* del hook con TDP habilitado; medir esfuerzo de integración (success criterion 3). | abierto |
| ¿Cómo forzar estado Modified exclusivo en RMW sin romper rendimiento? | Mapear `lock`-prefixed a adquisición de propiedad exclusiva; validar con litmus. | abierto |

> Si una incógnita requiere exploración profunda, usar un agente de investigación especializado (la 2ª ronda ya documentó los hooks en `03` §B; refinar con el kernel exacto).

## 2. Technical stack y decisiones (alineadas con constitution.md y ADRs)

- **Sustrato:** KVM + QEMU en **kernel LTS pinneado** (`codigo/tools/versions.env`), **TDP MMU** (default ≥ 5.15). *(ADR-001/002)*
- **Intercepción:** EPT violation; permisos R/W/X ↔ estado MSI (Invalid=sin permisos; Shared=R/X; Modified=R/W/X). *(ADR-004, FR-001)*
- **Protocolo:** Ivy/MSI write-invalidate por página 4 KiB + directorio centralizado (suficiente a 2 nodos). *(ADR-004, FR-002)*
- **Transporte:** **Ethernet convencional con TCP del kernel afinado** (Go puro): conexiones persistentes *pooled* por peer + framing binario len-prefixed + `TCP_NODELAY` + `sync.Pool`; two-sided (sin offload remoto). RDMA = contrato futuro por la misma interfaz `Transport`. *(ADR-009 deroga el "RDMA obligatorio" de ADR-005; FR-003)*
- **Consistencia:** piso x86-TSO; RMW ⇒ propiedad exclusiva. *(ADR-003, FR-004)*
- **Lenguaje:** C (módulo/kernel-space e instrumentación); arnés de medición con salida textual (P2 — CLI mandate).
- **Restricción clean-room:** prohibido copiar `ivy.c`/`Linux-DSM` de GiantVM; solo referencia conceptual. *(ADR-002)*

### Controles ISO aplicables (constitution.md §3)
- **ISO 9001:** este plan + el informe del spike son registros controlados del proceso de diseño.
- **ISO 25010:** las métricas de §7 de la spec se instrumentan aquí (latencia p99, tasa de localidad, corrupción).
- **ISO 27001:** N/A en el spike (sin datos sensibles); documentado como no-aplicable.

## 3. Task breakdown (hoja de ruta → `tasks.md`)

Descomposición en tareas pequeñas, revisables y aisladas (se materializan en `tasks.md` y en `sprint_backlog.json` de Sprint 2):

1. **T1** — Arnés de transporte **TCP afinado** (ADR-009): pool persistente por peer + framing binario len-prefixed + `TCP_NODELAY` + `sync.Pool`; medir RTT y transferencia de 4 KiB sobre cable (p50/p99/p999/máx). *(FR-003)*
2. **T2** — Hook de EPT violation en el TDP MMU del kernel pinneado. *(FR-001)*
3. **T3** — Máquina de estados Ivy/MSI + directorio centralizado + mensajes. *(FR-002)*
4. **T4** — Acoplar hook (T2) ↔ protocolo (T3) ↔ transporte (T1): fetch/invalidate remoto en el page-fault. *(FR-001/002/003)*
5. **T5** — Semántica RMW: propiedad exclusiva para `lock`; barreras. *(FR-004)*
6. **T6** — Suite de coherencia: atómicas, productor-consumidor, litmus x86-TSO. *(FR-006)*
7. **T7** — Carga sintética con localidad parametrizable + instrumentación de latencia p50/p99 y tasa local/remota. *(FR-005)*
8. **T8** — Informe go/no-go con evidencia frente a RNF-01 y C3-subset. *(FR-007)*

**Orden / dependencias:** T1 ∥ T2 → T3 → T4 → {T5, T7} → T6 → T8.

## 4. Riesgos del plan y mitigación

- **Integración con TDP MMU más costosa de lo previsto** → time-box; si excede, documentar como dato del gate (no fracaso del proyecto).
- **Latencia inválida sobre WiFi/VPN overlay** → medir RNF-01 **solo** sobre Ethernet CABLEADO con TCP afinado (lab, US-003-T1). La cola TCP (retransmisión/RTO) se acota reportando p99/p999/máx + política ante pérdida.
- **Correctitud sutil de x86-TSO** → litmus tests antes de declarar verde (P3 Test-First; gate bloqueante).

## 5. Definition of Done de esta feature (además del DoD global)
- T6 (coherencia) en verde sobre el **datapath TCP cableado real** (Ethernet convencional, ADR-009); T8 entregado con veredicto y evidencia (slowdown ≤ 5×, p99/p999/máx, hit-rate ≥ 99.2%); `spec_fidelity_verified` (implementación = spec).
