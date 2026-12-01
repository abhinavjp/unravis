# BL-819: backup, restore and CHECKDB running now: footprint record

Backlog: BL-819. Rule: `LOAD-NOT-DURATION.md`. Byte figures are estimated by reading the code; tests ran over fakes only (2026-12-01).

## What changed

The existing `bb:requests` statement (`internal/bbsql/allowlist.go`, `stmtRequests`) gained two aggregates over the rows it already reads:

- `maint_ops`: `SUM(CASE WHEN r.command IN (N'BACKUP DATABASE', N'BACKUP LOG', N'RESTORE DATABASE', N'RESTORE LOG', N'DBCC') THEN 1 ELSE 0 END)`
- `maint_pct`: `MAX(CASE WHEN <same list> THEN r.percent_complete END)`

The command text is only compared inside SQL against a closed list; it is never an output column. `DBCC` covers CHECKDB but also any other DBCC command that is running; the count says "a DBCC", not "a CHECKDB".

## Budget

| Resource | Budget | Why |
|---|---|---|
| SQL statements | +0 | same `bb:requests` statement, same TOP 257, same single SELECT |
| SQL sources | +0 | same `sys.dm_exec_requests` self-join; no `msdb`, no text source (BL-795 stays separate) |
| CPU on the server | +2 aggregates, one string compare per request row per aggregate | rows are already scanned; at most a few hundred requests |
| Memory, disk | +2 numbers per group row | a group with no maintenance command writes neither field (zero is never stored) |
| Row bytes | at most about 45 extra JSON bytes (`"maintOps":4294967295,"maintMaxPct":100`) on a group that has one | per-group budget tests in `internal/blackbox` pass unchanged |

## Tests that hold it

`internal/bbsql/requests_maint_test.go`: decode with and without the columns, a raw `command` or `percent_complete` column rejected, percent outside 0..100, negative count, count above the group size and percent without a count rejected, fields absent when none, and the statement stays one SELECT with TOP 257 and no `sql_text` or `msdb`. `cost_budget_test.go` pins the column list.

## Not measured

The T-SQL was not run: no SQL Server was available. The statement was checked by reading and by the allowlist lint only. The real cost of the two aggregates on a live instance, and whether `r.command` shows exactly these strings for CHECKDB, backup and restore there, are not verified.
