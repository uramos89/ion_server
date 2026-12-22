#!/usr/bin/env bash
# Control-plane PoC demo: 2 agents + backend, no lab or RDMA.
set -euo pipefail
cd "$(dirname "$0")/.."   # code/
go build -o /tmp/ion-agent ./cmd/agent
go build -o /tmp/ion-backend ./cmd/backend
# -discover=false so as not to depend on the runner's hardware; fixed PoC values.
/tmp/ion-agent -addr :19101 -node node-1 -discover=false -cores 32 -ram-gib 128 &  A1=$!
/tmp/ion-agent -addr :19102 -node node-2 -discover=false -cores 16 -ram-gib 64  &  A2=$!
sleep 0.5
# RBAC token via environment variable (not exposed in `ps`).
ION_BACKEND_TOKEN=demo /tmp/ion-backend -addr :19090 \
	-agents http://127.0.0.1:19101,http://127.0.0.1:19102 &  B=$!
sleep 0.5
AUTH=(-H "Authorization: Bearer demo")
echo "== /metrics del agente node-1 (extracto) =="
curl -s http://127.0.0.1:19101/metrics | head -4
echo "== vista agregada (backend, con RBAC) — 48 vCPUs, 192 GiB =="
curl -s "${AUTH[@]}" http://127.0.0.1:19090/api/v1/guest/aggregate; echo
echo "== mutation: drain node-2 (PoC stub, records an audit entry) =="
curl -s "${AUTH[@]}" -X POST http://127.0.0.1:19090/api/v1/nodes/node-2/drain; echo
echo "== audit log (RF-27) =="
curl -s "${AUTH[@]}" http://127.0.0.1:19090/api/v1/audit; echo
kill $A1 $A2 $B 2>/dev/null || true
