# spec.md — US-050: Tablas ACPI/SMBIOS sintéticas (MADT/SRAT/SLIT, NUMA-over-fabric)

> **Feature:** `US-050-tablas-acpi-smbios-sint-ticas-madt-srat-` · **Épica:** E5 Boot · **Prioridad:** MUST · **SP:** 8
> **Estado:** `PROPOSED` — se aprueba (P7) al comprometer su sprint, **tras superar el Gate 0**.
> **Trazabilidad:** RF-14, RF-15 · backlog `US`=US-050 · `documentacion/pmo/01_requirements/epics/`
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO se redacta en `plan.md` al planificar el sprint.

## 1. Contexto de negocio (BRS — ISO 29148)
Presentación agregada (NUMA-over-fabric) — define el producto. Forma parte del PoC funcional de ION Server (criterios C1-C3) y deriva de la arquitectura aprobada (`documentacion/arquitectura/00_Arquitectura_ION_Server.md`).

## 2. User scenario (StRS)
Como SO huésped quiero ver el agregado de CPU y RAM vía interfaces estándar (RF-14 — define el producto).

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado N nodos, Cuando el huésped arranca, Entonces free -h muestra ≈N×R, lscpu muestra N nodos NUMA y numactl --hardware reproduce la SLIT (criterio C1).

## 4. Functional requirements
- **FR-001** — El sistema debe presentar el agregado de CPU y RAM por interfaces estándar del SO (RF-14).
- **FR-002** — El sistema debe soportar un SO huésped Linux sin modificación (RF-15).

## 5. Edge cases
- Concurrencia cross-nodo sobre el mismo recurso (ping-pong / contención).
- Degradación del transporte a TCP/Soft-RoCE (correctitud sí, RNF-01 no).
- Fallo o reinicio de un nodo participante durante la operación (ver risk_register.yaml).

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Adecuación funcional: el comportamiento cumple los escenarios de aceptación.
2. Trazabilidad verificada a RF-14, RF-15 y criterios de aceptación automatizados.
3. Cumple el DoD (documentacion/pmo/03_development/definition_of_done.yaml) con evidencia ISO.

> Los umbrales numéricos concretos (p99, % localidad, cobertura) se fijan en `plan.md`/`test_strategy.yaml` por carga objetivo; aquí se fija QUÉ atributo se mide.

## 7. Key entities
Ver el modelo conceptual de la arquitectura; las entidades relevantes a esta feature se detallan en `plan.md`.

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-14, RF-15 | ✅ |
| ¿Respeta el piso x86-TSO si toca memoria? | ADR-003 | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (estado → ACCEPTED con revisor).
- **ISO 25010:** §6 atributos medibles (functional_suitability).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).


### Aprobación (P7)
- [ ] Product Owner: __________ Fecha: ______  (se aprueba al comprometer el sprint, post Gate 0)
