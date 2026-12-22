# spec.md — US-111: Topología visual + mapa de calor de páginas/vCPU (consola)

> **Feature:** `US-111-topologia-visual-heatmap` · **Épica:** E11 Consola · **Prioridad:** SHOULD · **SP:** 5
> **Estado:** `ACCEPTED` ✅ — aprobada el 2026-06-29 (PO, al comprometer el Sprint 4). Spec creada en Sprint 4 (US-111 carecía de spec; P4 exige spec ACCEPTED antes de codificar).
> **Trazabilidad:** RF-21, RF-24 · backlog `US`=US-111 · depende de US-110 (consola MVP).
> **Foco SDD:** el QUÉ y el PORQUÉ. El CÓMO vive en `plan.md`/tasks.

## 1. Contexto de negocio (BRS — ISO 29148)
La consola MVP (US-110) ya muestra recursos unificados y métricas en vivo. US-111 añade una **vista de topología** del clúster y un **mapa de calor** de la ubicación/actividad de páginas y vCPU por nodo, para que el operador entienda de un vistazo dónde está la carga y la localidad (RF-21/RF-24). Parte del PoC funcional (criterio C7: operar sin CLI por nodo).

## 2. User scenario (StRS)
Como operador quiero ver la **topología** de nodos y un **heatmap** de páginas/vCPU en tiempo real, para diagnosticar localidad y reubicación sin CLI por nodo.

## 3. Acceptance scenarios (Given/When/Then)
- **AS-1:** Dado datos de telemetría del plano de control, Cuando abro la vista de topología, Entonces se renderiza el clúster (nodos + roles) y un mapa de calor de localidad/accesos por nodo, actualizado vía **SSE** en tiempo real.
- **AS-2:** Dado el RBAC activo (US-120), Cuando cargo la vista sin token o con uno inválido, Entonces no se muestran datos (la API responde 401) y la vista lo indica.

## 4. Functional requirements
- **FR-001** — La consola debe renderizar una **topología** del clúster (nodos, roles, estado) a partir de la vista agregada (RF-21).
- **FR-002** — La consola debe mostrar un **mapa de calor** por nodo de la actividad/localidad (p. ej. tasa local/remota, accesos) alimentado por la telemetría `ion_*` (RF-24), actualizado por **SSE**.
- **FR-003** — La vista debe ser **autocontenida** (sin dependencias externas/CDN: SVG/canvas vanilla) y reusar el proxy + RBAC de la consola (US-110/US-120).

## 5. Edge cases
- Nodo no alcanzable: se representa como degradado (no rompe la vista; INV-2).
- Telemetría en cero (reposo): heatmap neutro, sin falsos positivos.
- Cliente sin permisos: 401/403 manejado por la UI sin exponer datos.

## 6. Success criteria (medibles — ISO/IEC 25010)
1. Adecuación funcional: AS-1/AS-2 verificados (topología + heatmap por SSE).
2. Usabilidad: el operador ubica la carga por nodo sin CLI.
3. Portabilidad/seguridad: cero dependencias externas; respeta RBAC (US-120).

## 7. Key entities
- **Vista de topología** (nodos + roles, derivada de `AggregateView.PerNode`).
- **Celda de heatmap** por nodo (intensidad = localidad/accesos del catálogo `ion_*`).

## 8. Verificación (CoVe-RAG)
| Pregunta | Fuente | OK |
|---|---|---|
| ¿La feature traza a un RF del ERS? | RF-21, RF-24 | ✅ |
| ¿Respeta independencia plano control/datos? | §2.4-g / ADR-008 (consola = presentación) | ✅ |
| ¿Tiene criterios de calidad medibles? | §6 (ISO 25010) | ✅ |
| ¿Reusa el contrato existente? | US-110 (proxy) + US-120 (RBAC) | ✅ |

## 9. Mapa ISO
- **ISO 9001:** esta spec es registro de diseño (ACCEPTED con revisor).
- **ISO 25010:** §6 (functional_suitability, usability).
- **ISO 29148:** §1-§2 (BRS/StRS) separados de §4 (FR técnicos).

### Aprobación (P7)
- [x] **Product Owner — ACCEPTED 2026-06-29** (al comprometer el Sprint 4). Revisión técnica/seguridad vía auditoría MoE o humana al cierre (DoD).
