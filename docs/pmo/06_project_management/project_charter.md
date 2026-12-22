# Project Charter — ION Server

> Project charter (ISO 21500 — integration). It authorizes the work and sets the governance framework.

## 1. Purpose and justification
Build a resource-aggregation hypervisor (many-to-one) that presents N physical nodes as a single VM to an unmodified Linux. Justification: run memory-intensive workloads that do not fit on a single server without rewriting the application. See `00_vision/product_vision.md`.

## 2. Measurable objectives (high level)
- **O1:** Pass **Gate 0** (DSM de-risk) with evidence of coherence and latency.
- **O2 (PoC):** Meet ERS criteria C1-C3 on 2-4 nodes.
- **O3 (Product):** Meet C4-C6 for a specific target workload, within RNF-02.

## 3. Scope
Included: coherent DSM, aggregated vCPU, time synchronization, presentation/bootstrap, distributed I/O, locality, fault tolerance, control plane/console. Excluded: interactive workloads, GPU/FPGA across nodes, Windows in the initial phase, replacing K8s/Slurm/MPI (ERS §2.3).

## 4. Milestones / governance by gates
| Gate | What it decides |
|---|---|
| **Gate 0** | DSM feasibility + freedom-to-operate → project go/no-go. |
| PoC Gate | C1-C3 → enables Phase 1. |
| Product Gate | C4-C6 → enables scaling/Phase 2. |

## 5. Organization and work model
**AI-intensive team with gates**, human-in-the-loop. Attribution in `team_agreement.yaml`. Low-level correctness is led by a senior human kernel engineer; the AI produces control plane, telemetry, tests and scaffolding under review.

## 6. Assumptions and constraints
- Homogeneous x86-64 HW with VT-x/EPT + RDMA (InfiniBand in the PoC); dedicated fabric.
- Target workloads: compute/memory-intensive with low I/O (non-interactive).
- Weekly cadence, initial velocity 15 SP, factor 0.85.

## 7. High-level risks
DSM (bottleneck), failure surface ~N×, patent US 10,853,119, multi-year effort, team profile. Details in `docs/architecture/00_ION_Server_Architecture.md` §5.

## 8. Regulatory compliance
ISO 9001, 25000, 27001, 42001, 21500, 29148 (see `../iso_compliance_map.md`).

## 9. Authorization
Project authorized to start **Phase 0**. Commitment to subsequent phases depends on the gates.
