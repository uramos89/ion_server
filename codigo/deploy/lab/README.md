# `codigo/deploy/lab`

**Trazabilidad:** §7.2; US-003

## Responsabilidad
Inventario de nodos, fabric InfiniBand dedicado, red de gestión segregada.

## Estado
🟢 **Provisión de nodo de desarrollo automatizada** (`setup-node.sh`), 🟡 fabric RDMA pendiente.

### `setup-node.sh`
Provisiona un nodo del lab de forma idempotente y reproducible. Copia el script al nodo y ejecútalo (requiere sudo):
```bash
scp setup-node.sh ubuntu@<nodo>:~/   # o tar/ssh
ssh ubuntu@<nodo> 'bash ~/setup-node.sh'
```
Deja el nodo:
- **Always-on**: suspensión/hibernación enmascaradas + `logind IdleAction=ignore` + GNOME sin auto-suspensión + **WiFi power-save OFF** (clave: en WiFi, el power-save tira el enlace aunque `sleep` esté enmascarado).
- **Toolchain**: Go 1.24.4 (`/usr/local/go`), gcc, git, protoc, rdma-core/ibverbs, headers del kernel, perftest.
- **Soft-RoCE `rxe0`** persistente (verbs RDMA sin NIC física, para desarrollo de correctitud).

### Lab actual (2 nodos, vía VPN overlay)
- **node0** `lab-node-0` (12c/14GB) y **node1** `lab-node-1` (6c/7GB), Ubuntu 26.04. Se ven entre sí por VPN overlay.
- DSM coherente verificada **cross-host** (`cmd/dsm-node`: 2×100 RMW → 200, sin pérdidas).
- **Falta para el Gate 0 de latencia (RNF-01):** NICs RDMA cableadas (Soft-RoCE solo valida correctitud, no latencia).

> Nota fiabilidad: ambos nodos están en **WiFi**; para un lab estable conviene cableado. El `setup-node.sh` desactiva el power-save del WiFi para mitigar caídas de red.

## Reglas
- Sigue `documentacion/pmo/03_development/coding_standards.yaml`.
- `codigo/dataplane/` **no** importa `codigo/control-plane/` (regla verificada en CI → invariante INV-1).
- Toda implementación debe trazar a una `spec.md` ACCEPTED y cumplir el DoD (`documentacion/pmo/03_development/definition_of_done.yaml`).
