# BL-1004 P-01: deadlock markers and top statements in the series answer: footprint record

Backlog: BL-1004 (packet P-01). Rule: [LOAD-NOT-DURATION.md](LOAD-NOT-DURATION.md). Figures were measured over synthetic samples (2026-12-22). NOT run on a real recording.

## What changed

Read-time only, in the server's series answer (`bbSeriesAnswer`, the one answer the web, the CLI, MCP and Code mode read). No SQL statement, no recorder change, no new collector, no line added to `lines[]`.

| Part | Where | What it reads |
|---|---|---|
| `markers[]` kinds `deadlock` and `deadlock-seen` | `internal/server/blackbox_sqldeadlocks.go`, called from the marker build in `blackbox_series.go` | The deadlock times already in the `deadlocks` (and legacy `health`) samples, and the host counter readings already in the host samples. |
| `sql.topStatements`, `sql.topStatementsState` | `internal/server/blackbox_sqltop.go`, called from `bbSQLSummary` | The `qhash` samples the route already reads for the `sqlDmv.qhash` lines. |
| `sql.deadlocksState`, `sql.deadlocksCut`, `sql.deadlocksTotal` | `blackbox_sqldeadlocks.go` | The same samples as the markers. |

The deadlock counter key is `sqlHost.<instance>.deadlocksPerSec`, with the instance named by `sqlInstanceLabel` (`internal/blackbox/sqlhost.go`): `sqlHost.MSSQLSERVER.deadlocksPerSec` for a default instance, `sqlHost.<NAME>.deadlocksPerSec` for a named one. It is PDH `Locks(_Total)\Number of Deadlocks/sec` (`sqlhost.go`, field `deadlocksPerSec`), a rate in every profile, Standard included.

Decisions as the owner answered them (23 Dec 2026), built 1 Jan 2027: D-2 (both sources, no double count: a counter marker carries `about`, the rate times one recorder interval less the exact times of the same instance in it, and is left out only when they account for all of them; an unknown instance takes each exact time off a reading's total once) and D-6 A (`planSeen`, "a new plan was seen", with `newPlan` and `planBefore`). The about number reads no more than before: the rate and times are in samples already read. D-7 A (owner, 2026-12-08) does not change this read side.

## Budget

- **24 hours (REQ-050).** At most 288 `qhash` samples (one every 5 minutes) of at most 50 rows: 14,400 rows, one pass. Test `TestBL1004TopStatementsBudget`: 411 allocations, limit 515 (first run plus 25%).
- **7 days (`bbMaxSpan`, the longest window the route allows).** At most 2,016 samples and 100,800 rows, one pass, never cut to a shorter span: the walk uses every `qhash` sample the `sqlDmv.qhash` lines sum. Test `TestBL1004TopStatementsSevenDayBudget`: 411 allocations, limit 515. Allocations grow with the distinct statements and plans in the window, not with the samples.
- **Answer size.** At most 20 statements, each with at most 8 plan hashes (`plansMore` counts the rest), and at most 50 deadlock markers of both kinds, newest kept (`deadlocksCut` and `deadlocksTotal` say how many were left out), so the recorder's own notes keep room under the MCP marker cap of 100.
- **Deadlock markers.** One pass over the deadlock samples, one over the counter readings above 0, one binary search per such reading.
- **Recording path.** Nothing runs on the recorder, so there is no throttled marker: nothing here can slow a recording.

## Not measured

- Not measured live: no real recording with `bb:qhash` or `bb:deadlocks` rows has been read through this code (UK-01 is not on Deep; live proof is packet P-08). Evidence is synthetic rows only.
- The counter key above is read from the code, not from a live answer.
- CPU time of the walk on the owner's PC for a full 7-day window was not timed; only allocations are bounded by tests.
