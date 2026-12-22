# `codigo/control-plane/proto`

**Épica:** E9  ·  **Trazabilidad:** RF-28; ver documentacion/pmo/specs y documentacion/desarrollo/12

## Responsabilidad
Fuente de verdad de la API (ion/v1). Genera stubs Go/TS.

## Estado
🟡 **Esqueleto.** Sin implementación todavía (gate-driven: el código de producto arranca tras el **Gate 0**, ver `documentacion/pmo/01_requirements/sprints/sprint_02/`). Este directorio fija la estructura y el contrato; la implementación se realiza dentro de la(s) spec(s) aprobada(s) correspondiente(s) (`documentacion/pmo/specs/`).

## Reglas
- Sigue `documentacion/pmo/03_development/coding_standards.yaml`.
- `codigo/dataplane/` **no** importa `codigo/control-plane/` (regla verificada en CI → invariante INV-1).
- Toda implementación debe trazar a una `spec.md` ACCEPTED y cumplir el DoD (`documentacion/pmo/03_development/definition_of_done.yaml`).
