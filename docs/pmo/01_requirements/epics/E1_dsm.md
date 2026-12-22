# Epic E1 DSM

> **Phase:** PoC->F1 · **Total story points:** 68 · **Stories:** 7

## Objective
Distributed shared memory that is COHERENT across the network (the heart and bottleneck of the product).

## Success metrics
- C3: zero corruption under concurrency
- Measurable locality rate (RNF-03)
- Measurable reduction of false sharing (sub-page, F1)

## Key risk
The DSM is the historical bottleneck (GiantVM). Critical risk for performance and for x86-TSO correctness.

## Stories

| ID | Title | Priority | SP | Status | Attribution |
|---|---|---|---|---|---|
| US-010 | Access interception via EPT/NPT (TDP MMU hooks) | MUST | 8 | PENDING | HUMAN |
| US-011 | Ivy/MSI write-invalidate protocol per 4 KiB page | MUST | 13 | PENDING | HUMAN |
| US-012 | Page migration/replication and ownership transfer | MUST | 8 | PENDING | HUMAN |
| US-013 | Consistency model ≥ x86-TSO (atomics/barriers) | MUST | 13 | PENDING | HUMAN |
| US-014 | Distributed directory (dynamic distributed manager) | SHOULD | 8 | PENDING | HUMAN |
| US-015 | False sharing detection + sub-page twin/diff | SHOULD | 13 | PENDING | HUMAN |
| US-016 | Batching/merging of invalidations over RDMA | SHOULD | 5 | PENDING | AI_ASSIST |

> Acceptance criteria (Gherkin) and dependencies per story: see `../product_backlog.json`.
