# ION Server — Checklist "Listo para Desarrollo"

> Estado de cierre de la fase de especificación/gobierno. Marca lo que está completo y lo que, por diseño, queda como acción humana o post-gate.

## ✅ Completo (listo)
- **Arquitectura:** ADRs (8), C4, tabla de tecnologías, trade-offs, plan de verificación — `documentacion/arquitectura/00`.
- **Investigación verificada:** 7 dominios + cierre de lagunas (tiempo, KVM/QEMU, bootstrap) — `documentacion/arquitectura/02`, `03`.
- **Gobierno Scrum/SDD/ISO:** constitución, visión, roadmap, charter — `documentacion/pmo/`.
- **Backlog:** 43 historias (SP Fibonacci, MoSCoW, Gherkin) + 13 épicas-documento — `documentacion/pmo/01_requirements/`.
- **Specs SDD:** Gate 0 `ACCEPTED` (spec+plan+tasks) + **21 specs del PoC** `PROPOSED` — `documentacion/pmo/specs/` (22 en total).
- **Planificación:** release plan gate-driven; Sprint 1 (fundación) y Sprint 2 (Gate 0) desglosados.
- **Calidad/proceso:** DoR, DoD (con evidencia ISO), coding standards, test strategy — `documentacion/pmo/03_development/`, `04_testing/`.
- **Gestión:** registro de riesgos (R-01..R-11), stakeholders + RACI, velocity/capacity — `documentacion/pmo/06_project_management/`.
- **Conformidad ISO:** mapa de las 6 normas + suite de validación (`overall_success: True`) — `documentacion/pmo/iso_compliance_map.*`, `documentacion/pmo/validation/`.
- **Repositorio listo:** esqueleto del monorepo (26 dirs con README), contrato `proto`, `Makefile`, CI base (`make validate`/`deps-check` verdes), `codigo/tools/versions.env`, `.editorconfig`, `CONTRIBUTING.md`, onboarding.

## 🟡 Acción humana requerida (no la puede hacer el agente)
- Confirmación técnica de la spec 001 por el **ingeniero de kernel** (2º control, P8).
- Montar el **laboratorio HW** (RDMA/fabric) — Sprint 1, US-003.
- Emitir el **dictamen freedom-to-operate** (US-002).
- Decidir el **Gate 0** (go/no-go) tras el spike.

## ⏭️ Por diseño, post-Gate 0 (no son huecos)
- **Código de implementación:** cero por ahora (gate-driven; el spike decide la viabilidad antes de invertir).
- **Specs de Fase 1/2:** se redactan *just-in-time* al comprometer sus sprints (práctica SDD correcta).
- **CI por subsistema (lint/build/test):** se habilita cuando exista código.

## Veredicto
**El proyecto está listo para que el equipo de desarrollo arranque el Sprint 1 inmediatamente.** La fase de documentación/gobierno/arquitectura está **finalizada**; lo que sigue es ejecución (lab + spike) y la decisión del Gate 0.
