# BL-1172: bb:blocking, the full blocking chain: footprint record

Backlog: BL-1172 (item 10). Rule: `LOAD-NOT-DURATION.md`. Byte figures are estimated by reading the code; tests ran over fakes only (2026-12-15).

## What changed

A new extra sampler, `bb:blocking` (`internal/bbsql/extras_blocking.go`), modelled on the existing `bb:waiting`: one new allowlisted statement, one new sample kind (`blocking`, Everything tier, same cadence as `bb:waiting`), and a pure read-time helper, `bbsql.ChainDepth`, that a reader (not the recorder) applies to the decoded rows.

- Source: `sys.dm_os_waiting_tasks AS w LEFT JOIN sys.dm_exec_requests AS r ON r.session_id = w.session_id LEFT JOIN sys.dm_exec_requests AS b ON b.session_id = w.blocking_session_id`, `TOP 65` (64 kept), one blocked user task per row.
- Output: `bk_spid`, `bk_blocker` (session numbers), `bk_wait_type`, `bk_wait_ms`, `bk_class` (a closed-list resource class matched by a `CASE` over the documented prefix of the blocked request's `r.wait_resource` in SQL; no description column is touched and the text is never selected or output), `bk_qhash`, `bk_blocker_qhash` (the usual `0x`-plus-16-hex fingerprints, or absent).
- `ChainDepth` (`internal/bbsql/chain.go`) adds depth, head and cycle-detection over the rows of one sample, at read time; the recorder never stores a chain, only the flat numbers above.

## Budget

| Resource | Budget | Why |
|---|---|---|
| SQL statements | +1 (`bb:blocking`) | one new allowlisted statement, Everything tier, same as `bb:waiting`/`bb:locks` |
| SQL sources | +1 approved FROM clause | `sys.dm_os_waiting_tasks` with two `LEFT JOIN`s back onto `sys.dm_exec_requests`; no new DMV beyond ones already read by `bb:requests` and `bb:waiting` |
| CPU on the server | one row-capped read (`TOP 65`) plus a `CASE` match (13 branches) per row | bounded by the row cap; no sort, no XML, no text build |
| Memory, disk | at most 64 rows kept per tick | same cap family as `bb:waiting`/`bb:locks` (`CapBlocking = 64`) |
| Row bytes | at most about 150 bytes per row widest case (two 18-character hashes, a 60-character wait type, five numbers) | per-row budget is the same shape as `bb:requests`' identity columns; no per-tick byte test added here (see Not measured) |
| Read-time cost | `ChainDepth` is O(rows) amortised (memoized), bounded by `CapBlocking` | pure Go over already-decoded rows, no SQL, no file I/O |

## Tests that hold it

`internal/bbsql/extras_blocking_test.go`: registration (Everything tier only, same cadence as `bb:waiting`), the `TOP 65`/cap 64 contract, the lint (the statement never names `resource_description`; no lint carve-out is used), column-key mapping, decode of a good row, the all-zero hash normalized to absent, rejection of an out-of-range session, a self-block, a wait type or class outside their closed shapes, a malformed hash, a missing/null required column and an unknown column (with no leak in the error), and the row cap. `internal/bbsql/chain_test.go`: a single head, a chain of three, a fan-out, a two-session cycle, a self-block, a missing blocker row read as a head, an over-cap sample, and that the result does not depend on row order. `internal/blackbox/sqlsamples_blocking_test.go`: the reader adds the chain at read time and never stores it, and refuses the same bad shapes the writer would never produce. `internal/bbsql/cost_budget_test.go` pins the statement's load note and row cap.

## Not measured

The T-SQL was not run: no SQL Server was available, so the real behaviour of the `bk_class` `CASE` match against live `wait_resource` text (a request whose wait_resource is empty or in another form reads as `OTHER`) and the actual CPU/row-byte cost on a busy, heavily blocked instance are to be measured on a SQL Server (BL-1173 overhead run), not assumed from this record.
