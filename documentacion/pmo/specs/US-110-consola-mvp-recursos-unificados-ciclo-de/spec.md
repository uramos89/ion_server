# spec.md — US-110: Consola MVP: recursos unificados + ciclo de vida del huésped

> **Feature:** `US-110-consola-mvp-recursos-unificados-ciclo-de` · **Épica:** E11 Consola · **Prioridad:** MUST · **SP:** 8
> **Estado:** `PROPOSED` — se aprueba (P7) al comprometer su sprint, **tras superar el Gate 0**.
> **Trazabilidad:** RF-20, RF-21, RF-23 · backlog `US`=US-110 · `documentacion/pmo/01_requirements/epics/`
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO se redacta en `plan.md` al planificar el sprint.

## 1. Contexto de negocio (BRS — ISO 29148)
Consola MVP: recursos unificados + ciclo de vida. Forma parte del PoC funcional de ION Server (criterios C1-C3) y deriva de la arquitectura aprobada (`documentacion/arquitectura/00_Arquitectura_ION_Server.md`).

## 2. User scenario (StRS)
Como operador quiero componer la VM, arrancar el huésped y ver recursos unificados desde la consola (RF-20, RF-21, RF-23).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado el plano de control activo, Cuando opero desde la consola, Entonces compongo la máquina, arranco el huésped y veo recursos unificados en tiempo real sin CLI por nodo (criterio C7).

## 4. Functional requirements
- **FR-001** — El sistema debe proveer una consola web de administración única (RF-20).
- **FR-002** — El sistema debe visualizar los recursos unificados en tiempo real (RF-21).
- **FR-003** — El sistema debe controlar el ciclo de vida del huésped (RF-23).

## 5. Edge cases
- Concurrencia cross-nodo sobre el mismo recurso (ping-pong / contención).
- Degradación del transporte a TCP estándar sobre Ethernet (ADR-009: sin RDMA/Soft-RoCE): correctitud sí, RNF-01 solo sobre cable.
- Fallo o reinicio de un nodo participante durante la operación (ver risk_register.yaml).

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Adecuación funcional: el comportamiento cumple los escenarios de aceptación.
2. Usabilidad: el operador completa el flujo sin CLI por nodo.
3. Trazabilidad verificada a RF-20, RF-21, RF-23 y criterios de aceptación automatizados.

> Los umbrales numéricos concretos (p99, % localidad, cobertura) se fijan en `plan.md`/`test_strategy.yaml` por carga objetivo; aquí se fija QUÉ atributo se mide.

## 7. Key entities
Ver el modelo conceptual de la arquitectura; las entidades relevantes a esta feature se detallan en `plan.md`.

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-20, RF-21, RF-23 | ✅ |
| ¿Respeta el piso x86-TSO si toca memoria? | ADR-003 | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (estado → ACCEPTED con revisor).
- **ISO 25010:** §6 atributos medibles (functional_suitability, usability).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).


### Aprobación (P7)
- [x] **Product Owner — ACCEPTED 2026-06-28** (añadida al Sprint 3, modo autónomo). MVP implementado: `codigo/console` (UI vanilla embebida + reverse-proxy al backend) + `cmd/console`. Verificado end-to-end EN VIVO (lab-node-0): índice servido, proxy reenvía Authorization, RBAC de punta a punta (sin token 401, viewer 403 en mutación, operator 200); cobertura paquete 93.3%, `-race` verde. Pendiente DONE: code review humano (P8). Fuera del MVP (US-111/112): topología/heatmap, OIDC login.
