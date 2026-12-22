# `code/deploy/lab`

**Traceability:** §7.2; US-003

## Responsibility
Node inventory, dedicated InfiniBand fabric, segregated management network.

## Status
🟢 **Development node provisioning automated** (`setup-node.sh`), 🟡 RDMA fabric pending.

### `setup-node.sh`
Provisions a lab node idempotently and reproducibly. Copy the script to the node and run it (requires sudo):
```bash
scp setup-node.sh ubuntu@<nodo>:~/   # or tar/ssh
ssh ubuntu@<nodo> 'bash ~/setup-node.sh'
```
It leaves the node:
- **Always-on**: suspend/hibernate masked + `logind IdleAction=ignore` + GNOME without auto-suspend + **WiFi power-save OFF** (key: on WiFi, power-save drops the link even when `sleep` is masked).
- **Toolchain**: Go 1.24.4 (`/usr/local/go`), gcc, git, protoc, rdma-core/ibverbs, kernel headers, perftest.
- **Soft-RoCE `rxe0`** persistent (RDMA verbs without a physical NIC, for correctness development).

### Current lab (2 nodes, via overlay VPN)
- **node0** `lab-node-0` (12c/14GB) and **node1** `lab-node-1` (6c/7GB), Ubuntu 26.04. They see each other through the overlay VPN.
- Coherent DSM verified **cross-host** (`cmd/dsm-node`: 2×100 RMW → 200, no losses).
- **Missing for the Gate 0 latency check (RNF-01):** wired RDMA NICs (Soft-RoCE only validates correctness, not latency).

> Reliability note: both nodes are on **WiFi**; for a stable lab, wired is preferable. `setup-node.sh` disables WiFi power-save to mitigate network drops.

## Rules
- Follow `docs/pmo/03_development/coding_standards.yaml`.
- `code/dataplane/` does **not** import `code/control-plane/` (rule verified in CI → invariant INV-1).
- Every implementation must trace to an ACCEPTED `spec.md` and meet the DoD (`docs/pmo/03_development/definition_of_done.yaml`).
