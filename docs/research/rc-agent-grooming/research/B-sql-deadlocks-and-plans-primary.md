# B: SQL deadlocks, plan changes and top statements: primary-source check (BL-1004)

Date read: 2026-12-08. Method: full pages fetched with WebFetch (the tool returns the page text through a small model, so quotes are short and the page's own `updated_at` line is the date I trust). Search-result pages only were used where marked `[unverified]`. This note checks the hub battle 23 note (`B-sql-deadlocks-and-plans.md`, confidence low, snippets only) and replaces its open items.

## 1. What the hub note got wrong or left open

| Hub claim | Verdict | Primary source |
|---|---|---|
| "system_health ... records detected deadlocks with their graphs by default" (blog snippet) | Confirmed | Microsoft Learn, Deadlocks Guide (updated 2026-10-19): "The system_health event session captures xml_deadlock_report events by default. These events contain the deadlock graph." https://learn.microsoft.com/en-us/sql/relational-databases/sql-server-deadlocks-guide?view=sql-server-ver17 |
| Size of the system_health event files: unknown ("reviewer believes up to 10 x 100 MB, UNVERIFIED" in `docs/blackbox/BL-810-822-footprint.md`) | **Settled, and it depends on edition, not version.** 5 MB x 4 files by default; "In SQL Server Standard and Enterprise editions, the event file target has increased limits: a maximum size of 100 MB and a file retention policy of 10 files." So up to 1 GB per instance on Standard and Enterprise. | Learn, Use the system_health session (updated 2026-10-19). https://learn.microsoft.com/en-us/sql/relational-databases/extended-events/use-the-system-health-session?view=sql-server-ver17 |
| `timestamp_utc` is a scalar column on the event-file function | Confirmed: `datetime2(7)`, "Applies to: SQL Server 2017 (14.x) and later". Before 2017 the column does not exist (matches the error-207 mapping in `extras_deadlocks.go`). | Learn, sys.fn_xe_file_target_read_file (updated 2026-10-19). https://learn.microsoft.com/en-us/sql/relational-databases/system-functions/sys-fn-xe-file-target-read-file-transact-sql?view=sql-server-ver17 |
| Permissions for the file function | 2019 and earlier: `VIEW SERVER STATE`. 2022 and later: `VIEW SERVER PERFORMANCE STATE` on the server, or `VIEW DATABASE PERFORMANCE STATE` on the database. Same page. | Same page |
| Event body holds query text, logins and host names (reason `event_data` is banned) | Confirmed: the deadlock graph XML has `victim-list`, a process list with `inputbuf` (the statement text) and a resource list; and the system_health session also collects `sql_text` for other events. | Deadlocks Guide; system_health page |
| "Redgate's query history graph marks a plan change" (blog) | Confirmed by a vendor doc: the Top queries page says the query history graph "is taken from SQL Server Query Store" and shows plan changes as an orange "Estimated plan changes" marker, beside executions per minute and average duration. | Redgate SQL Monitor 13 docs, Top queries (page updated 2023-11-08). https://documentation.red-gate.com/sm13/top-queries-195789668.html |
| "Redgate's Top queries tab shows the plan handle for deadlock statements" (article) | Confirmed, with detail: the article is dated 2018-03-10. The alert is "Deadlocks (Extended Events)", medium severity by default, graph on the Details tab, source XML on the Output tab. The incident timeline on the Overview graph marks when alerts occurred. Top queries lists queries near the alert, ordered by duration, with full text and a plan link. | https://www.red-gate.com/hub/product-learning/redgate-monitor/monitoring-troubleshooting-deadlocks-sql-monitor |
| SolarWinds DPA, SQL Sentry, Datadog, Intelligent Insights, PMM: "nothing sourced" | Filled in section 3. | see below |
| "Query text hidden by default in comparable tools": unverified | **Mixed.** Redgate SQL Monitor shows full SQL text and its doc names no switch to turn it off (only plan-parameter redaction, `SQLMONITOR_AlwaysRedactQueryPlanParameters`, since 13.0.30). Datadog obfuscates by default. Intelligent Insights reports a query hash, not text. SQL Sentry shows "Victim Text Data". So "off by default" is a Unravis choice and a Datadog and Azure pattern, not an industry norm. | sections 3 and 4 |

## 2. Microsoft primary facts we depend on

| Fact | Source and date |
|---|---|
| `sys.dm_exec_query_stats`: one row per statement in a cached plan; "When a plan is removed from the cache, the corresponding rows are eliminated from this view." `query_hash` and `query_plan_hash` are `binary(8)`. Totals are cumulative since compile. | Learn, updated 2026-11-09. https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-exec-query-stats-transact-sql?view=sql-server-ver17 |
| Same view, permissions: `VIEW SERVER STATE` (2019 and earlier), `VIEW SERVER PERFORMANCE STATE` (2022 and later). | same |
| Query Store plan table: `query_plan_hash` is an "MD5 hash of the individual plan"; reading it needs `VIEW DATABASE STATE` (2022 and later: `VIEW DATABASE PERFORMANCE STATE`) on each database. | Learn sys.query_store_plan, updated 2026-10-19 |
| Query Store is off by default before SQL Server 2022; on by default for new databases from 2022. Regressed Queries report: pick a metric (default Duration), shows queries and their plans, compare plans, force a plan. Plans per query are limited by `max_plans_per_query`. Capture mode `AUTO` is recommended to skip small ad hoc queries. | Learn, Monitor performance by using the Query Store (2026-10-19) and Best practices (2026-11-02) |
| `sys.dm_exec_procedure_stats` has `object_id`, `database_id`, cached time, cumulative CPU, `sql_handle`, `plan_handle`; **no `query_hash` and no `query_plan_hash` column**. Permission: `VIEW SERVER STATE` (2022+: `VIEW SERVER PERFORMANCE STATE`). | Learn, updated 2026-11-09 |
| `OBJECT_NAME(object_id, database_id)` "Returns NULL on error or if a caller does not have permission to view the object"; needs "ANY permission on the object" and, with a database id, CONNECT to that database or an enabled guest. | Learn OBJECT_NAME, updated 2026-11-02 |
| A statement-level object name for a query hash comes from `dm_exec_sql_text(sql_handle).objectid` and `dbid` (Learn's own OBJECT_NAME example B). `dm_exec_sql_text` is banned by the Unravis lint except in `bb:qtext`. | Learn example; `internal/bbsql/allowlist.go:317` |
| Deadlock victim: lower `DEADLOCK_PRIORITY` loses, else the cheaper rollback; the recorder runs with `DEADLOCK_PRIORITY LOW` so it is always the victim. | Deadlocks Guide |
| Performance counter "Number of Deadlocks/sec" exists (used by `sqlHost.deadlocksPerSec`). | Deadlocks Guide mentions the counter; `internal/blackbox/sqlhost.go:43` |

## 3. Per-tool findings (what is shown, how, permissions, text)

| Tool | Deadlocks | Plan changes | Top statements | Query text | Permissions and cost | Source and date |
|---|---|---|---|---|---|---|
| SSMS and Query Store | Deadlock graph from the system_health event_file target, drawn as a diagram. No timeline. | Regressed Queries: per query, one dot per plan over time (shape: circle completed, square cancelled, triangle failed; size = execution count). Compare plans, force a plan. | Top Resource Consuming Queries (bar chart, metric dropdown), Overall Resource Consumption. | The query text is stored (`query_sql_text`) and shown with a "view source query" button. | Reads need `VIEW DATABASE STATE` per database. Cost: Learn says writes are asynchronous and aggregated by interval; a 2026 page says Query Store "can silently change the operation mode" to read-only when its size quota is exceeded. | Learn pages above (2026-10-19, 2026-11-02) |
| Extended Events system_health | The deadlock graph is the event. | n/a | n/a | `inputbuf` inside the graph holds statement text. | Session "runs without any noticeable performance overhead" (Learn). Files: 5 MB x 4, or 100 MB x 10 on Standard and Enterprise. | Learn, 2026-10-19 |
| Redgate Monitor (SQL Monitor 13 docs, Monitor 14 permissions) | Alert "Deadlocks (Extended Events)", graph on Details, XML on Output, alert marker on the Overview incident timeline. | Orange "Estimated plan changes" marker on the query history graph, from Query Store. | Top queries table: default view "Avg. per execution" sorted by duration; a separate "Impact" table orders by Query Impact = log((CPU x 3) + logical reads + logical writes). A total view exists. Not a delta view. | Full SQL text shown, "Show full query". No documented switch to turn it off. | Monitor 14 (page updated 2026-11-26): `VIEW SERVER STATE`, `VIEW ANY DEFINITION`, `ALTER ANY EVENT SESSION`, `EXECUTE` on `xp_readerrorlog`, `VIEW DATABASE STATE` on all databases, msdb roles. Optional: `ALTER TRACE`. Sysadmin only for a few features. Missing data text: "If data isn't available for the selected time period, it may have already been purged from the Data Repository" and a "Why is data missing?" list. | https://documentation.red-gate.com/sm13/top-queries-195789668.html ; https://documentation.red-gate.com/monitor/permissions-required-to-monitor-sql-server-239667634.html |
| SolarWinds SQL Sentry | Deadlocks tab: Real Time (last 10 minutes) or History; grid with one row per deadlock; graph with the victim in red; "Jump to Top SQL"; alert condition "SQL Server: Deadlock". "Collect Deadlock Events" is True by default; 15 days retention. No marker on a dashboard is described on that page. | Plan button opens the plan in Plan Explorer. A plan-change feature page was not found. [unverified] | Top SQL tab with the deadlock query highlighted. | Victim text data and object shown. | The page names no permissions. | https://documentation.solarwinds.com/en/success_center/sqlsentry/content/performance-analysis/sql-server/deadlocks.htm (no date on the page) |
| SolarWinds DPA | "Number of Deadlocks" graph (a count over time) on the Sessions tab of Resources; custom alert from a count query. It reads the system_health **ring buffer**, 60 s frequency. | A DPA 12 release note says a change correlates with a plan change in Query Performance Analyzer. [unverified: only a search result] | Not covered. | Not covered. | Article names no permissions or overhead. | https://www.solarwinds.com/blog/collecting-and-alerting-on-deadlocks-for-sql-server (2016-12-07, old) |
| Datadog Database Monitoring | Opt-in `collect_deadlocks` (renamed in Agent 7.70); needs its own Extended Events session `datadog` on `xml_deadlock_report` (ring buffer 1024 KB); falls back to system_health. UI: Queries tab, Deadlocks tab, victim and survivor, diagram link. Also the counter `sqlserver.locks.deadlocks` per second. | Explain plans are tracked "over time"; a monitor can alert on plan cost change. No "plan signature" for SQL Server found. [unverified] | Per-query metrics for the "top 200 normalized queries" by total execution time per 10 s interval. Metrics are deltas per interval. | Obfuscated by default: "the Agent obfuscates all query bind parameters"; raw values are opt-in. Table, column and database names are not obfuscated; comments bypass obfuscation. Retention: metrics 15 months, samples 15 days. | Login needs `VIEW SERVER STATE`, `VIEW ANY DEFINITION`, `CONNECT ANY DATABASE` (2014+), optional msdb `SELECT`. "For most workloads, the Agent represents less than one percent of query execution time" (vendor claim). | https://docs.datadoghq.com/database_monitoring/setup_sql_server/selfhosted/ ; https://docs.datadoghq.com/database_monitoring/data_collected/ ; https://docs.datadoghq.com/database_monitoring/guide/sql_deadlock/ (pages carry no date) |
| Azure SQL Intelligent Insights | Not a deadlock tool: an AI "SQLInsights" resource log with 15 detection patterns; "excessive database locking" is one. It does not name deadlocks. | Detects "query duration increase" against a 7-day baseline. A plan-regression pattern was not confirmed. [unverified] | Reports "Query hash or error code" for impacted queries, never text. | Hash only. | Preview feature; Azure SQL Database and Managed Instance only (not on-premises SQL Server). Needs Query Store wait stats for the wait model. | https://learn.microsoft.com/en-us/azure/azure-sql/database/intelligent-insights-overview?view=azuresql (updated 2026-10-19) |
| Percona PMM | Not found for SQL Server. Search results list MySQL, PostgreSQL and MongoDB only. [unverified for SQL Server; treat as not applicable] | n/a | n/a | n/a | n/a | https://www.percona.com/software/pmm (marketing page, search result only) |

## 4. How they order "top"

- Redgate: average duration first, an Impact view second, a total view available. Nobody in the pages read orders by raw change since the last look.
- Datadog: metrics are per-interval derivatives, ranked by total time over the window, capped at 200 queries per interval.
- Query Store reports: the person chooses metric and statistic (average, max, min, std dev, total). A silent re-rank when the dropdown changes is the known confusion [hub hypothesis, [unverified] as a first-time-user finding].
- Unravis: the stored rows carry both the per-interval delta and the cumulative total (BL-816 footprint doc), so "by change in the window" and "by total" are both possible without a new statement.

## 5. Copy / avoid

Copy:
1. A discrete marker on a continuous chart: Redgate's orange "Estimated plan changes" marker on the duration line; Redgate's incident timeline. Unravis already draws dump and restart markers (`BlackboxCharts.svelte:370`); deadlocks and "a new plan was seen" join them.
2. Hash, not text, as the identity of a statement (Intelligent Insights). Hashes first, names only where they can be read safely.
3. A count-per-interval deadlock chart (DPA "Number of Deadlocks", Datadog `sqlserver.locks.deadlocks`). Unravis already records `deadlocksPerSec` in every profile; it is the cheap deadlock source.
4. Explain why data is missing, in words (Redgate "Why is data missing?"): collector off, no right, version too old, read cut, rolled off.
5. A jump from the marker to the statements near it (Redgate Top queries near an alert; SQL Sentry "Jump to Top SQL").
6. Datadog's per-interval deltas for "Top statements".

Avoid:
1. Plan handles and raw hashes as the only label with no sentence (Redgate shows a plan handle; hash alone confuses a first-time reader). Show a short form and a plain sentence.
2. A ranking dropdown that silently re-orders. Name the sort in the column header ("CPU in this range").
3. Showing full statement text with no off switch (Redgate sm13). Unravis stays off by default.
4. Treating a second plan hash as an error. One query often has several plans; say so.
5. A raw XML or diagram with no sentence about who lost (SSMS). Unravis stores only times, so say "a deadlock at 14:02; details are not recorded".
6. Reading the ring buffer on every run (DPA's method; measured as too heavy for BL-790).
7. Needing `VIEW ANY DEFINITION` (Redgate and Datadog both ask for it; the Unravis ceiling C8 does not allow it).

## 6. Permissions summary against the Unravis grant

The Unravis SQL service login holds exactly `CONNECT SQL`, `VIEW ANY DATABASE` and `VIEW SERVER [PERFORMANCE] STATE` (`docs/remote/SQL-SERVICE-RUNBOOK.md`, `docs/remote/SQL-GRANT-RECORD.md`).

| Need | Right | In the grant? |
|---|---|---|
| `dm_exec_query_stats` (hash, plan hash, deltas) | `VIEW [SERVER PERFORMANCE] STATE` | yes |
| `fn_xe_file_target_read_file` | same | yes |
| Query Store views (plan history, real "plan changed") | `VIEW DATABASE [PERFORMANCE] STATE` per database | **no** |
| `OBJECT_NAME(object_id, database_id)` for objects the login has no permission on | "ANY permission on the object" (metadata visibility), plus CONNECT to the database | **no, probably NULL** [unverified on a live host; the Learn page says "may return NULL"] |
| `VIEW ANY DEFINITION` (gives metadata visibility server-wide) | server right | **no, and it is outside C8** |

## 7. Overhead statements found

- system_health: "without any noticeable performance overhead" (Microsoft). The cost is on reading, not collecting.
- Reading the event files: the function builds each event row before any filter; with 100 MB x 10 files that is up to 1 GB per hourly read [Microsoft sizes confirmed; the "builds every row first" part is the Unravis reviewer's reading, `[unverified]` until measured on a server].
- Datadog: "less than one percent of query execution time" for most workloads (vendor claim, no method).
- Query Store: asynchronous writes; scalability fixes needed on 2016 to 2019 builds (KB 4340759 and later) [Best practices page, 2026-11-02]. Reading Query Store from Unravis would add a per-database read the grant does not allow.

## 8. Still unverified after this pass

- SolarWinds DPA and SQL Sentry plan-change features (no primary page found).
- Datadog "plan signature" for SQL Server.
- Intelligent Insights has a plan-regression pattern (the 15-pattern list was not read page by page).
- Percona PMM for SQL Server.
- Whether the three Unravis grants make `OBJECT_NAME` return NULL on UK-01 (needs one read on the host; see decision D-1).
- Real cost of the hourly event-file read on UK-01 (edition and file sizes unknown there).
