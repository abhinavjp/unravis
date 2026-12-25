# BL-816 footprint: bb:qhash rows carry the cumulative totals

Change: each `bb:qhash` row now also carries the four cumulative totals it was
computed from (`qExecsCum`, `qCpuUsCum`, `qElapsedUsCum`, `qReadsCum`). Nothing
else changes: the ranking (by change over the interval), the skip of a hash
whose counters went backwards, and the baseline handling (rebuilt from each
reply, so a hash that left the reply loses its baseline) are as before.

| Budget | Value | Enforced by |
| --- | --- | --- |
| SQL statements per round | unchanged: one statement, text not touched | `TestXQStatementContract`, allowlist and cost budget tests in `internal/bbsql` |
| Rows read | unchanged: TOP 51, keep `CapQHash` = 50 | `TestXQCapKeepsCapAndTruncates` |
| Memory | unchanged: the baseline map is rebuilt from each reply and holds at most `CapQHash` = 50 entries | `TestXQBaselineStaysBoundedUnderChurn` (2,500 distinct hashes over 50 cycles) |
| CPU | four extra copies per emitted row, at most 50 rows every 5 minutes | measured over fakes only |
| Disk / IO | the payload grows by four numbers per row (about 60 bytes per row, at most 3 KB per 5 minutes) | `TestXQJSONKeysAndInputContract` checks the keys; size not measured live |

Not measured live: the real size of the stored payload and the behaviour
against a live `sys.dm_exec_query_stats`.

## BL-1004 D-5: the split candidate list (2026-12-25)

Change: the owner answered BL-1004 D-5 on 2026-12-23 (owner message
cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp) with a split list, replacing the limit that was
kept on purpose here (the statement took the top rows by cumulative CPU only,
so a hash that was hot but outside that top 51 was not seen). Now the first 25
places go to the pairs with the most cumulative CPU and the rest to the pairs
with the most CPU per minute since their plan was cached, with a 5-minute
floor. Only the `ORDER BY` of the one `bb:qhash` statement changed
(`internal/bbsql/extras_qhash.go`, `stmtQHash`); today's statement stays in
the code as the fallback `stmtQHashTotalCPU`, not sent.

| Budget | Value | Enforced by |
| --- | --- | --- |
| SQL statements per round | zero extra statements: still one statement every 5 minutes, same view (`sys.dm_exec_query_stats`), no new right | `TestXQCandidateOrderIsPinnedBL1004` (one SELECT, the source), `TestEveryAllowlistedStatementStatesItsLoad` |
| Rows read | unchanged: TOP 51, keep `CapQHash = 50` | `TestXQCandidateOrderIsPinnedBL1004`, `TestXQCapKeepsCapAndTruncates` |
| Columns | unchanged: the same nine columns | `TestXQCandidateOrderIsPinnedBL1004`, `TestXQSplitFallbackIsTodaysListBL1004` |
| Cadence | unchanged: every 5 minutes (`ExtraEvery5m`) | `TestXQRegistered` |
| Server CPU and memory of the read | the split needs one `RANK()` window over the grouped rows (a window sort of every query and plan pair by cumulative CPU, then the top-51 sort of the final order, where the old order needed only the top-51 sort) and one CPU-per-minute sum over every cached row: not measured; measured in the UK-01 read-only checks before use (decision D-3 A) | the measure list in `BL-810-822-footprint.md` (split and fallback, same session) |
| Go memory, disk, IO of the reply | unchanged: same rows, same columns, same payload | the BL-816 rows above |

Fallback rule (written before any number; what counts as a real cost is in
`BL-810-822-footprint.md`, "Measure on a live instance before enabling", item
2). The fallback is not automatic at run time: if the UK-01 measurement shows a
real cost, the statement is switched back to today's list (a one-line change
and a new release candidate), without asking the owner again; Deep is not
turned on with the split list until the measurement passes. The pinned order in
the test follows, and the panel sentence is reworded (spec REQ-025 of
`.forge/bl-1004-sql-deadlocks-top-statements/`).

Not measured: the statement has not run on a real SQL Server; its cost and its
parse are proven only by that measurement.

### The two statements, exactly as the recorder holds them

Copy these into the UK-01 read-only checks (`BL-810-822-footprint.md`,
"Measure on a live instance before enabling", item 2) as they are: each block
is the whole text sent, its SET options included. The block between the two
markers is written by `go test ./internal/bbsql -run
TestXQStatementsInFootprintDocBL1004 -update` from the constants in
`internal/bbsql/extras_qhash.go`, and the same test without `-update` fails if
the block and the constants differ.

<!-- bb:qhash statements: begin -->

#### Split list, sent now (`stmtQHash`)

```sql
SET NOCOUNT ON; SET LOCK_TIMEOUT 1000; SET DEADLOCK_PRIORITY LOW; SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SELECT TOP 51 CONVERT(varchar(18), query_hash, 1) AS qhash,
  CONVERT(varchar(18), query_plan_hash, 1) AS qplanhash,
  SUM(execution_count) AS q_execs,
  SUM(total_worker_time) AS q_cpu_us,
  SUM(total_elapsed_time) AS q_elapsed_us,
  SUM(total_logical_reads) AS q_reads,
  MAX(max_elapsed_time) AS q_max_elapsed_us,
  MAX(max_worker_time) AS q_max_cpu_us,
  DATEDIFF_BIG(SECOND, N'19700101', DATEADD(MINUTE, DATEDIFF(MINUTE, SYSDATETIME(), SYSUTCDATETIME()), MAX(creation_time))) AS q_plan_created
FROM sys.dm_exec_query_stats
WHERE query_hash IS NOT NULL
GROUP BY query_hash, query_plan_hash
ORDER BY CASE WHEN RANK() OVER (ORDER BY SUM(total_worker_time) DESC) <= 25 THEN 0 ELSE 1 END,
  CASE WHEN RANK() OVER (ORDER BY SUM(total_worker_time) DESC) <= 25 THEN SUM(total_worker_time) ELSE 0 END DESC,
  SUM(CAST(total_worker_time AS float) * 60 / CASE WHEN DATEDIFF(SECOND, creation_time, SYSDATETIME()) < 300 THEN 300 ELSE DATEDIFF(SECOND, creation_time, SYSDATETIME()) END) DESC,
  query_hash, qplanhash /* unravis:bb:qhash */
```

#### Fallback, today's list (`stmtQHashTotalCPU`)

```sql
SET NOCOUNT ON; SET LOCK_TIMEOUT 1000; SET DEADLOCK_PRIORITY LOW; SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SELECT TOP 51 CONVERT(varchar(18), query_hash, 1) AS qhash,
  CONVERT(varchar(18), query_plan_hash, 1) AS qplanhash,
  SUM(execution_count) AS q_execs,
  SUM(total_worker_time) AS q_cpu_us,
  SUM(total_elapsed_time) AS q_elapsed_us,
  SUM(total_logical_reads) AS q_reads,
  MAX(max_elapsed_time) AS q_max_elapsed_us,
  MAX(max_worker_time) AS q_max_cpu_us,
  DATEDIFF_BIG(SECOND, N'19700101', DATEADD(MINUTE, DATEDIFF(MINUTE, SYSDATETIME(), SYSUTCDATETIME()), MAX(creation_time))) AS q_plan_created
FROM sys.dm_exec_query_stats
WHERE query_hash IS NOT NULL
GROUP BY query_hash, query_plan_hash
ORDER BY SUM(total_worker_time) DESC, query_hash, qplanhash /* unravis:bb:qhash */
```

<!-- bb:qhash statements: end -->
