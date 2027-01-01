# BL-1004: object names for the Top statements panel: design note for decision D-1

## Built (2027-01-01, BL-1175)

The owner answered D-1 on 2026-12-23 (cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp): match each top statement to its procedure, record the ids, send names to every door. Building is approved; enabling it on a live server is not (BL-1175). The text below this section is the design as it stood before the build.

**Option chosen: D, in its narrower form** (`internal/bbsql/extras_qobject.go`, `bb:qobject`): `sys.dm_exec_query_stats` joined on `plan_handle` to `sys.dm_exec_procedure_stats` and, so that functions are named too, to `sys.dm_exec_function_stats`. Why it is the cheapest and safest of the three that match a statement to its procedure: no call of the text function (option C), no attribute rows and no second APPLY per cached plan (D as drafted), and no source in it can return statement text. Option B does not match statements. `sys.dm_exec_function_stats` needs SQL Server 2016, which `bb:qhash` needs already.

| Question | Answer |
| --- | --- |
| On by default | No. Its own setting `sql.objectNames`, honoured only on the deep profile with Heaviest queries on. No profile and no check list can build it (`TierNames`). Leaving Deep, and a start on fallback settings, switch it off. |
| New right | None. The DMVs need what `bb:qhash` needs; the C8 ceiling is unchanged and `VIEW ANY DEFINITION` stays out. |
| A login that may not see the name | `OBJECT_NAME` gives NULL: the ids are kept, the name is blank, no error. Under today's rights every name may be blank (Grant check, below). |
| Lint | The whole statement must equal the reviewed text, so the select list, source, filter and functions are fixed. The one `_handle` fragment and `OBJECT_NAME` belong to that id only. |
| F-03 | The lint gained a function allowlist for every statement: a word before `(` must be one the reviewed statements use. `OBJECT_DEFINITION`, `SUSER_SNAME`, `DB_NAME` and `OBJECT_SCHEMA_NAME` are refused everywhere, as are `sql_modules` and `syscomments`. Not covered: the arguments of an allowed function such as `SERVERPROPERTY`. The exact-text send gate is still the real control. |
| A name is data | Kept only as a plain identifier of at most 128 characters (letters, digits, `_ @ # $ . -`). A name with a space, quote, control or format character is left blank. Checked when written, when read, and again in the MCP answer. |
| Where names go | The numbers file (`bb-sql-<hour>`), so also a copy or pull of a recording and anyone with the read key. The support bundle keeps the ids and drops the names. Switching the setting off does not delete names already recorded; they go with the retention. |
| Doors | `topStatements[].objects` of the series answer: CLI, MCP, Code mode. Not built: the screen column (fidelity gate) and the ops reader and Salt, whose rows are numbers only. |
| Footprint | One statement an hour, one processor (`MAXDOP 1`), TOP 51, keeps 50, no state in memory; at most about 12.5 KB a line, 300 KB a day (estimate). Server cost not measured. |
| Limits | No row for triggers, inline table functions and system databases. The 50 places go by cumulative CPU, so a statement that `bb:qhash` keeps for its CPU per minute can lack a name. A window inside one hour may read one more hourly file. A reader older than this change counts the line as damaged. |

Still needed before it is turned on anywhere: an independent security review of this section, the read-only check and the cost measurement below on the target server. The statement has not run on a real SQL Server. Tests: `internal/bbsql/bl1175_objects_test.go` and the other `*bl1175*` tests.

## The design before the build

Status: design only, written 2026-12-22 (BL-1004 packet P-03). At that time nothing in this note was built: no statement, lint entry, test or setting exists for options B, C or D. Corrected the same day after review: option D (the plan handle join) added, the claim that no key links a statement to its module withdrawn, and the C draft's grouping fixed. It is an input to a later Opus security review and to the owner's answer to D-1 (`.forge/bl-1004-sql-deadlocks-top-statements/decisions.md`). The release builds option A (statement code and plan code only), which is the recommendation and the default when D-1 is not answered.

## Why this is a decision

The RC Agent team's requirement R1 (`docs/research/rc-agent-grooming/source/Unravis-Developer-Requirements.txt`, lines 124-134) asks for "top statements by CPU/duration/reads with a stable query hash and object name (procedure/function), blocking chains, deadlocks, plan id per statement and plan changes. Query text optional and off by default".

What the recorder holds today for a statement is numbers and two codes, nothing that names an object:

- `bb:qhash` (`internal/bbsql/extras_qhash.go`, every 5 minutes, Deep or a hand tick of Heaviest queries) projects the query hash and the plan hash (each `0x` plus 16 hex digits), four cumulative sums, two running maxima and the plan creation time, `TOP 51` by cumulative CPU. The decoder turns them into per-interval deltas, `qPlanChange` and `qPlans`.
- `bb:qtext` (`internal/bbsql/extras_qtext.go`) is the only statement that may touch `sys.dm_exec_sql_text`, only with the owner's `sql.queryText` switch, and it is never read back or served.
- `bb:deadlocks` stores deadlock times only.

The two greps from `context.md`, run again on develop `d0bb45c2` on 2026-12-22, give the same answer:

1. `grep -n "object_name\|OBJECT_NAME\|procedure_stats\|objectid"` over the non-test files of `internal/bbsql/` hits only the deadlock filter `object_name = N'xml_deadlock_report'` (`extras_deadlocks.go:38`) and the performance counter columns (`extras_perfctr.go:7`, `:42`). No recorder statement reads a procedure or an object id.
2. The lint refuses `sql_text`, `dm_exec_sql_text`, `_handle` and `statement_` in every statement (`lintBannedColumns`, `internal/bbsql/allowlist.go:316-327`), and the approved sources (`lintApprovedFrom`, `allowlist.go:346-355`, plus the sources the extras register, pinned by `TestExtraSourcesArePinned` in `internal/bbsql/extras_test.go:223`) hold no procedure source. The text source `sys.dm_exec_query_stats AS qs CROSS APPLY sys.dm_exec_sql_text(qs.sql_handle) AS st` is approved, but only the `bb:qtext` fragments may name it. The one `OBJECT_NAME(` in non-test Go code is the separate database health check (`internal/dbhealth/sql.go:153`), not the recorder.

So an object name column is a new SQL read, a lint change, a rights question and a security review, not a screen task. Three ways are drafted below: B (a procedure list), C (the module of each statement through the text function) and D (the module of each statement through the plan handle, a subsection of C).

How a statement links to its module, from Microsoft Learn:

- `sys.dm_exec_procedure_stats` (updated 2026-11-09) has no `query_hash`, but its `sql_handle` "can be used to correlate with queries in sys.dm_exec_query_stats that were executed from within this stored procedure", and it carries the same `plan_handle` as `sys.dm_exec_query_stats` (updated 2026-11-02: `plan_handle` is "A token that uniquely identifies a query execution plan for a batch that has executed and its plan resides in the plan cache").
- `sys.dm_exec_plan_attributes(plan_handle)` (updated 2026-07-20) returns `objectid` ("the object ID stored in sys.objects for database objects (procedures, views, triggers, and so on). For plans of type "Adhoc" or "Prepared", it is an internal hash of the batch text") and `dbid` ("the ID of the database containing the entity the plan refers to"), without the text function.
- `sys.dm_exec_sql_text(sql_handle)` returns `objectid` and `dbid` too (Learn's own `OBJECT_NAME` example B); that is option C.

So a shared key does exist: the handles. Every way to use it names `_handle`, which the lint refuses in every statement today, so each needs a reviewed carve-out. Not one of them is free.

All three write object names into the recording. A name is not SQL text, but it is new data leaving the SQL Server into the recording, so B, C or D each needs the owner's go under the owner's rule that no new collector is added without that go, on top of the security review.

The security review record (`docs/blackbox/BL-810-822-security-review-record.md`, ruling (b) and condition 6) sets two preconditions for any of them: a select-list function rule in the lint with a test (finding F-03: today `OBJECT_DEFINITION(1)`, `SUSER_SNAME()` and `DB_NAME(1)` pass `lintStatement`), and `VIEW ANY DEFINITION` kept outside the C8 ceiling.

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

What it gives: the 20 procedures (and functions and triggers that keep procedure-level stats) with the most CPU, with CPU, time, reads and runs per interval, the same way the qhash rows do for statements. What it does not give: which statement codes belong to which procedure. As drafted, B shows both lists side by side and does not join them. A key to join them does exist (`plan_handle`, see option D), but joining names `_handle` and is option D, not B. A procedure whose name the login cannot see comes back with a NULL name (see the rights section below), so on UK-01 the list may be ids only.

## Option C: object of a statement through the text function

One of two ways to say "statement 0x1A2B... belongs to procedure X" (the other is option D below, through the plan handle, without the text function). The text function is called for its `objectid` and `dbid` columns only; the statement text column is never named. Draft as its own statement, id `bb:qobject`, kept apart from `bb:qhash` so that the reviewed `bb:qhash` text, its two pinned fragments and its budget tests do not change (extending `bb:qhash` itself is the other way, and it would put the APPLY cost on every 5-minute read):

```go
const CapQObject = 50 // bb:qobject fetches TOP 51, keeps 50

// The one carve-out fragment: the same text source as bb:qtext, registered
// again under this id only. No text expression, no offsets.
const qobjFromSource = "sys.dm_exec_query_stats AS qs CROSS APPLY sys.dm_exec_sql_text(qs.sql_handle) AS st"

// One row per (statement code, database, object): the id pair always comes
// from the same plan row, and a statement code used in two modules (or the same
// object id in two databases) gives two rows.
const stmtQObject = setPrefix + `SELECT TOP 51 CONVERT(varchar(18), qs.query_hash, 1) AS qhash,
  st.dbid AS q_obj_db,
  st.objectid AS q_obj_id,
  OBJECT_NAME(st.objectid, st.dbid) AS q_obj_name
FROM ` + qobjFromSource + `
WHERE qs.query_hash IS NOT NULL AND st.objectid IS NOT NULL
GROUP BY qs.query_hash, st.dbid, st.objectid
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

Cost: `extras_qtext.go` says it plainly: "Heavier than the numeric samplers: the APPLY runs for every cached plan before the TOP." The same holds here. `TOP 51` bounds only the reply; the APPLY and the grouping run over the whole plan cache, which is the F-02 concern a second time. So the draft runs once an hour (`ExtraEveryHr`), not every 5 minutes: which module a statement code belongs to changes only when code is deployed. `objectid` is NULL for ad hoc and prepared statements, so only statements inside a procedure, function or trigger get a row. When one statement code is used by more than one module, it comes back in more than one row (the draft groups by statement code, database and object, so an object id and its database id always come from the same row, and the same object id in two databases is two rows); the reader must then say "used in several objects" rather than show one name. A statement code in several modules takes several of the 50 places. (An earlier draft paired `MIN(objectid)` with `MIN(dbid)`, which can take the two ids from different rows, and counted `DISTINCT objectid`, which misses the same id in two databases; corrected after review on 2026-12-22.)

### Option D: object of a statement through the plan handle (no text function)

The same answer as C, from the plan's attributes instead of the text function. Draft, id `bb:qmodule` (not in the repository as code; checked by the lint only, never run on a SQL Server):

```go
const CapQModule = 50 // bb:qmodule fetches TOP 51, keeps 50

// The one carve-out fragment: the plan handle joins, under this id only.
// No text function, no offsets, no plan XML.
const qmodFromSource = "sys.dm_exec_query_stats AS qs JOIN sys.dm_exec_cached_plans AS cp ON cp.plan_handle = qs.plan_handle CROSS APPLY sys.dm_exec_plan_attributes(qs.plan_handle) AS pa_obj CROSS APPLY sys.dm_exec_plan_attributes(qs.plan_handle) AS pa_db"

const stmtQModule = setPrefix + `SELECT TOP 51 CONVERT(varchar(18), qs.query_hash, 1) AS qhash,
  TRY_CONVERT(int, pa_db.value) AS q_obj_db,
  TRY_CONVERT(int, pa_obj.value) AS q_obj_id,
  OBJECT_NAME(TRY_CONVERT(int, pa_obj.value), TRY_CONVERT(int, pa_db.value)) AS q_obj_name
FROM ` + qmodFromSource + `
WHERE qs.query_hash IS NOT NULL AND cp.objtype IN (N'Proc', N'Trigger')
  AND pa_obj.attribute = N'objectid' AND pa_db.attribute = N'dbid'
GROUP BY qs.query_hash, pa_db.value, pa_obj.value
ORDER BY SUM(qs.total_worker_time) DESC, qs.query_hash /* unravis:bb:qmodule */`

// in init():
// registerExtraStatementFrags("bb:qmodule", stmtQModule, CapQModule, qmodFromSource, []string{qmodFromSource})
```

- Why `sys.dm_exec_cached_plans` is in the join: for "Adhoc" and "Prepared" plans the `objectid` attribute "is an internal hash of the batch text" (Learn, above), which `OBJECT_NAME` could match to an unrelated object. The `objtype` filter (`Proc`, `Trigger`; Learn's `sys.dm_exec_cached_plans`, updated 2026-09-21) keeps module plans only. `value` is `sql_variant`; `TRY_CONVERT` avoids a conversion error if the server evaluates it before the attribute filter.
- A narrower variant joins `sys.dm_exec_procedure_stats AS ps ON ps.plan_handle = qs.plan_handle` and takes `ps.object_id` and `ps.database_id`: no attribute rows and no `sql_variant`, but stored procedures only (not triggers or functions).
- Lint: it needs a `_handle` carve-out (`extraLintFrags["bb:qmodule"]` holding the FROM fragment, as for `bb:qobject`) and the new source in `lintApprovedFrom`, but no text function, so `dm_exec_sql_text` and `sql_text` stay refused in it. Neither source in the join returns statement text, so the `st.text` hole of C does not arise; the exact-text pin is still the smaller way to keep the reviewed shape. The select-list function rule (F-03) is needed just the same.
- Rights: `sys.dm_exec_plan_attributes` and `sys.dm_exec_cached_plans` need `VIEW SERVER STATE`, or `VIEW SERVER PERFORMANCE STATE` on SQL Server 2022 and later (Learn, both pages), inside the C8 ceiling. `OBJECT_NAME` has the same visibility limit as for B and C (Grant check).
- Still needed: a new SQL read (one more whole-plan-cache aggregation, with two attribute APPLYs per cached plan instead of the text function; not measured, hourly like C), the read-only check below, the security review conditions, and the owner's go as a new collector part.
- Checked by execution on 2026-12-22 with a second throwaway test in `internal/bbsql` that was deleted afterwards (nothing committed), with the source added to `lintApprovedFrom` for the test: `lintStatementFrags` accepts the D draft with its fragment and refuses it without (`banned column token "_handle"`); the same for the `procedure_stats` variant; refuses a `bb:qmodule` text that also selects `qs.sql_handle` (`_handle`) even with the fragment; and accepts one that selects `OBJECT_DEFINITION(...)` with the fragment, so the function rule is needed for D too. The corrected C draft is accepted with its fragment and refused without (`sql_text`).

## Grant check

What the rights allow, from Microsoft Learn (`OBJECT_NAME`, updated 2026-11-02, quoted in `docs/research/rc-agent-grooming/research/B-sql-deadlocks-and-plans-primary.md` section 2): `OBJECT_NAME` "Returns NULL on error or if a caller does not have permission to view the object". Seeing an object's name needs any permission on that object, and, when a database id is passed, CONNECT to that database (or an enabled guest user there).

The Unravis SQL service login `NT SERVICE\UnravisBlackboxSql` holds exactly `CONNECT SQL`, `VIEW ANY DATABASE` and `VIEW SERVER PERFORMANCE STATE` on UK-01 (`docs/remote/SQL-GRANT-RECORD.md`, 2026-11-29; `VIEW SERVER STATE` on SQL Server 2019 and older). The C8 ceiling proves this on every connection (`internal/bbsql/ceiling.go:71-77`, `ceilingAllowed`, allows `CONNECT SQL`, `VIEW ANY DATABASE`, `VIEW SERVER STATE`, `VIEW SERVER PERFORMANCE STATE` and nothing else). These rights let the login read the plan-cache views and see that databases exist. They give no permission on any object, and the login has no user in the customer's databases, where the guest user is normally disabled. So `OBJECT_NAME` is expected to come back NULL for the customer's procedures on UK-01. That is a reading of Microsoft's text, unverified on the host; the read-only check below settles it.

`VIEW ANY DEFINITION` would make every object's metadata visible server-wide, names included, and also every module's definition, which is statement text by another route. It is outside C8, and the security review record (ruling (b)) keeps it out with no exception. Adding it would make the ceiling refuse the login at every connect. Per-database rights such as a database user with `VIEW DEFINITION` are also outside what the recorder may ask for: the setup script stays the fixed, minimal one (`cmd/unravis-blackbox/grant.go`), and any change to it is a new owner decision with its revoke text recorded first in `docs/remote/SQL-GRANT-RECORD.md`.

If B, C or D is built under today's rights, the screen and every door must say "name not visible" for a NULL name and never guess one.

## Read-only check for the owner

Run by the owner, or by the SQL administrator for the owner, in SSMS on the UK-01 SQL Server. Never run by an agent, and no Salt read exists for it (the Salt tool runs only the fixed setup and removal recipes, `docs/remote/SQL-SERVICE-RUNBOOK.md`). Nothing is changed: the check takes on the recorder login's identity for two reads, then returns to the administrator's own identity. It needs a login allowed to impersonate the recorder login, which the server's administrators have. Only two numbers per read come back, so no procedure name leaves SSMS.

```sql
USE master;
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

`USE master;` comes first because an impersonated login stays in the session's current database, and the recorder login has no user in a customer database (its default database is master, `docs/remote/SQL-GRANT-RECORD.md:12`). Run from a customer database, the reads could fail with error 916 (Microsoft Learn MSSQLSERVER_916, updated 2023-02-28: "The login does not have sufficient permissions to connect to the named database").

How to read it: paste the four numbers and the last line in chat. `names_hidden` equal to `procedures_read` (or to `statements_in_a_module`) means the recorder login sees no names, so B, C or D would show ids only unless the rights change. A lower `names_hidden` means some names are visible (for example where a guest user is enabled). `back_as` must show the administrator's own login, which proves the impersonation ended. The second read touches the text function under the administrator's eyes only to read `objectid` and `dbid`; it is the same shape as option C. If either read fails with a permission error, paste the error number only.

## Footprint budget

Option A (built in this release) adds nothing on the server: no statement, no row, no file, no state. The rest of this section applies only if the owner picks B, C or D, and becomes that packet's own footprint record (spec REQ-003).

| Resource | Option B `bb:procstats` | Option C `bb:qobject` |
|---|---|---|
| Statements added | 1, Deep only (never Standard or Everything), every 5 minutes | 1, Deep only, once an hour |
| SQL load | One read of `sys.dm_exec_procedure_stats` grouped by two keys; the view holds one row per cached module plan, far fewer than `sys.dm_exec_query_stats`. `OBJECT_NAME` runs for at most 21 rows after the sort. Not measured. | One APPLY of the text function for every cached plan, then grouping of the whole plan cache: the F-02 cost again, plus the APPLY. Not measured. The main reason for the hourly cadence. |
| Rows | Reply at most 21 rows, keep 20 | Reply at most 51 rows, keep 50 |
| CPU (Go) | Validate at most 21 rows, deltas for 20 | Validate at most 51 rows, no deltas (a lookup table) |
| Memory | One baseline map of at most 20 entries, rebuilt from each reply | A map of at most 50 hashes, rebuilt from each reply |
| Disk | Estimate, not measured: about 400 bytes per row in JSON with a 128-character name, at most about 8 KB per line, 288 lines a day, about 2.3 MB a day at the cap | Estimate: about 250 bytes per row, at most about 12.5 KB per hourly line, about 300 KB a day at the cap |
| IO (reply) | 21 rows of two ints, up to 256 bytes of name and four bigints: at most about 6 KB before TDS framing | 51 rows of an 18-byte hash, three ints and up to 256 bytes of name: at most about 15 KB |

Option D: as option C for statements, cadence, rows, CPU, memory, disk and reply size (the same 50 rows and columns). Its SQL load is the same whole-plan-cache join and grouping, with two `sys.dm_exec_plan_attributes` APPLYs and a join to `sys.dm_exec_cached_plans` per cached plan instead of the text function. Not measured.

The `throttled` marker rule: no option adds a `throttled` reason or a manifest marker. The SQL runner already keeps one statement in flight and skips a round that is still running (`docs/blackbox/LOAD-NOT-DURATION.md`), and since BL-812 (built 2026-12-09) a statement that times out is counted in the SQL status as `slowReads` and `lastSlowAt`, never as a failure, while a real error still backs off. The packet that builds B, C or D must show, with a test in the style of `internal/bbsql/runner_test.go`, that a slow read of the new statement never reaches the failure ladder or the AutoOff latch, and must keep the closed set of `throttled` reasons unchanged.

Gates the build must carry (none compares a wall time): the statement contract test for the new statement (row cap plus one, tag, source, as `TestXQStatementContract` does for `bb:qhash`), `TestLintC2` with the new select-list function rule, `TestExtraSourcesArePinned` with the new source, and a row in `TestSQLExtraPerGroupFootprint` (`internal/blackbox/budget_pergroup_test.go`) for allocations and line size at the row cap.

Measurement command, run by the owner or the SQL administrator on the target server under comparable load, read-only, before the option is turned on (the method of "Measure on a live instance before enabling" in `docs/blackbox/BL-810-822-footprint.md`): in a separate session note `SELECT @@SPID`, run `SET STATISTICS TIME ON; SET STATISTICS IO ON;`, execute the exact statement text, write down CPU time, elapsed time and logical reads, read `SELECT cpu_time, logical_reads, reads FROM sys.dm_exec_requests WHERE session_id = <that spid>;` from another session while it runs, then turn both options off. For option C, run `bb:qhash` the same way in the same session for comparison. The numbers go into the build packet's footprint record.

## What the reviewer must decide

1. D-1 itself (owner): A (statement and plan codes only, built in this release), B (a top procedures list beside the statements, not joined) or the object of each statement, through the text function (C) or the plan handle (D). B, C and D all write object names into the recording and need the owner's go. The recommendation stays A until the read-only check above has been run.
2. Whether the read-only check's result changes the answer: if the recorder login sees no names on UK-01, B, C and D show ids only, and each would need a rights change that C8 and ruling (b) do not allow today.
3. For B, C or D: the select-list function rule (F-03) and its test, built and reviewed before the new statement.
4. For C: the exact-text pin versus an `st.` column rule, and the hourly cadence versus extending `bb:qhash` itself. For C or D: which of the two (D needs a `_handle` carve-out but no text function).
5. For C or D: whether a second whole-plan-cache aggregation is acceptable under the five guard rails accepted for `bb:qhash` (D-7 A, F-02), or whether C waits for the live measurement of `bb:qhash` on UK-01 first.
6. For B, C or D: names are customer-identifying free text. Off by default like query text or on with Deep; the identifier shape and length check on write and read; and whether names may reach MCP and Code mode at all (REQ-002 forbids them in BL-1004 as built; BL-1175 lists "safely identifiable object names" as a later default and needs its own review).
