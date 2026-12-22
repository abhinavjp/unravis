# BL-1004: object names for the Top statements panel: design note for decision D-1

Status: design only, written 2026-12-22 (BL-1004 packet P-03). Nothing in this note is built: no statement, lint entry, test or setting exists for options B or C. It is an input to a later Opus security review and to the owner's answer to D-1 (`.forge/bl-1004-sql-deadlocks-top-statements/decisions.md`). The release builds option A (statement code and plan code only), which is the recommendation and the default when D-1 is not answered.

## Why this is a decision

The RC Agent team's requirement R1 (`docs/research/rc-agent-grooming/source/Unravis-Developer-Requirements.txt`, lines 124-134) asks for "top statements by CPU/duration/reads with a stable query hash and object name (procedure/function), blocking chains, deadlocks, plan id per statement and plan changes. Query text optional and off by default".

What the recorder holds today for a statement is numbers and two codes, nothing that names an object:

- `bb:qhash` (`internal/bbsql/extras_qhash.go`, every 5 minutes, Deep or a hand tick of Heaviest queries) projects the query hash and the plan hash (each `0x` plus 16 hex digits), four cumulative sums, two running maxima and the plan creation time, `TOP 51` by cumulative CPU. The decoder turns them into per-interval deltas, `qPlanChange` and `qPlans`.
- `bb:qtext` (`internal/bbsql/extras_qtext.go`) is the only statement that may touch `sys.dm_exec_sql_text`, only with the owner's `sql.queryText` switch, and it is never read back or served.
- `bb:deadlocks` stores deadlock times only.

The two greps from `context.md`, run again on develop `d0bb45c2` on 2026-12-22, give the same answer:

1. `grep -n "object_name\|OBJECT_NAME\|procedure_stats\|objectid"` over the non-test files of `internal/bbsql/` hits only the deadlock filter `object_name = N'xml_deadlock_report'` (`extras_deadlocks.go:38`) and the performance counter columns (`extras_perfctr.go:7`, `:42`). No recorder statement reads a procedure or an object id.
2. The lint refuses `sql_text`, `dm_exec_sql_text`, `_handle` and `statement_` in every statement (`lintBannedColumns`, `internal/bbsql/allowlist.go:316-327`), and the approved sources (`lintApprovedFrom`, `allowlist.go:346-355`, plus the sources the extras register, pinned by `TestExtraSourcesArePinned` in `internal/bbsql/extras_test.go:223`) hold no procedure source. The text source `sys.dm_exec_query_stats AS qs CROSS APPLY sys.dm_exec_sql_text(qs.sql_handle) AS st` is approved, but only the `bb:qtext` fragments may name it. The one `OBJECT_NAME(` in non-test Go code is the separate database health check (`internal/dbhealth/sql.go:153`), not the recorder.

So an object name column is a new SQL read, a lint change, a rights question and a security review, not a screen task. Two ways exist, B and C below. Neither can be matched to a statement code for free: `sys.dm_exec_procedure_stats` has no `query_hash` (Microsoft Learn, updated 2026-11-09), and the only link from a statement to its module is `sys.dm_exec_sql_text(sql_handle).objectid` (Learn's own `OBJECT_NAME` example B). The security review record (`docs/blackbox/BL-810-822-security-review-record.md`, ruling (b) and condition 6) sets two preconditions for either one: a select-list function rule in the lint with a test (finding F-03: today `OBJECT_DEFINITION(1)`, `SUSER_SNAME()` and `DB_NAME(1)` pass `lintStatement`), and `VIEW ANY DEFINITION` kept outside the C8 ceiling.

## Option B: procedure names from sys.dm_exec_procedure_stats

A new Deep extra, id `bb:procstats`, every 5 minutes beside `bb:qhash`. Draft in the style of `extras_qhash.go` (not in the repository as code):

```go
const CapProcStats = 20 // bb:procstats fetches TOP 21, keeps 20

const stmtProcStats = setPrefix + `SELECT TOP 21 database_id AS p_db,
  object_id AS p_obj,
  OBJECT_NAME(object_id, database_id) AS p_name,
  SUM(execution_count) AS p_execs,
  SUM(total_worker_time) AS p_cpu_us,
  SUM(total_elapsed_time) AS p_elapsed_us,
  SUM(total_logical_reads) AS p_reads
FROM sys.dm_exec_procedure_stats
WHERE database_id BETWEEN 5 AND 32766
GROUP BY database_id, object_id
ORDER BY SUM(total_worker_time) DESC, database_id, object_id /* unravis:bb:procstats */`

// in init(), next to the other extras:
// registerExtraStatement("bb:procstats", stmtProcStats, CapProcStats, "sys.dm_exec_procedure_stats")
```

Lint and approved source:

- `registerExtraStatement` adds `sys.dm_exec_procedure_stats` to `lintApprovedFrom` at init (`internal/bbsql/extras.go:172-213`), and `TestExtraSourcesArePinned` gains that one line. No banned token is in the text, so no `extraLintFrags` carve-out is needed. `TOP 21` is the row cap plus one, as the registration demands.
- Not enough on its own: the lint would also pass `OBJECT_DEFINITION(object_id, database_id)` in the same place (F-03). The select-list function rule must come first: an allowlist of functions per statement id (`OBJECT_NAME` for `bb:procstats` only), `OBJECT_DEFINITION` and module-definition sources such as `sys.sql_modules` refused everywhere, with a test.
- `database_id BETWEEN 5 AND 32766` leaves out the four system databases and the resource database, so system procedures never take the 20 places.
- A new column-to-key table (`p_db`, `p_obj`, `p_name`, the four sums), a decoder with the qhash delta rules (first cycle baselines only, a total that goes down is re-baselined), and a name check on write and on read: an identifier shape, at most 128 characters, no control characters, or the row keeps the ids and drops the name.

What it gives: the 20 procedures (and functions and triggers that keep procedure-level stats) with the most CPU, with CPU, time, reads and runs per interval, the same way the qhash rows do for statements. What it does not give: which statement codes belong to which procedure. Both lists would be shown side by side, never joined, because no shared key exists. A procedure whose name the login cannot see comes back with a NULL name (see the rights section below), so on UK-01 the list may be ids only.

## Option C: object of a statement through the text function

The only way to say "statement 0x1A2B... belongs to procedure X". The text function is called for its `objectid` and `dbid` columns only; the statement text column is never named. Draft as its own statement, id `bb:qobject`, kept apart from `bb:qhash` so that the reviewed `bb:qhash` text, its two pinned fragments and its budget tests do not change (extending `bb:qhash` itself is the other way, and it would put the APPLY cost on every 5-minute read):

```go
const CapQObject = 50 // bb:qobject fetches TOP 51, keeps 50

// The one carve-out fragment: the same text source as bb:qtext, registered
// again under this id only. No text expression, no offsets.
const qobjFromSource = "sys.dm_exec_query_stats AS qs CROSS APPLY sys.dm_exec_sql_text(qs.sql_handle) AS st"

const stmtQObject = setPrefix + `SELECT TOP 51 CONVERT(varchar(18), qs.query_hash, 1) AS qhash,
  MIN(st.dbid) AS q_obj_db,
  MIN(st.objectid) AS q_obj_id,
  COUNT(DISTINCT st.objectid) AS q_obj_count,
  OBJECT_NAME(MIN(st.objectid), MIN(st.dbid)) AS q_obj_name
FROM ` + qobjFromSource + `
WHERE qs.query_hash IS NOT NULL AND st.objectid IS NOT NULL
GROUP BY qs.query_hash
ORDER BY SUM(qs.total_worker_time) DESC, qs.query_hash /* unravis:bb:qobject */`

// in init():
// registerExtraStatementFrags("bb:qobject", stmtQObject, CapQObject, qobjFromSource, []string{qobjFromSource})
```

Lint change, in the same way as `extraLintFrags` for `bb:qtext` (`internal/bbsql/allowlist.go:387-449`, `extras.go:112-114`, `:208`):

- `extraLintFrags["bb:qobject"]` holds the one FROM fragment. `lintStatementFrags` removes it once before the banned-substring scan, so `dm_exec_sql_text`, `sql_text` and `_handle` are allowed in that one place of that one statement.
- The carve-out removes the source but not what is selected from it, and `text` is not a banned token, so `st.text` in the select list would pass. The statement must therefore be pinned to its exact reviewed text, as `bb:deadlocks` is (`text != stmtDeadlocks`, `allowlist.go:429-431`), or the lint must gain a rule that `st.` is followed only by `objectid` or `dbid` in `bb:qobject`. The pin is the smaller change.
- Checked by execution on 2026-12-22 with a throwaway test in `internal/bbsql` that was deleted afterwards (nothing committed): `lintStatementFrags` accepts the option B draft once its source is approved; accepts the option C draft with its fragment and refuses it without (`banned column token "sql_text"`); also accepts a `bb:qobject` text that selects `MIN(st.text)` with the fragment; and accepts `SELECT TOP 21 OBJECT_DEFINITION(object_id) ... FROM sys.dm_exec_procedure_stats` under `bb:procstats`. So the pin and the function rule are both needed, not optional.
- It is not a text statement: it is registered with `RegisterExtraFactory`, never `registerTextFactory`, it is not in `textStatementTexts`, and it never needs or adds the text unlock (`extras_qtext.go:82-101`). It must not reuse the `bb:qtext` statement or its switch (security review ruling (b)).
- The select-list function rule of option B applies here too (`OBJECT_NAME` allowed for `bb:qobject` only).

Why the `statement_` and `_handle` bans still hold for every other statement: the carve-outs are looked up by statement id (`extraLintFrags[id]`), each fragment is removed once and must be present, and a second copy of a fragment, the same fragment under another id, or any other text that names a handle, the offsets or the text function still fails the scan. `TestLintFragmentsBelongToTwoReviewedStatements` would become a test of three reviewed statements, and each new pair (fragment, id) needs a test that the fragment under any other id is refused.

Cost: `extras_qtext.go` says it plainly: "Heavier than the numeric samplers: the APPLY runs for every cached plan before the TOP." The same holds here. `TOP 51` bounds only the reply; the APPLY and the grouping run over the whole plan cache, which is the F-02 concern a second time. So the draft runs once an hour (`ExtraEveryHr`), not every 5 minutes: which module a statement code belongs to changes only when code is deployed. `objectid` is NULL for ad hoc and prepared statements, so only statements inside a procedure, function or trigger get a row. When one statement code is used by more than one module, `q_obj_count` is above 1 and the reader must say "used in several objects" rather than show one name.

## Grant check

What the rights allow, from Microsoft Learn (`OBJECT_NAME`, updated 2026-11-02, quoted in `docs/research/rc-agent-grooming/research/B-sql-deadlocks-and-plans-primary.md` section 2): `OBJECT_NAME` "Returns NULL on error or if a caller does not have permission to view the object". Seeing an object's name needs any permission on that object, and, when a database id is passed, CONNECT to that database (or an enabled guest user there).

The Unravis SQL service login `NT SERVICE\UnravisBlackboxSql` holds exactly `CONNECT SQL`, `VIEW ANY DATABASE` and `VIEW SERVER PERFORMANCE STATE` on UK-01 (`docs/remote/SQL-GRANT-RECORD.md`, 2026-11-29; `VIEW SERVER STATE` on SQL Server 2019 and older). The C8 ceiling proves this on every connection (`internal/bbsql/ceiling.go:71-77`, `ceilingAllowed`, allows `CONNECT SQL`, `VIEW ANY DATABASE`, `VIEW SERVER STATE`, `VIEW SERVER PERFORMANCE STATE` and nothing else). These rights let the login read the plan-cache views and see that databases exist. They give no permission on any object, and the login has no user in the customer's databases, where the guest user is normally disabled. So `OBJECT_NAME` is expected to come back NULL for the customer's procedures on UK-01. That is a reading of Microsoft's text, unverified on the host; the read-only check below settles it.

`VIEW ANY DEFINITION` would make every object's metadata visible server-wide, names included, and also every module's definition, which is statement text by another route. It is outside C8, and the security review record (ruling (b)) keeps it out with no exception. Adding it would make the ceiling refuse the login at every connect. Per-database rights such as a database user with `VIEW DEFINITION` are also outside what the recorder may ask for: the setup script stays the fixed, minimal one (`cmd/unravis-blackbox/grant.go`), and any change to it is a new owner decision with its revoke text recorded first in `docs/remote/SQL-GRANT-RECORD.md`.

If B or C is built under today's rights, the screen and every door must say "name not visible" for a NULL name and never guess one.

## Read-only check for the owner

Run by the owner, or by the SQL administrator for the owner, in SSMS on the UK-01 SQL Server. Never run by an agent, and no Salt read exists for it (the Salt tool runs only the fixed setup and removal recipes, `docs/remote/SQL-SERVICE-RUNBOOK.md`). Nothing is changed: the check takes on the recorder login's identity for two reads, then returns to the administrator's own identity. It needs a login allowed to impersonate the recorder login, which the server's administrators have. Only two numbers per read come back, so no procedure name leaves SSMS.

```sql
EXECUTE AS LOGIN = N'NT SERVICE\UnravisBlackboxSql';

SELECT COUNT(*) AS procedures_read,
  SUM(CASE WHEN OBJECT_NAME(p.object_id, p.database_id) IS NULL THEN 1 ELSE 0 END) AS names_hidden
FROM (SELECT TOP 20 object_id, database_id
      FROM sys.dm_exec_procedure_stats
      WHERE database_id BETWEEN 5 AND 32766
      ORDER BY total_worker_time DESC) AS p;

SELECT COUNT(*) AS statements_in_a_module,
  SUM(CASE WHEN OBJECT_NAME(s.objectid, s.dbid) IS NULL THEN 1 ELSE 0 END) AS names_hidden
FROM (SELECT TOP 20 st.objectid, st.dbid
      FROM sys.dm_exec_query_stats AS qs CROSS APPLY sys.dm_exec_sql_text(qs.sql_handle) AS st
      WHERE st.objectid IS NOT NULL AND st.dbid BETWEEN 5 AND 32766
      ORDER BY qs.total_worker_time DESC) AS s;

REVERT;
SELECT SUSER_SNAME() AS back_as;
```

How to read it: paste the four numbers and the last line in chat. `names_hidden` equal to `procedures_read` (or to `statements_in_a_module`) means the recorder login sees no names, so B or C would show ids only unless the rights change. A lower `names_hidden` means some names are visible (for example where a guest user is enabled). `back_as` must show the administrator's own login, which proves the impersonation ended. The second read touches the text function under the administrator's eyes only to read `objectid` and `dbid`; it is the same shape as option C. If either read fails with a permission error, paste the error number only.

## Footprint budget

Option A (built in this release) adds nothing on the server: no statement, no row, no file, no state. The rest of this section applies only if the owner picks B or C, and becomes that packet's own footprint record (spec REQ-003).

| Resource | Option B `bb:procstats` | Option C `bb:qobject` |
|---|---|---|
| Statements added | 1, Deep only (never Standard or Everything), every 5 minutes | 1, Deep only, once an hour |
| SQL load | One read of `sys.dm_exec_procedure_stats` grouped by two keys; the view holds one row per cached module plan, far fewer than `sys.dm_exec_query_stats`. `OBJECT_NAME` runs for at most 21 rows after the sort. Not measured. | One APPLY of the text function for every cached plan, then grouping of the whole plan cache: the F-02 cost again, plus the APPLY. Not measured. The main reason for the hourly cadence. |
| Rows | Reply at most 21 rows, keep 20 | Reply at most 51 rows, keep 50 |
| CPU (Go) | Validate at most 21 rows, deltas for 20 | Validate at most 51 rows, no deltas (a lookup table) |
| Memory | One baseline map of at most 20 entries, rebuilt from each reply | A map of at most 50 hashes, rebuilt from each reply |
| Disk | Estimate, not measured: about 400 bytes per row in JSON with a 128-character name, at most about 8 KB per line, 288 lines a day, about 2.3 MB a day at the cap | Estimate: about 250 bytes per row, at most about 12.5 KB per hourly line, about 300 KB a day at the cap |
| IO (reply) | 21 rows of two ints, up to 256 bytes of name and four bigints: at most about 6 KB before TDS framing | 51 rows of an 18-byte hash, three ints and up to 256 bytes of name: at most about 15 KB |

The `throttled` marker rule: neither option adds a `throttled` reason or a manifest marker. The SQL runner already keeps one statement in flight and skips a round that is still running (`docs/blackbox/LOAD-NOT-DURATION.md`), and since BL-812 (built 2026-12-09) a statement that times out is counted in the SQL status as `slowReads` and `lastSlowAt`, never as a failure, while a real error still backs off. The packet that builds B or C must show, with a test in the style of `internal/bbsql/runner_test.go`, that a slow read of the new statement never reaches the failure ladder or the AutoOff latch, and must keep the closed set of `throttled` reasons unchanged.

Gates the build must carry (none compares a wall time): the statement contract test for the new statement (row cap plus one, tag, source, as `TestXQStatementContract` does for `bb:qhash`), `TestLintC2` with the new select-list function rule, `TestExtraSourcesArePinned` with the new source, and a row in `TestSQLExtraPerGroupFootprint` (`internal/blackbox/budget_pergroup_test.go`) for allocations and line size at the row cap.

Measurement command, run by the owner or the SQL administrator on the target server under comparable load, read-only, before the option is turned on (the method of "Measure on a live instance before enabling" in `docs/blackbox/BL-810-822-footprint.md`): in a separate session note `SELECT @@SPID`, run `SET STATISTICS TIME ON; SET STATISTICS IO ON;`, execute the exact statement text, write down CPU time, elapsed time and logical reads, read `SELECT cpu_time, logical_reads, reads FROM sys.dm_exec_requests WHERE session_id = <that spid>;` from another session while it runs, then turn both options off. For option C, run `bb:qhash` the same way in the same session for comparison. The numbers go into the build packet's footprint record.

## What the reviewer must decide

1. D-1 itself (owner): A (statement and plan codes only, built in this release), B (a top procedures list beside the statements, not joined) or C (the object of each statement). The recommendation stays A until the read-only check above has been run.
2. Whether the read-only check's result changes the answer: if the recorder login sees no names on UK-01, B and C show ids only, and both would need a rights change that C8 and ruling (b) do not allow today.
3. For B or C: the select-list function rule (F-03) and its test, built and reviewed before the new statement.
4. For C: the exact-text pin versus an `st.` column rule, and the hourly cadence versus extending `bb:qhash` itself.
5. For C: whether a second whole-plan-cache aggregation is acceptable under the five guard rails accepted for `bb:qhash` (D-7 A, F-02), or whether C waits for the live measurement of `bb:qhash` on UK-01 first.
6. For B or C: names are customer-identifying free text. Off by default like query text or on with Deep; the identifier shape and length check on write and read; and whether names may reach MCP and Code mode at all (REQ-002 forbids them in BL-1004 as built; BL-1175 lists "safely identifiable object names" as a later default and needs its own review).
