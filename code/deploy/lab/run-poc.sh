#!/usr/bin/env bash
# run-poc.sh — brings up the control-plane PoC of ION Server on ONE node:
# agent + backend (RBAC via JWT, US-120) + console (US-110). Idempotent.
#
# Uso:
#   ION_JWT_SECRET=miclave ./run-poc.sh start            # builds and starts
#   ./run-poc.sh token operator                          # prints a JWT (role)
#   ./run-poc.sh stop                                    # stops the services
#
# Requires: Go in /usr/local/go (or in PATH), sudo (systemd-run), openssl.
# Intended to run INSIDE the repo (~/ION_Server) on a lab node.
set -uo pipefail

GO="${GO:-/usr/local/go/bin/go}"; command -v "$GO" >/dev/null 2>&1 || GO=go
REPO="${REPO:-$HOME/ION_Server}"
SECRET="${ION_JWT_SECRET:-dev-secret-cambiar}"
AGENT_ADDR="${AGENT_ADDR:-127.0.0.1:9101}"
BACKEND_ADDR="${BACKEND_ADDR:-127.0.0.1:9090}"
CONSOLE_ADDR="${CONSOLE_ADDR:-0.0.0.0:9080}"
PEERS="${PEERS:-http://$AGENT_ADDR}"   # agent URLs (comma-separated) for the backend

b64() { base64 -w0 | tr '+/' '-_' | tr -d '='; }
mint() { # mint <role> [sub]
  local role="$1"
  local sub="${2:-$role@lab}"
  local exp; exp=$(( $(date +%s) + 3600 ))   # expires in 1 h (do not issue eternal tokens)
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
    cd "$REPO/code" || { echo "no encuentro $REPO/code" >&2; exit 1; }
    # Fail-closed: do not expose the console beyond loopback with the dev secret.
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
    [ "$SECRET" = "dev-secret-cambiar" ] && echo "WARNING: using the development secret; export ION_JWT_SECRET for production." ;;
  *)
    echo "uso: $0 [start|stop|token <role>]" >&2; exit 2 ;;
esac
