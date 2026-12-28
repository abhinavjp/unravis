# BL-1591 footprint: incident figures in readings that exist

Change: seven statements ask the same views for more numbers: `bb:requests`, `bb:waits`, `bb:grants`, `bb:conns`, `bb:trans`, `bb:memclerks` and `bb:perfctr`. No new statement, kind, group or cadence.

| Budget | Value | Enforced by |
| --- | --- | --- |
| SQL statements per minute | unchanged | the kinds keep their interval |
| Rows read | waits TOP 27, was 21 (six named types and the 20 longest others); memclerks TOP 13, was 11; perfctr four rows and one for each workload group more, and ten fewer for each hidden database of the engine, inside its old cap; the others are the same | `cost_budget_test.go`, `registerExtraStatement` |
| Lines written | for these kinds a second line beside the first, only when it says something (below) | `TestNoSecondLineWithNothingToSay` |
| What is read | the views each statement read before; nothing grows with data size, no plan cache, no other database is entered | `TestExtraSourcesArePinned` |

Measured in a SQL Server 2022 container (Linux, 4 processors, almost idle) from `sys.dm_exec_query_stats`, average of 200 runs each, old and new text; compile time not included. The first three were measured again after the review (three rounds, the range is given), the others are the first measurement and their text did not change:

| Statement | Processor time before | Processor time now | Logical reads before | Logical reads now |
| --- | --- | --- | --- | --- |
| `bb:requests` | 0.54 to 0.60 ms | 0.55 to 0.77 ms | 0 | 0 |
| `bb:waits` | 0.46 to 0.83 ms | 0.69 to 1.07 ms | 0 | 138 |
| `bb:perfctr`, 4 databases | 5.1 to 6.3 ms | 5.1 to 5.7 ms | 1,566 | 1,570 |
| `bb:perfctr`, 44 databases | 16.0 ms | 17.4 ms | 1,566 | 1,570 |
| `bb:grants` | 0.007 ms | 0.010 ms | 0 | 0 |
| `bb:conns` | 0.06 ms | 0.09 ms | 0 | 0 |
| `bb:trans` | 0.014 ms | 0.018 ms | 0 | 0 |
| `bb:memclerks` | 0.43 ms | 0.44 ms | 0 | 0 |

The reads of `bb:waits` are a small work table for the total over all wait types; its size follows the number of wait types that ever waited, not the load.

The cap of `bb:perfctr` (1,024 rows): on SQL Server 2022 the reply went from 124 to 110 rows with 4 databases and from 524 to 510 with 44, because the two hidden databases (`model_msdb`, `model_replicatedmaster`, numbers above 32760) are left out. Versions without such databases get the four rows and one for each workload group more. The new counters are therefore sorted last: from about 96 databases on, the new counters are what is missing, and no counter that was read before is pushed out. A reply that is cut gives no suboptimal plans, because the sum over some of the groups would be wrong. The daily work of BL-1590 has its own statements and does not use these rows.

Second lines: an older Unravis refuses a line with a key, counter or row count it does not know. So the first line of a reading is what it always was, and the new figures are on a second line of the same kind and time with `"v":2`, written in the same write (no extra disk flush). Size of the second line and what it adds in a day, from a real recording of the container with everything on (28 rounds of 15 seconds, sizes as written):

| Kind | Bytes a line | Lines a day at most | Bytes a day |
| --- | --- | --- | --- |
| `perfctr` | 208 | 2,880 | 0.60 MB |
| `memclerks` | 210 | 1,440 | 0.30 MB |
| `waits` | 133 | 1,440 | 0.19 MB |
| `conns`, only while a transaction is open | 87 | 1,440 | 0.13 MB |
| `trans`, only while a transaction is open | 87 | 1,440 | 0.13 MB |
| `grants`, only while a query holds or waits for a grant (about 135 bytes, worked out, none was held) | 135 | 5,760 | 0.78 MB |
| `requests`, only while something rolls back | about 110 | 5,760 | nothing on a normal day |

Together 1.3 MB a day, and 2.1 MB when a query holds a grant at every reading. In the same recording the second lines were 2.4 percent of all bytes.

Rights: the product's grant script and nothing more. The container test runs with a login that has only those.

Versions: every new column is documented for SQL Server 2016 and comes from a view the statement already read, so nothing new can be refused and no simpler statement was added. A new number that is out of range is left out and the rest of the line stays. A counter a server does not have gives no line.

Older readers: update in any order. An older Unravis skips the second lines as "written by a newer version" and keeps every figure it had. Checked by reading new recordings with the reader of the commit before this change: 0 damaged lines and every reading there, in a synthetic four-hour recording (12,019 readings; the first form of this change lost 1,920 of them) and in the container recording (381 readings). The price: while such lines are in the window, the older Unravis also says that some samples were skipped, and marks its SQL part as only partly read where it draws conclusions (coverage, suspects, rank). It goes away when Unravis is updated. `TestFirstLineIsWhatAnOlderReaderTakes` keeps the first line inside the keys, counters and row counts of the older reader. A new Unravis reads old recordings and leaves the new figures out, except where the old line already settles them (no grant, no open transaction: 0).

Wait filter: compared on 2026-12-27 with the ignore lists of `sp_BlitzFirst` (First Responder Kit) and dbatools; 21 types that are idle by design were missing and are now left out, also from the per-type lines. `EXECSYNC` and the `PREEMPTIVE_OS_*` calls that dbatools ignores stay in, because they can be real work.

Commits that wait for a slow availability group replica (HADR_SYNC_COMMIT) or a slow mirror (DBMIRROR_DBM_EVENT) are kept; the other availability group waits are left out. Neither was provoked in the container.

Evidence: `TestContainerSQLIncident` passed on a SQL Server 2022 container on 2026-12-27. It provokes and compares with the administrator's own query: a server with nothing to do for five and a half minutes (total wait 249 ms; the two worst idle types, now left out, grew by 359,999 ms), worker threads running out, queries waiting for memory with the largest single grant, idle sessions with an open transaction, an implicit transaction, a rollback and one that XACT_ABORT began (its command was not one of a rollback, its status was), both with their progress, and a clear of the wait statistics.

Not proven:

- Compile memory waits, disk retries, Resource Governor waits, debugger stops and suboptimal plans were compared only while they were 0.
- A session that was killed always reported 0 percent in the container, so its rollback is counted and its progress is left out.
- Not run on SQL Server 2016, 2017 or 2019, on Windows, or on a real server.
- The time was not measured on a busy server with thousands of sessions.
- A clear of the wait statistics is missed when every counter had passed its old value again by the next reading, a minute later.
- The behaviour at the cap of `bb:perfctr` was tested with made-up rows, not on a server with 96 databases.
- The text of the memory clerk check in "What to record" still says only "the 10 biggest". Its file belongs to an approved screen, so a change of words there needs a new comparison of that screen with its prototype.
