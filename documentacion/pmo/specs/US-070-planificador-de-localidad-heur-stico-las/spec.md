# spec.md — US-070: Planificador de localidad heurístico (LaS / lado-hipervisor)

> **Feature:** `US-070-planificador-de-localidad-heur-stico-las` · **Épica:** E7 Localidad · **Prioridad:** MUST · **SP:** 5
> **Estado:** `PROPOSED` — se aprueba (P7) al comprometer su sprint, **tras superar el Gate 0**.
> **Trazabilidad:** RF-09, RNF-03 · backlog `US`=US-070 · `documentacion/pmo/01_requirements/epics/`
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO se redacta en `plan.md` al planificar el sprint.

## 1. Contexto de negocio (BRS — ISO 29148)
Planificador de localidad heurístico. Forma parte del PoC funcional de ION Server (criterios C1-C3) y deriva de la arquitectura aprobada (`documentacion/arquitectura/00_Arquitectura_ION_Server.md`).

## 2. User scenario (StRS)
Como sistema quiero reducir accesos remotos con una heurística determinista (RF-09, RNF-03).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado una carga con localidad, Cuando se activa el planificador, Entonces la tasa de localidad (ion_dsm_access_total) mejora de forma medible (A/B).

## 4. Functional requirements
- **FR-001** — El sistema debe reducir accesos remotos con planificación consciente de localidad (RF-09).
- **FR-002** — El sistema debe hacer la localidad medible y optimizable (RNF-03).

## 5. Edge cases
- Concurrencia cross-nodo sobre el mismo recurso (ping-pong / contención).
- Degradación del transporte a TCP/Soft-RoCE (correctitud sí, RNF-01 no).
- Fallo o reinicio de un nodo participante durante la operación (ver risk_register.yaml).

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Eficiencia de desempeño: latencia/throughput dentro de los presupuestos (RNF-01/02).
2. Trazabilidad verificada a RF-09, RNF-03 y criterios de aceptación automatizados.
3. Cumple el DoD (documentacion/pmo/03_development/definition_of_done.yaml) con evidencia ISO.

> Los umbrales numéricos concretos (p99, % localidad, cobertura) se fijan en `plan.md`/`test_strategy.yaml` por carga objetivo; aquí se fija QUÉ atributo se mide.

## 7. Key entities
Ver el modelo conceptual de la arquitectura; las entidades relevantes a esta feature se detallan en `plan.md`.

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-09, RNF-03 | ✅ |
| ¿Respeta el piso x86-TSO si toca memoria? | ADR-003 | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (estado → ACCEPTED con revisor).
- **ISO 25010:** §6 atributos medibles (performance_efficiency).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).


### Aprobación (P7)
- [x] **Product Owner — ACCEPTED 2026-06-29** (al comprometer el Sprint 4). Lógica ya implementada y SW_VALIDATED (`dataplane/dsm/locality`, `-race`); el Sprint 4 la formaliza a DONE con la demostración A/B de mejora de localidad.
