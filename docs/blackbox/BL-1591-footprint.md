# BL-1591 footprint: incident figures in readings that exist

Change: seven statements ask the same views for more numbers: `bb:requests`, `bb:waits`, `bb:grants`, `bb:conns`, `bb:trans`, `bb:memclerks` and `bb:perfctr`. No new statement, kind, group or cadence.

| Budget | Value | Enforced by |
| --- | --- | --- |
| SQL statements per minute | unchanged | the kinds keep their interval |
| Rows read | waits TOP 27, was 21 (keeps 26 types and one total row); memclerks TOP 13, was 11 (keeps 12); perfctr one row more for each server counter (3), one for the background writer and one for each workload group, inside its old cap; the others are the same | `cost_budget_test.go`, `registerExtraStatement` |
| What is read | the views each statement read before; nothing grows with data size, no plan cache, no other database is entered | `TestExtraSourcesArePinned` |

Measured in a SQL Server 2022 container (CU28, Linux, 4 processors, almost idle) from `sys.dm_exec_query_stats`, average of 200 runs each, old and new text in the same session; compile time not included:

| Statement | Processor time before | Processor time now | Logical reads before | Logical reads now |
| --- | --- | --- | --- | --- |
| `bb:requests` | 0.58 ms | 0.63 ms | 0 | 0 |
| `bb:waits` | 0.57 ms | 0.61 ms | 0 | 110 |
| `bb:grants` | 0.007 ms | 0.010 ms | 0 | 0 |
| `bb:conns` | 0.06 ms | 0.09 ms | 0 | 0 |
| `bb:trans` | 0.014 ms | 0.018 ms | 0 | 0 |
| `bb:memclerks` | 0.43 ms | 0.44 ms | 0 | 0 |
| `bb:perfctr`, 4 databases | 5.1 ms | 5.3 ms | 1,566 | 1,570 |
| `bb:perfctr`, 44 databases | 16.3 ms | 16.6 ms | 1,566 | 1,570 |

The reads of `bb:waits` are a small work table for the total over all wait types; its size follows the number of wait types with a time, not the load. A second round with 40 more databases gave the same picture for the other statements (the difference between old and new was within 0.08 ms).

Rights: the product's grant script and nothing more. The container test runs with a login that has only those.

Versions: every new column is documented for SQL Server 2016 and comes from a view the statement already read, so nothing new can be refused and no simpler statement was added. A new number that is out of range is left out and the rest of the line stays. A counter a server does not have gives no line.

Older readers: an Unravis from before this change cannot read the new lines of a newer recorder for waits, grants, connections, transactions, memory clerks and, while something rolls back, requests; it counts them as damaged. Update Unravis first, then the recorder. A new Unravis reads old recordings and leaves the new figures out.

Evidence: `TestContainerSQLIncident` passed on a SQL Server 2022 container on 2026-12-27. It provokes and compares with the administrator's own query: worker threads running out, queries waiting for memory with the largest single grant, idle sessions with an open transaction, an implicit transaction, a rollback with its progress, and a clear of the wait statistics.

Not proven:

- Compile memory waits, disk retries, Resource Governor waits, debugger stops and suboptimal plans were compared only while they were 0.
- A session that was killed always reported 0 percent in the container, so its rollback is counted and its progress is left out.
- Not run on SQL Server 2016, 2017 or 2019, on Windows, or on a real server.
- The time was not measured on a busy server with thousands of sessions.
