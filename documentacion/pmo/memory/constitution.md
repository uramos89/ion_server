# ION Server — Constitution (Gobierno del Proyecto)

> Artefacto raíz de gobierno (Fase 0 SDD). Combina los principios de **Spec-Driven Development** (GitHub Spec Kit) con la **Guía Scrum 2020** y la conformidad con las normas **ISO 9001, 25000, 27001, 42001, 21500, 29148**.
> Toda especificación (`spec.md`), plan (`plan.md`) y tarea (`tasks.md`) **debe** ser trazable a esta constitución. Cambios a este documento se aprueban en la Retrospectiva (Inspección y Adaptación) por un humano.
>
> **Versión:** 1.0.0 · **Estado:** ACCEPTED · **Ratificada por:** Product Owner + Scrum Master (humano) · **Última actualización:** 2026-06-25

---

## 1. Principios fundacionales (no negociables)

### P1 — Library-First
Cada funcionalidad comienza como una **librería independiente y testeable de forma aislada**, no como código acoplado a la aplicación. Para ION Server esto mapea a los subsistemas de `codigo/dataplane/` (dsm, vcpu, time, io, boot, ft) y a los módulos Go de `codigo/control-plane/` (ver `documentacion/desarrollo/11_Estructura_del_Repositorio_y_Entorno.md`).

### P2 — Mandato de Interfaz de Línea de Comandos (CLI)
Toda librería **debe** exponer una interfaz de texto (CLI o API verificable) que permita su validación por humanos **y** por agentes IA sin GUI. Justificación operativa: el equipo es IA-intensiva con gates; los agentes verifican por texto. Ejemplos: el spike de DSM expone un binario de prueba con salida textual de latencias/coherencia; el agente de nodo expone `/metrics` y `gRPC`.

### P3 — Imperativo Test-First
Las pruebas **preceden** a la implementación y forman parte de la *Definition of Done* (ver `03_development/definition_of_done.yaml`). Para subsistemas de bajo nivel (DSM/vCPU), el *gate de coherencia* (litmus x86-TSO, criterio C3) es bloqueante: ninguna implementación se acepta sin su prueba de correctitud verde.

### P4 — Transparencia (la especificación es el artefacto central)
`spec.md` es la unidad atómica de comunicación, comprensible por negocio e ingeniería. **El código se deriva de la especificación, no al revés.** Está prohibido escribir código de implementación fuera del contexto de una spec aprobada.

### P5 — Inspección y Adaptación
Tras cada Sprint, la especificación, los planes y esta constitución pueden refinarse con base en la Sprint Review y la Retrospectiva. El ciclo se cierra con un **Informe de Verificación de Fidelidad de la Especificación** (spec.md vs. implementación).

### P6 — Cumplimiento Normativo trazable
Toda decisión de arquitectura o proceso **debe** ser justificada y rastreable a un requisito de las normas ISO adoptadas (ver §3 y `iso_compliance_map.md`). Sin evidencia ISO mapeada, una historia no puede cerrarse.

### P7 — Human-in-the-Loop sobre el "qué" y el "porqué" *(restricción negativa del agente)*
El razonamiento estratégico —el **qué** (alcance de la spec) y el **porqué** (objetivo de negocio)— **requiere aprobación humana explícita** antes de pasar a `plan.md`. Los agentes IA ejecutan el **cómo** dentro de specs ya aprobadas. Una `spec.md` permanece en estado `PROPOSED` hasta que un humano la marca `ACCEPTED`.

### P8 — Cuello de botella Human-in-the-Loop (predictibilidad)
El rendimiento de los agentes autónomos se limita a la **capacidad de revisión del equipo humano**. Un backlog de Pull Requests no verificados destruye la predictibilidad del sprint; los PRs sin revisar cuentan como trabajo *no hecho*.

---

## 2. Cómo se gobierna ION Server (aplicación específica)

- **Naturaleza del proyecto:** ingeniería de sistemas de muy bajo nivel (hipervisor/kernel/DSM), no aplicación convencional. El riesgo dominante es la **DSM coherente por red** (ver `documentacion/arquitectura/00_Arquitectura_ION_Server.md`).
- **Gobierno por gates:** el proyecto es *gate-driven*. **Ningún sprint de implementación de producto se compromete antes de superar el Gate 0** (spike de de-risk de la DSM + dictamen *freedom-to-operate* de la patente US 10,853,119). Ver `01_requirements/release_plan.yaml`.
- **Modelo de equipo (IA-intensiva + gates):** la atribución de trabajo (Work Attribution) sigue `06_project_management/team_agreement.yaml`. Regla dura: el trabajo de **correctitud de bajo nivel y consistencia** (DSM, atómicas, x86-TSO) lo lidera un humano senior de kernel; los agentes IA producen el plano de control, telemetría, pruebas y andamiaje, siempre tras un gate de revisión humana.
- **Las decisiones arquitectónicas** ya tomadas viven como ADRs en `documentacion/arquitectura/00_Arquitectura_ION_Server.md` (ADR-001…008); nuevos ADRs se registran en `02_design/architecture/adr/`.

---

## 3. Marco de conformidad ISO (genoma de calidad embebido)

Las seis normas son obligatorias para ION Server. Cada una impone controles verificables en la spec/plan/DoD:

| Norma | Qué exige en este proyecto | Dónde se evidencia |
|---|---|---|
| **ISO 9001** (Cl. 8.3 Diseño y desarrollo) | Proceso de desarrollo definido, documentado y controlado; `spec.md` como registro de requisitos de diseño con revisión/aprobación. | `spec.md` (estado ACCEPTED + revisor), `definition_of_done.yaml` |
| **ISO/IEC 25000–25010** (SQuaRE) | Criterios de éxito con atributos de calidad **medibles** (fiabilidad, eficiencia de rendimiento, seguridad, mantenibilidad). Si faltan, el agente crea automáticamente una tarea para definirlos. | Sección *Success criteria* de cada `spec.md`; `04_testing/test_strategy.yaml` |
| **ISO/IEC 27001** (Seguridad) | Controles de seguridad explícitos en `plan.md` (cifrado inter-nodo RF-19, RBAC/TLS/auditoría RF-27); validación de seguridad en el DoD. | `plan.md`, `definition_of_done.yaml`, ADR-008 |
| **ISO/IEC 42001** (Gestión de IA) | Para la Fase 2 (ML de localidad y predicción de fallos): gobernanza de riesgos, control de sesgo, métricas de desempeño del modelo y *fallback* determinista. | `spec.md` de features ML, `iso_compliance_map.md` |
| **ISO 21500** (Gestión de proyecto) | La descomposición (`plan.md`/`tasks.md`) cubre integración, alcance, tiempo, costo, calidad, recursos, comunicaciones, riesgos y adquisiciones. | `release_plan.yaml`, `06_project_management/` |
| **ISO/IEC 29148** (Ingeniería de requisitos) | `spec.md` separa requisitos de negocio (BRS) de los de stakeholders (StRS) y de los técnicos; requisitos verificables y sin ambigüedad. | Estructura de `spec.md` (§ negocio vs técnica) |

**CoVe-RAG (anti-alucinación):** antes de entregar cualquier `spec.md`, el agente genera un conjunto de *preguntas de verificación* y las responde **exclusivamente** con esta constitución o las normas ISO citadas, comparando de forma cruzada. La sección *Verificación (CoVe)* de cada spec documenta este paso.

---

## 4. Reglas globales de formato (obligatorias)

- **Story Points:** estrictamente Fibonacci → `1, 2, 3, 5, 8, 13, 21`.
- **Prioridad:** MoSCoW → `MUST | SHOULD | COULD | WONT`.
- **Criterios de aceptación:** Gherkin con 3 cláusulas (`Dado que… / Cuando… / Entonces…`). Múltiples escenarios separados por `---`.
- **Definition of Ready / Done:** una historia pasa a `READY` solo si cumple `definition_of_ready.yaml`; se marca `DONE` solo tras `definition_of_done.yaml` (que incluye evidencia ISO).
- **Estados de historia:** `PENDING → READY → IN_PROGRESS → DONE`.

---

## 5. Enmiendas

Este documento es vivo. Las enmiendas se proponen en la Retrospectiva, se registran con incremento de versión semántica y requieren aprobación humana (Product Owner + Scrum Master). El historial de enmiendas se anota al pie de este archivo.

| Versión | Fecha | Cambio | Aprobado por |
|---|---|---|---|
| 1.0.0 | 2026-06-25 | Constitución inicial de ION Server | PO + SM (humano) |
