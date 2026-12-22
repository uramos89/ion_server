#!/usr/bin/env bash
# run-poc.sh — levanta el PoC del plano de control de ION Server en UN nodo:
# agente + backend (RBAC por JWT, US-120) + consola (US-110). Idempotente.
#
# Uso:
#   ION_JWT_SECRET=miclave ./run-poc.sh start            # construye y arranca
#   ./run-poc.sh token operator                          # imprime un JWT (rol)
#   ./run-poc.sh stop                                    # detiene los servicios
#
# Requiere: Go en /usr/local/go (o en PATH), sudo (systemd-run), openssl.
# Pensado para correr DENTRO del repo (~/ION_Server) en un nodo del lab.
set -uo pipefail

GO="${GO:-/usr/local/go/bin/go}"; command -v "$GO" >/dev/null 2>&1 || GO=go
REPO="${REPO:-$HOME/ION_Server}"
SECRET="${ION_JWT_SECRET:-dev-secret-cambiar}"
AGENT_ADDR="${AGENT_ADDR:-127.0.0.1:9101}"
BACKEND_ADDR="${BACKEND_ADDR:-127.0.0.1:9090}"
CONSOLE_ADDR="${CONSOLE_ADDR:-0.0.0.0:9080}"
PEERS="${PEERS:-http://$AGENT_ADDR}"   # URLs de agentes (coma-separadas) para el backend

b64() { base64 -w0 | tr '+/' '-_' | tr -d '='; }
mint() { # mint <role> [sub]
  local role="$1"
  local sub="${2:-$role@lab}"
  local exp; exp=$(( $(date +%s) + 3600 ))   # expira en 1 h (no emitir tokens eternos)
  local h p s; h=$(printf '{"alg":"HS256","typ":"JWT"}' | b64)
  p=$(printf '{"sub":"%s","role":"%s","exp":%s}' "$sub" "$role" "$exp" | b64)
  s=$(printf '%s.%s' "$h" "$p" | openssl dgst -sha256 -hmac "$SECRET" -binary | b64)
  printf '%s.%s.%s\n' "$h" "$p" "$s"
}

case "${1:-start}" in
  token)
    [ -n "${2:-}" ] || { echo "uso: $0 token <viewer|operator|admin>" >&2; exit 2; }
    mint "$2" ;;
  stop)
    sudo systemctl stop ion-agent ion-backend ion-console 2>/dev/null || true
    echo "PoC detenido (ion-agent, ion-backend, ion-console)." ;;
  start)
    cd "$REPO/codigo" || { echo "no encuentro $REPO/codigo" >&2; exit 1; }
    # Fail-closed: no exponer la consola fuera de loopback con el secreto de dev.
    case "$CONSOLE_ADDR" in
      127.0.0.1:*|localhost:*) ;;
      *) if [ "$SECRET" = "dev-secret-cambiar" ]; then
           echo "ABORTO: CONSOLE_ADDR=$CONSOLE_ADDR (no loopback) con secreto de desarrollo." >&2
           echo "Exporta ION_JWT_SECRET=<secreto-fuerte> o ata la consola a 127.0.0.1." >&2
           exit 1
         fi ;;
    esac
    echo "== build =="
    "$GO" build -o /tmp/ion-agent ./cmd/agent
    "$GO" build -o /tmp/ion-backend ./cmd/backend
    "$GO" build -o /tmp/ion-console ./cmd/console
    echo "== (re)start servicios =="
    sudo systemctl stop ion-agent ion-backend ion-console 2>/dev/null || true
    sudo systemd-run --unit=ion-agent --collect /tmp/ion-agent -addr "$AGENT_ADDR" -node "$(hostname)" >/dev/null
    sudo systemd-run --unit=ion-backend --collect /tmp/ion-backend -addr "$BACKEND_ADDR" -agents "$PEERS" -jwt-secret "$SECRET" >/dev/null
    sudo systemd-run --unit=ion-console --collect /tmp/ion-console -addr "$CONSOLE_ADDR" -backend "http://$BACKEND_ADDR" >/dev/null
    sleep 1
    echo "== estado =="
    for u in ion-agent ion-backend ion-console; do
      printf '  %-12s %s\n' "$u" "$(systemctl is-active "$u" 2>/dev/null)"
    done
    echo
    echo "Consola:  http://$CONSOLE_ADDR/   (pega un token; rol operator para mutar)"
    echo "Token operator:  $0 token operator"
    [ "$SECRET" = "dev-secret-cambiar" ] && echo "AVISO: usando secreto de desarrollo; exporta ION_JWT_SECRET para producción." ;;
  *)
    echo "uso: $0 [start|stop|token <role>]" >&2; exit 2 ;;
esac
