# Blackbox SQL collection vs the Brent Ozar First Responder Kit

Date: 2 Dec 2026 (BL-806, replaces the missing file cited by BL-546). Research only: no code was changed or run, no SQL Server was contacted.

## How scored

**Sources (primary only).**
- **BZ** = `Documentation/sp_Blitz_Checks_by_Priority.md` in BrentOzarULTD/SQL-Server-First-Responder-Kit: https://github.com/BrentOzarULTD/SQL-Server-First-Responder-Kit/blob/main/Documentation/sp_Blitz_Checks_by_Priority.md
- **BF** = `Documentation/sp_BlitzFirst_Checks_by_Priority.md`, same repo: https://github.com/BrentOzarULTD/SQL-Server-First-Responder-Kit/blob/main/Documentation/sp_BlitzFirst_Checks_by_Priority.md
- **RM** = the repo README: https://github.com/BrentOzarULTD/SQL-Server-First-Responder-Kit/blob/main/README.md
- **BA** = https://www.brentozar.com/askbrent/ (sp_BlitzFirst data sources)
- **MS-PC** = Microsoft Learn, `sys.dm_os_performance_counters`: https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-os-performance-counters-transact-sql (read; needs `VIEW SERVER STATE`, per-second counters are cumulative)

**What "confirmed" means.** A row exists only if the check name is listed in BZ, BF or RM (CheckID in brackets). The "Reads" column is **confirmed** only where BA, RM or MS-PC names the DMV or counter. Everywhere else the Kit's pages give the check name but not the DMV, so the "Reads" cell says "unverified" and shows the usual source as a hint only. `brentozar.com/blitz/` and `/blitzcache/` do not list checks or warnings (read 2 Dec); the check lists are in the repo files above. sp_BlitzCache's per-plan warning names are not on any page read, so they are not listed.

**Unravis today** (from `docs/blackbox/COVERAGE-MATRIX.md` section 1 and `internal/blackbox/catalogue.go:47`; read from code, nothing live-verified): **yes** = recorded, **partly** = some of it, **no** = nothing. Collector ids: `sql.host` (13 Windows counters, no login), `sql.errlog` (ERRORLOG file), `host.facts` (versions, services), `host.diskcpu`, `host.mempressure`. The SQL service `UnravisBlackboxSql` has no catalogue id; its samplers are named by kind (`waits`, `requests`, `schedulers`, `semaphores`, `tempdb`, `filestats`, `ag`; extras `perfctr`, `mem`, `memclerks`, `conns`, `trans`, `waiting`, `agdetail`, `locks`, `facts`, `factsdb`, `factscfg`, `grants`, `workers`, `pendingio`, `latches`, `rg`, `qhash`, `qtext`). On BG-SRV-UK-01 only `sql.host` records (matrix section 7).

**Counter-level read?** Could a read-only read of numbers (a performance counter, or a fixed DMV or catalog read returning counts or ids, no query text, no object names) cover it? **yes-counter** = a perf counter; **yes-numeric** = fixed numeric DMV/catalog read; **file** = ERRORLOG or file facts; **no** = needs text, history tables or a probe the Blackbox bans (`msdb`, query text, plan XML).

Rows: 100. "unverified" in the Reads cell means the DMV or counter was not confirmed from a primary page.

## 1. Waits, CPU and I/O (sp_BlitzFirst)

| # | Check (ID) | Detects | Reads | Unravis today | Counter-level read? | Source |
|---|---|---|---|---|---|---|
| 1 | Wait Stats, one per wait type (BF 6) | cumulative waits over the sample | `sys.dm_os_wait_stats` (BA) | yes: `waits`, `requests` | yes-numeric | BF, BA |
| 2 | Top Wait Stats (BZ 152) | worst waits since start | wait stats DMV, unverified | yes: `waits` | yes-numeric | BZ |
| 3 | Wait Stats Have Been Cleared (BZ 185, 205) | wait stats reset recently | unverified | no | yes-numeric (start time vs sample) | BZ |
| 4 | Poison Wait Detected (BZ 107; BF 30) | waits such as RESOURCE_SEMAPHORE or THREADPOOL | wait stats, unverified | partly: `waits` records the types, no alert rule | yes-numeric | BZ, BF |
| 5 | Poison Wait: CMEMTHREAD and NUMA (BZ 162) | one named wait | wait stats, unverified | partly: `waits` | yes-numeric | BZ |
| 6 | Poison Wait: Serializable Locking (BZ 121) | one named wait | wait stats, unverified | partly: `waits` | yes-numeric | BZ |
| 7 | Wait Time per Core per Second (BF 20) | waits relative to cores | wait stats, unverified | partly: `waits` plus host CPU | yes-numeric | BF |
| 8 | High CPU Utilization (BF 24) | CPU high | Perfmon counters (BA) | yes: `host.diskcpu` (host CPU) | yes-counter | BF, BA |
| 9 | High CPU, Non-SQL Processes (BF 28) | other processes eat CPU | unverified | partly: `proc.top10` (Windows processes), no SQL-vs-other split from SQL | yes-counter | BF |
| 10 | CPU Utilization (BF 23) | CPU info line | unverified | yes: `host.diskcpu` | yes-counter | BF |
| 11 | High Percentage Of Runnable Queries (BF 47) | runnable tasks queue | unverified | yes: `schedulers` | yes-numeric | BF |
| 12 | High Thread Time (BF 54), Thread Time (BF 50) | thread time share | unverified | no | yes-numeric | BF |
| 13 | CPU Schedulers Offline (BZ 101) | offline schedulers | unverified | partly: `schedulers` | yes-numeric | BZ |
| 14 | CPU w/Odd Number of Cores (BZ 198) | unusual core count | unverified | partly: `host.facts` | yes-numeric | BZ |
| 15 | Slow Data File Reads (BF 11) | slow reads per file | `sys.dm_io_virtual_file_stats` (BA) | partly: `filestats` (ids, no names) | yes-numeric | BF, BA |
| 16 | Slow Log File Writes (BF 12) | slow log writes | file stats (BA) | partly: `filestats`; log flush wait via `sql.host` | yes-numeric | BF, BA |
| 17 | Slow Storage Reads / Writes on Drive (BZ 36, 37) | drive latency | unverified | partly: `filestats`, `host.diskcpu` (disk ms) | yes-numeric | BZ |
| 18 | File Growths Slow (BZ 151) | slow auto-growth | unverified | no | yes-numeric | BZ |
| 19 | Data File / Log File Growing (BF 4, 13), Log File Shrinking (BF 14) | growth or shrink in progress | unverified | no | yes-numeric | BF |
| 20 | Instant File Initialization Not Enabled (BZ 192), Enabled (BZ 193) | IFI state | unverified | no | yes-numeric | BZ |
| 21 | Drive Space (BZ 92) | free space per drive | unverified | yes: `host.diskcpu` (disk free) | yes-counter | BZ |
| 22 | Batch Requests per Second (BF 19) | load | perf counters (BA) | yes: `sql.host` | yes-counter | BF, BA |
| 23 | SQL Compilations/sec, Re-Compiles/sec (BF 25, 26; BF 15, 16 high) | compile pressure | perf counters, unverified | yes: `sql.host` | yes-counter | BF |
| 24 | Suboptimal Plans/Sec High (BF 33) | auto-param or bad plan rates | perf counters, unverified | partly: `perfctr` | yes-counter | BF |
| 25 | Forwarded Fetches/Sec High (BF 29) | heap forwarding | perf counters, unverified | yes: `sql.host` | yes-counter | BF |
| 26 | High Number of Connections (BF 49) | user connections | perf counters, unverified | yes: `sql.host`, `conns` | yes-counter | BF |
| 27 | Performance counters (BA) | general counters | `sys.dm_os_performance_counters` (BA, MS-PC) | partly: 13 via `sql.host`, more via `perfctr` | yes-counter | BA, MS-PC |
| 28 | Page Life Expectancy (BA) | buffer pool churn | Perfmon counters (BA) | yes: `sql.host` | yes-counter | BA |

## 2. Memory

| # | Check (ID) | Detects | Reads | Unravis today | Counter-level read? | Source |
|---|---|---|---|---|---|---|
| 29 | Memory Dangerously Low (BZ 51, 159, 270; BF 52) | memory pressure, also per NUMA node, recent | unverified | partly: `host.mempressure`, `mem`, `memclerks` | yes-numeric | BZ, BF |
| 30 | Memory Grants pending (BF 39) | queries waiting for a grant | perf counters, unverified | yes: `sql.host`, `semaphores`, `grants` | yes-counter | BF |
| 31 | Memory Grant/Workspace info (BF 40) | grant info line | unverified | yes: `semaphores`, `grants` | yes-numeric | BF |
| 32 | Query with a memory grant exceeding the threshold (BF 46) | one big grant | unverified | partly: `grants` (no query identity) | yes-numeric | BF |
| 33 | Target Memory Lower Than Max (BF 35) | target below max server memory | unverified | partly: `perfctr` | yes-counter | BF |
| 34 | Too Much Free Memory (BZ 165; BF 34) | unused memory | unverified | partly: `mem` | yes-numeric | BZ, BF |
| 35 | Max Memory Set Too High (BZ 50) | config vs RAM | unverified | partly: `factscfg` (numeric ids) | yes-numeric | BZ |
| 36 | Memory Leak in USERSTORE_TOKENPERM (BZ 233; BF 45) | one clerk grows | unverified | partly: `memclerks` | yes-numeric | BZ, BF |
| 37 | Memory Pressure Affecting Queries (BZ 117) | pressure plus query effects | unverified | partly: `semaphores` | yes-numeric | BZ |
| 38 | Hardware, Memory Counters, NUMA Config (BZ 84, 266, 114) | host facts | unverified | partly: `host.facts` | yes-numeric | BZ |
| 39 | Memory Nodes Offline (BZ 110) | offline NUMA nodes | unverified | no | yes-numeric | BZ |
| 40 | Locked Pages in Memory Enabled (BZ 166) | LPIM state | unverified | no | yes-numeric | BZ |
| 41 | Non-Dynamic Memory (BZ 190) | min = max memory | unverified | partly: `factscfg` | yes-numeric | BZ |
| 42 | High Memory Use for In-Memory OLTP (BZ 145) | Hekaton memory | unverified | no | yes-numeric | BZ |
| 43 | Plan Cache Erased Recently (BZ 125; BF 7) | cache cleared | unverified | no | yes-numeric | BZ, BF |
| 44 | High Number of Cached Plans, Many Plans for One Query, Single-Use Plans (BZ 161, 160, 35) | plan cache bloat | unverified | no (`qhash` is cost deltas only) | yes-numeric (counts only) | BZ |

## 3. tempdb, files and database settings

| # | Check (ID) | Detects | Reads | Unravis today | Counter-level read? | Source |
|---|---|---|---|---|---|---|
| 45 | TempDB Over Half Full (BZ 278; BF 55) | tempdb space | unverified | partly: `tempdb` (session space), `perfctr` (free, version store) | yes-counter | BZ, BF |
| 46 | TempDB Only Has 1 Data File / Uneven / Many files (BZ 40, 183, 175) | tempdb layout | unverified | no | yes-numeric | BZ |
| 47 | TempDB File Error (BZ 191), TempDB Governor Config Problem (BZ 271) | tempdb faults | unverified | no | yes-numeric | BZ |
| 48 | TempDB / user / system databases on C drive (BZ 25, 26, 24) | file placement | unverified | no | yes-numeric (drive letter only) | BZ |
| 49 | File growth 1 MB or percent, uneven growth, max file size set (BZ 158, 82, 42, 80) | file growth settings | unverified | no | yes-numeric | BZ |
| 50 | High VLF Count (BZ 69) | log fragmentation | unverified | no | yes-numeric | BZ |
| 51 | Transaction Log Larger than Data File (BZ 75) | log size | unverified | no | yes-numeric | BZ |
| 52 | Multiple Log Files on One Drive (BZ 41) | layout | unverified | no | yes-numeric | BZ |
| 53 | Auto-Close, Auto-Shrink, Auto-Shrink Ran Recently (BZ 12, 13, 206) | database flags | unverified | yes: `factsdb` (per-db flags, opt-in, daily) | yes-numeric | BZ |
| 54 | Page Verification Not Optimal (BZ 14) | page_verify | unverified | partly: `factsdb` (matrix: page_verify is in factsdb) | yes-numeric | BZ |
| 55 | Auto-Create / Auto-Update Stats Disabled, Stats Updated Asynchronously (BZ 15, 16, 17) | stats options | unverified | no | yes-numeric | BZ |
| 56 | Old Compatibility Level (BZ 62) | compat level | unverified | yes: `factsdb` | yes-numeric | BZ |
| 57 | Read Committed Snapshot / Snapshot Isolation Enabled (BZ 133, 132) | row versioning | unverified | yes: `factsdb` | yes-numeric | BZ |
| 58 | Databases in Unusual States (BZ 102) | offline, suspect, restoring | unverified | no | yes-numeric | BZ |
| 59 | Database Snapshot Online, Snapshotting Too Many Databases (BZ 77, 236) | snapshots | unverified | no | yes-numeric | BZ |
| 60 | Query Store Disabled / Effectively Disabled / odd state or config (BZ 163, 262, 263, 264, 265, 182, 235) | Query Store state | unverified | partly: per-database on/off flag only (`factsdb`) | yes-numeric | BZ |
| 61 | Other non-default database options (BZ 135 to 144, 275, 230, 231; scoped config 194 to 197, 267) | flags like trustworthy, delayed durability, ADR | unverified | partly: `factsdb` covers some flags, not all | yes-numeric | BZ |

## 4. Server configuration and platform facts

| # | Check (ID) | Detects | Reads | Unravis today | Counter-level read? | Source |
|---|---|---|---|---|---|---|
| 62 | Non-default server config, about 76 settings (BZ 1001 to 1076), for example max server memory, MAXDOP, cost threshold, optimize for ad hoc | settings changed from default | unverified (config catalog) | partly: `factscfg` by numeric id, daily; reader must map ids to names | yes-numeric | BZ |
| 63 | Config Not Running at Set Value (BZ 81), Configuration Changed (BZ 269) | pending or changed settings | unverified | no | yes-numeric | BZ |
| 64 | Default Parallelism Settings, Parallelism Rocket Surgery (BZ 188, 115) | MAXDOP and cost threshold | unverified | partly: `factscfg` | yes-numeric | BZ |
| 65 | Priority Boost Enabled (BZ 126) | setting | unverified | partly: `factscfg` | yes-numeric | BZ |
| 66 | Remote Admin Connections Disabled (BZ 100) | DAC setting | unverified | partly: `factscfg` | yes-numeric | BZ |
| 67 | Trace flags: TraceFlag On / Recommended Off (BZ 74) | trace flag state | unverified | no | yes-numeric | BZ |
| 68 | Unsupported / Dangerous Build, Cumulative Update Available, Update May Fail (BZ 128, 129, 157, 217, 234) | version and patch level | unverified | partly: `host.facts` (version) and `facts`; no support-status judgement | yes-numeric | BZ |
| 69 | Evaluation Edition, Unusual Edition, Non-Production License (BZ 229, 97, 173) | edition | unverified | yes: `host.facts`, `facts` | yes-numeric | BZ |
| 70 | 32-bit SQL Server Installed (BZ 154) | bitness | unverified | partly: `host.facts` | yes-numeric | BZ |
| 71 | Server restarted in last 24 hours, Server / SQL Server Last Restart (BZ 221, 88, 91) | recent restart | unverified | partly: `host.facts`, `sql.errlog` startup events | yes-numeric | BZ |
| 72 | Services, SQL Server Service, Agent Offline, FTS Daemon Offline (BZ 83, 85, 167, 168) | service state | unverified | yes: `host.facts` (services and state; Agent state per matrix) | file / yes-numeric | BZ |
| 73 | Dangerous Service Account, NT Service account (BZ 258 to 261, 169, 170) | account type | unverified | no | yes-numeric | BZ |
| 74 | Power Plan, Windows Version, Virtual Server, Container, VBS (BZ 211, 172, 103, 214, 277) | host facts | unverified | partly: `host.facts`, `host.vm` | yes-numeric | BZ |
| 75 | Memory Dumps Have Occurred (BZ 171) | dump files | unverified | yes: `host.dumps` (list); SQL dump source not separate | file | BZ |
| 76 | Dangerous Third Party Modules (BZ 179) | loaded modules | unverified | no | yes-numeric | BZ |

## 5. Blocking, deadlocks, running queries

| # | Check (ID) | Detects | Reads | Unravis today | Counter-level read? | Source |
|---|---|---|---|---|---|---|
| 77 | Long-Running Query Blocking Others (BF 5) | blocking | sp_who family, per BA | partly: `requests` (head blockers, max block ms), `waiting`, `locks` (no chains) | yes-numeric | BF, BA |
| 78 | Sleeping Query with Open Transactions (BF 8) | idle open transaction | unverified | partly: `trans` | yes-numeric | BF |
| 79 | Query Rolling Back (BF 9) | rollback running | unverified | no | yes-numeric | BF |
| 80 | Implicit Transactions (BZ 215; BF 37) | implicit transaction use | unverified | no | yes-numeric | BZ, BF |
| 81 | Deadlocks, Deadlocks Happening Daily (BF 51; BZ 124) | deadlock rate | unverified | partly: `sql.host` and `perfctr` (Deadlocks/sec); event history not built (`health` is off) | yes-counter | BF, BZ |
| 82 | sp_BlitzLock: deadlock analysis (RM) | deadlock graphs | System Health or custom Extended Events (RM) | no (`.xel` reader is a stub) | no (graph XML) | RM |
| 83 | sp_BlitzWho: running queries, grants, DOP, plans (RM) | what runs now | `sys.dm_exec_requests`, `sys.dm_exec_sessions`, `sys.dm_exec_query_plan` (RM) | partly: `requests` (counts, no text or plan) | yes-numeric (no text, no plan) | RM |
| 84 | Skewed Parallelism (BF 43) | uneven parallel work | unverified | no | no | BF |
| 85 | Bad Estimates (BF 42) | estimate vs actual | unverified | no | no (plan data) | BF |
| 86 | Blocked process threshold setting (BZ 1009) | config | unverified | partly: `factscfg` | yes-numeric | BZ |

## 6. Plan cache and queries (sp_BlitzCache and plan checks)

| # | Check (ID) | Detects | Reads | Unravis today | Counter-level read? | Source |
|---|---|---|---|---|---|---|
| 87 | Top Resource-Intensive Queries (BF 17); sp_BlitzCache top 10 by reads, CPU, duration, executions, grants (RM) | worst queries | `sys.dm_exec_query_stats`, `sys.dm_exec_query_plan` (RM) | partly: `qhash` (top 50 by CPU, deltas, no text), `qtext` opt-in; nothing reads them back yet | yes-numeric (hash and cost only) | BF, RM |
| 88 | Query Plans: Missing Index, Implicit Conversion, Cursor, Scalar UDF, RID or Key Lookups (BZ 65, 63, 64, 66, 67, 118) | plan warnings | plan XML, unverified | no | no (plan XML) | BZ |
| 89 | Queries Forcing Join / Order Hints (BZ 45, 44) | hints in cache | unverified | no | no | BZ |
| 90 | Plan Guides Enabled / Failing (BZ 95, 164) | plan guides | unverified | no | yes-numeric (counts) | BZ |
| 91 | Stored Procedure WITH RECOMPILE (BZ 78) | recompile hint | unverified | no | no | BZ |
| 92 | Forced Parameterization On (BZ 18, 138) | setting | unverified | partly: `factsdb` | yes-numeric | BZ |
| 93 | Parameter Sniffing scoped config (BZ 196) | setting | unverified | no | yes-numeric | BZ |

## 7. Indexes and tables (sp_BlitzIndex and Blitz checks)

| # | Check (ID) | Detects | Reads | Unravis today | Counter-level read? | Source |
|---|---|---|---|---|---|---|
| 94 | Index usage, duplicate and unused indexes, missing indexes (RM) | index health | `sys.dm_db_index_usage_stats` (RM) | no (only index counters via `perfctr`: full scans, page splits) | yes-numeric (ids and counts; names excluded) | RM |
| 95 | Heap tables, fragmentation (RM) | physical layout | `sys.dm_db_index_physical_stats` (RM) | no | no (heavy scan, not counter-level) | RM |
| 96 | Indexes Disabled, Active Tables Without Clustered Indexes (BZ 47, 38) | table design | unverified | no | yes-numeric | BZ |
| 97 | Fill Factor Changed (BZ 60) | fill factor | unverified | partly: `factscfg` (server level) | yes-numeric | BZ |
| 98 | Check Constraint / Foreign Keys Not Trusted (BZ 56, 48) | untrusted constraints | unverified | no | yes-numeric | BZ |
| 99 | Statistics Without Histograms (BZ 220) | stats quality | unverified | no | yes-numeric | BZ |
| 100 | Triggers on Tables, Server Triggers Enabled (BZ 32, 11) | trigger use | unverified | no | yes-numeric | BZ |

## 8. Backups, corruption, errors, HA and security (not counter-level)

These areas are grouped as single rows so the table stays under the cap. IDs are BZ unless noted. All reads are "unverified" (the Kit's page names the check, not the DMV). Unravis column is per the coverage matrix.

| Area | Checks in BZ (IDs) | Unravis today | Counter-level read? |
|---|---|---|---|
| Backups, DR | Backups Not Performed Recently (1), Full Recovery w/o Log Backups (2), Same Drive (93), Log Backups to NUL (256), cert not backed up (202, 119), MSDB history (3, 186), Backup Compression Default (116), Snapshot Backups (178) | no: the Blackbox lint bans `msdb` | no (msdb history) |
| Corruption and integrity | Database Corruption Detected (34, 89, 90), Last good DBCC CHECKDB over 2 weeks old (68), DBCC events (203, 207 to 210) | no (`sql.errlog` pattern list does not include corruption messages) | partly: a fixed count of suspect pages is numeric; CHECKDB date needs a catalog read; no text |
| Error and trace events | Errors Logged Recently in the Default Trace (150), Default Trace File Error (199), Default Trace Contents (106) | partly: `sql.errlog` reads 4 patterns (errors with severity, startup, shutdown, slow I/O) | file |
| Availability and HA | AG Replica Falling Behind (268), No Failover Cluster Nodes Available (184), Possibly Broken Log Shipping (111), Cluster Node (53), AG without AlwaysOn_health (276) | partly: `ag`, `agdetail` (sync, health, queues) | yes-numeric |
| Agent, alerts, monitoring | Agent jobs, alerts and operators checks (123, 94, 59, 98, 219, 96, 61, 73, 31, 30), Extended Events Hyperextension (176), Disabled Internal Monitoring (177) | no (`msdb` banned; Agent service state only in `host.facts`) | no |
| Security | Sysadmins (4), Security Admins (5), Jobs Owned By Users (6), Control Server Permissions (104), DB Owner checks (55, 213), Elevated Permissions (86), Endpoints Owned (187), Invalid AD Accounts (2301) | no (login and role names are out of scope: no names stored) | no |
| Misc informational | Replication In Use (19), Linked Server (49), Database Encrypted (21), Resource Governor Enabled (10), Enterprise features in use (33), In-Memory OLTP in use (146), Hekaton transaction errors (147, BF 31, 32), Change Tracking (112), Full Text not updating (113), SSAS/SSIS/SSRS installed (224) | partly: `rg` (Resource Governor counters); the rest no | yes-numeric |
| Kit housekeeping | sp_Blitz or sp_BlitzFirst out of date, version check, component missing (BZ 155, 226 to 228; BF 27, 36), AI files present (BZ 273, 274), Thanks (BZ -1) | not applicable | not applicable |

## Count

- Numbered rows 1 to 100 in sections 1 to 7: **100 rows** (limit 150), plus 8 grouped summary rows in section 8 (not counted in the 100).
- **Rows whose check name is confirmed** from a primary page (BZ, BF or RM): all 100, plus section 8.
- **"Reads" confirmed** from a primary page (BA, RM or MS-PC): rows 1, 8, 15, 16, 22, 27, 28, 82, 83, 87, 94, 95 (12 rows). The other 88 numbered rows say "unverified" for the DMV or counter.
- **Unverified rows** (check named, DMV or counter not confirmed): 88 of 100, plus all of section 8.

## Matrix rows this research would change

Not re-scored here (BL-806 asks only for the list). The matrix's section 0 sentence "per-check coverage is unverified until the catalogue exists" would change, and these section 1 rows have a concrete Brent check behind them that is not yet listed:

1. **Backups, DR, Agent jobs** (missing): BZ lists about 14 backup and 10 Agent or alert checks. All need `msdb`, so they stay missing under the lint rule.
2. **Corruption and integrity** (missing): BZ 34, 89, 90, 68. A fixed numeric count read could cover part (suspect pages, last good CHECKDB date), no text.
3. **Trace flags** (missing): BZ 74.
4. **Config** (partly): BZ names about 76 settings; `factscfg` by numeric id covers the set only if the reader maps ids.
5. **Database settings** (recorded, opt-in): BZ rows 53 to 57, 61 also need Query Store state, stats options, and about 15 more flags; "recorded" may be too strong for the full BZ list.
6. **I/O file latency** (partly): BF 11 and 12 split data reads from log writes; the matrix row does not say whether `filestats` separates them.
7. **tempdb** (partly): BZ 40, 183, 175 (file count and sizing) are not in the row.
8. **Plan cache** (partly): BZ 35, 160, 161 (plan cache counts) are not in the row.
9. **Memory** (recorded): BZ 159 (per NUMA node) and BZ 110 (nodes offline) are not covered.
10. **Wait stats** (recorded): BZ 185 and 205 (wait stats cleared) are not covered; poison-wait alert rules do not exist.
11. **Error log events** (partly): the 4 patterns do not include corruption messages (BZ 34, 89, 90).
12. **Availability groups** (recorded): BZ 111 (log shipping) and 184 (cluster nodes) are not covered.

## Not done

- No per-check DMV list: the Kit's pages name checks, not the DMV; the SQL source (`sp_Blitz.sql`) was not read. Rows marked "unverified" need that read or a Microsoft Learn page per DMV.
- Only MS-PC was read on Microsoft Learn. Other Learn pages were not fetched.
- sp_BlitzCache's warning names and sp_BlitzIndex's priority list were not found on a page read, so they are not rows.
- Nothing was measured on a live server.
