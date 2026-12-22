# spec.md — US-100: Exporter de métricas DSM (catálogo ion_*)

> **Feature:** `US-100-exporter-de-m-tricas-dsm-cat-logo-ion` · **Épica:** E10 Observabilidad · **Prioridad:** MUST · **SP:** 5
> **Estado:** `PROPOSED` — se aprueba (P7) al comprometer su sprint, **tras superar el Gate 0**.
> **Trazabilidad:** RF-24 · backlog `US`=US-100 · `documentacion/pmo/01_requirements/epics/`
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO se redacta en `plan.md` al planificar el sprint.

## 1. Contexto de negocio (BRS — ISO 29148)
Observabilidad DSM de primera clase. Forma parte del PoC funcional de ION Server (criterios C1-C3) y deriva de la arquitectura aprobada (`documentacion/arquitectura/00_Arquitectura_ION_Server.md`).

## 2. User scenario (StRS)
Como operador quiero observabilidad DSM de primera clase (RF-24).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado tráfico DSM, Cuando se consulta Prometheus, Entonces existen tasa de localidad, latencia remota p99 e ion_dsm_* del catálogo.

## 4. Functional requirements
- **FR-001** — El sistema debe exponer observabilidad de DSM y rendimiento (RF-24).

## 5. Edge cases
- Concurrencia cross-nodo sobre el mismo recurso (ping-pong / contención).
- Degradación del transporte a TCP/Soft-RoCE (correctitud sí, RNF-01 no).
- Fallo o reinicio de un nodo participante durante la operación (ver risk_register.yaml).

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Eficiencia de desempeño: latencia/throughput dentro de los presupuestos (RNF-01/02).
2. Trazabilidad verificada a RF-24 y criterios de aceptación automatizados.
3. Cumple el DoD (documentacion/pmo/03_development/definition_of_done.yaml) con evidencia ISO.

> Los umbrales numéricos concretos (p99, % localidad, cobertura) se fijan en `plan.md`/`test_strategy.yaml` por carga objetivo; aquí se fija QUÉ atributo se mide.

## 7. Key entities
Ver el modelo conceptual de la arquitectura; las entidades relevantes a esta feature se detallan en `plan.md`.

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-24 | ✅ |
| ¿Respeta el piso x86-TSO si toca memoria? | ADR-003 | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (estado → ACCEPTED con revisor).
- **ISO 25010:** §6 atributos medibles (performance_efficiency).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).


### Aprobación (P7)
- [x] **Product Owner — ACCEPTED 2026-06-28** (al comprometer el Sprint 3, con Gate 0 = GO condicional). El catálogo `ion_*` ya está implementado y verificado con `-race` en `main`; el Sprint 3 lo lleva a DONE bajo DoD (review humano + tests + evidencia ISO).
