# `codigo/dataplane/ft`

**Épica:** E8  ·  **Trazabilidad:** RF-16/17; US-080..083

## Responsabilidad
Telemetría de salud, drain/evict, hot-spare predictivo; replicación (diferida).

## Estado
🟡 **Esqueleto.** Sin implementación todavía (gate-driven: el código de producto arranca tras el **Gate 0**, ver `documentacion/pmo/01_requirements/sprints/sprint_02/`). Este directorio fija la estructura y el contrato; la implementación se realiza dentro de la(s) spec(s) aprobada(s) correspondiente(s) (`documentacion/pmo/specs/`).

## Reglas
- Sigue `documentacion/pmo/03_development/coding_standards.yaml`.
- `codigo/dataplane/` **no** importa `codigo/control-plane/` (regla verificada en CI → invariante INV-1).
- Toda implementación debe trazar a una `spec.md` ACCEPTED y cumplir el DoD (`documentacion/pmo/03_development/definition_of_done.yaml`).
