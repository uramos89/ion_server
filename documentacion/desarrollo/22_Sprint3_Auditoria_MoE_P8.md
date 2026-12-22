# Sprint 3 — Auditoría de cumplimiento MoE (cierre del gate P8 de code-review)

> **Fecha:** 2026-06-28 · **Autorizado por:** Product Owner (sustituye la revisión humana P8 del Sprint 3 por una auditoría multi-experto).
> **Método:** workflow `wlg2x46ee` — panel **MoE** de 6 expertos especializados en paralelo → *gating*/síntesis → **verificación adversarial** de cada must-fix. 13 agentes, ~866k tokens.

## Veredicto
**GATE P8 = GO (tras aplicar los fixes).** El incremento del Sprint 3 (plano de control: agente, backend+RBAC, exporter, consola, transporte) es de buena calidad; el RBAC/JWT está bien endurecido, la independencia de planos se respeta y la degradación se reporta. Se detectó **1 defecto de seguridad real (XSS)** y varios de robustez/correctitud, todos corregidos.

## Expertos del panel (MoE)
seguridad (RBAC/JWT/proxy/TLS) · concurrencia Go · contrato/API · calidad de tests · gobernanza/ISO/SDD · arquitectura/invariantes.

## must-fix — 6 detectados, verificados adversarialmente
| # | Hallazgo | Sev | Verif. | Acción |
|---|---|---|---|---|
| 1 | **XSS** por `innerHTML` con datos del servidor en la consola (token JWT en localStorage → exfiltrable) | alto | REAL | ✅ corregido: render por `textContent`/`createElement` (`console/web/index.html`) |
| 2 | `transport.peer()` indexa sin límites → **panic** ante nodo no configurado (asimétrico con `Mem.Send`) | medio | REAL | ✅ corregido: devuelve error; +test `TestTCPSendUnconfiguredNode` |
| 3 | Guardas anti-DoS de `readFrame` y retry-once de `Send` **sin tests** (datapath primario) | medio | REAL | ✅ +tests `TestReadFrameGuards`, `TestTCPRetryStalePooledConn` (transport 90.5→95.8%) |
| 4 | `Render()` **muta** el slice del llamante (`sort.Slice` in-place) | bajo | REAL | ✅ corregido: copia defensiva; +test de pureza |
| 5 | Drift del catálogo de telemetría §4 ("17 series no cuadra") | bajo | **FALSO+** | ⏭️ refutado por verificación (el 17 sí cuadra; p99 ya documentado) — sin acción |
| 6 | Etiqueta `INV-1` del chequeo estático (canónicamente **INV-3**); oculta que el INV-1 runtime no está en CI | bajo | REAL | ✅ corregido: Makefile/ci.yml renombrados a INV-3 + nota de que el e2e runtime queda post-Gate-0 |

## should-fix aplicados (correctitud/seguridad)
- **SSE degradación total**: los handlers emitían una vista en cero indistinguible de un clúster sano → ahora `handleStream` emite `event: error` ante degradación total (honra INV-2 en el stream).
- **Retry-once idempotente**: `Send` solo reintenta si el request **no se entregó** (falló la escritura) → evita duplicar mutaciones no idempotentes (at-most-once).
- **JWT `exp` obligatorio**: se rechazan tokens sin expiración (`exp=0`); +test.
- **Comentarios RDMA** (`rdma.go`, `dsm_rdma.go`, Makefile): "ruta de producción, ADR-005" → contrato futuro por ADR-009.
- **`run-poc.sh`**: tokens con expiración de 1 h (no eternos) + *fail-closed* si se usa el secreto de dev con la consola fuera de loopback.

## Deuda diferida (out-of-scope del slice; registrada, NO defectos del incremento)
- **TLS** del canal consola↔backend↔agente (flags `-tls-cert/-tls-key`) → cierre de **US-120 completo**.
- **OIDC real** (RS256 + JWKS, validación `iss`/`aud`) en vez de HS256 mono-emisor → **US-120 completo**.
- **Auth del agente** (mTLS/token) — hoy atado a loopback por `run-poc.sh`; documentar que DEBE quedar en red de gestión.
- **plan.md/tasks.md** de las historias del Sprint 3 y desviaciones de proceso (test-after, over-commitment) → **Sprint Review/Retro**, no este gate técnico.

## Estado final verificado
`gofmt`/`build`/`vet` limpios · `go test -race ./...` **verde** en Linux real (lab-node-0): agente 85.5%, backend 90.1%, exporter 100%, transporte 95.8%, consola 93.3% · gobernanza 22/22.

**Conclusión:** el gate P8 del Sprint 3 queda **cerrado** por esta auditoría (con fixes aplicados y verificados). Las historias US-090/US-100/US-021/US-091/US-110 pasan a DONE; **US-120 = slice RBAC DONE**, el resto (OIDC/TLS) sigue como deuda de US-120 completo.
