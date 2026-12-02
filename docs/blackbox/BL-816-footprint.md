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
against a live `sys.dm_exec_query_stats`. Limit kept on purpose: the statement
still takes the top rows by cumulative CPU, so a hash that is hot but still
outside that top 51 is not seen.
