# Plan: any From/To range in Open charts (detailed)

Basis: context.md, decisions.md (D-001, D-002), spec.md (REQ-001..014), approved prototype docs/prototypes/open-charts-time-range/prototype.html.
Excluded: see spec "Not in scope". Commit per phase; push only claude/project-thread-mwydrq; tools/ci/prepush.sh before every push; no PR unless asked.

## Design (shared by all tasks)
- Stateless chunks on the existing series operation, newest first. No new collector, route or server-side session.
- ReadSamples already reads whole hourly files newest first and drops the file that breaks the budget with everything older, so "covered from" = the hour of the oldest kept file, a clean boundary. The one exception (the newest file alone breaks the budget) stays "limited" and its range is shown not loaded.
- From/To are frozen at Show; one bucket size is chosen from the whole range; every chunk edge is start + k*bucket, never a calendar day.
- A limited chunk is continued from coveredFrom; nothing unread is counted as loaded or as not recorded.
- bbMaxSpan and bbMaxWindow are shared by other operations and stay. Series gets its own window rule.
- INV-1 per-read budgets unchanged. INV-2 cancel stops further reads. INV-3 line/point/group/rate limits unchanged. INV-4 ranges <= 24 h answer as before plus new fields.

## Graph
T0 -> T1 -> T2 -> {T3 -> T4, T5}; {T3, T5} -> T6; {T4, T6} -> T7 -> T8
Frontier: T0. Parallel: T3 with T5.

| Phase | Tasks | Risk |
|---|---|---|
| 01-read | T0, T1, T2 | high |
| 02-surfaces | T3, T4, T5 | high |
| 03-prove | T6, T7, T8 | medium |

| REQ | Task |
|---|---|
| 001, 005, 006, 012, 013, 014 | T4 |
| 002, 003 | T2, T3, T5 |
| 004, 008 | T2, T3, T5 |
| 007, 011 | T1, T3, T4 |
| 009 | T1, T2, T5 |
| 010 | T6 |

## Cross-phase and final proof
- Live on this PC: 7-day preset's first point matches the oldest saved reading in that window; a 15-day pick warns; record wall time and peak heap.
- prepush.sh green, fidelity no FAIL, merge-sentinel no open blocker.
- Code Mode: schema/type tests only; report as not verified live.
- Rollback: revert the commits; no stored data or format changes.
