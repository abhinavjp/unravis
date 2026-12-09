# BL-1004 context: SQL deadlocks, plan changes and top statements in the charts

Groomed 2026-12-08 on `claude/rc-agent-grooming` (develop `e17e9178`). Read-only on product code. Requirements R1b and R1c of `docs/research/rc-agent-grooming/source/Unravis-Developer-Requirements.txt` (R1 text at lines 124-134: "top statements by CPU/duration/reads with a stable query hash and object name (procedure/function), blocking chains, deadlocks, plan id per statement and plan changes. Query text optional and off by default").

## Goal

**Problem.** The Blackbox already records SQL deadlock times (`bb:deadlocks`) and per-query cost with a plan fingerprint (`bb:qhash`), but a person looking at the charts cannot see a deadlock on the timeline, cannot see which statements were heaviest in the range, and cannot tell that a statement started using a different plan. The raw lines exist in the "SQL Server: deeper checks" group with hash keys that mean nothing to a first-time reader (`web/src/lib/blackboxSqlNames.ts` has no name for any `qhash` line: `sqlDmvLine()` returns null for five-part keys). The security review that BL-810 and BL-822 need before anyone turns them on was never written, and nothing has run on a real SQL Server.

**Outcome.** On a real recorder with the SQL service on the Deep profile:
1. A deadlock shows as a marker on the timeline at its time (and as a count where only the counter exists), on the chart screen, in `unravis blackbox series`, `unravis blackbox events`, MCP `blackbox_get_series` and `blackbox_get_events`, and in Code mode, with the same numbers.
2. A "Top statements" panel lists, for the range on screen, the heaviest statements by change in the range (not by lifetime total): short hash, how much CPU, time, reads and runs they added in the range, the plan fingerprint(s) seen, and a plain "a new plan was seen" mark. The same rows come back from the CLI, MCP and Code mode.
3. Query text appears nowhere unless the owner turned the text switch on, and then only the already-scrubbed text, behind a click (decision D-4).
4. A security review record for BL-810 and BL-822 exists at `docs/blackbox/BL-810-822-security-review-record.md`, written by an Opus reviewer, before Deep is turned on anywhere.
5. The numbers were read back on BG-SRV-UK-01 (BL-791, BL-808) and checked against the server's own deadlock count.

**Done when** each of these holds on the real data path: (a) the record exists with a verdict line and every finding closed or owner-accepted; (b) `go test` for the named BL-1004 tests passes and the CLI, MCP and Code mode tests read the same golden answer as the server test; (c) a Playwright spec whose titles carry BL-1004 passes at 1440 and 390 and in the empty, loading, error, long, many and keyboard states; (d) the live-proof checklist (`docs/blackbox/LIVE-CHECK-BL-1004.md`) is filled with reads from UK-01 and **your task:** read the deadlock count for the proof window from SQL Server yourself (or ask your SQL administrator) and tell me; I compare it with the chart; (e) `docs/BACKLOG.md` BL-1004, BL-810, BL-822, BL-816, BL-791, BL-808 are ticked only for what the live reads showed.

**Not in scope.** A new collector or agent (the project rule in `CLAUDE.md`: deferred items need the owner's go). Query Store reads (needs `VIEW DATABASE PERFORMANCE STATE`, outside the grant). Deadlock victim, resource and process ids (they live in `event_data`; banned, `docs/blackbox/BL-810-822-footprint.md`). Showing a query plan. Plan forcing or any write to SQL Server. Blocking chains (BL-815 has its own item). The prototype itself (BL-1011) and the wizard.

## What exists (verified by reading the code, with locators)

| Fact | Locator |
|---|---|
| `bb:deadlocks`: Deep only, hourly, `sys.fn_xe_file_target_read_file(N'system_health*.xel', ...)`, projects only `timestamp_utc` and a constant 1, `TOP 33` newest first, recorder keeps 32 | `internal/bbsql/extras_deadlocks.go:30-37`, `:45-46` |
| `bb:qhash`: Deep, every 5 minutes, `TOP 51` by cumulative CPU, groups by `(query_hash, query_plan_hash)`, hashes sent as `0x` plus 16 hex | `internal/bbsql/extras_qhash.go:41-49`; cadence `:95` |
| qhash rows carry four per-interval deltas and the four cumulative totals; first cycle after start only baselines; a pair whose counters went down is re-baselined | `internal/bbsql/extras_qhash.go:72-83` (struct), `:106-157` (Decode) |
| Decode already sorts the emitted rows by CPU in the interval | `internal/bbsql/extras_qhash.go:153` (`sort.SliceStable`), test `internal/bbsql/extras_qhash_test.go:209` and `:237` (`TestXQNewlyHotRanksFirstAndCarriesCumulative`) |
| Read back: `deadlocks` rows decode to `SQLSample.Health` (kind `deadlock`, time); `qhash` rows decode to `SQLSample.QHashes` | `internal/blackbox/sqlsamples.go:400-407`, struct `:94-103` |
| Series: deadlock times are bucketed into the line `sqlDmv.health.deadlocks` (repeats across reads counted once; a bucket with a read and no event is a real 0) | `internal/server/blackbox_sqlseries.go:389-455` |
| Series: query lines are `sqlDmv.qhash.<hash>[.<plan>].{qExecs,qCpuUs,qElapsedUs,qReads,...Cum}`; only the 5 busiest pairs by summed CPU delta over the window are kept (8 lines each = the 40-line cap) | `internal/server/blackbox_sqlseries.go:30` (`bbSQLMaxQueryPairs = 5`), `:111-113`, `:137`, `:262-275`, `:304-309` |
| Same series route serves the CLI, MCP and the web; it always reads the SQL samples | `internal/server/blackbox_series.go:440` (`readSQLSamples`), `internal/server/blackbox.go:1966` |
| MCP and CLI keep only the lines of group `sqlDmv` that start with `sqlDmv.health.` or `sqlDmv.qhash.` when those selectors are asked; 40 lines cap | `internal/mcp/blackbox.go:53`, `:630-636`, `bbMaxLines` |
| Tests that already name the shared behaviour | `internal/server/blackbox_sqlseries_test.go:251` (`TestBlackboxSeriesRouteAddsTheSQLLines`), `:466` (`TestSQLSeriesDeadlockFileAndQueryPlanKeys`); `internal/mcp/blackbox_test.go:410` (`TestBBSQLSeriesSelectorsReachLinesAfterOtherSQLMetrics`, the MCP fake injects the keys, so it proves the selector, not equal numbers); `internal/clicore/cmdtree/blackbox_reads_test.go:185` (`TestBlackboxSeriesReads`) |
| Cheap deadlock counter in every profile, Standard included: `deadlocksPerSec` from `Number of Deadlocks/sec` | `internal/blackbox/sqlhost.go:43`; Standard list `internal/blackbox/items/catalog.json:19` |
| Web: `sqlDmv.health.deadlocks` has a plain name; `qhash` lines have none | `web/src/lib/blackboxSqlNames.ts` (`health.deadlocks`), `sqlDmvLine()` returns null when `p.length` is 5 |
| Web: chart markers are dumps and restarts only; an unknown marker kind is shown as "Recorder note: <kind>" | `web/src/components/BlackboxCharts.svelte:370`, `web/src/lib/blackboxHappened.ts:203-214` |
| Query text: recorded by `bb:qtext` only when Deep and the owner's `sql.queryText` flag are on, scrubbed, never read back or shown anywhere | `internal/bbsql/extras_qtext.go:1-40`; no `qtext` decoder in `internal/blackbox/sqlsamples.go` (grep `qtext\|QText` over `internal cmd`, non-test, finds only bbsql, items, capabilities, record routes); the turn-on needs `ConfirmQueryText` `internal/server/blackbox_record.go:257-296` |

## Where the item text is wrong or overstated (each with the grep that shows it)

1. **Object name is not recorded anywhere.** The `bb:qhash` projection has hashes and four sums only (`extras_qhash.go:41-49`). `grep -n "object_name\|OBJECT_NAME\|procedure_stats\|objectid" internal/bbsql/*.go` (non-test) hits only the deadlock filter `object_name = N'xml_deadlock_report'` and `perfctr` columns. The lint bans `sql_text`, `dm_exec_sql_text`, `_handle`, `statement_` (`internal/bbsql/allowlist.go:317-327`) and the approved-sources list has no procedure or text source (`:346-355`). Microsoft's docs: `dm_exec_procedure_stats` has no `query_hash` or plan hash (so procedures cannot be joined to hashes), and the statement-to-object link needs `dm_exec_sql_text(...).objectid` (the lint allows that function only in `bb:qtext`). `OBJECT_NAME()` "returns NULL ... if a caller does not have permission to view the object" and the C8 grant (`VIEW ANY DATABASE`, `VIEW [SERVER PERFORMANCE] STATE`) has no object permission. So the panel's "object name" column is a new statement, a lint change, probably a grant change and a security review: an owner decision (D-1), not a UI task.
2. **`unravis blackbox events` does not carry deadlocks today.** The item says "`unravis blackbox events` (deadlock event type)". The events tool is the same series route; its `markers[]` come from the recording's manifest events, the recorder's own notes (`internal/server/blackbox_series.go:718-724`, kinds in `internal/blackbox/manifest.go:63-103`: throttled, restart, clock-jump, host-slow and so on). `grep -n "deadlock" internal/server/blackbox_series.go` finds nothing. The MCP tool text lists no SQL kind (`internal/mcp/blackbox.go:785`). Deadlocks reach the three doors today only as the series line `sqlDmv.health.deadlocks` (`--group sqlDmv.health`). The events door needs a code change (packet P-01) or its parity line must say series only.
3. **UK-01 runs the `everything` profile, not Deep.** BL-808 live note (2026-12-02): `config show` prints `sql.profile everything`. `bb:deadlocks` and `bb:qhash` are Deep only (`catalog.json:62-92` lists both under `deep`; `extras_deadlocks.go` registers `TierDeep`). So neither records on UK-01 today. Reaching Deep there is a remote write (`blackbox.sqlprofileset`, `docs/remote/SQL-SERVICE-RUNBOOK.md:74-83`) and needs the owner's own typed message. The counter `deadlocksPerSec` is in the Standard list and should already be recording on UK-01 (UNVERIFIED: the exact series key, expected `sqlHost.<instance>.deadlocksPerSec` from the key example at `internal/server/blackbox_series.go:67`; one read proves it).
4. **The item says BL-816 might be missing.** See the BL-816 section below: built except one limit.
5. **The system_health file size is no longer unknown.** `docs/blackbox/BL-810-822-footprint.md` says "UNVERIFIED" for 100 MB x 10 files. Microsoft's page (updated 2026-10-19) says that is the Standard and Enterprise edition setting; 5 MB x 4 files otherwise. The scan can read up to 1 GB every hour under today's 5 s limit (BL-812 not done). See `docs/research/rc-agent-grooming/research/B-sql-deadlocks-and-plans-primary.md`.

## BL-816 (order by delta): verdict

Built on the read side, not built in the SQL statement.

- Built: each stored qhash row holds the interval deltas and the cumulative totals; the emitted rows are sorted by interval CPU (`internal/bbsql/extras_qhash.go:153`, test `extras_qhash_test.go:237`); the series keeps the top 5 pairs by summed delta over the window (`blackbox_sqlseries.go:111-113,137`). Footprint note `docs/blackbox/BL-816-footprint.md`.
- Not built: the candidates are still chosen by cumulative CPU, `ORDER BY SUM(total_worker_time) DESC` with `TOP 51` (`extras_qhash.go:48`). A statement that just became hot but is not yet in the top 51 by lifetime total is never seen. `BL-816-footprint.md` last paragraph says this limit was kept on purpose, and `extras_qhash.go:22-26` repeats it.
- Fixing the SQL side changes an allowlisted statement (lint, security review) and BL-816's own budget says "zero extra statements ... same row cap". So it is decision D-5, and a gated packet (P-04), not a plain build.

## What is unavailable

| Missing | Effect |
|---|---|
| A real SQL Server run of `bb:deadlocks` and `bb:qhash` (BL-791, BL-808; footprint doc "Not measured") | Wildcard resolution, error behaviour with no files, scan cost, real fingerprints and deltas are all unmeasured. Everything below the live-proof packet is fake-row evidence. |
| Edition and file sizes of the SQL Server on UK-01 | Cannot say whether the hourly file read is 20 MB or 1 GB. |
| Deadlock victim, resource, statements | Not recorded, by design. The panel can say "a deadlock happened at 14:02" and nothing more. |
| Object name | See above. |
| Any read-back of `qtext` | Needed for "text behind a click" (D-4). |
| The prototype (BL-1011) | UI packets wait. |
| The status table `RC-AGENT-STATUS-2026-12-08.md` | Not on this PC; triage and the BL-1001 text carry its content. |

## Security review record: search result

Asked: does a security review record for BL-810 and BL-822 exist? **No.** Greps run from the worktree root:

- `ls docs/blackbox | grep -i -E "review|record"` finds `BL-810-822-security-review-brief.md` (the brief for a reviewer, added by commit `aeb2cb4d`, 2026-12-06) and `RECORDER-CREDENTIALS.md` (credentials design, unrelated).
- `git log --all --oneline -- docs/blackbox/BL-810-822-security-review-record.md` prints nothing.
- `git log --all --oneline -S"BL-810-822-security-review"` prints only `aeb2cb4d`.
- `grep -rIl -i "security-review-record\|security review record" --exclude-dir=node_modules --exclude-dir=dist .` finds only `docs/BACKLOG.md`, `docs/research/rc-agent-completion-triage.md` and this grooming folder.
- `docs/blackbox/BL-810-822-footprint.md` and `docs/BACKLOG.md` (BL-810 update 2026-12-06, "Needs the Opus security review") say the review is still owed.
- Nearest records that do NOT cover these items: `docs/research/blackbox-sql-security-review.md` (Opus, design only, 2026-11-13, covers BL-101, BL-102, BL-118, BL-119) and commits for the query-text scrubbers (`42957925`, `f717f444`, `40f7a95f`, BL-550). The 2026-11-13 review **rejected query-stats deltas (BL-102)** because they scan the whole plan cache and grow state without bound ("Query Store already has this history"). `bb:qhash` now reads the same view `sys.dm_exec_query_stats`. A reviewer must reconcile that finding with the shipped qhash design (capped at 50 pairs, state rebuilt each cycle). That is the biggest open question for P-00.

Plan: packet P-00 (Opus security reviewer), output `docs/blackbox/BL-810-822-security-review-record.md`. Not done in this grooming.

## Impact coverage

| Area | Notes |
|---|---|
| Actors | Investigator (reads charts, first-time reader); AI agents through CLI, MCP and Code mode; the owner (switches Deep and query text on, approves remote writes); the SQL DBA on the customer server (sees one more login query every 5 minutes and one hourly file scan). |
| States | No SQL service; service off or denied; SQL Server older than 2017 (deadlock file read gives "not supported"); Standard profile (counter only); Deep with no deadlock in range (a real zero); Deep with a cut read (`Truncated`); first qhash cycle (no deltas yet); a plan left the cache (counters went down, pair re-baselined, not a negative); old recordings with no plan fingerprint (`qPlanHash` optional); a range longer than the SQL read limit; recorder rolled off old files. |
| Permissions | C8 grant unchanged. Anything needing `VIEW ANY DEFINITION` or Query Store rights is out. Query text needs `ConfirmQueryText` in the window or CLI; MCP refuses to switch it on (`internal/mcp/blackbox_record.go:26`). |
| Integrations | Series route shared by web, CLI (`internal/clicore/cmdtree/blackbox_reads.go`), MCP (`internal/mcp/blackbox.go`), Code mode (bindings `internal/codemode/bindings/testdata/unravis.d.ts`); schemas `internal/clicore/schemas/blackbox.series.json`; capabilities `internal/capdata/capabilities.json`; ops reader and Salt module for UK-01 reads (`tools/remote`). |
| Regressions to guard | The 40-line cap (5 pairs x 8 lines already fills it); the `sqlDmv.health` and `sqlDmv.qhash` selectors; old recordings; BL-1002 and BL-1003 will edit `web/src/components/BlackboxCharts.svelte`, `web/src/lib/blackboxSeries.ts` and perhaps `internal/server/blackbox_series.go` in the same period (write-scope clash risk, see plan). |
| Footprint | No new statement in the recommended path (D-1 option A, D-5 option A). New work is read-time only. If D-1 option B or D-5 option B is chosen, the footprint doc pattern applies (budget, measurement command, `throttled` marker eval). |

## Open human decisions

D-1 Object name (Choice), D-2 Deadlock marker source (Confirm), D-3 Turn Deep on at UK-01 and measure first (Choice, with steps for you or your SQL administrator and your typed message), D-4 Query text in the panel (Choice), D-5 Candidate order in the SQL, the BL-816 limit (Confirm), D-6 Wording "plan change" versus "a new plan was seen" (Choice), and the prototype approval gate. Full text in `decisions.md`.
