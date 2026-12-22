# spec.md — US-021: Fallback TCP / Soft-RoCE para bootstrap y desarrollo

> **Feature:** `US-021-fallback-tcp-soft-roce-para-bootstrap-y-` · **Épica:** E2 RDMA · **Prioridad:** MUST · **SP:** 3
> **Estado:** `PROPOSED` — se aprueba (P7) al comprometer su sprint, **tras superar el Gate 0**.
> **Trazabilidad:** RF-13 · backlog `US`=US-021 · `documentacion/pmo/01_requirements/epics/`
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO se redacta en `plan.md` al planificar el sprint.

## 1. Contexto de negocio (BRS — ISO 29148)
Fallback de transporte para desarrollo y bootstrap. Forma parte del PoC funcional de ION Server (criterios C1-C3) y deriva de la arquitectura aprobada (`documentacion/arquitectura/00_Arquitectura_ION_Server.md`).

## 2. User scenario (StRS)
Como desarrollador quiero un transporte de respaldo para iterar sin HW RDMA, sabiendo que no sirve para medir RNF-01.

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado un entorno sin NIC RDMA, Cuando se usa Soft-RoCE/TCP, Entonces la DSM funciona para pruebas de correctitud (no de rendimiento).

## 4. Functional requirements
- **FR-001** — El sistema debe descubrir nodos, asignar roles y arrancar la VM agregada (RF-13).

## 5. Edge cases
- Concurrencia cross-nodo sobre el mismo recurso (ping-pong / contención).
- Degradación del transporte a TCP/Soft-RoCE (correctitud sí, RNF-01 no).
- Fallo o reinicio de un nodo participante durante la operación (ver risk_register.yaml).

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Mantenibilidad: cobertura de pruebas y diseño clean-room mantenible.
2. Trazabilidad verificada a RF-13 y criterios de aceptación automatizados.
3. Cumple el DoD (documentacion/pmo/03_development/definition_of_done.yaml) con evidencia ISO.

> Los umbrales numéricos concretos (p99, % localidad, cobertura) se fijan en `plan.md`/`test_strategy.yaml` por carga objetivo; aquí se fija QUÉ atributo se mide.

## 7. Key entities
Ver el modelo conceptual de la arquitectura; las entidades relevantes a esta feature se detallan en `plan.md`.

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-13 | ✅ |
| ¿Respeta el piso x86-TSO si toca memoria? | ADR-003 | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (estado → ACCEPTED con revisor).
- **ISO 25010:** §6 atributos medibles (maintainability).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).


### Aprobación (P7)
- [x] **Product Owner — ACCEPTED 2026-06-28** (al comprometer el Sprint 3, con Gate 0 = GO condicional). Nota ADR-009: el TCP afinado dejó de ser "fallback" y es el transporte PRIMARIO del datapath; la versión afinada se implementó en US-001-T1 (`-race` verde). El Sprint 3 lo lleva a DONE bajo DoD. Medición RNF-01 sobre cable pendiente (ACT-S2-01).
