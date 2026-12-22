# Sprint 2 — Sprint Goal (GATE 0)

**Decidir la viabilidad del proyecto.**

Ejecutar el spike de de-risk de la DSM (US-001, spec `001-dsm-derisk-spike` **ACCEPTED**) y producir un veredicto **go/no-go** con evidencia: coherencia correcta (≥ x86-TSO) y un criterio de **viabilidad por slowdown amortizado** (ADR-009: datapath sobre **Ethernet convencional cableado**, TCP afinado, **sin RDMA**), a 2 nodos. Medición obligatoria sobre cable (WiFi prohibido).

- **Tipo:** gate · **Duración:** 1 semana (2026-07-06 → 2026-07-10) · **Compromiso:** 13 SP
- **Depende de:** Sprint 1 (lab, versiones, dictamen) completado.
- **Tareas:** T1-T8 (ver `sprint_backlog.json`).
- **No-objetivo:** vCPU completa, I/O, consola, FT, sub-página, ML, >2 nodos.

## Criterios del Gate 0 (revisados por ADR-009 — sin RDMA)
1. Coherencia C3-subset en verde (litmus x86-TSO, 0 corrupción), sobre el datapath real.
2. **Medición sobre Ethernet CABLEADO** (WiFi/VPN overlay prohibido para RNF-01).
3. Latencia de transporte: page-fetch 4 KiB con TCP afinado, referencia p50 ≤ 60 µs; reportar **p99/p999/máx** + política ante pérdida.
4. **Viabilidad compuesta (decide):** slowdown medio ≤ 5× **y** p99 acotado, con contención; hit-rate ≥ 99.2 % (RNF-03 recalibrado, T_remoto≈50 µs).
5. Coste CPU del datapath descontado de la CPU agregada ofertada.
6. Honestidad de alcance: write-shared de grano fino queda **fuera de alcance**.
7. Dictamen freedom-to-operate (US-002) sin bloqueo.

**go** → planificar Fase PoC. **no-go** → reevaluar (Tipo I, licenciar IP, redefinir cargas) con la evidencia en mano.
