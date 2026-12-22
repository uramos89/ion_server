# Product Vision — ION Server

## Visión
Permitir que una aplicación **monolítica sin modificar** consuma la **suma** de CPU, RAM e I/O de varias máquinas físicas como si fueran una sola, mediante un **hipervisor inverso (many-to-one)** sobre el que arranca un Linux no modificado. Es *scale-up virtual sobre hardware scale-out* — el modelo TidalScale/ScaleMP/GiantVM.

## Para quién (cargas objetivo)
Cargas **computo/memoria-intensivas con E/S baja-moderada** y particionables por localidad: bases de datos en memoria (SAP HANA, Oracle, Redis), analítica *batch*, simulación, ML *batch*. **No** para cargas interactivas o sensibles a latencia (restricción física dura, ERS §7.1).

## Propuesta de valor
- Ejecutar problemas que **no caben en un solo servidor** sin reescribir la aplicación para distribuirse (a diferencia de Kubernetes/Slurm/MPI).
- Disponibilidad como diferenciador (detección predictiva + hot-spare, estilo TidalGuard).

## Lo que define el éxito
`nproc`, `lscpu`, `free -h`, `/proc/meminfo` dentro del huésped reportan el **agregado**, y una app monolítica consume memoria de varios nodos sin corrupción (criterios C1-C3 del ERS).

## El riesgo que gobierna todo
La **DSM coherente por red** es el cuello de botella y el determinante de viabilidad. Por eso el proyecto es *gate-driven*: el primer hito es el **spike de de-risk de la DSM** (Gate 0).

## Anti-visión (lo que NO somos)
No es migración de procesos (MOSIX), no es un framework de cómputo distribuido (K8s/Slurm/MPI/Ray), no es para cargas interactivas.
