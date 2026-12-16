# BL-1172 footprint: bb:qhash rows carry the longest single execution

Change: each `bb:qhash` row now also carries, per query/plan fingerprint pair,
the longest SINGLE execution since the plan was cached (`qMaxElapsedUs`,
`qMaxCpuUs`, both microseconds, from `sys.dm_exec_query_stats.max_elapsed_time`
/ `max_worker_time`), when that plan was created (`qPlanCreated`, unix
seconds, from `creation_time`), and `qNewRecord` (true when this interval's
execution beat every one since the plan was cached; a plan recompile resets
the maxima instead of setting a record, which `qPlanCreated` changing between
two cycles reveals). No new DMV and no new statement: the three added values
are three more aggregates (`MAX(...)` and one `DATEDIFF_BIG`) over the same
`GROUP BY query_hash, query_plan_hash` rows the statement already reads; the
row cap, the ordering, the TOP 51 fetch and the carve-out fragments are
unchanged. Everything else about ranking (by CPU change over the interval),
the skip of a pair whose cumulative counters went backwards, and the baseline
handling (rebuilt from each reply, so a pair that left the reply loses its
baseline) is as before (BL-816).

The figures are computed once, in `internal/blackbox.SQLQueryLongestFigures`,
and read by both doors that already built the per-pair figures (the one-shot
ops reader's `sqlQueryFigures` and the chart series' `qhash` case), so the
chart lines and `unravis ops blackbox --group sqlDmv.qhash` name and compute
them alike.

| Budget | Value | Enforced by |
| --- | --- | --- |
| SQL statements per round | unchanged: one statement, text not touched | `TestXQStatementContract`, allowlist and cost budget tests in `internal/bbsql` |
| Rows read | unchanged: TOP 51, keep `CapQHash` = 50 | `TestXQCapKeepsCapAndTruncates` |
| Memory | unchanged: the baseline map is rebuilt from each reply and holds at most `CapQHash` = 50 entries, now three uint64/int64 fields wider per entry | `TestXQBaselineStaysBoundedUnderChurn` |
| CPU | three extra comparisons per emitted row, at most 50 rows every 5 minutes | measured over fakes only |
| Disk / IO | the payload grows by three numbers and one flag per row: a representative row (`qMaxElapsedUs":41000000,"qMaxCpuUs":39000000,"qPlanCreated":1765900800,"qNewRecord":true`) adds 90 bytes to its JSON encoding (187 to 277 bytes), so at most about 4.5 KB more per 5-minute reply at the 50-row cap; an old recording with none of the four keys is unchanged (`omitempty`) | `TestXQJSONKeysAndInputContract` checks the keys; the byte count above is computed from one example row's `encoding/json` output, not measured live |

Not measured live: the real size of the stored payload, the real distribution
of `max_elapsed_time` / `max_worker_time` values, and the behaviour against a
live `sys.dm_exec_query_stats`. Limit kept on purpose: the statement still
takes the top rows by cumulative CPU, so a pair that is hot but still outside
that top 51 is not seen, and its longest execution is not seen either.

## Known limits (independent review, stated so nobody assumes more than is there)

- **Three pairs, not five.** Each pair now carries 12 lines (8 cost lines and up to 4 longest-execution lines), so the CLI and MCP 40-line cap fits three pairs (36 lines). The chart route and the ops reader both keep the three busiest pairs by CPU. A fourth and fifth busy query no longer appear in `sqlDmv.qhash`.
- **`qPlanCreated` is the server's local clock, in seconds since 1970 as read from that clock**, not true UTC: the server hands over a local `creation_time` and no time-zone conversion is done in the statement. It is meant for "did the plan change" and for ordering, not as an absolute time; on a UTC server it is exact.
- **`qPlanCreated` is the newest creation time among the cached entries of one query and plan pair.** If a second entry joins the pair, the number changes and `qNewRecord` reads false for that interval (it never reads true wrongly in that case). Two compilations within the same second look like one.
- **`qNewRecord` is set only when the maximum rose since the previous five-minute sample and the plan creation time did not change.** The first sample after a service start only baselines. A pair that leaves the plan cache and returns is a new plan: no flag.
- **A rising maximum is emitted even when every cumulative counter delta is zero**, so a record is not lost when one entry is evicted while another raises the maximum.
- **A zero longest CPU time is kept** when the pair has any longest-execution data (a sub-millisecond natively compiled query can really report zero); it is absent only for recordings from before this change.
- **Older readers.** A recording written with these fields is read by an older build that refuses unknown columns; this is the same trade as when `qPlanHash` was added. Newer readers read old recordings with the fields absent.
- `DATEDIFF_BIG` needs SQL Server 2016 or later. Not run on a live server: the statement text and its lint are tested, the behaviour of the three aggregates on a real plan cache is not.
