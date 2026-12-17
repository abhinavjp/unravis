# Query Store reader (BL-1172 item 9b): design for security review

Status: design only, no code. Needs an independent security review (Opus-class, read-only, no context) before any implementation. Owner rule: no SQL statement text is ever exposed (fingerprints, plan ids and numbers only).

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
