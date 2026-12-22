# ISO Compliance Map — ION Server

> Mapa de conformidad con las 6 normas adoptadas. Versión legible; el equivalente estructurado para la suite de validación está en `iso_compliance_map.json`.
> Principio (constitution.md P6): sin evidencia ISO mapeada, una historia no puede cerrarse.

| Norma | Qué exige | Evidencia en este repo | Verificación continua |
|---|---|---|---|
| **ISO 9001** (Cl. 8.3) | Proceso de diseño/desarrollo definido, documentado y controlado. | `memory/constitution.md`; `spec.md` como registro de requisitos con estado ACCEPTED + revisor (P7). | DoD: `iso9001_design_record_updated`. |
| **ISO/IEC 25000–25010** (SQuaRE) | Criterios de éxito con atributos de calidad medibles. | `spec.md` §Success criteria (≥3, agnósticos); `04_testing/test_strategy.yaml` mapea performance/reliability/security/maintainability; RNF-01/02/03. | DoD: `iso25010_quality_attributes_measured`. Si faltan métricas, el agente crea tarea automática. |
| **ISO/IEC 27001** | Controles de seguridad explícitos; validación de seguridad en el "Done". | `plan.md` (cifrado inter-nodo RF-19, RBAC/TLS/audit RF-27); ADR-008; red de gestión segregada. | DoD: `iso27001_security_validation_passed` (cuando aplique). |
| **ISO/IEC 42001** (Gestión de IA) | Gobernanza de riesgo, control de sesgo, métricas de modelo y *fallback* para features de IA. | **PLANIFICADO (Fase 2)** — las specs US-071 (ML localidad) y US-081 (predicción de fallos) con gobernanza de riesgo, control de sesgo, métricas de modelo y *fallback* determinista **aún no existen**; se redactarán al comprometer la Fase 2. | DoD: `iso42001_ai_governance_checked` (gate de Fase 2). |
| **ISO 21500** (Gestión de proyecto) | Cobertura de integración, alcance, tiempo, costo, calidad, recursos, comunicaciones, riesgos, adquisiciones. | `project_charter.md`, `release_plan.yaml`, `capacity_calendar.yaml`, `team_agreement.yaml`. | Revisión por sprint (planning/review/retro). |
| **ISO/IEC 29148** (Ingeniería de requisitos) | Separar requisitos de negocio (BRS) / stakeholder (StRS) / técnicos; verificables y sin ambigüedad. | `spec.md` §1-§2 (BRS/StRS) vs §5 (FR técnicos); FR-XXX numerados; trazabilidad RF/RNF del ERS. | DoR: `has_approved_spec_md`. |

## CoVe-RAG (anti-alucinación)
Cada `spec.md` incluye una sección *Verificación (CoVe)* cuyas preguntas se responden **exclusivamente** con `constitution.md` o las normas ISO citadas, con comparación cruzada antes de marcar la spec como ACCEPTED.

## Cómo correr la suite de validación del contrato
La estructura de `iso_compliance_map.json` cumple el esquema esperado por `ScrumSDDValidator.validate_iso_compliance` (cada norma con `evidence` no vacío). La suite Python del contrato puede ejecutarse contra un `agent_output` que referencie `spec.md`/`plan.md` reales de `specs/001-dsm-derisk-spike/`.
