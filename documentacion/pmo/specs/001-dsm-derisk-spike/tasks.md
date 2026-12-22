# tasks.md — 001 DSM De-risk Spike

> Lista comprobable derivada de `plan.md` §3. Cada tarea es pequeña, revisable y aislada. Estas tareas alimentan el `sprint_backlog.json` del Sprint 2 (Gate 0).
> Atribución: la correctitud de bajo nivel la **lidera un humano** (constitution.md P7); la instrumentación/medición puede ser **AI_ASSIST** con revisión humana.

- [ ] **T1 — Transporte TCP afinado (FR-003, ADR-009)** · *AI* (Go puro, drop-in en la interfaz `Transport`)
  - [ ] Conexiones persistentes *pooled* por peer (eliminar el `DialTimeout` efímero por operación)
  - [ ] Framing binario len-prefixed (sin JSON/base64) + `TCP_NODELAY` + `sync.Pool` de buffers
  - [ ] Medir RTT de mensaje pequeño y transferencia de 4 KiB **sobre cable** (p50/p99/p999/máx)
  - [ ] RDMA fuera de alcance (contrato futuro absorbible por la misma interfaz `Transport`)
- [ ] **T2 — Hook EPT violation en TDP MMU (FR-001)** · *HUMAN*
  - [ ] Trazar la ruta `handle_ept_violation → … → kvm_faultin_pfn` en el kernel pinneado
  - [ ] Insertar punto de invocación del cliente DSM antes de resolver GPA→HPA
  - [ ] Mapear permisos EPT R/W/X ↔ estado MSI
- [ ] **T3 — Protocolo Ivy/MSI + directorio (FR-002)** · *HUMAN*
  - [ ] Estados Modified/Shared/Invalid + copyset por página 4 KiB
  - [ ] Directorio centralizado (2 nodos) + mensajes REQ_READ/WRITE/INVALIDATE
  - [ ] Transferencia de propiedad
- [ ] **T4 — Integración hook↔protocolo↔transporte (FR-001/002/003)** · *HUMAN*
  - [ ] Fetch/invalidate remoto disparado por el page-fault
- [ ] **T5 — Semántica RMW / x86-TSO (FR-004)** · *HUMAN*
  - [ ] `lock`-prefixed ⇒ propiedad exclusiva (Modified) antes de completar
  - [ ] Barreras `mfence/lfence/sfence` coherentes
- [ ] **T6 — Suite de coherencia (FR-006)** · *AI_ASSIST → revisión HUMAN*
  - [ ] Contadores atómicos compartidos cross-nodo
  - [ ] Productor-consumidor
  - [ ] Litmus tests de x86-TSO (GATE bloqueante)
- [ ] **T7 — Carga sintética + instrumentación (FR-005)** · *AI_ASSIST*
  - [ ] Carga con % de accesos remotos parametrizable
  - [ ] Medir latencia p50/p99 de página remota y tasa local/remota
- [ ] **T8 — Informe go/no-go (FR-007)** · *HUMAN*
  - [ ] Consolidar evidencia vs RNF-01 y C3-subset
  - [ ] Adjuntar dictamen freedom-to-operate (US-002)
  - [ ] Veredicto firmado: **go / no-go**

**Criterio de cierre de la feature:** T6 verde sobre el **datapath TCP cableado real** (Ethernet convencional, ADR-009) + T8 entregado con veredicto y evidencia (slowdown ≤ 5×, p99/p999/máx, hit-rate ≥ 99.2%).
