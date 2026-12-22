# `codigo/dataplane/kmod`

**Épica:** E1  ·  **Trazabilidad:** ADR-002; RF-04

## Responsabilidad
Extensión clean-room de KVM (hooks TDP MMU). NO copiar GiantVM (ADR-002).

## Estado
🟡 **Esqueleto.** Sin implementación todavía (gate-driven: el código de producto arranca tras el **Gate 0**, ver `documentacion/pmo/01_requirements/sprints/sprint_02/`). Este directorio fija la estructura y el contrato; la implementación se realiza dentro de la(s) spec(s) aprobada(s) correspondiente(s) (`documentacion/pmo/specs/`).

## Reglas
- Sigue `documentacion/pmo/03_development/coding_standards.yaml`.
- `codigo/dataplane/` **no** importa `codigo/control-plane/` (regla verificada en CI → invariante INV-1).
- Toda implementación debe trazar a una `spec.md` ACCEPTED y cumplir el DoD (`documentacion/pmo/03_development/definition_of_done.yaml`).
