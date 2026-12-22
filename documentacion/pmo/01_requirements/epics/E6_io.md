# Épica E6 IO

> **Fase:** F1 · **Story Points totales:** 21 · **Historias:** 3

## Objetivo
Virtualizacion de I/O distribuida (almacenamiento de arranque + red) por forwarding.

## Métricas de éxito
- Huesped arranca desde almacenamiento remoto
- Red unificada funcional con throughput aceptable

## Riesgo clave
Rendimiento de I/O remota; evaluar vhost-user en el nodo dueno.

## Historias

| ID | Título | Prioridad | SP | Estado | Atribución |
|---|---|---|---|---|---|
| US-060 | Forwarding PIO/MMIO al nodo dueño | SHOULD | 8 | PENDING | HUMAN |
| US-061 | Almacenamiento de arranque vía nodo dueño | SHOULD | 5 | PENDING | AI_ASSIST |
| US-062 | Red unificada (virtio/vhost-user) | SHOULD | 8 | PENDING | AI_ASSIST |

> Criterios de aceptación (Gherkin) y dependencias por historia: ver `../product_backlog.json`.