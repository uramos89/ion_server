# spec.md — US-011: Protocolo Ivy/MSI write-invalidate por página 4 KiB

> **Feature:** `US-011-protocolo-ivy-msi-write-invalidate-por-p` · **Épica:** E1 DSM · **Prioridad:** MUST · **SP:** 13
> **Estado:** `PROPOSED` — se aprueba (P7) al comprometer su sprint, **tras superar el Gate 0**.
> **Trazabilidad:** RF-02 · backlog `US`=US-011 · `documentacion/pmo/01_requirements/epics/`
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO se redacta en `plan.md` al planificar el sprint.

## 1. Contexto de negocio (BRS — ISO 29148)
Coherencia de página MSI: vista de memoria consistente. Forma parte del PoC funcional de ION Server (criterios C1-C3) y deriva de la arquitectura aprobada (`documentacion/arquitectura/00_Arquitectura_ION_Server.md`).

## 2. User scenario (StRS)
Como sistema quiero coherencia de página (Modified/Shared/Invalid + copyset) para dar una vista de memoria consistente (RF-02).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado que varias vCPUs comparten una página, Cuando una escribe, Entonces las demás copias se invalidan y la coherencia se mantiene sin corrupción (criterio C3).

## 4. Functional requirements
- **FR-001** — El sistema debe presentar memoria compartida distribuida coherente entre nodos (RF-02).

## 5. Edge cases
- Concurrencia cross-nodo sobre el mismo recurso (ping-pong / contención).
- Degradación del transporte a TCP/Soft-RoCE (correctitud sí, RNF-01 no).
- Fallo o reinicio de un nodo participante durante la operación (ver risk_register.yaml).

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Adecuación funcional: el comportamiento cumple los escenarios de aceptación.
2. Fiabilidad: cero corrupción/sin regresiones bajo concurrencia y fallo.
3. Trazabilidad verificada a RF-02 y criterios de aceptación automatizados.

> Los umbrales numéricos concretos (p99, % localidad, cobertura) se fijan en `plan.md`/`test_strategy.yaml` por carga objetivo; aquí se fija QUÉ atributo se mide.

## 7. Key entities
Ver el modelo conceptual de la arquitectura; las entidades relevantes a esta feature se detallan en `plan.md`.

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-02 | ✅ |
| ¿Respeta el piso x86-TSO si toca memoria? | ADR-003 | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (estado → ACCEPTED con revisor).
- **ISO 25010:** §6 atributos medibles (functional_suitability, reliability).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).


### Aprobación (P7)
- [ ] Product Owner: __________ Fecha: ______  (se aprueba al comprometer el sprint, post Gate 0)
