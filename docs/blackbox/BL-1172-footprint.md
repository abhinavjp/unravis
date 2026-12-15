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
| CPU on the server | one read of `sys.dm_os_waiting_tasks` joined twice to `sys.dm_exec_requests`, a `CASE` match (12 branches) per row, and an `ORDER BY` wait time over all blocked tasks before `TOP 65` | the reply is bounded by the row cap, but the engine reads and sorts every blocked task first: on a heavily blocked server that is the cost to measure (the overhead run, packet item 14), not assumed small |
| Memory, disk | at most 64 rows kept per tick | same cap family as `bb:waiting`/`bb:locks` (`CapBlocking = 64`) |
| Row bytes | a widest-case row is about 240 bytes of JSON (two 18-character hashes, a 60-character wait type, the class, five numbers), so a full 64-row sample is about 15 KB | no per-tick byte test added here (see Not measured) |
| Read-time cost | `ChainDepth` is O(rows) amortised (memoized), bounded by `CapBlocking` | pure Go over already-decoded rows, no SQL, no file I/O |

## Tests that hold it

`internal/bbsql/extras_blocking_test.go`: registration (Everything tier only, same cadence as `bb:waiting`), the `TOP 65`/cap 64 contract, the lint (the statement never names `resource_description`; no lint carve-out is used), column-key mapping, decode of a good row, the all-zero hash normalized to absent, rejection of an out-of-range session, a self-block, a wait type or class outside their closed shapes, a malformed hash, a missing/null required column and an unknown column (with no leak in the error), and the row cap. `internal/bbsql/chain_test.go`: a single head, a chain of three, a fan-out, a two-session cycle, a self-block, a missing blocker row read as a head, an over-cap sample, and that the result does not depend on row order. `internal/blackbox/sqlsamples_blocking_test.go`: the reader adds the chain at read time and never stores it, and refuses the same bad shapes the writer would never produce. `internal/bbsql/cost_budget_test.go` pins the statement's load note and row cap.

## Not measured

The T-SQL was not run: no SQL Server was available, so the real behaviour of the `bk_class` `CASE` match against live `wait_resource` text (a request whose wait_resource is empty or in another form reads as `OTHER`) and the actual CPU/row-byte cost on a busy, heavily blocked instance are to be measured on a SQL Server (the overhead run, packet item 14), not assumed from this record.

## Known limits (from the independent review, stated here so nobody assumes more than is there)

- A blocked task whose blocker is an orphaned distributed transaction (-2) or a deferred-recovery transaction (-3) is not a row: only real session numbers are recorded.
- System sessions (number 50 and below) are not rows, so a chain that runs through one is cut there: the user session blocked by it names the system session as the head.
- A connection with several requests (MARS) or a parallel request can appear in more than one row. The read-time chain picks the row with the longest wait for each session. The class comes from the blocked request's own wait resource, which for a parallel request describes the coordinator, so a worker's lock class can read OTHER.
- A sample the service cut at its row cap gives only the task count, the longest wait and the class counts (lower bounds). Heads, depth, cycles and per-head figures are left out, because the dropped rows could change every one of them.
- An empty answer from the server records no sample (the same rule as bb:waiting), so a recovery shows as a gap, not as a zero.
- The figures serve who blocks what by head, depth and fingerprint, not every blocked-to-blocker edge. The edge list stays in the recording.
- Under the Standard profile the kind is not recorded: the readers do not yet say "not recorded because of the profile" per kind (BL-1173, the Doctor work).
