# Epic E6 IO

> **Phase:** F1 · **Total story points:** 21 · **Stories:** 3

## Objective
Distributed I/O virtualization (boot storage + network) via forwarding.

## Success metrics
- Guest boots from remote storage
- Unified network functional with acceptable throughput

## Key risk
Remote I/O performance; evaluate vhost-user on the owner node.

## Stories

| ID | Title | Priority | SP | Status | Attribution |
|---|---|---|---|---|---|
| US-060 | PIO/MMIO forwarding to the owner node | SHOULD | 8 | PENDING | HUMAN |
| US-061 | Boot storage via the owner node | SHOULD | 5 | PENDING | AI_ASSIST |
| US-062 | Unified network (virtio/vhost-user) | SHOULD | 8 | PENDING | AI_ASSIST |

> Acceptance criteria (Gherkin) and per-story dependencies: see `../product_backlog.json`.
