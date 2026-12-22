# ION Server — Runbook del Spike de De-risk de la DSM

> **El primer trabajo de ingeniería del proyecto** (Fase 0). Objetivo: validar —o refutar— la viabilidad del núcleo (DSM coherente por red) **antes** de comprometer el roadmap completo. Es un *gate* go/no-go (ver `10_Plan_de_Implementacion_y_Roadmap.md`).
> Fundamento técnico: hallazgos verificados en `../arquitectura/03_Investigacion_Complementaria.md` (hooks de KVM, GiantVM `interrupt-router.c`, TDP MMU).

---

## 1. Pregunta que el spike debe responder

> **¿Podemos mantener coherencia de memoria correcta (≥ x86-TSO) entre 2 nodos con una latencia de página remota dentro del presupuesto RNF-01, sobre un kernel/QEMU modernos?**

Si la respuesta es **no** (coherencia incorrecta o latencia inaceptable), se reevalúa el proyecto (Tipo I, licenciar IP, o cancelar) antes de gastar el presupuesto principal.

---

## 2. Alcance (mínimo viable)

**Dentro:** 2 nodos; DSM de página 4 KiB write-invalidate (Ivy/MSI) sobre EPT; transporte RDMA (o Soft-RoCE para arranque); medición de latencia de fallo de página remoto y prueba de coherencia.
**Fuera:** vCPU agregada completa, I/O forwarding, consola, tolerancia a fallos, sub-página, ML. (Eso es PoC/F1, no el spike.)

> Es legítimo que el spike use una **carga sintética** que toque páginas remotas directamente, sin necesidad de un huésped Linux completo arrancado, para aislar la medición de la DSM.

---

## 3. Pasos

### Paso 0 — Entorno
1. Fijar versión de **kernel LTS** y **QEMU** objetivo (`codigo/tools/versions.env`). Nota crítica: el TDP MMU es el *default* desde Linux 5.15 — los ganchos van sobre el TDP MMU, **no** sobre el shadow MMU de la era GiantVM (ver riesgo de APIs internas en `03`).
2. Lab: 2 nodos homogéneos x86-64 con VT-x+EPT y NICs RDMA (InfiniBand preferida). Alternativa de arranque sin HW RDMA: **Soft-RoCE (rxe)**/**SoftiWARP (siw)** — solo para correctitud, nunca para medir RNF-01.

### Paso 1 — Transporte (E2)
3. Implementar `codigo/dataplane/dsm/transport/` con verbs RDMA: establecer Queue Pairs entre los 2 nodos; operaciones two-sided (request-reply, como GiantVM por el patrón Ivy) y un READ one-sided de prueba.
4. **Métrica base:** medir RTT de un mensaje pequeño y de una transferencia de 4 KiB. Comparar con las referencias del dossier (RDMA ~1-3 µs one-sided; ConnectX-6 HDR <600 ns end-to-end).

### Paso 2 — Intercepción EPT (E1, RF-04)
5. Enganchar el cliente DSM en el page-fault path del TDP MMU. Ganchos identificados en la investigación: `handle_ept_violation` → `kvm_mmu_page_fault` → `kvm_tdp_page_fault` → `direct_page_fault`/`kvm_faultin_pfn`.
6. Mapear permisos EPT al estado MSI: **Invalid** = sin permisos (atrapa todo), **Shared** = R/X sin W (atrapa escrituras), **Modified** = R/W/X local.

### Paso 3 — Protocolo de coherencia (E1, RF-02)
7. Implementar Ivy/MSI por página 4 KiB con `copyset` y directorio (centralizado entre 2 nodos es suficiente para el spike). Mensajes: `REQ_READ`, `REQ_WRITE`, `REQ_INVALIDATE`, transferencia de propiedad.
8. Al EPT violation de un GPA cuya página no está en estado local válido: ejecutar el protocolo (fetch/invalidate remoto) **antes** de resolver GPA→HPA.

### Paso 4 — Coherencia (gate de correctitud)
9. Ejecutar la prueba **C3** (subset): contadores atómicos compartidos cross-nodo, productor-consumidor, *litmus tests* de x86-TSO sobre páginas compartidas. **Páginas objeto de `lock cmpxchg` deben adquirir estado Modified exclusivo antes de completar** (equivale a vaciar el store buffer) — es el punto más sutil.
10. Criterio: **cero corrupción**, invariantes x86-TSO respetados.

### Paso 5 — Latencia (gate de rendimiento)
11. Carga sintética: hilos en ambos nodos accediendo a un conjunto de páginas con localidad controlada (variar % de accesos remotos).
12. Medir: latencia de fallo de página remoto (p50/p99), throughput de páginas/seg, y el coste de una invalidación + transferencia de propiedad.

---

## 4. Criterios de salida (Gate 0)

| Criterio | Umbral (orientativo, ajustar con el cliente) | Resultado |
|---|---|---|
| Coherencia correcta a 2 nodos | Cero corrupción en C3-subset + litmus x86-TSO | ☐ |
| Latencia de página remota p99 | Dentro del presupuesto RNF-01 (orden de µs con RDMA) | ☐ |
| Viabilidad sobre kernel/QEMU modernos | Los hooks del TDP MMU sostienen el protocolo sin reescritura inviable | ☐ |
| Dictamen legal freedom-to-operate (paralelo) | Sin bloqueo de US 10,853,119 (o ruta de licencia/clean-room clara) | ☐ |

**Go:** los cuatro ✓ → proceder a Fase PoC.
**No-go / condicional:** documentar la causa (coherencia, latencia, esfuerzo de kernel o IP) y reevaluar alternativas (Tipo I, licenciar, redefinir cargas).

---

## 5. Entregables del spike
1. Código del spike en una rama/carpeta aislada (no es el producto; es prueba de viabilidad).
2. Informe con las mediciones (latencias, resultados de coherencia) y comparación con los presupuestos.
3. Recomendación go/no-go con evidencia.
4. Lista de sorpresas técnicas (especialmente sobre la integración con el TDP MMU moderno) que actualicen las estimaciones de la Fase PoC.

> **Por qué este spike primero:** GiantVM identificó la DSM como el cuello de botella *después* de construir el sistema completo. ION Server invierte el orden: mide el riesgo dominante con el mínimo de ingeniería, para no descubrir la inviabilidad tras invertir el presupuesto.
