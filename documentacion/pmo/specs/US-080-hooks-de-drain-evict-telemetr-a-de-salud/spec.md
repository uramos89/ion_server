# spec.md — US-080: Hooks de drain/evict + telemetría de salud por nodo

> **Feature:** `US-080-hooks-de-drain-evict-telemetr-a-de-salud` · **Épica:** E8 FT · **Prioridad:** MUST · **SP:** 5
> **Estado:** `PROPOSED` — se aprueba (P7) al comprometer su sprint, **tras superar el Gate 0**.
> **Trazabilidad:** RF-17, RF-25 · backlog `US`=US-080 · `documentacion/pmo/01_requirements/epics/`
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO se redacta en `plan.md` al planificar el sprint.

## 1. Contexto de negocio (BRS — ISO 29148)
Hooks de drain/evict + telemetría de salud por nodo. Forma parte del PoC funcional de ION Server (criterios C1-C3) y deriva de la arquitectura aprobada (`documentacion/arquitectura/00_Arquitectura_ION_Server.md`).

## 2. User scenario (StRS)
Como operador quiero telemetría de salud y poder drenar un nodo (RF-17, RF-25).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado un nodo en el clúster, Cuando se consulta su salud, Entonces se exponen MCE/EDAC, SMART y térmica; y un drain manual mueve sus páginas/vCPU fuera.

## 4. Functional requirements
- **FR-001** — El sistema debe detectar y tolerar el fallo de un nodo (RF-17).
- **FR-002** — El sistema debe mostrar salud y disparar alertas (RF-25).

## 5. Edge cases
- Concurrencia cross-nodo sobre el mismo recurso (ping-pong / contención).
- Degradación del transporte a TCP/Soft-RoCE (correctitud sí, RNF-01 no).
- Fallo o reinicio de un nodo participante durante la operación (ver risk_register.yaml).

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Fiabilidad: cero corrupción/sin regresiones bajo concurrencia y fallo.
2. Trazabilidad verificada a RF-17, RF-25 y criterios de aceptación automatizados.
3. Cumple el DoD (documentacion/pmo/03_development/definition_of_done.yaml) con evidencia ISO.

> Los umbrales numéricos concretos (p99, % localidad, cobertura) se fijan en `plan.md`/`test_strategy.yaml` por carga objetivo; aquí se fija QUÉ atributo se mide.

## 7. Key entities
Ver el modelo conceptual de la arquitectura; las entidades relevantes a esta feature se detallan en `plan.md`.

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-17, RF-25 | ✅ |
| ¿Respeta el piso x86-TSO si toca memoria? | ADR-003 | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (estado → ACCEPTED con revisor).
- **ISO 25010:** §6 atributos medibles (reliability).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).


### Aprobación (P7)
- [x] **Product Owner — ACCEPTED 2026-06-29** (al comprometer el Sprint 4) para la parte **control-plane** (telemetría de salud + orquestación/auditoría de drain/evict). El movimiento real de páginas/vCPU depende del datapath (kernel) y queda fuera del alcance de este sprint.
