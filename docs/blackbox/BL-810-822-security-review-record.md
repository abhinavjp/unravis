# BL-810 and BL-822: security review record

Reviewer: Opus, fresh context, security review only (packet P-00 of BL-1004). Date: 2026-12-08. No code, test, backlog line or other document was changed. No SQL was sent to any server. No real SQL Server was available: every statement below about real SQL Server behaviour is marked as depending on one.

## Scope and inputs

- Diff scope: commit `aeb2cb4d` (BL-810 `bb:deadlocks`, BL-822 `qPlanHash` in `bb:qhash`), as listed in `docs/blackbox/BL-810-822-security-review-brief.md`. The code was reviewed at `ec22ba70` (origin/develop), which also carries later hardening that the brief does not describe: `lintBannedFunctions` (`fn_xe_`, audit, trace and log functions), the extra banned tokens `file_name` and `.xel`, and `lintPinnedExempt` (`internal/bbsql/allowlist.go:323-341`). `git diff --stat aeb2cb4d HEAD -- internal/bbsql` shows those changes in `allowlist.go`, `errors.go`, `extras_deadlocks.go` and their tests.
- Brief and context: the brief; `docs/blackbox/BL-810-822-footprint.md`; `docs/research/blackbox-sql-security-review.md` (2026-11-13); `docs/research/rc-agent-grooming/research/B-sql-deadlocks-and-plans-primary.md`; `docs/blackbox/LOAD-NOT-DURATION.md`; `docs/blackbox/PANEL-SQL-STATE.md`; `docs/blackbox/RECORDER-CREDENTIALS.md`; `docs/remote/SQL-GRANT-RECORD.md`; `docs/remote/SQL-SERVICE-RUNBOOK.md`.
- SQL service: `internal/bbsql/allowlist.go`, `extras_qhash.go`, `extras_deadlocks.go`, `extras_qtext.go`, `extras_health.go`, `extras.go`, `errors.go`, `conn.go`, `runner.go` (budgets, tick, `remaining`, `itemLimit`), `backoff.go` (interval constants), `ceiling.go`, `readback.go`, `output.go` (`decodeRows`, `decodeRow`), and the tests `allowlist_test.go`, `extras_deadlocks_test.go`, `extras_qhash_test.go`, `cost_budget_test.go`.
- Read side: `internal/blackbox/sqlsamples.go`, `internal/blackbox/items/catalog.json`, `internal/blackbox/items/selection.go`, `internal/server/blackbox_sqlseries.go`, `internal/server/blackbox_series.go`, `internal/mcp/blackbox.go`, `internal/clicore/cmdtree/blackbox_reads.go`.
- Query text and credentials: `internal/server/blackbox_record.go` (`ConfirmQueryText`), `internal/mcp/blackbox_record.go` (`bbrQueryTextRefused`), `internal/querytext/querytext.go`, `cmd/unravis-blackbox/grant.go`, `tools/remote/RemoteSalt.Lib.ps1` (grant text, lines 954-969), plus `internal/blackbox/config.go` (`SQLQueryText`), `internal/blackbox/sqltextpurge.go`, `internal/remote/pull/plan.go`, `internal/blackbox/bundle.go`, `internal/blackbox/server.go`, `docs/prototypes/fidelity/reject-builds-plan.md` (FID-10) and `docs/prototypes/fidelity/blackbox-status.decisions.md` (DEV-8).
- Planned design, reviewed as design only: `.forge/bl-1004-sql-deadlocks-top-statements/spec.md` REQ-010 to REQ-024 and `decisions.md` D-1, D-4, D-5, D-6.

## Method

- Read every input above in the packet's order and traced the lint (`lintStatementFrags`, `allowlist.go:396-546`), the registration path (`registerExtraStatementFrags`, `extras.go:179-214`), the send gates (`IsAllowed`, `isAllowedCtx`, `Query`), the extra failure ladder (`extraFailed`, `extras.go:515-564`), the writer decoders and the reader decoders.
- Ran the packet's proof command in Git Bash from the worktree root (go1.27.4 windows/amd64). Pass lines, as printed:

```text
--- PASS: TestLintC2 (0.00s)
--- PASS: TestPlanHashLintException (0.00s)
--- PASS: TestDeadlockFileSourceIsPinned (0.00s)
--- PASS: TestLintFragmentsBelongToTwoReviewedStatements (0.00s)
--- PASS: TestLintNeverAllowsEventBodies (0.00s)
--- PASS: TestDeadlockFileSourceBelongsToOneStatement (0.00s)
--- PASS: TestDeadlocksUnsupportedStaysOnHourlyCadence (0.28s)
PASS
ok  	api-audit-explorer/internal/bbsql	0.461s
```

- Also ran, read-only: `go test ./internal/bbsql -count=1` (ok, 44.8 s) and `go test ./internal/blackbox -run 'SQL|Sql|Deadlock|QHash|Health' -count=1` (ok).
- One probe outside the repository: a copy of `allowlist.go` with stub constants in a scratch folder, to check by execution what the grammar admits in a select list (finding F-03). Nothing was added under `internal/`.
- No real SQL Server was available. These depend on one and are unverified: F-01 (whether a cancelled or disconnected file scan stops server work, and the real scan cost), F-02 (real plan-cache aggregation cost), F-04 (wildcard resolution, the no-file error, a moved session target), Q3 in full, the edition file sizes on the live host, and whether `OBJECT_NAME` returns NULL under the current grant ((b)).

## Findings

| id | severity | finding | path:line | status |
|---|---|---|---|---|
| F-01 | medium | The hourly `bb:deadlocks` file scan runs after the Standard samples inside the same 5 s tick budget, so it gets only what is left of `longLimit`. On timeout the guarded statement closes the physical connection, which forces a reconnect and a new C8 proof. Because the statement sorts before `TOP 33` (a blocking sort over up to 1 GB of event files on Standard and Enterprise), SQL Server may keep scanning after the client is gone, so the timeout may protect nothing on the server and a second statement can run there beside the next Standard read. Depends on a real SQL Server. BL-812 alone does not fix this: it removes the failure, not the load. | internal/bbsql/extras.go:425-436 | open |
| F-02 | medium | `bb:qhash` aggregates the whole of `sys.dm_exec_query_stats` every five minutes (GROUP BY two keys, ORDER BY SUM, TOP 51 bounds only the reply). The 2026-11-13 reason "scans the whole plan cache" still stands; the second grouping key can raise the group count. No owner acceptance of reversing the BL-102 rejection is on record. Real cost depends on a real SQL Server. | internal/bbsql/extras_qhash.go:41-49 | accepted by owner |
| F-03 | low | The C2 grammar checks keywords, banned substrings, one SELECT and the FROM source, but has no allowlist for scalar functions in the select list. Checked by execution on a copy: `SELECT TOP 1 CAST(SERVERPROPERTY(N'MachineName') AS int)`, `OBJECT_DEFINITION(1)` over an approved source, `SUSER_SNAME()` and `DB_NAME(1)` all pass `lintStatement`. The real control is the exact-text `IsAllowed` gate plus code review. Not exploitable at runtime; it matters for any future statement, and directly for D-1 B or C. | internal/bbsql/allowlist.go:339-341 | open |
| F-04 | low | The relative wildcard `system_health*.xel` matches any file of that name pattern in the folder it resolves to. A privileged administrator can add files (or another session's target named `system_health*`) and inject deadlock times (integrity only, no content: only `timestamp_utc` and a constant are projected). If the system_health target was moved elsewhere, the read silently finds nothing and reads as "no deadlocks". The error SQL Server gives when no file matches is unverified; if it is an error, it becomes a generic strike and after ten the extra is off. Depends on a real SQL Server. | internal/bbsql/extras_deadlocks.go:32 | open |
| F-05 | low | Query and plan fingerprints are SQL Server's own unsalted `query_hash` and `query_plan_hash`: the same on every server, so two recordings can be correlated, and anyone with a SQL Server can confirm a guessed query shape. They already reach MCP and Code mode today as series keys. Owner decision on a per-install salt (this record recommends no salt for now, see Q9). | internal/bbsql/extras_qhash.go:16-17 | open |
| F-06 | low | Hash case is not canonical on read. `qHashRe` accepts upper and lower hex, and the series key is built from the stored string, so a mixed-case or edited file gives two lines (and, in the planned panel, two rows) for one hash, which breaks REQ-042 "two statements never show the same label". The writer itself always gets upper case from `CONVERT(varchar(18), ..., 1)`. | internal/server/blackbox_sqlseries.go:304-310 | open |
| F-07 | info | The `qhash` and `deadlocks` readers use `strictJSON` (unknown fields refused) but not `everyRowHasExactly`, unlike `waiting` and `locks`. `encoding/json` matches key names case-insensitively and leaves an absent counter at 0, so an edited line can read a missing counter as a real zero. Integrity only, no private value can enter. | internal/blackbox/sqlsamples.go:400-407 | open |
| F-08 | info | The reader accepts any non-zero deadlock time (`ValidHealthEvent` has no bound against the sample time), while the writer drops events more than 5 minutes in the future. An edited recording can place deadlock markers anywhere in time. Integrity only. | internal/bbsql/readback.go:38-52 | open |
| F-09 | info | The footprint record is stale on two points: it still calls the 10 x 100 MB file size "UNVERIFIED" (now settled by edition, Standard and Enterprise), and its "one statement in flight" claim does not hold on the server side if F-01 is confirmed. | docs/blackbox/BL-810-822-footprint.md:28-29 | open |
| F-10 | info | The brief says error 207 "naming 'timestamp_utc'" becomes `CodeNotSupported`; the code matches the number only, under the exact-text pin, because the message is localized. That is the safer design (no driver text is read for the decision); only the brief's wording is off. | internal/bbsql/errors.go:33-42 | open |
| F-11 | info | The recorder serves files over plain HTTP (no TLS in the recorder server), behind the read key. Not new and not in the diff scope, but it is the route any future query-text read-back would travel, so it is a condition of (c). | internal/blackbox/server.go:137 | open |
| F-12 | info | Series markers today carry a free-text `Detail` from recorder events. The planned `deadlock` and `deadlock-seen` markers (REQ-010, REQ-011) must carry no detail text, or only a fixed word, to keep REQ-002. Design condition, nothing built yet. | internal/server/blackbox_series.go:718-724 | open |

## Answers

### Q1. Can either `bb:qhash` fragment hide a banned identifier?

No. Each fragment is removed once, case-sensitively, from the full text, and replaced by a space (`allowlist.go:434-440`); the banned-substring scan then runs case-insensitively on what is left (`:441-449`), and the keyword, single-SELECT and approved-source checks run on the full text (`:458-535`).

- Every banned variant the brief lists (`sys.dm_exec_query_plan`, `query_plan`, `query_plan_text`, `dm_exec_text_query_plan`, `dm_exec_query_plan_stats`, `query_plan_hash_x`, other case) sits outside a removed fragment and is caught; `TestPlanHashLintException` (`allowlist_test.go:382-410`) proves each one under both `bb:qhash` and `bb:other`, and that changing a fragment or the tag leaves a text that neither the lint nor `IsAllowed` admits.
- A second use of either fragment is caught: only the first copy is removed, and the second still contains `query_plan` (`TestLintFragmentsBelongToTwoReviewedStatements`, `allowlist_test.go:459-471`).
- The context is tight. In `qPlanProjection` the identifier is bounded by `, ` and `,` inside the fragment itself (`extras_qhash.go:38`), so nothing can extend it. In `qPlanGroup` it is bounded by `, ` and a newline (`:39`); anything after the newline is a new token that the scan still sees, and `[`, quotes other than `N'`, and comments are refused by the lexer (`allowlist.go:242-289`, `:406-408`). A multi-part continuation such as a newline then `.query_plan` would itself contain a banned substring.
- A comment cannot hide one (comments in the body are refused, `:406-408`). A literal cannot hide one: removing a copy that sits inside `N'...'` leaves the real column copy to be scanned, and a column named only inside a literal returns nothing.
- Under another id the fragments do not apply at all: `extraLintFrags` is keyed by id (`extras.go:207`, `allowlist.go:388`), and `bb:qtext` naming `query_plan_hash` is refused (`allowlist_test.go:454-457`).
- Removing "once" is enough because the statements are compile-time constants pinned by exact text at send time (`allowlist.go:222-229`); the lint is an init-time guard against a future edit, and every such edit that adds a second plan reference fails it. The wider gap is F-03 (no select-list function allowlist), which is not about the fragments.

### Q2. Can any other statement reach the event file function, or can `bb:deadlocks` return more?

No other statement can reach it, and `bb:deadlocks` cannot return more than a time and a constant.

- Three independent gates: (1) for `bb:deadlocks` the whole text must equal `stmtDeadlocks` byte for byte (`allowlist.go:429-431`); (2) the source text `deadlockSource` is refused for every other id (`:529-531`); (3) for every non-pinned text, `fn_xe_` and the audit, trace and log functions are refused as a lowercase substring anywhere (`:339-341`, `:450-457`), and `event_data`, `file_name` and `.xel` are refused as banned tokens, with only `.xel` exempt for the pinned text (`:316-332`). Gate 3 closes the "a second extra registers a near-identical source" case that the map alone would not.
- `event_data`, `*`, another file pattern, a metadata file, an offset, another event, another cap and another order all fail (`TestDeadlockFileSourceIsPinned`, `allowlist_test.go:412-435`; `TestDeadlockFileSourceBelongsToOneStatement`, `:497-518`; `TestLintNeverAllowsEventBodies`, `:476-493`). The writer also refuses any row that is not exactly two columns of `time.Time` and `int64` equal to 1 (`extras_deadlocks.go:66-70`).
- "Pin to the constant" is safe although `lintApprovedFrom` is a mutable package map filled at init (`extras.go:205`): the map is consulted only by the lint at init; what may be sent is the private `statements` map compared by exact text (`allowlist.go:195`, `:222-229`), and that map is written only by init-time registration (`extras.go:211`). A runtime write to `lintApprovedFrom` changes nothing that is sent.

### Q3. Does `system_health*.xel` resolve only to the intended files?

Cannot be confirmed without a real SQL Server; finding F-04. What the code guarantees and what it does not:

- Guaranteed: whatever files match, only `timestamp_utc` and `CAST(1 AS int)` leave the server (`extras_deadlocks.go:36-39`), so foreign or planted files cannot leak content; at most they add or hide deadlock times.
- The filter `object_name = N'xml_deadlock_report'` is fixed text and evaluated by the server; "bypassing" it would only return other events' times, still with no content. Two copies of the same deadlock at the same instant collapse to one event (`extras_health.go:183-191`, `blackbox_sqlseries.go:432-433`).
- Other files named `system_health*` in the same folder do matter for integrity (fake or duplicated times). The relative path is believed to resolve to the instance's error log folder; that, Linux paths, the behaviour when no file matches, and a system_health target moved by an administrator (which would make the read silently return nothing) must be checked on a real server before enabling. A stored-login target on another machine (allowed since BL-548) that is an Azure SQL service would not have local event files at all; the read should simply fail there and back off.

### Q4. Is the error-207 mapping local and fixed?

Yes. The mapping runs only when the sent text equals `stmtDeadlocks`, the context is not done, and the driver error is `mssql.Error` number 207 (`errors.go:33-42`); it returns a fixed `CodeNotSupported` sentence, and the driver message is never read for that decision (F-10 notes the brief's wording). The same 207 from any other statement goes through `fixedQueryError` and stays a generic query failure; the test covers that negative case (`extras_deadlocks_test.go:147`) and proves the private driver text never reaches the error or the log (`:151`, `:174`). The handler logs the fixed sentence only, gives no strike and no latch, and keeps the hourly cadence (`extras.go:527-536`). Under the pin, the only column that can be missing is `timestamp_utc` (`object_name` exists in every version that has the function), so a 207 cannot be mistaken for anything worse.

### Q5. Does anything new exceed C8 or add a write?

No. `sys.fn_xe_file_target_read_file` and `sys.dm_exec_query_stats` need `VIEW SERVER STATE` (2019 and earlier) or `VIEW SERVER PERFORMANCE STATE` (2022 and later) (`B-sql-deadlocks-and-plans-primary.md:12`, `:24`), both inside the C8 set (`ceiling.go:82-86`), which is still proved on every physical connection (`conn.go:437-445`) with the Go subset assert as second gate (`ceiling.go:182`). The grant texts are unchanged and grant nothing new (`cmd/unravis-blackbox/grant.go:11-37`, `tools/remote/RemoteSalt.Lib.ps1:954-969`). No new login, no credential, no write keyword (`allowlist.go:303-312`). `CAST(... AS int)` and `TOP n` were already in the grammar (`bb:requests` and `bb:hadr`, `allowlist.go:37-51`, `:123`); `TOP 33` equals the row cap plus one as the registration requires (`extras.go:194-198`). A permission error on one extra latches only that extra off, never the instance (`extras.go:537-540`). Reading event files is a file read by the SQL Server service account, not a write, and the path is pinned.

### Q6. Do writers and readers refuse bad values before persisting or displaying them?

Yes for confidentiality; two integrity gaps (F-07, F-08).

- Writer, `qhash`: every column must be mapped or the row is refused (`output.go:362-367`); `qHash` and a present `qPlanHash` must be `0x` plus 16 hex digits (`extras_qhash.go:116-125`); a duplicate pair is refused (`:127-129`). Writer, `deadlocks`: exactly two columns of the right scalar types, the count equal to 1, a plausible year and newest-first order (`extras_deadlocks.go:66-74`); future events beyond 5 minutes are dropped and never move the cursor (`extras_health.go:179-197`). A string timestamp, `victim`, `query_plan` or `event_data` cannot be decoded and is refused.
- Reader: each line is strict JSON with unknown fields refused (`sqlsamples.go:303-311`), a known kind, a row cap (`readback.go:15-28`), `ValidQHash` for hashes (`readback.go:32-34`) and, for `deadlocks`, the fixed kind with `ms` 0 (`sqlsamples.go:400-404`). A `qPlanHash` of the wrong shape, an unknown field or a non-RFC 3339 time makes the line corrupt and it is never charted.
- Old recordings: `health` lines still decode (`sqlsamples.go:397-399`), and a `qhash` row without `qPlanHash` is valid (`readback.go:33`); old and new rows draw different keys, as the footprint record states.
- Gaps: F-07 (missing counter reads as 0 in `qhash`), F-08 (no time bound on read), F-06 (hash case). None lets free text into a sample, an error or a series key: series keys are built only from validated hashes (`blackbox_sqlseries.go:304-310`) and MCP selectors are a closed list (`internal/mcp/blackbox.go:53`, `:443`).

### Q7. Cost: is one statement in flight enough, and does the live procedure cover it?

Not fully; finding F-01. The client side is serialized: one connection (`conn.go:279`), ticks never queue (`runner.go:420-431`), extras run after Standard inside the same budget (`runner.go:544`, `extras.go:425-436`). But a cut read closes the connection (`conn.go:539-547`, `:569-585`), and the server may go on scanning, so "one in flight" holds for the client and may not hold on the server. The cost bound is the server's work, not the reply: `TOP 33` and `TOP 51` bound only bytes on the wire (`cost_budget_test.go:59`, `:72`). The live procedure (`BL-810-822-footprint.md:46-54`) is the right shape (version, edition, file count and size, `STATISTICS TIME` and `IO`, `dm_exec_requests` while it runs, process read bytes, old and new `bb:qhash` grouping). It must add three things: (1) cancel the deadlock read from the client at about 2 s and watch, from a second session, whether its request disappears or keeps running; (2) record the row count of `sys.dm_exec_query_stats` beside the `bb:qhash` timings; (3) write the results into the footprint record before anyone chooses Deep.

### Q8. Is the capped, grouped TOP 51 read an acceptable answer to the 2026-11-13 rejection?

Acceptable only with conditions, and only once the owner accepts the reversal of that rejection (F-02). Against the three reasons given (`docs/research/blackbox-sql-security-review.md:11`):

- "State grows without bound": answered. The baseline map is rebuilt from at most 50 rows each cycle (`extras_qhash.go:112`, `:148`), an empty reply clears it, and Go memory is bounded by test (footprint record budget table).
- "Scans the whole plan cache": still true. Every five minutes the server aggregates every cached statement row; the second grouping key can raise the group count. This is the cost the rejection was about, and nothing in the diff bounds it.
- "Query Store already has this history": weakened. Query Store is off by default before SQL Server 2022 and needs per-database rights outside C8 (`B-sql-deadlocks-and-plans-primary.md:25-26`, `:80`), so it is not available to the recorder.
- Conditions: Deep only and never in a default or Everything profile (the catalog lists it as a check, `catalog.json:725-740`); measured on the target server under comparable load (Q7 item 2) before Deep is chosen; switched back off if the measured CPU or reads are not small against the server's load; no change of cadence or cap without a new footprint record; the owner's written acceptance recorded beside BL-102. **Owner decision D3, 17 Dec 2026 (cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H):** "Deep only" is replaced: Heaviest queries may be turned on outside Deep by a person's tick, with a plain load warning (PR #1176). It is still in no default or Everything profile; the other conditions stand.

### Q9. Do the planned fields leak anything new, and is a salt required?

No new class of data. `deadlock` markers are the event times already stored and already drawn as `sqlDmv.health.deadlocks` (`blackbox_sqlseries.go:395-459`); `deadlock-seen` comes from the counter already recorded; `topStatements`, `plans`, `planSeen` and `planSeenAt` are sums, hashes and times derived from `qhash` rows already read for the `sqlDmv.qhash` lines (`blackbox_sqlseries.go:109-137`), which MCP and Code mode already return (`internal/mcp/blackbox.go:632-633`). What changes is volume: up to 20 statements and 8 plans each instead of five pairs. A salt is not required before a shared answer goes through MCP and Code mode, for three reasons: the same unsalted hash already leaves through `head_qhash` (`allowlist.go:44`) and the qhash lines; the hash holds no literal value and the confirm-a-guess attack needs both the recording (behind the read key) and a guessed statement; and a salt would break the investigator's main use, looking the statement up by `query_hash` in SSMS or Query Store. Conditions: a hash is never paired with statement text on any MCP or Code mode path (D-4 A); every new field passes the REQ-002 shape test (hash, number, time or fixed word only); the new markers carry no detail text (F-12); hashes are canonicalized to upper case on read (F-06); the tool texts say the code is SQL Server's own and is the same on every server. If the owner later wants answers to cross customers (a shared pack or export between organisations), a per-install salt should be reviewed again then.

### (a) Edition fact and the 5 s limit

Fact: the system_health event file target keeps 4 files of 5 MB by default, and on Standard and Enterprise editions up to 10 files of 100 MB, about 1 GB per instance (Microsoft Learn, "Use the system_health session", updated 2026-10-19, as quoted in `B-sql-deadlocks-and-plans-primary.md:10`). The function builds every event row before the `object_name` filter (the footprint record's reading, unverified until measured).

Ruling: the hourly file read must not be turned on anywhere under today's 5 s limit until the measurement in Q7 has been made on that server and shows the read finishing well inside what is left of the tick budget after the Standard samples, with small server CPU and reads. If a cut read is shown to keep running on the server, it must not be turned on even then, until a server-side bound exists (for example a reviewed change to read from a stored file and offset instead of the whole history). BL-812 is not that bound: without the timeout a 1 GB scan would simply run to the end every hour. On Express and Developer-sized files (4 x 5 MB) the risk is small, but the same measurement still comes first.

### (b) `OBJECT_NAME` and metadata visibility under D-1 B or C

- Option B (top procedures) needs a new source, `sys.dm_exec_procedure_stats`, in `lintApprovedFrom` and its own footprint record and statement review. Option C needs `sys.dm_exec_sql_text(sql_handle).objectid`, which today exists only behind the text carve-out (`extras_qtext.go:58-63`, `allowlist.go:317`); it would need a new carve-out of the same kind and its own review, and must not reuse the text statement or its unlock.
- The lint will not gate `OBJECT_NAME`, `OBJECT_DEFINITION`, `DB_NAME` or `SERVERPROPERTY` on its own (F-03). Before B or C is built, the grammar must gain a select-list function rule (an allowlist, with `OBJECT_DEFINITION` and module-definition sources such as `sql_modules` refused everywhere) and a test for it.
- `VIEW ANY DEFINITION` stays out of C8, with no exception: it grants server-wide metadata visibility, including module definitions, which is statement text by another route. The ceiling's allowed set must stay `CONNECT SQL`, `VIEW ANY DATABASE`, `VIEW SERVER STATE`, `VIEW SERVER PERFORMANCE STATE` (`ceiling.go:82-86`). Under the current grant `OBJECT_NAME` probably returns NULL for objects the login has no permission on (Learn, quoted in `B-sql-deadlocks-and-plans-primary.md:28`, `:81`), unverified on the live host; the panel must say "name not visible", never guess.
- Names, if ever recorded, are customer-identifying free text (a table or procedure per customer): an identifier-shape check and a length cap on write and read, off by default like query text, and a new review before they reach MCP or Code mode. REQ-002 forbids them in BL-1004 as recommended.

### (c) The query text switch and any read-back

Ruling: safe to leave selectable in the window. Every FID-10 control (`reject-builds-plan.md:223-236`) holds at `ec22ba70`:

- Consent in the request: a `qtext` tick without `confirmQueryText` is refused (`internal/server/blackbox_record.go:259-262`). Size limited to the fixed list and to `querytext.MinMaxChars`..`MaxMaxChars` (`:263-268`).
- MCP and Code mode cannot switch it on without a person's confirmation (`internal/mcp/blackbox_record.go:417-421`, fixed sentence at `:26`); the only setter of that confirmation is the command line's own backend (`internal/clisrv/mcpbackend.go:18-22`).
- `Config.SQLQueryText` is on with Deep or with `qhash` in the effective extras (`internal/blackbox/config.go:201-212`), closing the silent no-op.
- Audit event without text (`internal/server/blackbox_record.go:537`, `internal/server/blackbox.go:1625`).
- Untick and removal purge the text files (`cmd/unravis-blackbox/configchange.go:349`, `cmd/unravis-blackbox/sqlrunner.go:83`, `internal/blackbox/sqlservice.go:1227`).
- No reader: text goes only to `bb-sqlq-<hour>` files (`internal/bbsql/runner.go:1149-1152`), which `/sql/files/` does not serve (`internal/blackbox/sqlsamples_test.go:536-538`), a pull never copies (`internal/remote/pull/plan.go:135-137`), and the support bundle leaves out (`internal/blackbox/bundle.go:307`). The send gate needs the text unlock in the context (`extras_qtext.go:91-101`).
- DEV-8 itself stays `open` in `blackbox-status.decisions.md:15` until its gate step (W10) closes it; that is a process item, not a security gap.

Before any screen reads `qtext` back (D-4 B), all of these must hold, with a new security review record: the text travels on a route that is not the plain-HTTP read-key route alone (F-11): local only or TLS, and a scope stronger than the read key; the reader re-runs `querytext.Scrub` with the size cap and refuses lines over a byte cap; text is shown only behind a click with the catalog sentence (`catalog.json:742-758`) as the warning; the CLI, MCP and Code mode either do not return text or say "text is shown in the window only" (text sent to an AI client leaves the machine); text never enters case files, exports, snapshots, the support bundle or a pull; an audit event records each reveal without text; and a hash shown next to text is never part of an MCP or Code mode answer.

## Conditions before Deep is turned on anywhere

1. The live measurement in `docs/blackbox/BL-810-822-footprint.md` is run on that server, with the three additions in Q7, and its numbers are written into the footprint record (F-01, F-02, F-09). The owner types the switch himself (D-3 A).
2. `bb:deadlocks` stays off on any server where the read does not finish well inside what is left of the 5 s tick, or where a cut read keeps running on the server (ruling (a)).
3. The owner accepts, in writing beside BL-102, that `bb:qhash` reverses the 2026-11-13 rejection under the conditions in Q8 (F-02). Done on 2026-12-08, see "Owner decision on F-02" below. Conditions 1, 2, 4, 5 and 6 still stand.
4. On a real SQL Server: where the wildcard resolves, what happens when no file matches, and that a moved system_health target is detected or at least documented (F-04).
5. For the BL-1004 read side before it ships through MCP and Code mode: the REQ-002 shape test, markers without detail text (F-12), hash case canonicalized (F-06), and no hash paired with text (Q9).
6. Before D-1 B or C: a select-list function rule in the lint with a test (F-03) and `VIEW ANY DEFINITION` kept outside C8 (ruling (b)). Before D-4 B: the conditions in ruling (c).

## Owner decision on F-02 (2026-12-08)

Recorded by the grooming replan, not by the reviewer. The owner (nachi) answered decision BL-1004 D-7 with **A** on 2026-12-08: he accepts the plan-cache read (`bb:qhash`, which reads `sys.dm_exec_query_stats`) in Deep mode only, with the five guard rails of ruling Q8:

1. Deep only, never in a default or Everything profile. **Owner decision D3, 17 Dec 2026 (cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H):** "Deep only" is replaced: Heaviest queries may be turned on outside Deep by a person's tick, with a plain load warning (PR #1176). It is still in no default or Everything profile; the other conditions stand.
2. Measured on the target server under comparable load before Deep is chosen (Q7 item 2).
3. Switched back off if the measured CPU or reads are not small against the server's load.
4. No change of cadence or cap without a new footprint record.
5. The owner's written acceptance recorded beside BL-102 (this section, `docs/research/blackbox-sql-security-review.md` and `docs/BACKLOG.md` BL-102).

This reverses the 2026-11-13 rejection of query-statistics deltas for this one read only. It does not turn Deep on anywhere: the live measurement (conditions 1, 2 and 4), decision D-3 A and the owner's own typed switch on UK-01 still come first. F-02 is now `accepted by owner`; the other eleven findings stay as listed. The verdict line is unchanged.

## Addendum: BL-816 order (BL-1004 D-5, 2026-12-25)

Written by the builder of packet P-04 (workstream 3), not by an independent reviewer. Independent review: pending; the reviewer adds their name, the date, the revision read and any finding here before the merge. This addendum does not change the verdict line of this record.

What changed. The owner answered BL-1004 D-5 on 2026-12-23 (owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp) with a split list for the plan-cache read `bb:qhash` accepted under F-02. Only the `ORDER BY` of `stmtQHash` (`internal/bbsql/extras_qhash.go`) changed: the first 25 places go to the query and plan pairs with the most cumulative CPU (`RANK() OVER (ORDER BY SUM(total_worker_time) DESC) <= 25`), the rest to the pairs with the most CPU per minute since cached (`total_worker_time` over the seconds since `creation_time`, at least 300, summed per pair), ties by `query_hash` and the alias `qplanhash`. Same source (`sys.dm_exec_query_stats`, `lintApprovedFrom` untouched), same nine columns, `TOP 51` (keeps `CapQHash` = 50), same 5-minute cadence, same two lint fragments, no new right inside C8. No statement text, plan or handle is read or recorded; `creation_time` was already read (`q_plan_created`, BL-1172) and is not a new column.

Lint. The new text passes `lintStatement` with no rule change: one SELECT (the rank is a window function in `ORDER BY`, not a derived table; `UNION` stays banned), the tag as the only comment, no semicolon, only N'...' literals (none added). `query_plan_hash` is still named only inside its two reviewed fragments (`TestPlanHashLintException` unchanged and passing). The fallback `stmtQHashTotalCPU` (byte-identical to the statement before D-5) passes the same lint and is not in the send policy while the split list is sent (`TestXQSplitFallbackIsTodaysListBL1004`), so `bb:qhash` keeps exactly one allowlisted text.

Data. What a row holds is unchanged (Q9 stands): only which 50 pairs are chosen changes. The per-minute part can choose a pair with little total CPU, which is still a hash pair and numbers.

Cost (F-02). The aggregate over every cached statement row is the same as before. The split order needs two sorts where the old order needed one: a window sort of every group by cumulative CPU for the `RANK()`, then the top-N (top-51) sort of the final order, plus a per-row division; the old order needed only the top-51 sort. On a server with a large plan cache the window sort can need more memory and CPU. Cost: not measured; measured in the UK-01 read-only checks before use (decision D-3 A). The fallback rule is written in `docs/blackbox/BL-810-822-footprint.md` (measure list item 2) before the numbers. The fallback is not automatic at run time: If the UK-01 measurement shows a real cost, the statement is switched back to today's list (a one-line change and a new release candidate), without asking the owner again; Deep is not turned on with the split list until the measurement passes. There is no runtime switch. Guard rail 4 (no change of cadence or cap without a new footprint record) is kept: cadence and cap are unchanged and the change has its footprint note (`docs/blackbox/BL-816-footprint.md`).

## Addendum: BL-1571 daily server settings (2026-12-27)

Reviewer: independent review by a Claude agent that did not build the change. Date: 2026-12-27. Revision read: `c65e80d08`. This entry was written by the agent that fixed the findings, from the reviewer's findings and verdict. It does not change the verdict line of this record, which is for BL-810 and BL-822.

What was reviewed. The daily statements `bb:facts`, `bb:factsdb` and `bb:factscfg` (`internal/bbsql/extras_facts.go`) read more columns, and step down to a simpler allowlisted statement where the server refuses a view or lacks a column. New sources: `sys.dm_server_services`, `sys.dm_server_memory_dumps` and `tempdb.sys.database_files`.

Verdict for this change: acceptable. No name, path, login or text can leave: the statements give numbers, fixed codes and the version number only, and the service name is a filter. No injection: every statement is a fixed allowlisted text with no input. No right beyond the product's grant script is needed or asked for. Evidence is from containers only; no real Windows server was read.

| id | severity | finding | status |
|---|---|---|---|
| S-01 | medium | No step of `bb:factsdb` worked without `tempdb.sys.database_files`, so a refusal or a long lock there switched the whole kind off. | fixed: `bb:factsdbbase` reads `sys.databases` alone |
| S-02 | medium | `settings.pending` stayed above 0 for min server memory configured as 0 to 16 and max server memory configured as 0, with nothing waiting. | fixed: `FactsCfg.Pending` |
| S-03 | low | The texts named VIEW SERVER SECURITY STATE for both server views. It is documented for `sys.dm_server_services` only (SQL Server 2022 and later); the dump list is inside the grant. | fixed: texts, and `bb:factsdumps` keeps the dump figures |
| S-04 | low | The texts gave one minimum version for three columns. | fixed: texts |
| S-05 | low | A step down after time-outs or general errors lasted until a restart, with no visible sign. | fixed: it lasts for one reading, and each one is logged; refusals and missing columns still last until a restart |
| S-06 | low | One new optional value out of range cost the whole row. | fixed: the writer records it as absent; the reader stays strict |
| S-07 | low | Nothing said that an older Unravis counts the new lines as damaged. | fixed: What's New and the backlog line |

After the fixes `TestContainerSQLFacts` passed on a SQL Server 2022 container (`docs/blackbox/BL-1571-footprint.md`). The two new statements, `bb:factsdumps` and `bb:factsdbbase`, read a part of what the reviewed ones read, and were not themselves seen by the reviewer.

## For the PR body

- Security review record: docs/blackbox/BL-810-822-security-review-record.md, pass with conditions
- Parity: no: review record only, no feature behaviour changes
- UI change: no UI change
- Open findings: 11 (F-01, F-03, F-04, F-05, F-06, F-07, F-08, F-09, F-10, F-11, F-12)

VERDICT: pass with conditions
