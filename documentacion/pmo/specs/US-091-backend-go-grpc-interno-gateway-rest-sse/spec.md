# spec.md — US-091: Backend (Go): gRPC interno + gateway REST/SSE

> **Feature:** `US-091-backend-go-grpc-interno-gateway-rest-sse` · **Épica:** E9 ControlPlane · **Prioridad:** MUST · **SP:** 5
> **Estado:** `PROPOSED` — se aprueba (P7) al comprometer su sprint, **tras superar el Gate 0**.
> **Trazabilidad:** RF-28 · backlog `US`=US-091 · `documentacion/pmo/01_requirements/epics/`
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO se redacta en `plan.md` al planificar el sprint.

## 1. Contexto de negocio (BRS — ISO 29148)
Backend del plano de control (gRPC/REST/SSE). Forma parte del PoC funcional de ION Server (criterios C1-C3) y deriva de la arquitectura aprobada (`documentacion/arquitectura/00_Arquitectura_ION_Server.md`).

## 2. User scenario (StRS)
Como consola quiero una API estable hacia el backend (RF-28).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado la consola, Cuando llama a la API REST/SSE, Entonces el backend traduce a gRPC hacia los agentes y responde según los contratos de 12_Contratos_de_API.

## 4. Functional requirements
- **FR-001** — El sistema debe exponer una API estable del plano de control (RF-28).

## 5. Edge cases
- Concurrencia cross-nodo sobre el mismo recurso (ping-pong / contención).
- Degradación del transporte a TCP estándar sobre Ethernet (ADR-009: el datapath ya es Ethernet/TCP, sin RDMA/Soft-RoCE): correctitud sí, RNF-01 (latencia) solo sobre cable.
- Fallo o reinicio de un nodo participante durante la operación (ver risk_register.yaml).

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Mantenibilidad: cobertura de pruebas y diseño clean-room mantenible.
2. Seguridad: control de acceso, cifrado y auditoría donde aplique (ISO 27001).
3. Trazabilidad verificada a RF-28 y criterios de aceptación automatizados.

> Los umbrales numéricos concretos (p99, % localidad, cobertura) se fijan en `plan.md`/`test_strategy.yaml` por carga objetivo; aquí se fija QUÉ atributo se mide.

## 7. Key entities
Ver el modelo conceptual de la arquitectura; las entidades relevantes a esta feature se detallan en `plan.md`.

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-28 | ✅ |
| ¿Respeta el piso x86-TSO si toca memoria? | ADR-003 | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (estado → ACCEPTED con revisor).
- **ISO 25010:** §6 atributos medibles (maintainability, security).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).
- **ISO 27001:** controles de seguridad aplicables (ver plan.md).

### Aprobación (P7)
- [x] **Product Owner — ACCEPTED 2026-06-28** (añadida al Sprint 3 por decisión del PO, con Gate 0 = GO condicional). El backend está implementado y endurecido (cobertura 91.3%, `-race` verde en Linux real); el Sprint 3 lo lleva a DONE bajo DoD. Pendiente para producción (fuera de US-091): RBAC por roles/claims OIDC → US-120.
