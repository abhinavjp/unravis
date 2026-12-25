# BL-810 and BL-822: SQL deadlock times and plan fingerprints: footprint record

Backlog: BL-810 and BL-822. Rule: [LOAD-NOT-DURATION.md](LOAD-NOT-DURATION.md). Byte figures were measured over fake replies (2026-12-06). NOT run on a real SQL Server.

## What changed

| Statement | Tier and cadence | What it reads and sends |
|---|---|---|
| `bb:deadlocks` (new, `extras_deadlocks.go`) | Deep only, once an hour (`ExtraEveryHr`). Check id `deadlocks`. Not in Standard or Everything, so no existing install starts it on an update; it is chosen on purpose (Deep, or `sql.extras add deadlocks`). | `sys.fn_xe_file_target_read_file(N'system_health*.xel', NULL, NULL, NULL)` with the fixed filter `object_name = N'xml_deadlock_report'`. Projects only `timestamp_utc` and `CAST(1 AS int) AS deadlock_count`, newest first, `TOP 33`. The recorder keeps 32 and marks a longer reply `truncated` only when a cut row could still be new. |
| `bb:qhash` (changed, `extras_qhash.go`) | Deep, every five minutes (unchanged) | Same read of `sys.dm_exec_query_stats`. Adds `CONVERT(varchar(18), query_plan_hash, 1) AS qplanhash` (an 8-byte hash as `0x` plus 16 hex digits, never a plan), groups by `query_hash, query_plan_hash`, `TOP 51` (keeps 50) by cumulative CPU with a fixed tie-break. |

Both use the existing session prefix (`LOCK_TIMEOUT 1000`, `DEADLOCK_PRIORITY LOW`, `READ UNCOMMITTED`). `bb:health` (the ring-buffer XQuery of BL-790) stays off and unregistered (`healthEnabled = false`; `TestHealthIsNotRegistered` now fails, not skips, if it is switched on).

### What is NOT available

Victim, resource and process ids are inside the event body (`event_data`). Reading them means casting that column to XML and walking it with XQuery, which is exactly what made BL-790 too heavy, and the body also holds query text, logins and host names. So `bb:deadlocks` never selects, casts or parses `event_data` (the lint now bans the word in every statement) and the payload is only the UTC time of each deadlock. Two deadlocks at the same instant collapse to one event (the count column is the constant 1 and carries no information; it exists so the projection is "a time and a count").

### Choices, and why

- **Plan identity key.** The grammar allows one SELECT, so "the most-CPU plan of each query" cannot be chosen in SQL. The smallest change is a second grouping column, so the baseline and the deltas are keyed by the pair `(query_hash, query_plan_hash)`. A query with two cached plans takes two of the 50 slots, and a reset of one plan (it left the cache) does not wipe the other's delta. The cost is that a query with many plans can crowd the top 50. `qPlanHash` is optional: absent when SQL returns NULL, and absent in recordings made before this change.
- **Old recordings.** A recording without `qPlanHash` reads back as before. In the series answer, old rows draw `sqlDmv.qhash.<query>.*` and new rows draw `sqlDmv.qhash.<query>.<plan>.*`, so across the update the same query has two lines that do not join.
- **Reading the data back.** Before this slice no `qhash` line was read back at all (`qhash` was a "pending" kind). The read side now decodes it (`qHash`, optional `qPlanHash`, the deltas and the cumulative totals), keeps the five busiest pairs by CPU and draws eight lines for each (40 lines, the CLI and MCP cap). The selectors `sqlDmv.qhash` and `sqlDmv.health` work in `unravis blackbox series --group`, MCP `blackbox_get_series` and Code mode, and keep those lines reachable even when other `sqlDmv` lines fill the 40-line cap. Deadlock times come back as the existing `sqlDmv.health.deadlocks` lane.
- **Tier.** The brief said "opt-in" and BL-810 says the cost must be measured first. Everything is what UK-01 runs (BL-808), so a file scan in Everything would start there on the next update. It is Deep only. Moving it to Everything is a one-word change (`TierDeep` to `TierEverything` in `extras_deadlocks.go`) plus the catalog profile lists.
- **First read.** A restart looks back one hour (`healthFirstLookback`); afterwards the cursor is the newest event time already stored. An outage longer than an hour loses the older deadlocks from the recording (they stay in the server's files).

## Server load notes

- Source: the function reads the matching rollover files of the `system_health` session. Microsoft says the event file target keeps four files of 5 MB by default, and on Standard and Enterprise editions up to 10 files of 100 MB, so up to about 1 GB per instance (Use the system_health session, Microsoft Learn, updated 2026-10-19, https://learn.microsoft.com/en-us/sql/relational-databases/extended-events/use-the-system-health-session?view=sql-server-ver17). The edition of the SQL Server on UK-01 is still unknown, so the hourly read there covers 20 MB or up to 1 GB. The scan builds every event row, including the `event_data` column, inside the engine before the `object_name` filter is applied, even though the statement never returns `event_data`. So the cost scales with the total size of the files, not with `TOP 33` (which bounds only the reply), and it then sorts the qualifying timestamps. The statement must be measured on the target server before the Deep tier is chosen there.
- Frequency: once an hour, one statement in flight (the SQL runner runs one read at a time and skips a tick that is still running), with the `LOCK_TIMEOUT` and `READ UNCOMMITTED` prefix.
- **Known risk, not changed here.** The hourly read still runs under today's per-statement limit (`longLimit`, 5 s) and the 5 s tick budget in `runner.go`. On a server where the scan is slower than that, the read times out and counts toward the extra's failure ladder (a read cut short by the tick budget is forgiven only a few times in a row). Making a slow read a non-failure is BL-812 and was left alone on purpose. This is the main reason to measure before enabling.
- `bb:qhash`: the second grouping key can raise the number of groups the aggregate builds and sorts on a server where one query has many cached plans. The reply stays at 51 rows.
- Permission: the same as the other extras (`VIEW SERVER STATE`, or `VIEW SERVER PERFORMANCE STATE` on SQL Server 2022 and later), inside the C8 ceiling. `timestamp_utc` exists from SQL Server 2017. On an older version the server answers error 207; the sampler turns that into the fixed status "not supported on this version" (`CodeNotSupported`). It is not a strike, does not latch, writes no sample (never a false zero) and the statement is asked again after an hour.

## Budget

| Resource | `bb:deadlocks` | `bb:qhash` |
|---|---|---|
| SQL load | One file scan and timestamp sort per hour. Depends on the number and size of the rollover files (not measured). | One plan-cache read every five minutes, as before, with one more grouping key. |
| CPU | Go: validates at most 33 rows, keeps 32. | Go: validates at most 50 pairs. |
| Memory | About 8,951 B and 10 allocations per capped reply (measured over fakes); limit 18,000 B and 22 allocations. One time cursor. | About 191,608 B and 1,736 allocations per capped reply (measured over fakes); limit 384,000 B and 3,500 allocations. At most 50 baseline entries. |
| Disk | At most 2,176 B per hourly line including the newline (about 51 KiB a day). | About 36 more JSON bytes per kept row (`"qPlanHash":"0x...",`); the test limit for a full 50-pair line is 16 KiB, written every five minutes (up to about 4.5 MB a day at the limit). |
| IO | Reply of at most 33 rows of `datetime2` plus `int`: 396 bytes of values before TDS framing. Server file IO is not measured. | Reply of at most 51 rows, 18 more bytes each (918 bytes). |

Gates that hold this (none compares a wall time): `cost_budget_test.go` (load note and reply cap per statement), `TestDeadlocksReplyAndRecordingByteCaps`, `TestDeadlocksTruncationIsAboutNewEventsOnly`, and `TestSQLExtraPerGroupFootprint` in `internal/blackbox/budget_pergroup_test.go` (allocations and recorded line size at the row caps). The SQL service's extras are not catalogue groups, so they have no row in the `pgBudgets` table of the recorder's own groups.

## Measure on a live instance before enabling

Read-only, on a server where the owner agrees, before choosing Deep or running `sql.extras add deadlocks`.

1. Record the SQL Server version and edition, and the count and total size of the `system_health*.xel` files in the instance's log folder.
2. In a separate session note `SELECT @@SPID`, then run `SET STATISTICS TIME ON; SET STATISTICS IO ON;` and execute the exact text of `stmtDeadlocks` (and `stmtQHash`, once with the old grouping and once with the new one, under comparable load). Write down CPU time, elapsed time, and logical and physical reads.
   BL-1004 D-5 (split list, 2026-12-25): also run the exact text of `stmtQHash` (the split list) and of `stmtQHashTotalCPU` (the fallback, today's order) from `internal/bbsql/extras_qhash.go`, three times each, alternating, in the same session under comparable load, with the actual execution plan on. The exact texts of both are in `docs/blackbox/BL-816-footprint.md` (section "The two statements, exactly as the recorder holds them"). Fallback rule, written before the numbers (the thresholds were set by the builder; the owner may change them): the split list counts as a real cost if its median CPU time is more than 10% and more than 50 ms above the fallback's, if its median elapsed time is over 1 s while the fallback's stays under 1 s, or if its actual plan shows a sort spill (a spill warning or a Worktable with reads) that the fallback does not show. Otherwise the split list stays. The fallback is not automatic at run time: If the UK-01 measurement shows a real cost, the statement is switched back to today's list (a one-line change and a new release candidate), without asking the owner again; Deep is not turned on with the split list until the measurement passes. Write both sets of numbers into this record.
3. While it runs, from another session read `SELECT cpu_time, logical_reads, reads FROM sys.dm_exec_requests WHERE session_id = <that spid>;` a few times. File reads may not show as page reads, so also watch the SQL process's read bytes.
4. Turn the two SET options off. If the scan is heavy or slower than the 5 s limit, do not enable it (or do BL-812 first).
5. After enabling, compare the recorded deadlock times with the server's own record of those deadlocks, and check that a query with two cached plans shows two pairs. Read both back with `unravis blackbox series --group sqlDmv.health` and `--group sqlDmv.qhash`.

## Not measured

NOT run on a real SQL Server. The default file sizes are now Microsoft's stated limits by edition (see Server load notes); the real file count and size on a given server are not. Unverified: that the wildcard resolves to the instance's log folder, the exact error SQL Server returns when no `system_health*.xel` file exists, version and permission behaviour, the cost of the file scan under real retention, the cost of the extra grouping key, and real plan fingerprints and deltas. The tests use fake rows and lint tests only.
