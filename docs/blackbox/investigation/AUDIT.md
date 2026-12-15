# Blackbox collection-to-investigation audit

Date: 15 Dec 2026. Thread: "Audit Blackbox collection to investigation". Repo state read: `origin/develop` 7d9c110c, tags rc.90 and rc.91.
Method: read the code and docs only (cloud clone). **Nothing here was run on a live server.** Items marked LIVE-UNPROVEN need a PC or UK-01 check.

## 1. Short answer

1. **The RC Agent is on rc.90. The SQL reader groups it asks for are in rc.91.** `unravis ops blackbox --group sqlDmv`, `sqlDmv.health`, `sqlDmv.qhash` and 11 more SQL groups exist in rc.91 (`internal/clicore/cmdtree/ops_blackbox.go:471-483`); rc.90 has none (`git grep sqlDmv v0.1.0-rc.90` finds nothing). Requirements 1, most of 2 and most of 4 are therefore a deploy question first. The rc.90 symptom (sqlHost and sqlLog empty) is not the SQL service data: those two groups are Windows counters and the ERRORLOG.
2. **Real gaps remain** (section 4): no max single-execution duration, no statement text (deliberately), no Query Store, no plans, no SQL service state in `ops coverage`, the Salt `unravis.coverage` call is broken against the reader, and the state words differ per door.
3. **The systemic weakness is real.** Each door keeps its own hand-written list of groups. They already disagree (section 3). Nothing fails when a collector writes data that a door cannot read.

## 2. Inventory (what exists)

| Source | Count | Where |
|---|---|---|
| Recorder groups (RegisterGroup, non-test) | 21 | aspnet, clr, diskCpu, dumps, events, extraCounters, facts, http, iis, iisLog, memPressure, mongo, mongoOps, paths, proc10, procIO, redis, sqlHost, sqlLog, tcp, vm |
| Catalogue entries (`internal/blackbox/catalogue.go`) | 23 | ids like `redis.info`, `sql.host` |
| SQL service sample kinds (`bbsql.SampleKinds`) | 25 + qtext | requests, waits, schedulers, semaphores, tempdb, filestats, ag, health, deadlocks, qhash, waiting, locks, pendingio, grants, workers, trans, conns, mem, memclerks, latches, rg, agdetail, perfctr, facts, factsdb, factscfg |
| Status doc rows (`docs/blackbox/COLLECTIONS-STATUS.md`) | 108 | prose table, not machine readable; says DONE 69, IN PROGRESS 8, PENDING 31 |

Status words in the 108-row doc mix "code merged" with "works"; its own legend says DONE is not live-checked. That is the confusion nachi named.

## 3. Door-by-door disagreement (computed from code, 15 Dec)

Recorder groups missing from each door's own list:

| Door | Missing recorder groups | Note |
|---|---|---|
| Chart series (UI, `blackbox_series.go` `bbSeriesGroups`) | extraCounters, facts, mongo, mongoOps, paths, redis, sqlLog | sqlLog has its own file; redis and mongo may be charted elsewhere. To verify, not assumed. |
| MCP (`mcp/blackbox.go` `bbSeriesGroupNames`) | facts, paths | |
| Ops reader / CLI offline (`clioffline` groupCopiers) | none | complete for host groups |
| Coverage type map (`coverage/types.go`) | redis, mongo, mongoOps, facts, paths, extraCounters fall to the default "host_metrics" | wrong type, so their state is judged by the host heartbeat |
| Salt module (`tools/salt/_modules/unravis.py` `_BLACKBOX_GROUPS`) | many reader groups (proc10, procIO, iis, http, tcp, redis, mongo, ...) | the module list is its own small list: counters, disk, facts, memory, queries, sessions, waiting, sqlDmv.* |

Salt module group names `counters`, `queries`, `sessions`, `waiting`, `facts`, `disk`, `memory`: several are not reader group names (`queries`, `sessions`, `counters`, `waiting` are not in `GroupNames()` or the SQL selectors). A call with them is refused by the reader. This is requirement 6, second half. **Confirmed still present on develop.**

Requirement 6, first half: `ops coverage` is declared `NeedsWindow: true` (`ops_coverage.go:107`), so `--from` and `--to` are required. The Salt module sends none for `coverage` (`_READERS["coverage"]` has no `window`; the requirement doc says it refuses times). **Confirmed still present on develop.** The Salt test only checks the fake-binary argv, so it never met the real reader.

SQL service kinds: every kind in `SampleKinds` has a reader path in `internal/blackbox/sqlfigures.go` / `sqlsamples.go`, except `qtext` (never served by design, `NotServedKinds`). Whether each is **enabled and recording on a real server** is LIVE-UNPROVEN except what UK-01 showed.

## 4. RC Agent requirements 1 to 7, answered

| # | Ask | State on develop / rc.91 | Work |
|---|---|---|---|
| 1 | SQL groups through `ops blackbox` | **Done in rc.91**: `sqlDmv` (requests, waits, blocking, schedulers, memory grants, tempdb, file stalls, AG, locks), `sqlDmv.health`, `.qhash`, `.memory`, `.pressure`, `.pools`, `.agDetail`, `.perf*`, `.blocking`, `.dbOptions`. Numbers only. LIVE-UNPROVEN. | Deploy rc.91+ to UK-01. Add a plain "not recorded vs not exposed" word (item 4). Group names are fixed, so Salt regexes can be exact. |
| 2 | Read back qhash and qtext | qhash: served (executions, CPU, elapsed, reads, deltas and cumulative, plan hash). qtext: **not served on purpose**. The 13 Dec security record lists 7 conditions before any reader may serve text, and says text sent to an AI client leaves the machine. | **Decision for nachi (card).** |
| 3 | Longest single run | Not recorded. qhash has totals only; its own header says so. | Phase 2, see section 5. |
| 4 | SQL state in `ops coverage` | A `sql` row exists (PR 1013) but only says recorded true/false. No service state, no profile, no reason. | Phase 1. |
| 5 | Exact Salt shapes | Section 6. | Document and test. |
| 6 | Two rc.82 mismatches | Both still present. | Phase 1, small, no new data. |
| 7 | Query Store, blocking chains, plans | Blocking: head blocker and maintenance only (`sqlDmv.blocking`), not the full chain. Query Store: not built (`dbOptions` only reads whether it is on). Plans: only the plan hash. | Phase 2 and 3. |

### Questions

- **Can top-query data be read anywhere in rc.90?** No door reads it in rc.90. In rc.91 `ops blackbox --group sqlDmv.qhash`, MCP and Code Mode (blackbox series with the sqlDmv selector) read the hashes and figures. Text: nowhere.
- **Does `ops diag` / `ops logs` expose SQL service status?** `ops logs` reads Unravis's own logs (kinds app, crash, setup, blackbox, ops-audit, keeper-audit). It has no SQL-service kind. SQL status comes from `unravis-blackbox sql-status` (local, admin) and the Blackbox doctor. Neither is a Salt-safe read today. Phase 1 adds the state to `ops coverage`.
- **Is Deep plus `sql.queryText` safe on production-size load?** **Not proven.** Existing numbers: qhash is `TOP 51` over `sys.dm_exec_query_stats` with a per-tick budget, and footprint tests exist (`extras_footprint_test.go`, `cost_budget_test.go`, BL-816/817/819 footprint docs). qtext joins `sys.dm_exec_sql_text` on the top 41 plans and is re-sent every 6 h per hash. No measurement on a production-size SQL Server exists in the repo (BL-575 "live proof owed"). Recommendation: do not turn on Deep or queryText on UK-01 until a measured run on a busy SQL Server is recorded; standard profile first. Measurement plan in section 8.

## 5. Longest single execution: what is accurate

Do not derive it from `total_elapsed_time` deltas: those give sum and average, never a maximum.

| Source | What it gives | Limit |
|---|---|---|
| `sys.dm_exec_query_stats.max_elapsed_time` (microseconds, accurate to milliseconds; Microsoft docs, fetched 15 Dec) | Longest completed execution of a plan **since the plan was cached** | Rows vanish when the plan leaves the cache or SQL restarts. A rise between two samples proves a new longest run happened in that interval and gives its length. No rise says nothing about runs shorter than the old maximum. Cheap: same view the qhash step already reads. |
| Query Store `sys.query_store_runtime_stats.max_duration` (per plan, per aggregation interval, microseconds; Microsoft docs, fetched 15 Dec) | True per-interval maximum, survives restart and cache eviction, has plan ids, also `max_cpu_time` | Only where Query Store is on for that database (read from each database). Interval is Query Store's own (often 60 min). Needs `VIEW DATABASE STATE` (`VIEW DATABASE PERFORMANCE STATE` on 2022+) per database. |
| Extended Events `sql_statement_completed` / `rpc_completed` with a duration predicate | Every individual execution above a threshold, exact duration, start time | Needs a setup step (create an event session, an authorized admin runs a script). Event file or ring buffer reading cost; the ring buffer was already judged too heavy (BL-790). Not re-fetched this session. |
| `sys.dm_exec_requests` sampling | Longest still-running request at each sample | Misses anything shorter than the interval (15 s). Good for stuck queries, not for "longest today". Already recorded as the requests kind. |

**Recommendation:** layer them. (a) Add `max_elapsed_time` and `max_worker_time` to qhash now (cumulative max plus a "new record this interval" flag, labelled as longest since the plan was cached). (b) Add a Query Store reader, off unless Query Store is on, bounded to top N by max duration. (c) Offer an Extended Events long-query session as an opt-in setup script for authorized users, never executed by us. (d) Keep request sampling for live "stuck" cases. Each answer must say which source it came from, so a gap is never read as "no long query".

## 6. Salt command shapes (least privilege)

Verified from `tools/salt/_modules/unravis.py` and `docs/ops/SALT-AGENT-REQUIREMENT.md`. Reader path: `C:\Program Files\Unravis\bin\unravis.exe`. Salt runs as SYSTEM, so the SQL files (administrators and SYSTEM only) open; the `rcagent` Salt identity itself needs no Windows rights, only Salt ACL entries.

Exact `cmd.run` shapes (if the module is not used):

```
unravis.exe ops version --json
unravis.exe ops coverage --from <UTC> --to <UTC> --json
unravis.exe ops blackbox --from <UTC> --to <UTC> --group sqlDmv --json
unravis.exe ops blackbox --from <UTC> --to <UTC> --group sqlDmv.qhash --json
unravis.exe ops blackbox --from <UTC> --to <UTC> --group sqlDmv.health --group sqlDmv.blocking --json
unravis.exe ops blackbox --from <UTC> --to <UTC> --group sqlDmv --summary --json
```

`<UTC>` is `YYYY-MM-DDTHH:MM:SSZ`. ACL regex idea (one line, anchored, fixed group list, at most 4 groups, no other flags):

```
^"C:\\Program Files\\Unravis\\bin\\unravis\.exe" ops blackbox --from \d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z --to \d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z( --group (cpu|memory|disk|network|sqlDmv(\.(health|qhash|memory|pressure|pools|agDetail|perfBuffer|perfMemory|perfActivity|perfLocking|perfDatabases|blocking|dbOptions))?)){1,4}( --summary)? --json$
```

Untested against the RC team's Salt build; they must test it. The module path (`salt X unravis.blackbox group=sqlDmv from_utc=... to_utc=...`) is safer because the module builds argv itself. Caps: 24 h window (7 d with `--summary`), 5000 rows, 4 groups, 2 MiB out.

JSON envelope example (shape from `ops_blackbox.go`; values illustrative, not from a server):

```json
{"ok":true,"data":{"window":{"from":"2026-12-15T10:00:00Z","to":"2026-12-15T11:00:00Z"},"timeZone":"UTC","host":"BG-SRV-UK-01","groups":["sqlDmv.qhash"],"intervalSeconds":15,"rows":[{"recordId":"...","t":"2026-12-15T10:00:15Z","sqlDmv.qhash":{"<line key>":123}}],"gaps":[],"truncated":false,"caps":[]},"warnings":[],"meta":{"coverage":"complete","untrustedText":false}}
```

## 7. Code signing

What is true in the code: the Salt module refuses to run `unravis.exe` unless **WinVerifyTrust passes and the leaf certificate thumbprint is pinned** (`_binary`, `_verify_signature`). Unsigned releases therefore fail by design. It checks Authenticode on the exe, not on the module.

Signing the module is a different thing: a `.py` file has no Authenticode. Salt has no built-in module signing. Integrity of the module comes from the master's file server plus a pinned SHA-256 the Salt admin reviews (the requirement doc already says so).

Real options for the exe:
1. **Sign releases** with a certificate (BL-400, owner action). Public OV/EV cert or Azure Artifact Signing; or an **internal CA code-signing certificate** (the RC team's enterprise CA), which Salt minions already trust, so no public cert is needed for internal servers. The module then pins that thumbprint.
2. **SHA-256 allowlist pin** in the module instead of a signer pin: the master publishes the hash of each released `unravis.exe`. No certificate, but the hash changes every release and the module needs a new, reviewed code path (security-sensitive; Opus review).
3. Keep the module unused and use `cmd.run` exact regexes (the RC team's current plan). Works, loses the module's argv checks, the lock and the audit.

Recommendation: 1 with the internal CA first (fast, no purchase), 2 as a bridge only if nachi wants it. **Decision for nachi.** Not changed in code.

## 8. Overhead and privacy: how it will be measured (not yet done)

No measurement on a production-size SQL Server exists. Plan, to run on the PC with a loaded SQL instance (not UK-01): run the SQL service at standard, then everything, then deep, then deep plus queryText, 30 min each, with a synthetic mixed workload; record service CPU, working set, bytes written per hour and the SQL-side cost (`sys.dm_exec_requests` of the recorder session, `cpu_time` and `logical_reads`). Pass line is the existing footprint budget in `bbsql/cost_budget_test.go`. Privacy: scan the written files for string literals, numbers that look like keys, e-mail and card patterns after a workload that runs such literals; qtext lines are scrubbed by `querytext.Scrub`, the test must show zero leaks over a fuzz set. Report numbers, not words.

## 9. One state vocabulary

Today: coverage has `recording, behind, quiet, stopped, not-recorded, not-allowed, cannot-tell` (`coverage/types.go`); ops coverage has `recorded`, `stale`; the doctor has its own words; the status doc has DONE / IN PROGRESS / PENDING. Target (nachi's seven, as one enum shared by every door, one Go file, one JSON schema):

| State | Meaning | Allowed only with |
|---|---|---|
| `observed` | data in the window | a newest record time and a count |
| `no_incident` | collector healthy, nothing of this kind happened (for example no blocking) | proof the collector ran: samples present, last success time |
| `no_data` | collector enabled, no record in the window, not stale | |
| `disabled` | switched off by settings or profile | the setting name |
| `service_unavailable` | not installed, stopped, cannot connect | reason word |
| `insufficient_permissions` | needs a grant | the missing permission, no secret |
| `recorded_not_exposed` | files exist, this door has no reader | the door name |
| `stale_or_failed` | last sample too old, errors, partial read | age or error word |

Rule: `observed` or `no_incident` need evidence fields; the shared function refuses to emit them without. A door cannot invent its own word.

## 10. Living matrix and factory check

File: `docs/blackbox/collection-matrix.json`, generated, never hand-edited, plus a hand-written `collection-matrix.evidence.json` (only humans or live checks add evidence). One row per collection id. Separate fields, never merged:

`implemented` (code + test) / `enabledBy` (profile or setting) / `recordsRealData` (evidence id) / `persisted` (file kind) / `readable.{cli,mcp,codemode,ui,opsReader,saltSafe}` each `yes | no | not_applicable | withheld` with `reason` / `permissions` / `restriction` / `verifiedEndToEnd` (`{date,build,journey,evidenceFile}` or null) / `states` (which section 9 states it can report).

Deterministic checks (`node tools/factory/...` plus a Go test that builds the generated half from the registries):
1. Every recorder group, catalogue id and SQL kind is a row (nothing missing).
2. A row with `recordsRealData` set and `readable.opsReader` = `no` without a `withheld` reason fails.
3. `verifiedEndToEnd` needs an evidence file that exists and names a journey.
4. A door's group list is derived from the matrix, so a new group cannot be added to one door only.
5. "Investigation-ready" is computed: implemented, enabled, recorded, persisted, readable on cli+mcp+codemode+ops, and verified. Never typed by hand.

## 11. Phases (by investigation value)

- **Phase 1 (rc.93)**: shared state enum; `ops coverage` sql row with service state, profile, reason; fix Salt `coverage` window and group names; the matrix generator and check; consumer journey test (section 12). Small, no new collection, no new permission.
- **Phase 2**: max elapsed per qhash row, Query Store reader, longest-run view; full blocking chain; `recorded_not_exposed` gaps from the matrix closed (redis, mongo, facts, paths, extraCounters in chart series and MCP).
- **Phase 3**: Extended Events opt-in script and reader; plan information by plan hash; text decision outcome.
- Overhead measurement (section 8) before any recommendation of Deep on production.

## 12. Consumer journeys to test

RC Agent, no human: (1) `version` then `coverage` over Salt shape; (2) "which statements ran longest today by duration and CPU"; (3) "what was SQL waiting on and when"; (4) "what was blocked, by whom, how long"; (5) a host spike correlated with a SQL event by time; (6) a server with SQL not installed, needing a grant, turned off, stopped: each must return a different state word. Run against fixture recordings built by the real recorder code, then once on a real SQL Server on the PC. Pass = the answer names the suspect, not just exit code 0.

## 13. Not done in this pass

Nothing was implemented or run. No live server, no SQL Server, no Salt. Counts in section 3 come from reading code.
