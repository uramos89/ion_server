# spec.md — US-012: Migración/réplica de página y transferencia de propiedad

> **Feature:** `US-012-migraci-n-r-plica-de-p-gina-y-transferen` · **Épica:** E1 DSM · **Prioridad:** MUST · **SP:** 8
> **Estado:** `PROPOSED` — se aprueba (P7) al comprometer su sprint, **tras superar el Gate 0**.
> **Trazabilidad:** RF-03 · backlog `US`=US-012 · `documentacion/pmo/01_requirements/epics/`
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO se redacta en `plan.md` al planificar el sprint.

## 1. Contexto de negocio (BRS — ISO 29148)
Migrar/replicar páginas para consumir memoria agregada. Forma parte del PoC funcional de ION Server (criterios C1-C3) y deriva de la arquitectura aprobada (`documentacion/arquitectura/00_Arquitectura_ION_Server.md`).

## 2. User scenario (StRS)
Como sistema quiero migrar o replicar páginas según política para que una app multi-nodo consuma memoria agregada (RF-03).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado un acceso a página remota, Cuando aplica la política de localidad, Entonces la página se migra o replica y el acceso se completa correctamente.

## 4. Functional requirements
- **FR-001** — El sistema debe migrar o replicar páginas según política de localidad (RF-03).

## 5. Edge cases
- Concurrencia cross-nodo sobre el mismo recurso (ping-pong / contención).
- Degradación del transporte a TCP/Soft-RoCE (correctitud sí, RNF-01 no).
- Fallo o reinicio de un nodo participante durante la operación (ver risk_register.yaml).

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Adecuación funcional: el comportamiento cumple los escenarios de aceptación.
2. Eficiencia de desempeño: latencia/throughput dentro de los presupuestos (RNF-01/02).
3. Trazabilidad verificada a RF-03 y criterios de aceptación automatizados.

> Los umbrales numéricos concretos (p99, % localidad, cobertura) se fijan en `plan.md`/`test_strategy.yaml` por carga objetivo; aquí se fija QUÉ atributo se mide.

## 7. Key entities
Ver el modelo conceptual de la arquitectura; las entidades relevantes a esta feature se detallan en `plan.md`.

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-03 | ✅ |
| ¿Respeta el piso x86-TSO si toca memoria? | ADR-003 | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (estado → ACCEPTED con revisor).
- **ISO 25010:** §6 atributos medibles (functional_suitability, performance_efficiency).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).


### Aprobación (P7)
- [ ] Product Owner: __________ Fecha: ______  (se aprueba al comprometer el sprint, post Gate 0)
