# Security review brief for BL-810 and BL-822 (self-contained, for a reviewer with no context)

Unravis Blackbox is a read-only recorder that runs on a customer's Windows server. Its SQL service connects to SQL Server and may send ONLY a fixed allowlist of statements. Each statement is checked at init by a restricted grammar (`lintStatement` in `internal/bbsql/allowlist.go`) and at every send by exact text equality (`IsAllowed`). The C8 ceiling checks that the login has no more than `VIEW SERVER STATE` (`VIEW SERVER PERFORMANCE STATE` on SQL Server 2022 and later) and nothing writable. Results are typed, capped rows written to local NDJSON; no query text, plan, handle, login, host name, address or URL may leave the server. Nothing here has been run against a real SQL Server.

Review `git diff` of the branch (base: master) for these files only.

## Diff scope

1. `internal/bbsql/allowlist.go`
   - `lintBannedColumns` gains `event_data`. The substring `query_plan` stays in the list unchanged.
   - `lintStatementFrags`: `bb:deadlocks` must equal the reviewed constant `stmtDeadlocks` byte for byte, and the new source text `deadlockSource` is refused for any other statement id. (`registerExtraStatement` adds the source to `lintApprovedFrom` at init, as for every extra; the id check is what narrows it.)
2. `internal/bbsql/extras_qhash.go` (BL-822): two exact fragments, `qPlanProjection` = `CONVERT(varchar(18), query_plan_hash, 1) AS qplanhash,` and `qPlanGroup` = `GROUP BY query_hash, query_plan_hash` plus a newline, are passed through the existing `extraLintFrags` mechanism (the same one `bb:qtext` uses). Each fragment is removed ONCE from the text before the banned-substring scan; the whole text still goes through the keyword, single-SELECT and approved-source checks. The ban on `query_plan` is not weakened for any other statement.
3. `internal/bbsql/extras_deadlocks.go` (BL-810, new). The statement is:
   `SELECT TOP 33 timestamp_utc, CAST(1 AS int) AS deadlock_count FROM sys.fn_xe_file_target_read_file(N'system_health*.xel', NULL, NULL, NULL) WHERE object_name = N'xml_deadlock_report' ORDER BY timestamp_utc DESC`, with the standard session prefix and tag. `event_data` is never selected, cast or parsed. Deep tier only, once an hour.
4. `internal/bbsql/errors.go` and `conn.go`: SQL error 207 naming `'timestamp_utc'` on this one statement becomes the fixed status `CodeNotSupported` (no driver text). `extras.go`: the handler for that code (no strike, no latch), and a small `extraCheckpoint` hook that puts the deadlock cursor back if writing the sample fails.
5. Read side: `internal/bbsql/readback.go`, `internal/blackbox/sqlsamples.go`, `internal/server/blackbox_sqlseries.go` and `blackbox_series.go`, `internal/mcp/blackbox.go`, CLI help and schema, capabilities and Code mode golden files. They validate and draw `qhash` rows (with the optional `qPlanHash`) and `deadlocks` rows (fixed kind `deadlock` plus a time). Selectors `sqlDmv.health` and `sqlDmv.qhash` filter lines in MCP.
6. Catalog (`internal/blackbox/items/catalog.json`): a `deadlocks` check in the Deep profile only. A one-line count in `web/tests/blackbox.checks.model.test.cjs` needs a matching change that is not in this diff.

## Threat model

- The SQL connection is trusted for neither content nor size: replies are capped by `TOP`, by the row caps and by typed column rules, and a reply with an unknown or wrongly typed column is refused.
- The directory that `system_health*.xel` resolves to is under the control of a privileged SQL administrator, who could place or alter files. The statement projects only a timestamp and a constant, so file content is not returned, but check this.
- A tampered recording or reply must not put free text into a sample, an error or a series key. Fingerprints are unsalted (the same on every server), so they can correlate recordings; a guessed query shape can be confirmed by anyone with a SQL Server. This was already true for `query_hash`.
- No write, no new permission beyond `VIEW SERVER STATE`, no new login or credential. The C8 ceiling is unchanged and still checked on every physical connection.
- The file function accepts arbitrary paths and returns whole event bodies. That is why the source is allowed for one statement id, pinned to one exact text, and `event_data` is banned everywhere.

## Questions to answer

1. Can either `bb:qhash` fragment hide a banned identifier? Try: the text of `sys.dm_exec_query_plan`, `query_plan`, `query_plan_text`, `dm_exec_text_query_plan`, `dm_exec_query_plan_stats`, `query_plan_hash_x` (a bare `showplan` word is not in the ban list; it is only reachable through `SET`, which is a banned keyword), other case, a second use of either fragment, a comment, a literal, and the fragments inside another statement id (`bb:qtext`, `bb:other`). Is removing "once" enough, and is the leading and trailing context of each fragment tight enough? (Tests: `TestPlanHashLintException`, `TestLintFragmentsBelongToTwoReviewedStatements`.)
2. Can any statement other than `bb:deadlocks` reach `sys.fn_xe_file_target_read_file`, or can `bb:deadlocks` return `event_data`, a file path, `*`, a different event, a different file pattern, a different cap or order? Is "pin to the constant" safe given that `lintApprovedFrom` is a map filled at init? (Tests: `TestDeadlockFileSourceIsPinned`, `TestDeadlockFileSourceBelongsToOneStatement`, `TestLintNeverAllowsEventBodies`.)
3. Does the wildcard `system_health*.xel` resolve only to the intended files under every supported version and configuration (relative to the instance's log directory)? A reviewer with a SQL Server should confirm. Can the filter `object_name = N'xml_deadlock_report'` be bypassed, and do other sessions' files named `system_health*` matter?
4. Is the error-207 mapping local to this statement, and does it surface only the fixed sentence (no server text)? Could another statement's 207 be mistaken for it? (Test: `TestDeadlocksUnsupportedStaysOnHourlyCadence`.)
5. Does anything new exceed C8 or add a write? Does the `CAST(1 AS int)` or `TOP 33` introduce anything the grammar did not already allow?
6. Do the writers and readers reject oversize, malformed or private values (a `qPlanHash` that is not `0x` plus 16 hex digits, a deadlock row with a string timestamp, an unknown field such as `victim`, `query_plan` or `event_data`) before persisting or displaying them? Do old recordings still load?
7. Cost, which the fake tests cannot show: a file scan once an hour, and one more grouping key every five minutes. Is the one-statement-in-flight rule enough, and does the live procedure in [BL-810-822-footprint.md](BL-810-822-footprint.md) cover what must be measured before this is enabled? Note the known risk there: the read runs under today's 5 s per-statement limit, so a slow scan counts as a failure until BL-812.

Evidence in this slice is fake-row, lint and mutation tests only. Everything about real SQL Server behaviour is unverified.
