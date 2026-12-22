# Épica E4 Tiempo

> **Fase:** PoC · **Story Points totales:** 18 · **Historias:** 3

## Objetivo
Reloj coherente y monotonico del huesped repartido en N nodos (RF-12).

## Métricas de éxito
- Sin 'clocksource tsc unstable' en operacion normal
- Offset de PHC sub-microsegundo en el fabric (PTP)

## Riesgo clave
El master-clock de KVM asume host unico; ION debe sintetizar el equivalente cross-host.

## Historias

| ID | Título | Prioridad | SP | Estado | Atribución |
|---|---|---|---|---|---|
| US-040 | TSC virtual maestro-anclado (offset/scaling) | MUST | 8 | PENDING | HUMAN |
| US-041 | Propagación de kvmclock desde el maestro | MUST | 5 | PENDING | HUMAN |
| US-042 | PTP (linuxptp) para alinear relojes físicos | SHOULD | 5 | PENDING | AI_ASSIST |

> Criterios de aceptación (Gherkin) y dependencias por historia: ver `../product_backlog.json`.