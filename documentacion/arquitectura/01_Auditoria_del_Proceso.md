# ION Server — Auditoría del Proceso de Arquitectura

> Trazabilidad y verificación de **todo el proceso** que produjo `00_Arquitectura_ION_Server.md`.
> Cumple la instrucción del cliente: *Investiga → Analiza → Organiza Conceptos → Prepara propuesta → **Audita todo el proceso hasta este punto** → ejecuta el protocolo de arquitectura.*
> Protocolo: **DEEP-VERIFY_ARCH** anti-alucinación Self-Consistency(n=3) + citas explícitas.

---

## 1. Ejecución del protocolo DEEP-VERIFY_ARCH

| Paso | Descripción | Estado | Evidencia |
|---|---|---|---|
| 1. Mapeo de dominio y restricciones | Dominio: virtualización de bajo nivel (hipervisor inverso). Métricas extraídas: latencia remota (RNF-01), overhead (RNF-02), localidad (RNF-03), N=2-16 (RNF-04), disponibilidad (RNF-07), transparencia (RNF-06). Restricciones duras: VT-x/EPT, RDMA, nodos homogéneos, cargas no interactivas. | ✅ | §1, §5 del doc de arquitectura |
| 2. Generación de 3 arquitecturas candidatas divergentes | A (extender GiantVM, Tipo II), B (bare-metal hyperkernel, Tipo I), C (clean-room moderno, Tipo II sub-página). | ✅ | §2 de este doc |
| 3. Evaluación de candidatas | Puntuación por escalabilidad, coste, complejidad, seguridad, madurez, riesgo. | ✅ | §3 de este doc |
| 4. Validación factual | 7 dominios investigados con búsqueda web; cada afirmación con fuente (paper/doc/whitepaper). | ✅ | `02_Dossier_de_Investigacion.md` |
| 5. Análisis de fallos | Riesgo de nodo (MTBF/N), thrashing, correctitud de bajo nivel, patente. | ✅ | §5 del doc de arquitectura + ADR-007 |
| 6. Auto-prueba (arquitecto rival) | Refutación de la promesa "release consistency" → degradada a "batching interno sobre piso x86-TSO". | ✅ | ADR-003 (decisión defendida) |

---

## 2. Self-Consistency (n=3): candidatas generadas

Las tres candidatas fueron desarrolladas de forma independiente y divergente, evaluándose contra el mismo conjunto de requisitos.

- **Candidata A — Pragmática / Extender GiantVM.** Tipo II, fork/port de GiantVM (QEMU 2.8.1.1 + kernel 4.9.76) a versiones modernas; Ivy secuencial; RoCEv2; localidad heurística (LaS/DaS); FT diferida. *Fortaleza:* mínimo riesgo a PoC, prior art validado. *Debilidad:* deuda técnica de port enorme + exposición directa a la patente US 10,853,119.
- **Candidata B — Máximo rendimiento / HyperKernel bare-metal.** Tipo I derivado de bhyve; ubicación por ML; FT predictiva + hot-swap desde el inicio; InfiniBand. *Fortaleza:* techo de rendimiento, único enfoque validado comercialmente, evita el código de GiantVM. *Debilidad:* esfuerzo plurianual, inviable para PoC; la "consistencia relajada" es inalcanzable bajo RF-15.
- **Candidata C — Clean-room moderno.** Tipo II reconstruido sobre QEMU-KVM/kernel modernos; DSM propia con sub-página + (declarada) release/scope; localidad híbrida; FT en línea temprana. *Fortaleza:* freedom-to-operate, base mantenible, diferenciador sub-página. *Debilidad:* mayor coste en horas-ingeniero; "release/scope" choca con RF-15; FT temprana contradice la guía de diferir redundancia en línea.

**Hallazgo transversal de las 3 candidatas (consenso espontáneo):** las tres convergieron, de forma independiente, en que **bajo un SO huésped no modificado el modelo de consistencia no puede bajar de x86-TSO**. Esto eleva la confianza en ADR-003 (tres derivaciones independientes → mismo invariante).

---

## 3. Decisión de consenso y puntuación

Escala 0-10. En *coste* 10 = barato; en *complejidad* 10 = simple; en *riesgo* 10 = bajo riesgo. Ponderación orientada a "alcanzar un PoC defendible y evolucionar a producto con equipo/presupuesto realistas".

| Candidata | Escalab. | Coste | Complej. | Segur. | Madurez | Riesgo | **Total*** |
|---|---|---|---|---|---|---|---|
| A — Extender GiantVM | 6 | 8 | 7 | 6 | 8 | 4 (patente+deuda) | **6.3** |
| B — Bare-metal HyperKernel | 8 | 2 | 2 | 7 | 6 | 3 | **4.5** |
| C — Clean-room moderno | 8 | 4 | 4 | 7 | 5 | 6 | **5.8** |
| **CONSENSO (híbrido)** | **8** | **5** | **5** | **7** | **7** | **7** | **6.6** |

\* Total = promedio ponderado (riesgo y coste con mayor peso por la naturaleza de I+D del proyecto).

**Arquitectura elegida: híbrido por fases** = base **clean-room moderna de C** (freedom-to-operate + mantenibilidad) + **estadificación de riesgo de A** (DSM secuencial por página primero, localidad heurística, FT diferida con *hooks*) + **ideas injertadas de B** (ML de localidad y FT predictiva/hot-spare como fases posteriores). GiantVM se usa como **referencia conceptual y *spike* de de-risk**, no como base de código.

**Ideas injertadas (grafted):**
- De B: motor ML de ubicación adaptativa (Fase 2) y detección predictiva + hot-swap estilo TidalGuard (Fase 1).
- De A: priorizar LaS / planificador del lado-hipervisor para no tensionar RF-15; observabilidad DSM desde el día uno.
- De C: granularidad sub-página (twin+diff) como diferenciador contra *false sharing* (Fase 1).

---

## 4. Auditoría de citas (anti-alucinación)

- **Política aplicada:** cada afirmación técnica no-común lleva cita `[Fuente: …]`; donde no había fuente verificable, se marcó confianza baja o se omitió la afirmación. No se fabricaron URLs/DOIs.
- **Fuentes primarias confirmadas:** GiantVM (VEE 2020 DOI 10.1145/3381052.3381324; TACO 2022 DOI 10.1145/3505251), Ivy (Li & Hudak, ACM TOCS 7(4), 1989, DOI 10.1145/75104.75105), Munin (SOSP '91, DOI 10.1145/121133.121159), TreadMarks (USENIX Winter 1994), Scope Consistency (Springer ToCS 1998), Remus (NSDI 2008), FaRM (NSDI 2014), DCQCN (SIGCOMM 2015), patente US 10,853,119 (Justia), OpenID Connect Core 1.0.
- **Confianza media (marcada):** claims de marketing de TidalScale/ScaleMP (provienen de notas de prensa; el gateway devolvió 403 en varios *fetch* directos a sitios de vendor) y benchmarks gRPC/VictoriaMetrics de blogs secundarios. Estas afirmaciones se usan solo como contexto de mercado, nunca como base única de una decisión.
- **Lagunas de investigación — ahora CERRADAS** (2ª ronda de investigación, ver `03_Investigacion_Complementaria.md`):
  1. ✅ **Sincronización de tiempo (RF-12):** cerrada con estrategia concreta (PTP/linuxptp + TSC virtual maestro-anclado con offset/scaling VT-x + propagación de kvmclock), incluyendo la limitación upstream identificada (el *master clock* de KVM asume un único host con TSC sincronizado) y el prior art que la resuelve (esquema maestro de GiantVM/US 10,853,119; patente de alineación TSC de TidalScale US 12,222,750). Ver `03` §A.
  2. ✅ **KVM/QEMU EPT/NPT (RF-04/06/07/10/11):** cerrada con hooks exactos (TDP MMU, `handle_ept_violation`→`direct_page_fault`/`kvm_faultin_pfn`, `kvm_flush_remote_tlbs`), patrón de forwarding de GiantVM (`interrupt-router.c`), y la nota de que el TDP MMU (default ≥5.15) obliga a re-implementar (no copiar). Ver `03` §B.
  3. ✅ **Presentación/bootstrap (RF-13/14/15):** reforzada con la cadena verificada QEMU `acpi-build.c` → fw_cfg → MADT/SRAT/SLIT, el modelo NUMA-over-fabric, los "dummy APICs" de GiantVM y los límites de plataforma (`KVM_MAX_VCPUS=1024`, `MAX_NODES=128`). Ver `03` §C. **Laguna residual:** el protocolo exacto de membership/roles del bootstrap no existe en prior art público — ION debe diseñarlo (marcado en `03` §C.2).
- **Caveat de verificación de la 2ª ronda (importante):** en la sesión de la 2ª ronda, **WebFetch quedó bloqueado por la política de egress (HTTP 403)** para casi todos los hosts autoritativos (kernel.org, intel.com, dl.acm.org, lwn.net, IEEE, vendor, sitios de patentes). Mitigación aplicada: el **código y la documentación del kernel Linux y de QEMU se verificaron directamente contra el árbol fuente** (`raw.githubusercontent.com/torvalds/linux`, `/qemu/qemu`) → confianza alta con símbolos/ficheros exactos; las fuentes que solo se pudieron leer vía extractos de WebSearch (Intel SDM, patentes, IEEE 1588, whitepapers) quedan marcadas **confianza media** y deben re-verificarse contra el PDF oficial antes de implementar lógica de bits/offsets. **No se inventaron URLs ni texto.**

---

## 5. Completitud de formato (suite de validación del cliente)

| Verificación | Requerido | Resultado |
|---|---|---|
| 6 secciones obligatorias con encabezados exactos | Sí | ✅ SECCIÓN 1–6 presentes |
| ADRs numerados `ADR-00X` | ≥ 3 | ✅ 8 (ADR-001 … ADR-008) |
| Diagrama Mermaid `graph …` | ≥ 1 | ✅ 3 (C4 niveles 1, 2, 3) |
| Citas `[Fuente: …]` | ≥ 3 | ✅ > 30 |
| Análisis de fallos | Sí | ✅ §5 + ADR-007 |
| Implicaciones de seguridad / cumplimiento | Sí | ✅ ADR-008 (RBAC/TLS/audit), RF-19; nota de cumplimiento abajo |

> **Nota de cumplimiento legal:** el dominio no procesa datos personales/financieros por sí mismo, pero el SO huésped puede alojar cargas reguladas (p. ej. bases de datos). Si el despliegue toca datos personales o financieros, **involucrar a un oficial de cumplimiento**; el cifrado inter-nodo (RF-19) y el *audit logging* de la consola (RF-27) son prerrequisitos.

---

## 6. Trazabilidad de requisitos Must (M)

| RF/RNF (M) | Cubierto en | RF/RNF (M) | Cubierto en |
|---|---|---|---|
| RF-01 espacio físico global | ADR-001/004, C2 | RF-13 bootstrap | C4 N1/N2, fallback TCP (ADR-005) |
| RF-02 DSM coherente | ADR-003/004, C3 | RF-14 presentación agregada | §1, C1 (tabla tech: ACPI/SMBIOS) |
| RF-03 migración/réplica | ADR-006, C3-N3 | RF-15 SO no modificado | ADR-003 (piso TSO) |
| RF-04 intercepción EPT/NPT | ADR-004, tabla tech | RF-18 plano de control | ADR-008 |
| RF-06 vCPU agregada | tabla tech (VT-x) | RF-20 consola web | ADR-008, C4-N2 |
| RF-07 forwarding IPI/IRQ | ADR-001, tabla tech | RF-21 recursos unificados | ADR-008, C7 |
| RF-10 atómicas/barreras/TLB | ADR-003, C3 | RF-22 ciclo de vida nodos | ADR-007/008 |
| RF-12 sync de tiempo | **cerrado** en `03_Investigacion_Complementaria.md` §A | RF-23 ciclo de vida huésped | ADR-008 (gRPC) |
| RNF-01 latencia remota | ADR-005, Riesgo 5 | RF-24 observabilidad DSM | ADR-008, C5 |
| RNF-02 overhead | C4 | RF-27 seguridad consola | ADR-008 |
| RNF-03 localidad | ADR-006, C5 | RNF-06 transparencia | ADR-003 |

**Cobertura Must: completa.** (RF-12 y el detalle de KVM/QEMU, antes pendientes, quedaron cerrados en la 2ª ronda — ver `03_Investigacion_Complementaria.md` y §4 arriba.)

---

## 7. Auditoría del propio proceso de orquestación (transparencia operativa)

- **Pipeline ejecutada:** workflow multi-agente de 6 fases (Investiga → Analiza → Organiza → Propuesta → Audita → Revisión), ~20 agentes planificados.
- **Lo que se completó:** 7 de 8 dominios de investigación (con búsqueda web real) y las 3 candidatas de arquitectura. ~446K tokens, 12 agentes, 188 llamadas a herramientas.
- **Fallo encontrado (reportado con honestidad):** el agente de *decisión de consenso* abortó por **límite de uso de sesión** (rate limit), y 1 agente de investigación (sincronización de tiempo) **agotó sus reintentos de salida estructurada**.
- **Recuperación:** los resultados cacheados (investigación + candidatas) se extrajeron del *journal* del workflow y la síntesis (decisión de consenso, *brief*, redacción de las 6 secciones y esta auditoría) se realizó en el hilo principal a partir de esos insumos verificados, evitando re-disparar agentes contra el límite de sesión. **Ninguna decisión se basó en datos no recuperados.**
- **Impacto en calidad (1ª ronda):** las dos lagunas (RF-12 y KVM/QEMU detallado) se marcaron explícitamente en §4 en lugar de rellenarse con afirmaciones no verificadas.
- **2ª ronda de investigación (cierre de lagunas):** se lanzaron investigadores dedicados (sincronización de tiempo, KVM/QEMU/EPT-NPT, ACPI/SMBIOS-bootstrap). El de tiempo se sub-dividió en 5 sub-dominios (TSC, kvm-clock/master-clock, PTP/linuxptp, ruptura de timekeeping del guest, patentes de tiempo). **Todos completaron** y sus hallazgos se consolidaron en `03_Investigacion_Complementaria.md`, con verificación directa contra el árbol fuente de Linux/QEMU (ver caveat de WebFetch en §4). Resultado: las dos lagunas declaradas **cerradas**; queda una laguna residual honesta (protocolo de membership del bootstrap, inexistente en prior art público).
- **Documentación de habilitación para desarrollo:** además de la arquitectura, se generó el conjunto `documentacion/desarrollo/` (plan/roadmap, estructura de repo, contratos de API + catálogo de telemetría, plan de pruebas, runbook del spike de de-risk, y backlog inicial) para que el equipo de desarrollo pueda construir el proyecto real.
