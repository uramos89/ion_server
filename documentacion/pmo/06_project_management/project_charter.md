# Project Charter — ION Server

> Acta de constitución del proyecto (ISO 21500 — integración). Autoriza el trabajo y fija el marco de gobierno.

## 1. Propósito y justificación
Construir un hipervisor de agregación de recursos (many-to-one) que presente N nodos físicos como una sola VM a un Linux no modificado. Justificación: ejecutar cargas memoria-intensivas que no caben en un solo servidor sin reescribir la aplicación. Ver `00_vision/product_vision.md`.

## 2. Objetivos medibles (alto nivel)
- **O1:** Superar el **Gate 0** (de-risk de la DSM) con evidencia de coherencia y latencia.
- **O2 (PoC):** Cumplir C1-C3 del ERS sobre 2-4 nodos.
- **O3 (Producto):** Cumplir C4-C6 para una carga objetivo concreta, dentro de RNF-02.

## 3. Alcance
Incluido: DSM coherente, vCPU agregada, sincronización de tiempo, presentación/bootstrap, I/O distribuida, localidad, tolerancia a fallos, plano de control/consola. Excluido: cargas interactivas, GPU/FPGA entre nodos, Windows en fase inicial, sustituir K8s/Slurm/MPI (ERS §2.3).

## 4. Hitos / gobierno por gates
| Gate | Qué decide |
|---|---|
| **Gate 0** | Viabilidad de la DSM + freedom-to-operate → go/no-go del proyecto. |
| Gate PoC | C1-C3 → habilita Fase 1. |
| Gate Producto | C4-C6 → habilita escalado/Fase 2. |

## 5. Organización y modelo de trabajo
Equipo **IA-intensiva con gates** human-in-the-loop. Atribución en `team_agreement.yaml`. La correctitud de bajo nivel la lidera un humano senior de kernel; la IA produce plano de control, telemetría, pruebas y andamiaje bajo revisión.

## 6. Supuestos y restricciones
- HW homogéneo x86-64 con VT-x/EPT + RDMA (InfiniBand en PoC); fabric dedicado.
- Cargas objetivo computo/memoria-intensivas con E/S baja (no interactivas).
- Cadencia semanal, velocidad inicial 15 SP, factor 0.85.

## 7. Riesgos de alto nivel
DSM (cuello de botella), superficie de fallo ~N×, patente US 10,853,119, esfuerzo plurianual, perfil de equipo. Detalle en `documentacion/arquitectura/00_Arquitectura_ION_Server.md` §5.

## 8. Conformidad normativa
ISO 9001, 25000, 27001, 42001, 21500, 29148 (ver `../iso_compliance_map.md`).

## 9. Autorización
Proyecto autorizado para iniciar **Fase 0**. El compromiso de fases posteriores depende de los gates.
