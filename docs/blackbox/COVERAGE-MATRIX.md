# Blackbox coverage matrix: what is recorded, what is not

Date: 28 Nov 2026. Read from `develop` at `85da14a2` by reading source only (no code run, no tests read, no new web research). Asked by nachi: "Is every Brent Ozar suggested SQL stat getting recorded? And Redis? All possible things? Mongo? IIS? .NET API?"

**Short answer: no.** Wait stats, memory, CPU scheduler pressure, host counters, HTTP queues, Redis INFO and slowlog are recorded. Deadlock and blocking history, Query Store, missing indexes, backups and Agent jobs, integrity checks, Mongo and per-request API timing are not.

## How to read this

- **recorded**: the code collects it and writes it to the hourly files. "(opt-in)" means it runs only on the Everything or Deep profile, or after a tick.
- **partly**: some of it, or only for selected targets, or only a path or count.
- **missing**: no code found (a search of `internal/blackbox`, `internal/bbsql`, `internal/bbredis`, `cmd/unravis-blackbox`).
- **blocked**: built, but not recording on BG-SRV-UK-01 today (section 7).
- **NLV**: not live-verified. Written and unit-tested on Linux, never run against a real server. Almost everything below is NLV except what section 7 says was seen on BG-SRV-UK-01.
- "Where" is a file under `internal/` unless stated.

## 0. Brent Ozar catalogue: source-only re-score (BL-806)

The merged [SQL catalogue](../research/blackbox-sql-vs-brent-ozar.md) now cites each numbered row against First Responder Kit `94c281ae29c042330ccf71246090bc4267caae7c` and current Unravis code (`409cebb58`, 16 Dec 2026): **100 numbered collection rows — 39 YES, 38 PARTLY, 23 MISSING**; **8 separate groups — 6 PARTLY, 1 MISSING, 1 NA** (counted again 27 Dec 2026, BL-1590 and BL-1591). Several rows bundle checks/settings/wait types: these are not individual Kit-check totals, percentages or an exhaustive checklist. YES means the principal statistic/setting is collected, not an equivalent diagnostic alert; readback is separately documented and **all rows remain NLV**. No server was contacted. Unmerged `claude/bbx-sqlread` readback/mapping intent is not imported as evidence. Only this section and SQL rows/summary are updated; later cross-stack totals and historical live notes remain the old snapshot, not the revised SQL tally.

## 1. SQL Server (21 areas): recorded 6, partly 13, missing 2

Two parts record SQL data. The host recorder reads 13 Windows counters with no SQL login (`sqlHost`: batch requests/sec, user connections, lock waits/sec, processes blocked, memory grants pending, page life expectancy, free list stalls, compilations, recompilations, deadlocks/sec, lock wait time, log flush wait time, forwarded records; `blackbox/sqlhost.go:32`). A separate service, `UnravisBlackboxSql`, runs read-only samplers: 7 Standard and 17 opt-in "extras" (`bbsql/allowlist.go`, `bbsql/extras_*.go`). It needs a grant the owner runs. Default instance only (`(local)`), named instances refused. Only numbers and wait types are stored. PK-COUNTERS (BL-1154, built, not live-verified) adds 11 more `sqlHost` counters with no SQL login, read when `sql.hostCounters` is absent (every starting point) and not shown as picker rows: SQL Attention rate (client cancels and timeouts), Logins/sec, Logouts/sec, Plan Cache(_Total) Cache Pages, Databases(_Total) Log File(s) Used Size and Size, Transactions Version Store Size and Free Space in tempdb, Memory Manager Target and Total Server Memory (all KB stored as bytes), Buffer Manager Lazy writes/sec (`sqlHostExtraCounters` in `blackbox/sqlhost.go`).

| Brent-style area | Status | What exists | Where |
|---|---|---|---|
| Wait stats | recorded | filtered interval deltas for the 20 longest types, and since BL-1591 six named ones always, the total of every kept type and a clear seen while recording (missed when every counter passed its old value again within the minute), 60 s; request snapshots, 15 s; not full since-start waits, a clear from before the recorder started, or equivalent poison-wait alerts (catalogue 1-7) | `bbsql/waits.go:52-154`, `requests.go:24` |
| CPU: scheduler and runnable | recorded | current and runnable tasks, 15 s; workers (opt-in) | `bbsql/schedulers.go:61`, `extras_workers.go` |
| CPU: SQL process vs other (ring buffer) | missing | host CPU only; main app has it, Blackbox does not | `dbhealth/sql.go` qCPU only |
| Memory: PLE, grants pending, target vs total | recorded | PLE and grants pending via `sqlHost` (no login); Target and Total Server Memory and lazy writes/sec via `sqlHost` (PK-COUNTERS BL-1154, built, not live-verified); Std semaphores; opt-in perfctr (since BL-1591 also free, stolen and maximum workspace memory), process memory, clerks (the security cache and In-Memory OLTP always listed), grants (since BL-1591 also the largest one) | `blackbox/sqlhost.go`, `bbsql/schedulers.go:189`, `extras_mem.go`, `extras_grants.go` |
| I/O file latency | partly | per-file stalls/counts by db/file ID, no names or data/log file type; no SQL-file-to-drive join (catalogue 15-17); opt-in pending I/O and ERRORLOG slow-I/O | `bbsql/filestats.go:32`, `allowlist.go:108-112`, `extras_pendingio.go`, `blackbox/sqllog_errorlog.go` |
| tempdb usage | partly | session space only (Std); free space and version store via `sqlHost` with no login (PK-COUNTERS BL-1154, built, not live-verified) and in opt-in perfctr | `bbsql/schedulers.go:87`, `extras_perfctr.go` |
| tempdb contention | partly | waits plus opt-in latch classes; no page-latch resource sampling | `bbsql/extras_latches.go` |
| Blocking history | partly | head blockers, max block ms; opt-in waiting, locks, transactions and capped chain edges (64 tasks), reader-computed depth; not complete between-sample history or resource descriptions (catalogue 77-79) | `bbsql/requests.go`, `extras_blocking.go:38-74`, `chain.go`, `server/blackbox_sqlseries.go:283-284` |
| Deadlock history | partly | host/SQL counter rates plus Deep hourly scalar XE timestamps (SQL 2017+, cap 32, same-timestamp deduplication), read back as `sqlDmv.health.deadlocks`; not graphs, participants or complete daily history (catalogue 81-82). Ring-buffer XQuery remains disabled (`healthEnabled = false`); the separate local `.xel` reader remains a stub. Built, NLV in this re-score | `bbsql/extras_deadlocks.go:36-90`, `extras_health.go:227`, `extras_perfctr.go`, `server/blackbox_sqlseries.go:429-497`, `blackbox/sqllog_health.go:14` |
| Plan cache and top queries | partly (opt-in, NLV) | qhash: top 50 query/plan pairs by cumulative CPU, deltas/totals/maxima and bounded plan-hash signals; numeric readback exists. Not full cache counts, all rankings or Kit warnings (catalogue 43-44, 87-93). qtext stays local opt-in and explicitly unserved; no statement text/plan XML/user object names externally | `bbsql/extras_qhash.go:21-36`, `readback.go:38-44`, `server/blackbox_sqlseries.go:287-304` |
| Parameter sniffing signals | partly | compile, recompile, auto-param rates; qhash cost deltas; no plan variance | `bbsql/extras_perfctr.go` |
| Index health and missing indexes | missing | only index counters (full scans, searches, page splits, forwarded records) | `bbsql/extras_perfctr.go` |
| Query Store | partly (opt-in) | the per-database on/off flag; with `sql.queryStore` on, its state and the plans with the longest runs of the last hour (BL-1172), not every option | `bbsql/querystore.go`, `bbsql/extras_facts.go` |
| Backups, DR, Agent jobs | partly (opt-in) | age of each last full, differential and log backup, failed and running Agent jobs (BL-795); no operators, alerts or restore proof. Agent service state is in facts | `bbsql/extras_upkeep.go`, `bbsql/extras_jobs.go`, `blackbox/facts.go` |
| Config (max memory, MAXDOP, cost threshold) | partly (opt-in) | running `value_in_use` and configured `value` by numeric configuration ID, daily (BL-1590), so a change that waits is recorded; default comparisons and complete change history absent; reader name mapping is separate. Server fill-factor/MAXDOP values do not cover BZ60 index fill factor or BZ115 make_parallel (catalogue 62-66, 97) | `bbsql/extras_facts.go:120-122` |
| Corruption and integrity | partly (opt-in) | suspect pages and the age of the last clean CHECKDB (BL-795); `page_verify` is in factsdb; no DBCC output | `bbsql/extras_upkeep.go`, `bbsql/extras_facts.go` |
| Database settings (auto-shrink, auto-close, RCSI, compat level) | partly (opt-in) | daily visible-db state, page verification, auto-close/shrink/create/update stats, compatibility and RCSI/snapshot-isolation flags; since BL-1590 also async stats, forced parameterization, database snapshots, delayed durability, accelerated recovery (2019 and later) and the layout of the tempdb data files; no database-scoped options and no file layout of other databases (needs more than the recorder may have). Offline DBs may be invisible to restricted login; not recent shrink history (catalogue 53-61, 92-93) | `bbsql/extras_facts.go:85-122` |
| Error log events | partly (opt-in) | errors with severity (every "Error: N, Severity: S, State: T" line: number, severity, state, count; 18456 as a count only), startup, shutdown, slow I/O (833, both the older "(db id)" and the current "database id N" shape), and since BL-1161 a fixed allowlist of informational messages by number only (17890 memory paged out, 3197/3198 VSS I/O frozen/resumed, 17883/17884/17887/17888/17891 non-yielding or deadlocked schedulers, 844 buffer latch wait, 5144/5145 autogrow, 18264/18265 backup completed; built, NOT live-verified, numbers checked on Microsoft Learn); 845, 9002, 701 come through their Error line; read back as one series line per kind and number (`sqlLog.<instance>.message.<number>.count`), counts summed per bucket; starts at end of file, no backfill; none on Std | `blackbox/sqllog_errorlog.go`, `sqllog.go:193`, `importer/bbsource/logs.go`, `server/blackbox_series_sqllog.go` |
| Availability groups | recorded | sync state (Std); health, queues and rates (opt-in) | `bbsql/filestats.go:123`, `extras_agdetail.go` |
| Trace flags | recorded | global flags that are on, hourly, numbers only; not seen on a real server | `bbsql/extras_traceflags.go` |
| Version, edition, patch level | recorded | facts per instance (hourly, registry) and opt-in `facts` (daily) | `blackbox/facts.go`, `bbsql/extras_facts.go:190` |

The main app's 13-step SQL health report (`dbhealth/sql.go`, not read for this matrix) covers query text, missing indexes, backups, Agent jobs and Query Store as one-off checks. The Blackbox keeps no history of them.

## 2. Redis (12 items): recorded 6, partly 2, missing 4

Local only (`127.0.0.1`, port from settings, default 6379). Own RESP client with a fixed command allowlist; keys, values, client addresses and slowlog arguments are dropped. All of it is NLV, and the trusted-listener check is marked "UNVERIFIED on a live server". `docs/blackbox/WHOLE-STACK.md` still says Redis is not built; it is (BL-693).

| Item | Status | What exists | Where |
|---|---|---|---|
| INFO, always on | recorded | 30 numbers (clients, memory, fragmentation, ops/sec, evictions, hits and misses, fork time, replication, CPU) and 6 words (version, role, rdb/aof status) | `bbredis/parse.go:35`, `blackbox/redis.go` |
| commandstats | recorded | top 32 commands by time, once a minute | `blackbox/redis.go:247` |
| SLOWLOG | recorded (argument opt-in) | up to 64 entries, command name and duration; first argument only if ticked | `bbredis/parse.go:163` |
| LATENCY LATEST | recorded (opt-in) | event, latest and max ms | `bbredis/parse.go:220` |
| CLIENT LIST | recorded (opt-in) | counts only | `bbredis/parse.go:244` |
| Sealed password and sign-in | recorded | `set-redis-password`, machine-scope sealed file; states ok, password-needed, password-refused, down, not-trusted, denied | `bbredis/password.go`, `blackbox/redis.go:93` |
| CONFIG GET (maxmemory, eviction policy, persistence) | recorded | fixed names only, hourly; needs a user that may run CONFIG GET; not seen on a real server | `blackbox/redis_settings.go` |
| Redis log content | partly | path catalogued, content not read | `blackbox/paths.go:81` |
| RDB and AOF file size and age | recorded | Redis on this machine only; not seen on a real server | `blackbox/redis_settings.go` |
| Keyspace per database | partly | totals of keys and expires only (keys never read, by design) | `bbredis/parse.go` |
| Cluster, Sentinel, error stats | recorded | totals and fixed error kinds only; not seen on a real server | `bbredis/settings.go` |
| Redis on another host | built, not live verified | accepted remote address, sealed with the password (BL-1196) | `internal/bbredis`, #1179 |
| Server flavour and absent fields (Garnet, research C25/F5) | built, NOT live-verified (BL-1162) | `flavour` word (redis, garnet, valkey, unknown) from the INFO server section (garnet_version, valkey_version or server_name, redis_version); `garnet_version`/`valkey_version` kept as words. An INFO field that is absent is missing, never 0 (already true of `Numbers`); on Garnet the figures it has no data for (fork time, evictions, expirations, CPU, blocked clients, allocator memory, RDB changes, replica down time; Netdata's Garnet collector limits) are also dropped when sent as 0. Read back: raw sample, importer gap note for Garnet. Garnet's field names are unverified against a live Garnet | `bbredis/parse.go`, `blackbox/redis.go`, `importer/bbsource/redis.go` |

## 3. MongoDB (6 items): missing 6

No Blackbox Go file mentions Mongo. WHOLE-STACK.md lists it as phase 3 needing sealed credentials. The main app has a Mongo health lane (`dbhealth/lane_mongo.go`, `dbhealth/mongo.go`, not read here); that is a one-off check, not history.

| Item | Status |
|---|---|
| serverStatus (connections, opcounters, memory) | missing |
| WiredTiger cache and checkpoint | missing |
| Replica set status and lag | missing |
| Slow operations (profiler or log) | missing |
| mongod log events | missing |
| mongod config and file paths | missing |

## 4. IIS and HTTP.sys (14 items): recorded 8, partly 4, missing 2

| Item | Status | What exists | Where |
|---|---|---|---|
| HTTP.sys request queues | recorded | queue size, oldest item age, rejected, arrival rate, per pool, every sample | `blackbox/http.go:12` |
| Pool Active Requests, Active Threads, WAS ping latency | partly | selected pools only; none selected means silent absence | `blackbox/iis.go:22`, `iis.go:66` |
| Worker recycle detection | recorded | pool, PID and start time per worker (selected pools) | `blackbox/groups_types.go` |
| App pool current state | partly | only through events and w3svc and was service state | `blackbox/facts.go:159` |
| WAS and System events (recycle, rapid-fail, resource exhaustion) | recorded, **blocked** on UK-01 | IDs and a fixed provider code only, no text | `blackbox/events_providers.go` |
| Application Error 1000, Windows Error Reporting 1001, Application Hang 1002, .NET Runtime 1026 | recorded, **blocked** on UK-01 | IDs and a fixed provider code only; 1001/1002 provider names fixed in PK-EVENTS (BL-1140, built, not live-verified) | `blackbox/events_providers.go` |
| App pool current state | recorded (built, not live-verified) | APP_POOL_WAS for every pool, selected or not, running or stopped: state number, worker processes, and the totals of worker failures, startup failures, ping failures and recycles, every sample, rows keyed by pool in the `http` group (PK-COUNTERS BL-1153); also events and w3svc and was service state | `blackbox/http.go` (`appPoolWASCounters`), `blackbox/facts.go:159` |
| WAS and System events (recycle, rapid-fail, resource exhaustion) | recorded, **blocked** on UK-01 | IDs only, no text | `blackbox/events.go:30` |
| Application Error 1000-1002, .NET Runtime 1026 | recorded, **blocked** on UK-01 | IDs only | `blackbox/events.go:30` |
| HTTPERR log | partly | path and size only | `blackbox/paths.go:78`, `sources_discover.go:63` |
| IIS site logs | partly | found by reading applicationHost.config; catalogue of files only, content not opened | `blackbox/sources_discover.go:306`, `logs.go:18` |
| Failed request tracing (FREB) | partly | path only | `blackbox/paths.go:81` |
| Bindings, pool settings, limits | missing | config path listed, content not read except log folders | `blackbox/sources_discover.go:300` |
| Per-site web service counters (connections, bytes, 503s) | missing | not found | none |
| Crash dumps | recorded | name, size, time, target | `blackbox/dumps.go:50` |
| IIS version and w3svc and was state | recorded | hourly facts | `blackbox/facts.go:159` |
| Certificate end dates | recorded | up to 200, computer Personal store | `blackbox/facts_windows.go:185` |

## 5. .NET, ASP.NET and the API (8 items): recorded 4, partly 1, missing 3

| Item | Status | What exists | Where |
|---|---|---|---|
| ASP.NET (Framework): requests queued, rejected, wait time, restarts, current | recorded, NLV (BL-691 part 1: opens the `ASP.NET` object, else `ASP.NET v4.0.30319`, each counter independent; an absent object is a quiet "not applicable" with a plain reason in the diagnostics log) | machine-wide, NLV | `blackbox/aspnet.go` |
| CLR (Framework): GC generations, % in GC, allocation rate, contention, threads, exceptions | partly | selected targets only, Framework only | `blackbox/clr.go:20` |
| Per-process CPU, working set, private bytes (`proc10`) and I/O, page file, virtual bytes (`procIO`) of selected targets | recorded, NLV | every selected pool or service whatever its runtime (Framework, .NET Core and later, unknown), joined by PID and start time; an empty round names its reason in the round log (`empty(no-matching-process)`) | `blackbox/proc10.go`, `procio.go` |
| Top processes (10 by CPU, 5 by working set) | recorded | pid, name, CPU, working set, private bytes, handles, threads | `blackbox/sample.go:19` |
| .NET Framework version and runtime error events | recorded | facts plus events 1026 and 1000 (events blocked on UK-01) | `blackbox/facts.go`, `events.go` |
| .NET Core and .NET 5+ runtime counters (System.Runtime via EventPipe) | missing | `internal/dotnetdiag` exists only behind the manual `diag-probe` command; not in the recording loop (BL-110) | `cmd/unravis-blackbox/main.go:105` |
| ASP.NET Core and Kestrel counters | missing | none | none |
| Per-request API timing and status codes | missing | nothing on the app side; nearest signals are HTTP queue age and ASP.NET wait time | none |

## 6. Host and OS (18 items): recorded 13, partly 4, missing 1

| Item | Status | What exists | Where |
|---|---|---|---|
| CPU | recorded | busy %, queue, privileged, DPC, interrupt, context switches; busiest single core (highest per-processor % Processor Time, % DPC Time, % Interrupt Time, PK-COUNTERS BL-1150, built, not live-verified; optional in the same query, so a Processor object that cannot expand leaves only these maxima absent) | `blackbox/sample.go:35`, `diskcpu.go:15` |
| Memory available and committed | recorded | each sample; commit limit, % of it committed, and the machine's handle, process and thread totals from the same GetPerformanceInfo read (PK-COUNTERS BL-1151, live-verified on Windows 11, 2026-12-17) | `blackbox/sample.go:36`, `blackbox/collector.go` (`hostTotals`) |
| Memory pressure | recorded (always on) | hard faults, pools, page file, page file peak (BL-1151), standby, modified, free | `blackbox/mempressure.go:15` |
| Disk queue and latency (total) | recorded | each sample | `blackbox/extras_windows.go:41` |
| Per-disk read and write split | recorded | each sample | `blackbox/diskcpu.go:15` |
| Disk free space | partly | the recordings volume only, not each volume | `blackbox/sample.go:40` |
| Network and TCP | recorded | bytes, output queue, discards, errors, retransmits, resets, failures | `blackbox/tcp.go:16`, `sample.go:38` |
| Top processes | recorded | see section 5 | `blackbox/sample.go:19` |
| Windows events | partly, **blocked** on UK-01 | allowlist of (provider, ID) pairs only, not the full System or Application logs; each entry has a fixed provider code read back with a plain meaning. PK-EVENTS (BL-1140, built, not live-verified) added storage-miniport resets (129), restarts (41, 6005/6006/6008, 1074), service deaths (SCM 70xx), port exhaustion (4227/4231), clock changes and time sync, firmware CPU limits (37), hardware errors (WHEA), DNS timeouts and Netlogon. Limit (R-09): 129 is read only from the 20 miniport names in the fixed list; a reset from an unlisted driver (for example Dell PERC megasas2i/megasas35, HPE HpSAMD, VirtIO vioscsi, none checked) is not recorded, so no 129 row is not proof of no resets; the CLI and MCP answers say so. If the event service refuses the structured query the recorder falls back and notes `events-query-fallback` in the manifest (R-10); in the `flat` form only the original storage, WAS and crash rows are read | `blackbox/events_providers.go` |
| Process starts and exits per interval (research C20) | built, NOT live-verified (BL-1160) | count of processes started and ended since the previous process read, from the same enumeration as the top lists, keyed on (PID, creation time) so a reused PID is one exit and one start; up to 10 distinct image names of the started ones (no path, no command line) plus a count of the names left out, only with the `all` process scope (with a top-N scope, the default, counts only: R-12). First read of a run is marked `procBaseline` (no counts). **Limit:** a process that starts and ends between two reads is never seen; a process whose creation time is unreadable is keyed on its PID only. Read back: host series lines `procStarts`/`procExits`, `processStarts` list in the series answer and MCP `blackbox_get_series` (processes group), importer counters `Blackbox Processes` and `process-start` events | `blackbox/procchurn.go`, `server/blackbox_series.go`, `importer/bbsource/procs.go` |
| Windows events | partly, **blocked** on UK-01 | allowlist of IDs only, not the full System or Application logs | `blackbox/events.go:30` |
| VM (ballooning, steal) | partly | ballooned MB only; `stealPct` exists but is never written | `blackbox/vm.go:21`, `groups_types.go:220` |
| Facts: OS build, versions, services, pending reboot, time zone, last boot time, link speed (BL-820, BL-821; unverified live) | recorded | hourly | `blackbox/facts.go:19` |
| Windows service state per reading (BL-1008) | recorded (built, **unverified live**) | collector `host.services`, group `services`, on by default: every reading (15 s by default; a missing reading is a gap, never a state) the state of each watched service in words (running, stopped, paused, starting, stopping, resuming, pausing, not installed; could not be read has no row), when it last changed, how often it came up again since the recorder started, and the exit code while stopped. Default list: IIS, SQL Server and its named instances, SQL Server Agent, Redis or Memurai, MongoDB, the three Unravis services; up to 8 exact names added with `config set services.watch add <name>`; at most 16 a reading. Names, states, times, counts and exit code only: never a path, command line or account. Windows' own event log entries about services stay numbers only in the events row and are not recorded by this group. Read back: `unravis blackbox series --group services`, `blackbox events`, `blackbox coverage`, the MCP and Code mode twins, `unravis ops blackbox --group services`; the owner approved the chart prototype on 27 Dec 2026 (decision page round 6) and the dedicated chart lane is not built yet (BL-1008 P-11); until then the chart picker shows the services lines through the generic group. See [SERVICE-STATE.md](SERVICE-STATE.md) | `blackbox/services.go`, `services_model.go`, `server/blackbox_series_services.go` |
| Paths: logs and config files (exists, size, time) | recorded | hourly, plus `paths.extra` | `blackbox/paths.go:78` |
| Extra counters the owner adds | recorded (opt-in) | any Windows counter path | `blackbox/extracounters.go:16` |
| Crash dumps | recorded | list only | `blackbox/dumps.go:50` |
| Salt minion | partly | service state hourly in the facts, log and config paths; no version or master. Not on the default list of the Windows services collector (BL-1008 D-1 A): `unravis-blackbox config set services.watch add salt-minion` records its state at every reading (built, unverified live) | `blackbox/facts.go:159`, `paths.go:88`, `blackbox/services.go` |
| Time sync (w32tm offset) | recorded (built, not live-verified) | Windows Time Service: computed offset and NTP round trip (microseconds), clock frequency adjustment (ppb), every sample, in the `memPressure` query as `memPressure.timeSync`; absent on hosts without the counter object (PK-COUNTERS BL-1152) | `blackbox/mempressure.go` |
| Scheduled tasks, hotfixes, firewall, DNS | missing | none | none |
| Recorder self-cost | recorded | CPU, heap, private bytes in the run record; widens the interval 15, 30, 60 s under load | `blackbox/budget.go`, `selfstat.go` |

## 7. Blocked on BG-SRV-UK-01 (live read 28 Nov, rc.69, read-only)

- `aspnet` and `clr` groups showed `skipped` with 0 ms (BL-691 part 1). Cause from code: the groups opened their counters strictly, so one missing counter or counter object failed the whole group, three failures put it into back-off, and the round log then printed `skipped`. Fixed in code with tolerant opens and a plain "not applicable" reason; NOT live-verified on UK-01 (see ROOT-CAUSE-SCENARIOS.md BL-691).
- `events` group times out: `events:1000:timeout` (the group budget is 1 s, `budget.go:17`). So no WAS, Application Error or .NET Runtime events are recorded there.
- The SQL service `UnravisBlackboxSql` is not installed and does not start on its own (BL-604, BL-692). So **none of the section 1 service samplers record there**: no waits, requests, schedulers, file stats, tempdb, extras or qhash.- `sqlHost` (the 13 Windows counters) works there. So PLE, batch requests, blocked processes, deadlock rate and the other 10 do record.
- Redis, IIS and SQL log locations show up in `sources.json` as paths only. No Redis figures were confirmed live.
- The self-update on BG-SRV-UK-01 is off (BL-763); it runs rc.69.

## 8. Totals

| Source | Items | Recorded | Partly | Missing |
|---|---|---|---|---|
| SQL Server (Brent-style areas, unverified list) | 21 | 6 | 9 | 6 |
| Redis | 12 | 6 | 2 | 4 |
| MongoDB | 6 | 0 | 0 | 6 |
| IIS and HTTP.sys | 14 | 8 | 4 | 2 |
| .NET, ASP.NET, API | 8 | 4 | 1 | 3 |
| Host and OS | 18 | 13 | 4 | 1 |
| **All** | **79** | **37** | **20** | **22** |

"Recorded" counts what the code does. Two items are also blocked on UK-01 (events twice; aspnet and clr were fixed in code for BL-691 part 1 but are not live-verified), and every SQL service item is blocked there until the service is installed.

## 9. Where WHOLE-STACK.md is out of date

- It says Redis is not in the Blackbox (lines 34, 41). Built: `blackbox/redis.go`, `bbredis`, `set-redis-password`, collector `redis.info`. CONFIG GET and the Redis log tail are not built.
- It says "about 20" SQL extras and omits memclerks, factsdb and factscfg. There are 17 kinds.
- It lists collector ids such as `sql.waits` and `redis.slowlog`. The real catalogue has 18 ids (`blackbox/catalogue.go:47`): no per-DMV ids, Redis is one id.
- It plans a `w32tm` collector. Not built.
- `diag-probe` is a manual test command, not wired into the recorder.
- The `system_health` reader is still a stub, as it says.

## 10. Possible fault found while reading

On a host with no SQL Server, `sqlHost` returns nothing and `groups.go:679` adds "sqlHost" to the sample's `Missing` list. That would show a false "missing" on non-SQL hosts. Read from code only, not confirmed (BL-805).

Gaps are in `docs/BACKLOG.md` as BL-790 to BL-810. Anything that needs a new collector or agent is marked deferred and waits for nachi's go.
