# `console`

**Épica:** E11  ·  **Trazabilidad:** RF-20/21/30; US-110..112

## Responsabilidad
Recursos unificados, topología, heatmap, ciclo de vida del huésped. Consume REST+SSE.

## Estado
🟢 **MVP (US-110), Sprint 3.** Implementado como paquete Go `console` (UI vanilla embebida con `go:embed` + reverse-proxy `/api/` al backend, mismo origen → sin CORS, SSE en streaming, `Authorization` reenviado). Binario: `cmd/console` (`-addr`, `-backend`). UI: `web/index.html` (recursos unificados, nodos, métricas en vivo por SSE, ciclo de vida, auditoría). Verificado end-to-end con RBAC (US-120). Fuera del MVP: topología/heatmap (US-111), login OIDC (US-120 completo).

Uso: `console -addr :9080 -backend http://<backend>:9090`, abrir `http://localhost:9080` y pegar un Bearer JWT (rol `operator` para mutar).

## Reglas
- Sigue `documentacion/pmo/03_development/coding_standards.yaml`.
- `codigo/dataplane/` **no** importa `codigo/control-plane/` (regla verificada en CI → invariante INV-1).
- Toda implementación debe trazar a una `spec.md` ACCEPTED y cumplir el DoD (`documentacion/pmo/03_development/definition_of_done.yaml`).
