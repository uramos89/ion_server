# spec.md — US-120: OIDC + RBAC + TLS + audit logging (consola)

> **Feature:** `US-120-oidc-rbac-tls-audit-logging-consola` · **Épica:** E12 Seguridad · **Prioridad:** MUST · **SP:** 5
> **Estado:** `PROPOSED` — se aprueba (P7) al comprometer su sprint, **tras superar el Gate 0**.
> **Trazabilidad:** RF-27 · backlog `US`=US-120 · `documentacion/pmo/01_requirements/epics/`
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO se redacta en `plan.md` al planificar el sprint.

## 1. Contexto de negocio (BRS — ISO 29148)
OIDC/RBAC/TLS/auditoría en la consola (ISO 27001). Forma parte del PoC funcional de ION Server (criterios C1-C3) y deriva de la arquitectura aprobada (`documentacion/arquitectura/00_Arquitectura_ION_Server.md`).

## 2. User scenario (StRS)
Como organización quiero autenticación/autorización y auditoría en la consola (RF-27, ISO 27001).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado un usuario, Cuando ejecuta una acción de control, Entonces se exige JWT OIDC válido, se autoriza por rol (RBAC) y se registra en auditoría con audit_id.

## 4. Functional requirements
- **FR-001** — El sistema debe asegurar la consola (RBAC/TLS/auditoría) (RF-27).

## 5. Edge cases
- Concurrencia cross-nodo sobre el mismo recurso (ping-pong / contención).
- Degradación del transporte a TCP estándar sobre Ethernet (ADR-009: sin RDMA/Soft-RoCE): correctitud sí, RNF-01 solo sobre cable.
- Fallo o reinicio de un nodo participante durante la operación (ver risk_register.yaml).

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Seguridad: control de acceso, cifrado y auditoría donde aplique (ISO 27001).
2. Trazabilidad verificada a RF-27 y criterios de aceptación automatizados.
3. Cumple el DoD (documentacion/pmo/03_development/definition_of_done.yaml) con evidencia ISO.

> Los umbrales numéricos concretos (p99, % localidad, cobertura) se fijan en `plan.md`/`test_strategy.yaml` por carga objetivo; aquí se fija QUÉ atributo se mide.

## 7. Key entities
Ver el modelo conceptual de la arquitectura; las entidades relevantes a esta feature se detallan en `plan.md`.

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-27 | ✅ |
| ¿Respeta el piso x86-TSO si toca memoria? | ADR-003 | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (estado → ACCEPTED con revisor).
- **ISO 25010:** §6 atributos medibles (security).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).
- **ISO 27001:** controles de seguridad aplicables (ver plan.md).

### Aprobación (P7)
- [x] **Product Owner — ACCEPTED (parcial) 2026-06-28** para el slice **RBAC por roles** (decisión del PO; cierra el hallazgo de la revisión adversarial del Sprint 3). Implementado: autorización por claims de rol (viewer/operator/admin) vía JWT **HS256** en el backend, mutaciones exigen ≥ operator, sujeto registrado en auditoría; tests de autz (viewer no muta → 403, operator sí → 200, rechazos 401); `-race` verde, cobertura backend 91.5%.
- [ ] **Pendiente del resto de US-120** (no en este slice): **OIDC real** (RS256 + JWKS/discovery del IdP, reemplaza HS256), **TLS** del canal consola↔backend, y auditoría durable. Quedan para cuando se planifique US-120 completo.
- [ ] Ingeniero senior de kernel / seguridad (humano): _______________ *(revisión de seguridad recomendada antes de producción)*
