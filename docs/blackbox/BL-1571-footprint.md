# BL-1571 footprint: more settings in the daily SQL Server facts

Change: the statements of `bb:facts`, `bb:factsdb` and `bb:factscfg` read more columns, once a day as before. No new kind.

| Budget | Value | Enforced by |
| --- | --- | --- |
| SQL statements per day | unchanged: three, plus at most two retries after a start on a server that refuses a view or lacks a column | `TestFactsStepDown` |
| Rows read | facts TOP 2 (keeps 1), factsdb TOP 513 (keeps 512), factscfg TOP 257 (keeps 256) | `cost_budget_test.go`, `registerExtraStatement` |
| What is read | catalogue views, one-row DMVs, the engine's list of its own dump files and tempdb's own file list; nothing that grows with data size, no other database is entered | `TestExtraSourcesArePinned`, `TestFactsStatementsProjectNoNames` |
| Recording | about 60 bytes for the server, 85 for each database and 12 for each setting a day | measured below |

Measured in a SQL Server 2022 container (CU28, Linux, 4 processors) from `sys.dm_exec_query_stats`, average of four runs; compile time not included:

| Statement | Processor time | Logical reads |
| --- | --- | --- |
| `bb:facts` | 2.8 ms (0.2 ms before this change) | 11 |
| `bb:factsdb`, 7 databases | 0.8 ms | 118 |
| `bb:factsdb`, 66 databases | 4.1 ms, one run | 1,138 |
| `bb:factscfg` | 0.5 ms | 197 |

Rights: the product's grant script and nothing more (VIEW SERVER PERFORMANCE STATE, or VIEW SERVER STATE up to 2019, and VIEW ANY DATABASE). Microsoft documents VIEW SERVER SECURITY STATE for `sys.dm_server_services` and `sys.dm_server_memory_dumps` on SQL Server 2022 and later; the container gave both to a login without it. Where a server does refuse, the recorder asks `bb:factsos` from then on, and instant file initialization and the dump figures are absent.

Versions: `sql_memory_model`, `socket_count` and `numa_node_count` need SQL Server 2016 SP2, else `bb:factsold` is used. `is_accelerated_database_recovery_on` needs 2019, else `bb:factsdbold` is used. The step to `bb:factsdbold` was seen on a SQL Server 2017 container; the one to `bb:factsold` is proven with a stand-in server only.

Not measured: a real Windows server, a server with thousands of dump files, and hundreds of databases. SQL Server on Linux lists no engine service and dates every dump 1601, so instant file initialization and the dump age have never been seen with a value.
