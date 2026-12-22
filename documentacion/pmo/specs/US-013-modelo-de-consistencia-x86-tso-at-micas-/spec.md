# spec.md — US-013: Modelo de consistencia ≥ x86-TSO (atómicas/barreras)

> **Feature:** `US-013-modelo-de-consistencia-x86-tso-at-micas-` · **Épica:** E1 DSM · **Prioridad:** MUST · **SP:** 13
> **Estado:** `PROPOSED` — se aprueba (P7) al comprometer su sprint, **tras superar el Gate 0**.
> **Trazabilidad:** RF-10, RNF-06 · backlog `US`=US-013 · `documentacion/pmo/01_requirements/epics/`
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO se redacta en `plan.md` al planificar el sprint.

## 1. Contexto de negocio (BRS — ISO 29148)
Consistencia ≥ x86-TSO para no corromper al huésped no modificado. Forma parte del PoC funcional de ION Server (criterios C1-C3) y deriva de la arquitectura aprobada (`documentacion/arquitectura/00_Arquitectura_ION_Server.md`).

## 2. User scenario (StRS)
Como SO huésped no modificado quiero coherencia no más débil que x86-TSO para no corromperme (RF-10, RNF-06).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado un lock cmpxchg sobre una página compartida, Cuando se ejecuta cross-nodo, Entonces la página adquiere estado Modified exclusivo y los litmus tests de x86-TSO pasan.

## 4. Functional requirements
- **FR-001** — El sistema debe mantener atómicas, barreras y TLB-shootdowns coherentes entre nodos (RF-10).
- **FR-002** — El sistema debe mantener transparencia total al huésped (RNF-06).

## 5. Edge cases
- Concurrencia cross-nodo sobre el mismo recurso (ping-pong / contención).
- Degradación del transporte a TCP/Soft-RoCE (correctitud sí, RNF-01 no).
- Fallo o reinicio de un nodo participante durante la operación (ver risk_register.yaml).

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Fiabilidad: cero corrupción/sin regresiones bajo concurrencia y fallo.
2. Trazabilidad verificada a RF-10, RNF-06 y criterios de aceptación automatizados.
3. Cumple el DoD (documentacion/pmo/03_development/definition_of_done.yaml) con evidencia ISO.

> Los umbrales numéricos concretos (p99, % localidad, cobertura) se fijan en `plan.md`/`test_strategy.yaml` por carga objetivo; aquí se fija QUÉ atributo se mide.

## 7. Key entities
Ver el modelo conceptual de la arquitectura; las entidades relevantes a esta feature se detallan en `plan.md`.

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-10, RNF-06 | ✅ |
| ¿Respeta el piso x86-TSO si toca memoria? | ADR-003 | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (estado → ACCEPTED con revisor).
- **ISO 25010:** §6 atributos medibles (reliability).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).


### Aprobación (P7)
- [ ] Product Owner: __________ Fecha: ______  (se aprueba al comprometer el sprint, post Gate 0)
