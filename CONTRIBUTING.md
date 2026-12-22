# Contribuir a ION Server

Antes de escribir una línea de código, lee `documentacion/desarrollo/16_Onboarding_Desarrollo.md` y `documentacion/pmo/memory/constitution.md`.

## Reglas duras
1. **Spec-first (P4/P7):** no se implementa una feature sin su `spec.md` en estado `ACCEPTED`.
2. **Gate-driven:** no hay implementación de producto antes de superar el **Gate 0** (`documentacion/pmo/01_requirements/sprints/sprint_02/`).
3. **Test-First (P3):** las pruebas preceden a la implementación; forman parte del DoD.
4. **Revisión humana obligatoria (P8):** todo PR se revisa; los PRs sin revisar son WIP que frena el sprint.
5. **Gate de coherencia:** cambios en `codigo/dataplane/dsm` o `codigo/dataplane/vcpu` requieren litmus x86-TSO en verde (criterio C3) — bloqueante.
6. **Regla de dependencia (INV-1):** `codigo/dataplane/` no importa `codigo/control-plane/` (`make deps-check` en CI).
7. **Trazabilidad:** todo PR referencia su historia (`US-XXX`) y su `spec.md`; toda decisión técnica nueva añade un ADR.

## Flujo de PR
1. `make validate && make deps-check` en local.
2. Cumplir DoR antes de empezar, DoD antes de cerrar (`documentacion/pmo/03_development/`).
3. Rama y push a **`main`** (convención del repo). Mensajes de commit en inglés técnico.

## Definition of Done (resumen)
Code review ✓ · Test-First ✓ · unit ≥80% ✓ · integración ✓ · AC verificados ✓ · docs ✓ · evidencia ISO (9001/25010/27001/42001 según aplique) ✓ · fidelidad spec↔implementación ✓.
