# Architecture Decision Records — index

The foundational architecture decisions of ION Server are already recorded (full ADR format: context, decision, alternatives, consequences, sources) in:

- [`../../../../arquitectura/00_ION_Server_Architecture.md`](../../../../arquitectura/00_ION_Server_Architecture.md) — **Section 2 (ADR-001 … ADR-008)**:
  - ADR-001: Type II (hosted) vs Type I bare-metal hypervisor
  - ADR-002: Clean-room reconstruction on modern QEMU-KVM
  - ADR-003: Consistency model with x86-TSO floor
  - ADR-004: Ivy/MSI coherence + distributed directory + sub-page
  - ADR-005: RDMA interconnect (InfiniBand PoC)
  - ADR-006: Heuristic locality → ML
  - ADR-007: Predictive fault tolerance + hot-spare
  - ADR-008: Decoupled control plane

## New ADRs
Every **new** architectural decision (not covered above) is recorded here as `adr_{NNN}_{titulo}.md` using the contract template (date/status/deciders → Context / Decision / Consequences), and is linked from the `spec.md`/`plan.md` that originates it. Numbering continues from ADR-009.
