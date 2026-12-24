# Query Store reader (BL-1172 item 9b): design for security review

Status: built 2026-12-23 in `internal/bbsql/querystore.go` after an independent security review, whose changes are section 0. Where section 0 and a later section differ, section 0 is what the code does. Owner rule: no SQL statement text is ever exposed (fingerprints, plan ids and numbers only).

## 0. What the security review changed
- **Off by default.** `sql.queryStore` (`unravis-blackbox config set sql.queryStore on|off`). No profile turns it on, `sql.extras` cannot name it, and a fallback to the last-known-good settings switches it off.
- **Its own kind, `querystore`**, keyed by database id and plan id, with its own strict reader check (`bbsql.ValidQueryStore`), read back as `sqlDmv.queryStore`. It does not feed the `qhash` figures; both carry the query hash, so they can be compared. Database ids only: a name is never in a record, a status, an error or a log line.
- **Discovery** filters in SQL: online, id above 4, Query Store on, auto-close off; 65 rows, 64 kept, the databases the login can open first (`HAS_DBACCESS`). One it cannot open is only counted, so "no access" is told apart from "Query Store is on nowhere" (BL-1330). A name that is not valid UTF-8, or holds a control character or a rune above U+FFFF, is never connected.
- **Connect**: the connection string is parsed for each connection and only `.Database` is set on the copy, so nothing is shared with the main connection. After connecting, `DB_ID()` must be the discovered id.
- **Rights per database, before reading**: not `db_owner`, and no effective right outside CONNECT, VIEW DATABASE STATE, VIEW DATABASE PERFORMANCE STATE and the two column-key definition rights. An empty list or a NULL refuses. Only that database is skipped; the SQL service is **not** latched off (this replaces section 3). On SQL Server 2022 a login with VIEW SERVER STATE also holds VIEW DATABASE SECURITY STATE and is refused: grant VIEW SERVER PERFORMANCE STATE there, as the grant script does.
- **Failures never reach `Runner.fail`.** Each database backs off alone: 10 minutes doubling to 6 hours, at least an hour for a rights problem.
- **One database per tick**, in turn, after every other sample, with its own 6 second limit and 3 seconds per statement; a round starts at most every 5 minutes; a tick that ran out of time skips it. The main connection stays open and idle: at most two sessions, one running statement.
- **Statement**: 21 rows (20 kept) of the last hour, no internal queries, weighted averages. The lint refuses `query_store_query_text` in any statement. A read-only Query Store is still read, and says it is read-only. Error 207 is "not supported".

Limits: only the first 64 such databases by id are read. A database the login has no user in is not discovered, so it is not reported either. "The last hour" is the Query Store intervals with a run in the last hour, so it can reach back by up to one interval more.

## 1. Why this is not a normal sampler
Query Store data lives **per database** (`sys.query_store_*` views describe the current database only). Every other sampler reads server-wide DMVs on the one connection (rule C5: max open 1, one idle, recycled hourly) with one constant statement from `internal/bbsql/allowlist.go`. Reading Query Store therefore needs one of:

| Option | How | Verdict |
|---|---|---|
| A. Three-part names `[db].sys.query_store_runtime_stats` | The database name is part of the statement text, so it needs dynamic SQL | **Rejected**: breaks "compile-time constant, one SELECT, no dynamic SQL" |
| B. `USE [db]` before the SELECT | Name in the batch text again | **Rejected**, same reason |
| C. **One constant statement, run on a connection whose default database is set through the driver's typed config** (`msdsn.Config.Database`), one database at a time, sequentially, closing each connection before the next | The statement never contains a name; the name travels only as a typed field | **Proposed** |

## 2. Proposal (option C)
1. **Discovery**, one more constant statement on the existing connection: `SELECT TOP 65 name, database_id, is_query_store_on FROM sys.databases WHERE state = 0 AND database_id > 4` (user databases only, online only). Names are data from the server, never concatenated.
2. **Validation of each name before use**: length 1..128, the name must come from this discovery result in this cycle (exact match against the list), reject control characters, `;`, and any character that the DSN encoder treats as a separator. Anything else is dropped and counted, never connected.
3. **Connect through the typed config**: take the already-parsed `msdsn.Config` of the main connection, copy it, set only `.Database` to the validated name. No string DSN is built. Same guarded driver, same timeouts (C4), same TLS settings, same SET prefix (C3: `READ UNCOMMITTED`, `LOCK_TIMEOUT 1000`, `DEADLOCK_PRIORITY LOW`).
4. **One connection at a time**: open, run the one constant statement, close. Concurrent open connections stay at 1 (the main connection is idle during the Query Store pass, or the pass runs after it in the same cycle). C5 is amended from "one connection" to "one connection at any moment".
5. **Bounded**: at most 8 databases per cycle (round-robin over the discovered list, the rest next cycle), `TOP 20` rows per database ordered by max duration, a total time budget per cycle, and the existing self-throttle (never saturates the server). A database that fails is skipped and recorded as `stale_or_failed` for that database only.
6. **The statement** (new constant `bb:querystore`, one SELECT, no text columns): per query_id and plan_id over the lookback interval: `query_hash` (0x), `plan_id`, `is_forced_plan`, `count_executions`, `avg_duration`, `max_duration`, `avg_cpu_time`, `max_cpu_time`, `last_execution_time`, plus the count of distinct plans of the same query. **Never selects** `query_sql_text`, `query_plan` or any column of `sys.query_store_query_text` or `sys.query_store_plan.query_plan`. The Go decoder emits the same line shape as the qhash kind (fingerprint, plan hash, numbers) so the four doors reuse the existing figure builders (`SQLQueryFigures`).
7. **Plan changes and regressions (item 11) from Query Store**: the plan count and `is_forced_plan`/`last_force_failure_reason` flags give plan change history that survives a service restart (the DMV-based flip in `extras_qhash.go` cannot). Both feed the same `qPlanChange`/`qPlans` figures; neither replaces the other.

## 3. Rights and the ceiling (C8)
- Reading Query Store needs `VIEW DATABASE STATE` (SQL Server 2016 to 2019) or `VIEW DATABASE PERFORMANCE STATE` (2022+) **in each database**. The product never grants it and never asks to; the SQL setup script stays user-run only, and the owner chooses whether to add the grant.
- Missing right: that database answers `insufficient_permissions` with the plain sentence "the Unravis login cannot read Query Store in database X" (the database name is shown only as a name already visible to the login). It is a warning for that database, never a block for the other kinds.
- The rights ceiling (`bb:ceiling_role`, `bb:ceiling_perms`) is checked once at the server level today. Proposal: the ceiling also runs on each connection opened for Query Store (same two statements, run in that database), and any elevated right (sysadmin, `db_owner`, `ALTER`, `CONTROL`) latches the whole SQL service off exactly as today. No weakening: a database where the login is over-privileged is not read.

## 4. States (the shared state words, nothing new)
- Query Store off for a database (`is_query_store_on = 0`, or `actual_state_desc = OFF`): `disabled`, with the reason "Query Store is off in database X".
- Read-only or error state (`actual_state_desc` READ_ONLY/ERROR): `stale_or_failed`, plain sentence.
- No rows in the window: `no_data`; rows present: `observed`; permission refused: `insufficient_permissions`; SQL service off: `service_unavailable`.
- Doctor, `ops coverage` (a `querystore` kind), MCP and Code Mode show the same words through `internal/blackbox/state`.

## 5. Threats this design must survive (for the reviewer)
1. A database name containing SQL or DSN syntax (`x;Server=evil`, brackets, quotes, Unicode lookalikes): must never reach a DSN or a statement as text.
2. A hostile database owner creating a database named like a system database or with a very long name, or 10,000 databases, to exhaust the budget.
3. A login that is over-privileged in one database only.
4. Query Store data poisoned by users (query hashes are server computed; plan ids are integers; no text is read), numeric overflow in durations (`bigint` microseconds), negative values.
5. Leakage: any path where a text column, a plan XML or a database name the login cannot already see reaches an answer, log, export or the Salt reader.
6. Connection exhaustion or a server stall caused by us: bounded count, one at a time, timeouts, no retry storm.
7. A regression of C5 for the main sampler loop (it must never be starved by the Query Store pass).

## 6. Not decided here, needs the owner or the reviewer
- Whether a database allowlist in the recorder config (explicit names) should be required instead of discovery. Safer, less seamless.
- Whether the C5 amendment ("one connection at any moment") is acceptable.
- The lookback interval and the per-database row cap.

## 7. Verification plan (after review)
- Unit: name validation (injection corpus), statement lint (no text columns), decoder bounds, state words per database.
- Parity: the Query Store lines pass through the same figure builders and the parity test.
- Guarded-driver test: only the new constant and the discovery constant are sendable; the connection uses `Config.Database`, never a string.
- Live (needs a real SQL Server with Query Store on, user-run): footprint (rows, bytes, CPU per cycle) with 1, 8 and 50 databases.

Known limit: the reader's own statements run inside the user database, so Query Store can capture them. On a quiet database one of them can appear among the plans with the longest runs.
