# ION Server — PMO (Gobierno Scrum + SDD + ISO)

> Índice del gobierno del proyecto generado por el agente **`agente Scrum`** (Scrum 2020 + Spec-Driven Development + conformidad ISO).
> Se aloja bajo `documentacion/pmo/` para no contaminar la raíz de código del monorepo (`codigo/dataplane/`, `codigo/control-plane/`, `codigo/console/`… ver `documentacion/desarrollo/11_Estructura_del_Repositorio_y_Entorno.md`).

## Cómo leer este directorio (flujo SDD)
`constitution.md` (gobierno) → `spec.md` (el qué/porqué, aprobación humana) → `plan.md` (el cómo) → `tasks.md` → `sprint_backlog.json` (ejecución) → Sprint Review/Retro (inspección y adaptación).

## Mapa de artefactos
| Ruta | Qué es |
|---|---|
| [`memory/constitution.md`](memory/constitution.md) | **Constitución**: principios SDD/Scrum + marco ISO. Raíz de gobierno. |
| [`specs/001-dsm-derisk-spike/`](specs/001-dsm-derisk-spike/) | Primera feature (Gate 0): `spec.md` + `plan.md` + `tasks.md`. |
| [`00_vision/product_vision.md`](00_vision/product_vision.md) · [`product_roadmap.yaml`](00_vision/product_roadmap.yaml) | Visión y roadmap por fases (gate-driven). |
| [`01_requirements/epics/`](01_requirements/epics/) | **Épicas** E0-E12 como documentos (objetivo, métricas, riesgos, historias). |
| [`01_requirements/product_backlog.json`](01_requirements/product_backlog.json) | **Backlog maestro** (43 historias, SP Fibonacci, MoSCoW, Gherkin). |
| [`01_requirements/release_plan.yaml`](01_requirements/release_plan.yaml) | Cálculo de sprints (CEILING(SP/velocidad)+buffer) y compromiso gate-driven. |
| [`01_requirements/sprints/sprint_01/`](01_requirements/sprints/sprint_01/) · [`sprint_02/`](01_requirements/sprints/sprint_02/) | Sprint 1 (fundación) y Sprint 2 (Gate 0): `sprint_backlog.json` + `sprint_goal.md`. |
| [`02_design/architecture/adr/`](02_design/architecture/adr/) | Índice de ADRs (los fundacionales viven en `documentacion/arquitectura/`). |
| [`03_development/`](03_development/) | `definition_of_ready.yaml`, `definition_of_done.yaml`, `coding_standards.yaml`. |
| [`04_testing/test_strategy.yaml`](04_testing/test_strategy.yaml) | Estrategia de pruebas (ISO 25010 + C1-C7). |
| [`05_operations/runbook.yaml`](05_operations/runbook.yaml) | Runbook de Fase 0. |
| [`06_project_management/`](06_project_management/) | `project_charter.md`, `team_agreement.yaml`, `risk_register.yaml`, `stakeholder_register.yaml` (+ RACI), `velocity_history.csv`, `capacity_calendar.yaml`. |
| [`07_meetings/`](07_meetings/) | `sprint_01/` y `sprint_02/`: `planning_summary.md`, `retro_actions.json`. |
| [`iso_compliance_map.md`](iso_compliance_map.md) · [`iso_compliance_map.json`](iso_compliance_map.json) | Mapa de conformidad ISO (narrativo + estructurado para la suite). |

## Estado actual
- **Configuración:** ISO {9001, 25000, 27001, 42001, 21500, 29148} · equipo IA-intensiva con gates · gate-driven · sprints semanales, velocidad 15 SP, capacidad 0.85.
- **Backlog:** 43 historias · MUST=175, SHOULD=87, COULD=37 SP.
- **Comprometido en firme:** Sprint 1 (fundación, 13 SP) y Sprint 2 (spike del **Gate 0**, 13 SP, desglosado en T1-T8). El resto es **condicional al Gate 0**.
- **Spec del Gate 0:** `specs/001-dsm-derisk-spike/spec.md` en estado **`ACCEPTED`** (aprobada 2026-06-25 por el PO vía agente). Confirmación técnica del ingeniero de kernel pendiente como segundo control (P8) antes de tocar código de datapath.
- **Pendiente humano:** confirmación técnica de la spec 001 por el ingeniero de kernel; montar el lab (Sprint 1) y emitir el dictamen *freedom-to-operate*. **No hay código de implementación** (gate-driven).

## Reglas globales (recordatorio)
SP ∈ Fibonacci {1,2,3,5,8,13,21} · Prioridad MoSCoW · AC en Gherkin (Dado/Cuando/Entonces) · DoR/DoD con evidencia ISO.
