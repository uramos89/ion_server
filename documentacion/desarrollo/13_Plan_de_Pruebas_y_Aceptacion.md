# ION Server — Plan de Pruebas y Aceptación

> Habilitación para desarrollo. Detalla **cómo se verifica** cada criterio del ERS (C1-C7), la correctitud de bajo nivel, el rendimiento, el caos y la independencia de planos. Complementa la SECCIÓN 6 de `../arquitectura/00_Arquitectura_ION_Server.md`.
> **Regla de oro:** la suite de aceptación se ejecuta tras cada entrega; el *gate de coherencia* (correctitud) es bloqueante para cualquier merge en `codigo/dataplane/dsm` o `codigo/dataplane/vcpu`.

---

## 1. Niveles de prueba

| Nivel | Ubicación | Dónde corre | Frecuencia |
|---|---|---|---|
| Unitarias / componente | junto al código | CI (runner normal) | cada PR |
| Correctitud de coherencia | `codigo/test/correctness/` | virt. anidada / Soft-RoCE o lab | cada PR (gate) + nightly en lab |
| Rendimiento | `codigo/test/perf/` | **lab físico** (RDMA real) | nightly / release-candidate |
| Caos / tolerancia a fallos | `codigo/test/chaos/` | **lab físico** | release-candidate |
| End-to-end (C1-C7) | `codigo/test/e2e/` | **lab físico** | release-candidate |

---

## 2. Matriz de aceptación (criterios del ERS)

### C1 — Arranque agregado (RF-14) · *Fase PoC*
- **Procedimiento:** arrancar el Linux huésped no modificado sobre ≥2 nodos; ejecutar dentro: `nproc`, `lscpu`, `free -h`, `cat /proc/meminfo`, `cat /proc/cpuinfo`, `numactl --hardware`.
- **Éxito:** vCPUs reportadas = suma de núcleos aportados; RAM total = suma (menos overhead) de la RAM aportada; `numactl` muestra los nodos como dominios NUMA.
- **Evidencia:** captura de salidas + métrica `ion_agg_vcpus`/`ion_agg_ram_bytes` coincidente con el inventario.

### C2 — App monolítica multi-nodo (RF-01/RF-03) · *Fase PoC*
- **Procedimiento:** ejecutar un proceso que asigne y recorra (touch) más RAM de la que tiene un solo nodo (p. ej. `> RAM_nodo`), con patrón secuencial y aleatorio.
- **Éxito:** termina sin error consumiendo memoria de varios nodos; se observan migraciones/fetch remotos en `ion_dsm_*`.

### C3 — Coherencia bajo concurrencia (RF-02/RF-10) · *Fase PoC* — **GATE**
- **Procedimiento:** *stress* concurrente cross-nodo con: contadores atómicos compartidos (LOCK/CAS), spinlocks, barreras, productor-consumidor; *litmus tests* de x86-TSO; carga que fuerza TLB-shootdowns entre nodos.
- **Éxito:** **cero corrupción**; los invariantes de los litmus tests se respetan (no se observan reordenamientos prohibidos por x86-TSO); sin *deadlocks*.
- **Nota:** este es el criterio que valida ADR-003 (piso x86-TSO). Su fallo bloquea el avance de fase.

### C4 — Overhead vs bare-metal (RNF-02) · *Fase 1*
- **Procedimiento:** ejecutar la(s) **carga(s) objetivo concreta(s)** (a definir con el cliente, §12.9) en ION Server vs en una máquina física equivalente; medir tiempo de ejecución / throughput.
- **Éxito:** degradación dentro del presupuesto RNF-02 definido **por carga** (no universal).
- **Acompañar con** microbenchmarks de latencia de página remota (p99) vía `ion_dsm_remote_latency_seconds`.

### C5 — Tasa de localidad (RNF-03) · *Fase 1*
- **Procedimiento:** durante C4, medir la tasa de aciertos de localidad y el heatmap de páginas/vCPU.
- **Éxito:** tasa de localidad por encima del umbral definido bajo la carga objetivo; el planificador de localidad (RF-09) la mejora de forma medible (A/B con/sin planificador).

### C6 — Supervivencia a fallo de nodo (RF-17) · *Fase 1*
- **Procedimiento:** *fault injection*: marcar un nodo no esencial como en riesgo (telemetría sintética de ECC/térmica), disparar drenado y hot-swap a *spare*; luego simular muerte abrupta de un nodo replicado.
- **Éxito:** el huésped sobrevive al drenado planificado; (con replicación, Fase 2) sobrevive a la muerte de un nodo cuyas páginas estaban replicadas.

### C7 — Operación desde consola (RF-20/21/24) · *Fase PoC (MVP) → Fase 1* 
- **Procedimiento:** desde la consola web, sin CLI por nodo: descubrir/registrar nodos, componer la máquina agregada, arrancar el huésped, ver recursos unificados + tasa de localidad en tiempo real, ver topología y heatmap.
- **Éxito:** el operador completa el flujo end-to-end solo desde la consola.

---

## 3. Invariantes de independencia de planos (§2.4-g)

### INV-1 — La caída del plano de control NO afecta al huésped
- **Procedimiento:** durante una ejecución estable, **matar** backend + consola + Prometheus + (un) agente.
- **Éxito:** `nproc`/`free`/la app del huésped siguen intactos; la DSM no se interrumpe. Al reiniciar el plano de control, la observabilidad se recupera (con un *gap* de métricas).

### INV-2 — La caída de un agente solo degrada su observabilidad
- **Procedimiento:** matar un agente de nodo.
- **Éxito:** solo se pierde la telemetría de ese nodo (gap); DSM y demás nodos intactos.

### INV-3 — Regla de dependencia de código
- **Procedimiento:** análisis estático en CI: `codigo/dataplane/*` no importa paquetes de `codigo/control-plane/*`.
- **Éxito:** sin violaciones.

---

## 4. Pruebas específicas de subsistema crítico

| Subsistema | Prueba clave | Fuente del riesgo |
|---|---|---|
| DSM (E1) | Litmus x86-TSO + stress de páginas calientes; medición de thrashing con/sin anti-false-sharing | DSM = cuello de botella; correctitud atómicas |
| Tiempo (E4) | Verificar reloj monotónico del huésped con vCPUs en nodos distintos; detección de "TSC unstable"/clock backwards; `clocksource` estable | kvm-clock asume host único con TSC sincronizado |
| vCPU/IPI (E3) | Reenvío de IPIs entre vCPUs en nodos distintos; corrección de TLB-shootdown remoto con ACK | APICv/AVIC deshabilitado inter-nodo |
| I/O (E6) | Arranque desde almacenamiento remoto; tráfico de red vía nodo dueño; throughput con vhost-user | I/O forwarding |
| FT (E8) | Precisión/recall del predictor calibrado al HW; tiempo de drenado; RPO de replicación | No hay predictor universal |

---

## 5. Criterios de salida por fase (resumen)

- **PoC:** C1 ✓, C2 ✓, C3 ✓ (gate), INV-1/2/3 ✓, C7 (MVP) ✓.
- **Fase 1:** C4 ✓ (por carga objetivo), C5 ✓, C6 ✓ (drenado), I/O de arranque+red ✓.
- **Fase 2:** RNF-04 (8-16 nodos) ✓, C6 ✓ (muerte de nodo con replicación), RF-16 (hot add/remove) ✓.

> Toda prueba de rendimiento/caos/e2e requiere el **lab físico con RDMA real**; los resultados sobre TCP/Soft-RoCE solo valen para correctitud funcional, nunca para validar RNF-01/RNF-02.
