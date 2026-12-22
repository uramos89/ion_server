# Epic E4 Time

> **Phase:** PoC · **Total story points:** 18 · **Stories:** 3

## Objective
Coherent and monotonic guest clock distributed across N nodes (RF-12).

## Success metrics
- No 'clocksource tsc unstable' in normal operation
- Sub-microsecond PHC offset across the fabric (PTP)

## Key risk
KVM's master-clock assumes a single host; ION must synthesize the cross-host equivalent.

## Stories

| ID | Title | Priority | SP | Status | Attribution |
|---|---|---|---|---|---|
| US-040 | Virtual TSC master-anchored (offset/scaling) | MUST | 8 | PENDING | HUMAN |
| US-041 | kvmclock propagation from the master | MUST | 5 | PENDING | HUMAN |
| US-042 | PTP (linuxptp) to align physical clocks | SHOULD | 5 | PENDING | AI_ASSIST |

> Acceptance criteria (Gherkin) and per-story dependencies: see `../product_backlog.json`.
