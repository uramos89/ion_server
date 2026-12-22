# ION Server — Onboarding de Desarrollo (arranque)

> Guía mínima para que un desarrollador (humano o agente) empiece a contribuir. El repositorio ya está estructurado y el gobierno está completo; aquí está el "por dónde empiezo".

## 1. Mapa mental en 30 segundos
- **`documentacion/pmo/`** = gobierno (qué/porqué/cuándo): constitución, backlog, épicas, specs SDD, sprints, riesgos, ISO. **Empieza aquí.**
- **`documentacion/arquitectura/`** = decisiones técnicas (ADRs, C4, investigación verificada).
- **`documentacion/desarrollo/`** = cómo construir (plan, repo, API, pruebas, spike, backlog, este onboarding).
- **`codigo/dataplane/` · `codigo/control-plane/` · `codigo/console/`** = esqueleto del código (vacío, por diseño).
- **`codigo/deploy/` · `codigo/test/` · `codigo/tools/`** = lab, pruebas, utilidades.

## 2. Regla de oro (no negociable)
**No se escribe código de una feature sin su `spec.md` en estado `ACCEPTED`** (constitution.md P4/P7) y el proyecto es **gate-driven**: no hay implementación de producto antes de superar el **Gate 0**. Hoy solo `documentacion/pmo/specs/001-dsm-derisk-spike/` está ACCEPTED; las 21 specs del PoC están `PROPOSED` (se aprueban al comprometer su sprint, post-gate).

## 3. Flujo de trabajo de una historia
1. Verificar **DoR** (`documentacion/pmo/03_development/definition_of_ready.yaml`) → estado `READY`.
2. Confirmar `spec.md` `ACCEPTED` (P7). Redactar/actualizar `plan.md` + `tasks.md`.
3. Implementar en su subsistema (`codigo/dataplane/…` o `codigo/control-plane/…`), **Test-First** (P3).
4. Abrir PR → **revisión humana obligatoria** (gate, P8). Para `codigo/dataplane/dsm` o `vcpu`: el **gate de coherencia** (litmus x86-TSO) es bloqueante.
5. Verificar **DoD** (`definition_of_done.yaml`, incluye evidencia ISO) → estado `DONE`.

## 4. Comandos
```bash
make validate     # valida los artefactos de gobierno (suite del contrato) — ya operativo
make deps-check   # invariante INV-1: codigo/dataplane/ no importa codigo/control-plane/
make proto        # (post-arranque) genera stubs desde codigo/control-plane/proto
make build test   # (post-arranque) por subsistema, contra codigo/tools/versions.env
```

## 5. Qué hacer AHORA (primeros 2 sprints)
- **Sprint 1 — Fundación** (`documentacion/pmo/01_requirements/sprints/sprint_01/`): montar el lab (US-003), finalizar `codigo/tools/versions.env` (US-004, **pre-sembrado**), emitir el dictamen legal (US-002). El esqueleto del repo y el CI base **ya están** en este commit.
- **Sprint 2 — Gate 0** (`sprint_02/`): ejecutar el spike de DSM (US-001, spec ACCEPTED, tareas T1-T8) y entregar el veredicto **go/no-go**.

## 6. Convenciones
- Rama de trabajo del proyecto: **`main`** (decisión del equipo para este repo).
- Docs en español; identificadores y commits en inglés técnico.
- SP ∈ Fibonacci; prioridad MoSCoW; AC en Gherkin. Toda decisión técnica nueva → ADR en `documentacion/pmo/02_design/architecture/adr/`.
