# BL-790 research: SQL deadlock and long-wait history

> Update 2026-11-29: `bb:health` is OFF in this build (a compile-time constant, no config switch) after the live measurement. On a production host (SQL Server 2022, 24 CPUs) with the ring buffer at its 4 MB cap (8,388,028 bytes of UTF-16 text, about 4 million characters) the statement was heavy work for the SQL engine on every run (an XML cast of that buffer plus an XQuery over every event; it ran for more than 30 s in the live check before it was cancelled). The reason it is off is that server CPU and memory cost, NOT that it was slow: slowness alone is never a reason to cancel or drop a read (`docs/blackbox/LOAD-NOT-DURATION.md`). Deadlocks come from `bb:perfctr` (counter `Number of Deadlocks/sec`, key `lk.deadlocks`) and long waits from the requests and waiting data (`max_wait_ms`, `wt_max_ms`). The XQuery ring-buffer read is not to be used. The statement, sampler registration and profile entry are off (`healthEnabled = false` in `internal/bbsql/extras_health.go`); decoders and the read side stay for old dumps. A later cheaper read is BL-810 (`event_file` target, hard cap, measured cost, owner go). `internal/bbsql/cost_budget_test.go` now fails for any allowlisted statement without a stated server-load note and a row cap (a load gate, not a time gate).

Date: 28 Nov 2026. nachi's go: coordinator relay 28 Nov 19:12 UTC (build the gaps in COVERAGE-MATRIX.md, order by value, lightweight footprint is a hard rule). Read from `develop`; no code run.

## What exists today

- `internal/blackbox/sqllog.go` already has the whole pipeline for system_health events: `rawHealth`, a per-instance time cursor, `aggregateSQLHealth`, the `SQLHealthEvent` payload (kind, count, maxMs, time; no text) and the recorder write. Only `decodeSystemHealth` (`sqllog_health.go`) is missing: it returns `errXELUnsupported`, so the group says "not available".
- Reason given in the code (23 Nov): the `.xel` binary format has no public specification and no sample file was at hand, so a guessed parser would invent numbers. Also decided: the host recorder never falls back to a SQL right.
- The host recorder reads the 13 Windows SQL counters, including `Number of Deadlocks/sec` (rate only, no time, no victim count).
- The separate service `UnravisBlackboxSql` (`internal/bbsql`) holds the SQL right (VIEW SERVER STATE) and runs allowlisted read-only statements: one SELECT, constant text, the FROM source on an allowlist, banned words (`sql_text`, `query_plan`, `_handle`, `login`, `host_name`, `program_name`, `physical_name`, `msdb`, dbcc, kill), TOP-capped, numbers and wait types only (`bbsql/allowlist.go`). Extras are added with `registerExtraStatement` (example: `extras_trans.go`).

## Options

| Option | For | Against |
|---|---|---|
| A. Parse the `.xel` files in the host recorder | no SQL right; fits the existing seam | binary format with no public spec; needs a real sample from a live server (BG-SRV-UK-01 has SQL Server; the file would have to be pulled through Salt); a wrong parser invents numbers |
| B. New bbsql extra reading the `system_health` session's ring buffer target with XQuery, projecting only event name, timestamp and a duration | no format guessing; no text leaves SQL (the XQuery returns three scalar columns); same safety lint and caps as the other 17 extras; deadlock count, time and long-wait duration | needs the SQL service installed and granted (BL-791); the ring buffer is volatile (about 4 MB, oldest events fall off), and casting it to XML costs some SQL CPU on every read |
| C. Turn on the blocked-process report / a trace flag | blocking chains | changes server settings; never allowed for the Blackbox |

## Recommendation

Option B, as a new Everything-tier extra `bb:health`, read every 5 minutes (demoted to 15 minutes under budget pressure), scoped to two event kinds: deadlock (`xml_deadlock_report`) and long wait (`wait_info` with duration over 15 s, if the event is in the session on that version). Non-yielding scheduler events are dropped from this item (they live in a different source, the scheduler ring buffer).
Keep the host-recorder `.xel` seam as it is. The `HealthUnavailable` word stays for hosts with no SQL service.

Blocking history needs no new sampler: `bb:requests` (head blockers, max block ms, 15 s) and the opt-in `bb:waiting`, `bb:locks`, `bb:trans` already record snapshots. What is missing is reading them back and charting them (BL-792). No server setting is changed to get blocked-process reports.

## Facts to check during the build (not verified here)

- The `system_health` ring buffer exists on every supported version and the DMV names (`sys.dm_xe_session_targets`, `sys.dm_xe_sessions`) and columns, from the Microsoft documentation, with the page link in the file header like the other extras.
- Whether the allowlist lint accepts the XQuery `.nodes()` / `.value()` shape and a two-DMV join; if not, extend the lint minimally and say so in the PR (security review item).
- The `wait_info` event is present in the default `system_health` definition on the oldest supported version; if not, ship deadlock only.
