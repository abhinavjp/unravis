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

- **Two separate picks in `sqlDmv.qhash`.** The CLI and MCP cap is 40 lines. The cost lines (8 per pair) go to the three busiest pairs by CPU (24 lines). The longest-execution lines (up to 4 per pair) went to the four pairs with the longest single execution, new records first (16 lines; item 11 later cut this to three pairs, 12 lines, to make room for two plan-change pairs), picked on their own because a query that ran long while blocked or waiting uses almost no CPU and would never be among the busiest by CPU. Both doors pick with one function (`blackbox.SQLQueryLongestRank`); a journey test with a quiet 41 s pair that is only sixth by CPU proves it is served.
- **`qPlanCreated` is unix seconds in UTC.** The statement converts the server's local `creation_time` with the offset of the moment of sampling (`SYSDATETIME` against `SYSUTCDATETIME`), so it is off by the clock-change hour only for a plan created before a daylight-saving change that happened between its creation and the sample. It is meant for "did the plan change" and for ordering against the UTC lines of the other collections.
- **`qPlanCreated` is the newest creation time among the cached entries of one query and plan pair.** If a second entry joins the pair, the number changes and `qNewRecord` reads false for that interval (it never reads true wrongly in that case). Two compilations within the same second look like one.
- **`qNewRecord` is set only when the maximum rose since the previous five-minute sample and the plan creation time did not change.** The first sample after a service start only baselines. A pair that leaves the plan cache and returns is a new plan: no flag.
- **A rising maximum is emitted even when every cumulative counter delta is zero**, so a record is not lost when one entry is evicted while another raises the maximum.
- **A zero longest CPU time is kept** when the pair has any longest-execution data (a sub-millisecond natively compiled query can really report zero); it is absent only for recordings from before this change.
- **Older readers.** A reader older than this change refuses the new columns as an unknown field. The refusal is per line: that one qhash line is counted corrupt and left out, every other kind in the same hour file is read as before. The same trade was made when `qPlanHash` was added. Newer readers read old recordings with the fields absent.
- `DATEDIFF_BIG` needs SQL Server 2016 or later. Not run on a live server: the statement text and its lint are tested, the behaviour of the three aggregates on a real plan cache is not.
