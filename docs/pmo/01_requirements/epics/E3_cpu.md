# Epic E3 CPU

> **Phase:** PoC->F1 · **Total story points:** 32 · **Stories:** 4

## Objective
Aggregated vCPU and forwarding of interrupts/IPI/TLB between nodes.

## Success metrics
- nproc = N x C (C1)
- Correct inter-node IPIs
- Coherent remote TLB shootdown (C3)

## Key risk
APICv/AVIC must be disabled inter-node; TLB correctness under load.

## Stories

| ID | Title | Priority | SP | Status | Attribution |
|---|---|---|---|---|---|
| US-030 | Aggregated vCPU presented to the guest | MUST | 8 | PENDING | HUMAN |
| US-031 | Forwarding of inter-node IPIs and interrupts | MUST | 8 | PENDING | HUMAN |
| US-032 | Remote TLB shootdown with ACK | MUST | 8 | PENDING | HUMAN |
| US-033 | vCPU mobility between nodes | SHOULD | 8 | PENDING | HUMAN |

> Acceptance criteria (Gherkin) and per-story dependencies: see `../product_backlog.json`.
