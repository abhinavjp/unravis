# BL-1590 footprint: more settings in the daily SQL Server facts

Change: the statements of `bb:facts`, `bb:factsdb` and `bb:factscfg` read more columns, once a day as before. No new kind.

| Budget | Value | Enforced by |
| --- | --- | --- |
| SQL statements per day | unchanged: three. A refused view or a missing column costs up to five more once after a start (three for `facts`, two for `factsdb`). A statement that times out or fails otherwise is followed by the simpler one 15 seconds later and asked again once at the next daily reading, so a server where every one keeps failing gets those five each day, and nothing after ten such days in a row | `TestFactsStepDown`, `TestFactsStepDownIsRetriedDaily` |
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

The simpler statements (`bb:factsdumps`, `bb:factsos`, `bb:factsold`, `bb:factsdbold`, `bb:factsdbbase`) read a part of these and were not measured on their own.

Rights: the product's grant script and nothing more (VIEW SERVER PERFORMANCE STATE, or VIEW SERVER STATE up to 2019, and VIEW ANY DATABASE). `sys.dm_server_memory_dumps` needs no more than that. Microsoft documents VIEW SERVER SECURITY STATE, which the script does not give, only for `sys.dm_server_services` on SQL Server 2022 and later; the container gave it to a login without it. Where a server does refuse it, the recorder asks `bb:factsdumps` until it restarts, and only instant file initialization is absent. Where the dump list is refused too, it asks `bb:factsos`. Where tempdb's own file list cannot be read (refused, or locked for more than a second), it asks `bb:factsdbbase`: `sys.databases` alone, with the options recorded before this change.

Versions: Microsoft documents `sql_memory_model` for SQL Server 2012 SP4 and for 2016 SP1 and later, and `socket_count` and `numa_node_count` for 2016 SP2 and later. They are asked for together, so a server without all three gets `bb:factsold` and gives none of them. `is_accelerated_database_recovery_on` needs 2019, else `bb:factsdbold` is used.

Older readers: an Unravis from before this change cannot read the lines of these three readings that a newer recorder writes; it counts them as damaged. Update Unravis first, then the recorder.

Evidence: `TestContainerSQLFacts` passed on a SQL Server 2022 container on 2026-12-27, after the independent review. It compares each figure with the administrator's own query, sets min server memory to 8 and max server memory to 0 (both stay different from the running value, and no setting is counted as waiting), refuses the service list (every other figure stays, the dump count too), and then refuses the dump list and tempdb's file list as well (the figures from before this change stay). The step to `bb:factsdbold` was seen on a SQL Server 2017 container; the one to `bb:factsold` is proven with a stand-in server only.

Not measured: a real Windows server, a server with thousands of dump files, and hundreds of databases. SQL Server on Linux lists no engine service and dates every dump 1601, so instant file initialization and the dump age have never been seen with a value.
