# BL-816 footprint: bb:qhash ranked by the change over the interval

Change: `bb:qhash` ranks and reports its rows by the delta against the stored
counters (it did so before), now also carries the cumulative totals, reports a
hash whose counters went backwards as its new totals instead of skipping it,
and remembers baselines for hashes that left the reply for a few cycles.

| Budget | Value | Enforced by |
| --- | --- | --- |
| SQL statements per round | unchanged: one statement, text not touched | `TestXQStatementContract`, allowlist and cost budget tests in `internal/bbsql` |
| Rows read | unchanged: TOP 51, keep `CapQHash` = 50 | `TestXQCapKeepsCapAndTruncates` |
| Memory | one map of at most `CapQHash * 4` = 200 entries of four uint64 and a hash string (about 200 x 100 bytes, around 20 KB) | `TestXQBaselineStaysBoundedUnderChurn` (2,500 distinct hashes over 50 cycles) |
| CPU | one map lookup and one subtraction set per returned row, 50 rows every 5 minutes; the eviction walk runs only when the map is over 200 | measured over fakes only |
| Disk / IO | the payload grows by four numbers per row (about 60 bytes per row, at most 3 KB per 5 minutes) | not measured live |

Not measured live: the real size of the stored payload and the behaviour
against a live `sys.dm_exec_query_stats`. Limit kept on purpose: the statement
still takes the top rows by cumulative CPU, so a hash that is hot but still
outside that top 51 is not seen. Ordering the statement by delta would need a
second statement or a larger cap.
