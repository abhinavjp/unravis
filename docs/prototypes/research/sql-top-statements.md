# Research: SQL Server top statements list and deadlock marks on a timeline (screen type: ranked query list under a time chart)

Date: 2026-12-25. One pass, standard search. For BL-1004 (prototype `bl-1004-sql-top`).

## 1. Goal and real data
One card in the Blackbox charts pop-up that lists the statements that used the most SQL Server CPU in the range on screen, and deadlock marks on the charts' time axis. Data shape: the series answer's `sql` part on origin/develop (`internal/server/blackbox_sqltop.go`, `blackbox_sqldeadlocks.go`, golden `internal/server/testdata/bl1004-series.golden.json`): rows `{rank, qHash, cpuUs, elapsedUs, reads, execs, plans[], planSeen, planSeenAt}`, states `rows | none | not-recorded | cut`, deadlock states `rows | none | counter-only | not-recorded`, `deadlocksCut`, `deadlocksTotal`. No live Deep recording exists yet (UK-01 is not on Deep, D-3), so numbers are examples in that shape.

## 2. What similar screens do
- [Redgate SQL Monitor, Top 10 queries](https://documentation.red-gate.com/sm11/sql-server-performance-and-activity-monitoring/dashboards-and-overviews/server-overview-pages/performance-diagnostics-queries-and-waits/top-10-queries): the table follows the chart's focus window; "Totals" vs "Avg. per execution" is a named switch; plan changes are orange circles on the query's own history graph.
- [Azure SQL Query Performance Insight](https://learn.microsoft.com/azure/azure-sql/database/query-performance-insight-use): top 5 by CPU first (5 to 20 on request); queries are shown by id, text needs more rights; says plainly that small queries are left out and why a range can be empty.
- [Datadog DBM query metrics](https://docs.datadoghq.com/database_monitoring/query_metrics): "the 200 queries with the most total time"; the scope sentence is on the page; a hash (`query_signature`) is the stable id; hovering a column heading explains the metric.
- [pganalyze query performance](https://pganalyze.com/docs/query-performance): one default sort (% of runtime) named in the header; normalized query, fingerprint for identity.
- [SQL Sentry deadlocks](https://documentation.solarwinds.com/en/success_center/sqlsentry/content/performance-analysis/sql-server/deadlocks.htm): a deadlock list with "Jump to Top SQL"; the deadlock graph shows who lost (we do not record that).

## 3. Patterns to copy (and why they fit a first-time investigator)
1. The list follows the range on screen, and the sort is named once in the column header (Redgate, pganalyze). No silent re-rank.
2. A short scope sentence: which statements are watched and what can be missing (Azure, Datadog). Ours is the D-5 sentence, with the detail behind "?".
3. A stable short id as the row label, the code behind "?" (Datadog, Azure). Ours: "Statement 1A2B3C", lengthened if two collide.
4. Explain a column on hover or focus, not in a legend paragraph (Datadog).
5. A jump from a deadlock to the statements of that time (SQL Sentry "Jump to Top SQL").
6. Plan change as a small mark tied to the statement (Redgate), worded "New plan seen" (D-6 A).

## 4. Patterns to avoid
- A sort dropdown with many metrics (Azure custom tab): too many choices; the server ranks by CPU only.
- "Plan changed" or a plan graph: the recorder sees the cache, not plan history (D-6).
- Showing query text by default (Redgate, Datadog): not built; D-4 B needs an independent review and BL-1211 H10 first.
- One mark per deadlock with a label each on a busy range: labels only when 6 or fewer (as dumps and restarts do today).

## 5. Visual style
The approved charts pop-up (same tokens, cards, status line with tone bar and icon). One focal point: the summary line "About 7 deadlocks and 1 new plan in this range" with one button. Shapes plus colour for marks (filled diamond = exact, hollow ring = counted), numbers over words, help behind "?", row detail collapsed, ADHD defaults from [St Andrews](https://digitalcommunications.wp.st-andrews.ac.uk/2025/02/12/designing-for-users-with-adhd/).
