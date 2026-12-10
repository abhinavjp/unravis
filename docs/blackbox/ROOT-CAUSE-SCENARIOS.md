# Blackbox root-cause scenarios and gaps

Date: 2026-11-29. Repo read: `D:\Scratch\wt-cb` at 6dae8719 (read-only). One bounded web pass (about 17 sources, listed at the end).

Goal from the owner: when CPU, memory, network or anything else spikes, the recording must show WHEN and WHAT rose first, isolate the component, find what blocks, and name the culprit (for example a SQL query), even when the host is saturated. The recorder must stay small: own CPU under 1% of one core, heap about 4 MB.

Rules applied (`docs/blackbox/LOAD-NOT-DURATION.md`): slow is not failure; limit our load, not the server's duration; reads are light, one in flight, bounded in bytes and rows; core sampling is never thinned; only optional heavy collectors back off, on our own overspend, with a marker; every new SQL statement needs a server-load note and a row cap (`internal/bbsql/cost_budget_test.go`).

## How to read this file

State tags used in every "Today" line:

- **R** = recorded by code in this repo.
- **X** = collected by an SQL extra sampler but not read back or shown yet (BL-792).
- **S** = needs the separate SQL service (`UnravisBlackboxSql`), which is not installed on BG-SRV-UK-01 (BL-791) and has no verb to switch profile (BL-808).
- **N** = not collected at all.

Verification: only items observed on BG-SRV-UK-01 (rc.69) are live-verified. Everything else is **NLV** (not live-verified; read from code or docs). Known live facts on UK-01: the `aspnet` and `clr` groups showed `skipped` (BL-691, code fix made, not yet live-verified; verify with `typeperf -qx "ASP.NET"`, `typeperf -qx "ASP.NET v4.0.30319"` and `typeperf -qx ".NET CLR Memory"` on UK-01; the recorder diagnostics log writes a `group ... state=not-applicable why=...` line at start when the server has no such counters); the `events` group times out (`events:1000:timeout`, BL-604, BL-804); own CPU is 1.0 to 1.4% of one core, over budget (BL-813); self-update is off.

Footprint numbers in this file are estimates from reading the code and the SQL being added. None was measured.

Cost scale: **L** = a few extra numbers on an existing read, no new syscall class. **M** = one extra bounded read per cadence or a new light sampler. **H** = new collector or agent, ETW or trace, or a heavy server-side read.

Already in progress and NOT duplicated here: BL-811 and BL-813 (named in the brief; BL-811's text was not found in `docs`, so it is not described).

### Prerequisite gates (not scored in the ranking)

Many SQL items below are already written but cannot help yet:

1. BL-791: install the SQL service on UK-01.
2. BL-808: a verb to switch the SQL profile (standard, everything, deep).
3. BL-792: decoders and screens to read back the 17 extra samplers.

Until these three land, every SQL row marked X or S is invisible to the investigator.

### What the recorder reads today (short map, verified in code)

- Core, every 15 s (`diskcpu`, `mempressure` are Always): CPU, available and committed memory, disk queue and latency (PhysicalDisk per instance counters; whether per-instance values are stored is not verified), reads/writes per second, split IO, processor queue length, % privileged, % DPC, % interrupt, processor utility, processor performance (the speed against the normal speed: under 100 is throttling or power saving, over 100 is boost), context switches/s, pages input/s, pool paged and nonpaged, paging file %, page faults/s, standby, modified and free lists, network in/out, free space of the recordings volume only, top 10 processes by CPU and top 5 by working set (pid, name, CPU, working set, private bytes, handles, threads).
- TCP (`host.tcp`): retransmits/s, resets, connection failures, NIC output queue, packets discarded, outbound errors, TCP state counts from `GetTcpTable2`. Only the state field is read (`tcp.go:46`, `tcptable_windows.go`). The dynamic port range is not read.
- IIS and HTTP.sys: HTTP Service Request Queues (CurrentQueueSize, MaxQueueItemAge, RejectedRequests, ArrivalRate); selected pools: Active Requests, Active Threads, WAS ping latency, worker PID and start time (recycle detection).
- ASP.NET Framework: Requests Queued, Rejected, Wait Time, Application Restarts, Current. CLR (.NET Framework only, selected targets): gen sizes, LOH, % Time in GC, allocated bytes/s, contention rate, physical threads, exceptions/s. `procIO` for selected targets: IO read/write bytes/s, page file bytes, virtual bytes.
- Events (`events.go`, allowlist, IDs and numbers only, no text, record caps, no elapsed-time cut): System disk/Ntfs/volmgr {7, 9, 11, 15, 51, 55, 57, 98, 129, 140, 153}; Resource-Exhaustion-Detector 2004; WAS {5002, 5009, 5011, 5013, 5021, 5057, 5074, 5079, 5080, 5117, 5186}; Application Error 1000-1002; .NET Runtime 1026.
- Hourly facts: services, versions, pending reboot, certificate end dates (up to 200). Dumps: list only. HTTPERR, IIS log and FREB: paths only, no content.
- VM: only `\VM Memory\Memory Ballooned in MB`. `stealPct` exists in `groups_types.go:220` but is never written.
- SQL host path (`sqlHost`, 13 Windows counters, no login): batch requests/s, user connections, lock waits/s, processes blocked, memory grants pending, page life expectancy, free list stalls, compilations, recompilations, deadlocks/s, lock wait time, log flush wait time, forwarded records.
- SQL service path, Standard profile (**S**): `bb:waits` (top 20 cumulative waits, 60 s), `bb:requests` (wait-type groups with task count, max wait, blocked count, distinct head blockers, max block time; no session id, no query hash; 15 s), `bb:schedulers`, `bb:semaphores`, `bb:tempdb` (session space totals), `bb:filestats` (per database_id and file_id stalls, no names), `bb:ag`, `bb:hadr`.
- SQL service path, Everything or Deep (**S + X**): 17 extras. `bb:perfctr` (about 63 counters including PLE, grants pending, compiles, recompiles, full scans, page splits, lock escalations, lock waits, deadlocks, tempdb free space, version store, longest transaction, errors, log flushes, log growths, log % used), `bb:mem`, `bb:memclerks`, `bb:conns`, `bb:trans`, `bb:waiting`, `bb:agdetail`, `bb:locks`, `bb:facts`, `bb:factsdb`, `bb:factscfg`, `bb:grants`, `bb:workers`, `bb:pendingio`, `bb:latches`, `bb:rg`, `bb:qhash` (Deep). `bb:qtext` (TierText, scrubbed text, 5 min) is unlocked only by deep plus `sql.queryText`, and its files are not served (BL-575).
- `bb:health` (system_health ring buffer) is OFF as a load decision (BL-790). A cheaper read is BL-810 (deferred).
- `sql.errlog`: 4 patterns (errors with severity, startup, shutdown, slow I/O).
- Redis (`internal/bbredis`, local 127.0.0.1, own RESP client, all NLV): INFO (30 numbers, 6 words; includes used_memory, maxmemory, fragmentation ratio, evicted_keys, rejected_connections, blocked_clients, latest_fork_usec, rdb_bgsave_in_progress, aof_rewrite_in_progress, rdb/aof status words), commandstats top 32 per minute, SLOWLOG up to 64 entries (command name and duration; first argument opt-in), LATENCY LATEST and CLIENT LIST counts (opt-in).
- Mongo: nothing in Blackbox (BL-797). Web API: no per-request timing or status codes (BL-800); the `internal/dotnetdiag` EventPipe package runs only behind the manual `diag-probe` (BL-110, BL-799).
- Lint limits that shape what can be added (`internal/bbsql/allowlist.go`): one SELECT, constant text, TOP cap, numbers only. Banned whole words include backup, restore, exec, set, union, declare, while. Banned column substrings include sql_text, query_plan, input_buffer, `_handle`, statement_, resource_description, program_name, host_name, login, physical_name. `query_hash` and `blocking_session_id` are not banned. `query_plan_hash` contains the banned substring `query_plan`, so it would be rejected today (read from the list; not tested).

---

## 1. CPU spike (which process; SQL vs IIS vs AV vs other)

- **Symptom:** host CPU near 100%, slow pages, queues grow.
- **First signals, in order:** Processor Queue Length and Processor Utility rise (a Processor Performance well under 100 while they rise means the CPU was throttled, not just busy); context switches/s rise; the top-10 process list shows who owns the CPU. If it is the SQL process, batch requests/s may stay flat while SOS_SCHEDULER_YIELD waits grow. If it is w3wp, IIS active requests and ASP.NET requests current climb. If it is the antivirus process (MsMpEng), % privileged and disk reads rise with no matching request growth.
- **Isolate the component:** compare top-10 CPU per process (sqlservr vs w3wp vs MsMpEng vs other) with % privileged, % DPC and % interrupt (kernel, driver and network-card load show here, not in a process).
- **Drill to the culprit:** SQL: top queries by CPU delta (`bb:qhash`, Deep) and, with text, `bb:qtext`. IIS: which pool (selected pools only), then which request (no per-request data, BL-800). Antivirus: Defender's own performance recording (`New-MpPerformanceRecording`, `Get-MpPerformanceReport`) lists top files, paths and extensions by scan time; platform 4.18.2108.7 or later.
- **Today:** process CPU split R (UK-01 verified: top-10 list present). Kernel split counters R. SQL per-query CPU: X + S (Deep only; BL-791, BL-808, BL-792). SQL process CPU as SQL sees it (ring buffer scheduler monitor): N (BL-793, deferred). Antivirus: only the MsMpEng row in the top-10 list; no scan start/end event, no path, no scan type: N.
- **Gap:** (a) a newly hot query is missed by `bb:qhash` until it climbs into the cumulative top 50 (it orders by cumulative CPU). (b) no per-IIS-request or per-site CPU (BL-798, BL-800). (c) no antivirus scan start/end marker.
- **Cost to close:** (a) change the ordering to the per-interval delta in the existing statement: same row cap (50), no new statement; server load unchanged to slightly lower; no new memory or disk. Cost L. (b) see scenario 17. (c) add Defender scan start/end event IDs to the events allowlist (BL-804): cost L (a few numbers per scan). Defender's own performance recording is an ETW trace: cost H, on demand only, never always-on.

## 2. Memory pressure and leaks

- **Symptom:** available memory falls, paging, process restarts, out-of-memory errors.
- **First signals, in order:** committed bytes and the paging file % climb; available memory and standby list shrink; pages input/s and page faults/s rise; disk latency rises on the paging disk; Resource-Exhaustion-Detector 2004 fires.
- **Isolate:** top-5 by working set and private bytes (a leak is a steady climb of one pid); `procIO` page file bytes and virtual bytes for selected targets; handles and threads per process; pool paged and nonpaged bytes (driver leak) from `mempressure`. Inside SQL: memory clerks and grants.
- **Drill:** for .NET: gen sizes and LOH (CLR counters, Framework only). For SQL: `bb:memclerks`, `bb:mem`, `bb:grants`. For a leaking native process: a dump (list only today).
- **Today:** host memory, process memory, handles, pool, standby, paging: R (UK-01 verified). Resource-Exhaustion 2004: R. CLR gens (Framework, selected targets): R, NLV. SQL clerks, mem, grants: X + S. SQL memory grants pending and PLE from `sqlHost`: R.
- **Gap:** (a) no per-process growth rate or "leak suspect" mark (derivable at read time from private bytes; no new collection). (b) .NET Core/.NET 10 process heap and GC memory counters (gc-committed, fragmentation): N (BL-799). (c) no commit limit headroom per process.
- **Cost:** (a) read-time only: no recorder cost. (b) BL-799: EventPipe or counters attach per process; cost M to H, new collector, owner go. (c) none worth building.

## 3. GC pauses

- **Symptom:** latency spikes of tens to hundreds of ms in all requests of one app at once; CPU may look normal.
- **First signals:** % Time in GC rises; Gen2 and LOH sizes jump; allocated bytes/s high; request latency tails widen; thread count may rise.
- **Isolate:** which process: CLR counters for selected targets (.NET Framework); `proc10` gives CPU, working set and private bytes for every selected target, Framework included (NLV); for .NET Core and .NET 10 it is the only per-process source.
- **Drill:** .NET counters `time-in-gc`, `alloc-rate`, `gen-0/1/2-size`, `gc-fragmentation`, `gc-committed` and, from .NET 8, `total-pause-time-by-gc` (Microsoft Learn, available counters). Culprit allocation sites need a trace or dump: outside always-on scope.
- **Today:** Framework: R, NLV (`clr.go`). .NET Core: N (BL-799; `internal/dotnetdiag` runs only through manual `diag-probe`, BL-110). ASP.NET group did not open on UK-01 (BL-691): fixed in code with tolerant opens, NLV on UK-01.
- **Gap:** no GC pause time for any runtime; no GC counters for .NET Core / .NET 10 apps (the main Web API case).
- **Cost:** BL-799: one in-process counter session per selected target, about one sample per 15 s; memory and CPU small but non-zero per target; it is a new collector, so owner go. Estimate M. Do not poll more than once per second (Microsoft states counters are not designed for that).

## 4. Thread-pool starvation

- **Symptom:** requests queue, latency grows in steps, CPU stays LOW (well under 100%), thread count slowly climbs.
- **First signals, in order (Microsoft guidance):** thread count rises slowly while CPU is well below 100%; request or work-item queue length grows; completed work items per second stay low. A stable thread count above about 3 times the core count suggests code is blocking threads. Sync-over-async is the most common cause.
- **Isolate:** ASP.NET Framework: Requests Queued, Request Wait Time, CLR physical threads, IIS Active Threads. HTTP.sys queue (CurrentQueueSize, MaxQueueItemAge) shows requests waiting before IIS.
- **Drill:** `dotnet-stack`, `dotnet-dump`, or `dotnet-trace` with the `WaitHandleWait` event (.NET 9) to find the blocking call. Also see SQL: if requests wait on SQL, `bb:requests` shows many tasks in one wait type.
- **Today:** Framework counters: R, NLV, the UK-01 `aspnet` skip (BL-691) is fixed in code, NLV. HTTP.sys queue R. IIS Active Threads and Active Requests (selected pools) R. .NET Core thread-pool queue length, thread count and lock contention: N (BL-799).
- **Gap:** no thread-pool queue length for .NET Core; no stack at the moment of starvation; the working `aspnet` group on UK-01.
- **Cost:** fix BL-691: cost L (existing counters). BL-799: as scenario 3. Stack capture (BL-110): H, manual and on demand only; do not run on a saturated host without the owner.

## 5. SQL blocking, deadlocks, long waits, tempdb, log growth, missing index, plan regression, parameter sniffing

- **Symptom:** requests stall while CPU is low; timeouts in the Web API; a few sessions hold everyone else.
- **First signals, in order:** lock waits/s and processes blocked rise (`sqlHost`, no login needed); lock wait time rises; then batch requests/s drops; LCK_M_* waits grow in `bb:waits`/`bb:requests`; for tempdb: tempdb free space falls, version store grows, PAGEIOLATCH and allocation waits; for log: WRITELOG waits, log flush wait time, log % used, log growths; for missing index or plan regression: CPU and PAGEIOLATCH rise, full scans and page reads rise while batch requests/s stay flat.
- **Isolate:** `sqlHost` tells you SQL is the component; wait-type groups tell you the class (lock, IO, CPU, memory grant, log); `bb:filestats` tells which database_id/file_id stalls; `bb:tempdb` tells whether tempdb space is the issue.
- **Drill to the culprit:** the root blocker is the session with `blocking_session_id = 0` that others wait on; its `query_hash` identifies the statement. `sys.dm_exec_requests` exposes blocking_session_id, wait_type, wait_time, query_hash, query_plan_hash, cpu_time, command, percent_complete. Special blocking values: -2 orphaned distributed transaction, -3 deferred recovery, -4 and -5 latch owner unknown. Needs VIEW SERVER STATE (VIEW SERVER PERFORMANCE STATE on 2022 and later). Plan regression: Query Store (SQL Server 2016 and later; on by default only for new databases from 2022) keeps plans, runtime stats and wait stats, and can show regressed queries. Parameter sniffing shows as one query_hash with two very different CPU per execution; needs plan identity.
- **Today:** `sqlHost` 13 counters: R, NLV on UK-01 (BL-805 notes a possible false "Missing" for it). Wait groups and blocked counts: S (not installed on UK-01, BL-791). `bb:requests` records distinct head blockers and max block time but NOT the blocker's session id and NOT its query hash. `bb:waiting`: wait-type groups, no chain depth, no session id: X + S. `bb:perfctr` lock waits, deadlocks, tempdb, log: X + S. `bb:qhash` TOP 50 by cumulative CPU with per-interval deltas, no text: X + S, Deep. Deadlock detail (graph): N (BL-790 `bb:health` off; BL-810 deferred). Query Store and missing-index counts: N (BL-794 deferred).
- **Gap:** (a) no root-blocker identity or its query hash. (b) qhash ordering (see scenario 1). (c) no plan identity: `query_plan_hash` is banned by the lint substring `query_plan`; plan regression and sniffing need either Query Store (BL-794) or a lint change that needs an owner decision. (d) no deadlock detail. (e) tempdb and log growth are only readable after BL-792.
- **Cost:** (a) add `blocking_session_id` and `query_hash` of the head blocker as numbers to the existing `bb:requests` statement; same row cap, no new statement; server load unchanged in kind (a DMV already read); cost L. Whether the lint accepts the exact SELECT is unverified, but neither name is on the banned list. (b) cost L. (c) Query Store read: M on the server (a read of its views, row-capped). (d) BL-810 reads the `event_file` target: M, deferred. (e) BL-792: read-time only, no recorder cost.

## 6. Backups and scheduled jobs

- **Symptom:** a repeating spike at the same hour: disk and IO latency up, SQL IO waits, slowdowns, sometimes log growth.
- **First signals:** disk queue and latency rise on the data or backup volume; IO bytes of the SQL process (`procIO`, selected targets) rise; BACKUPIO, BACKUPBUFFER or ASYNC_IO_COMPLETION waits appear; log growth if a log backup stalls.
- **Isolate:** time pattern (same minute every day), then the process (sqlservr, a backup agent, a scheduled task) from the top-10 list and `procIO`.
- **Drill:** inside SQL, `sys.dm_exec_requests.command` equals BACKUP DATABASE, RESTORE or DBCC CHECKDB, and `percent_complete` is set for those. Job names and history are in msdb (BL-795, deferred, needs msdb). Outside SQL: Task Scheduler (BL-801, deferred).
- **Today:** disk and process IO: R, NLV. SQL IO waits (top 20 cumulative): S. `bb:perfctr` has no Backup/Restore Throughput counter (grep of the extras: zero matches). No command or percent_complete read: N. Jobs and backups from msdb: N (BL-795). Scheduled tasks: N (BL-801). Whether `bb:waits` top 20 surfaces BACKUPIO on a busy server: unverified.
- **Gap:** no marker that a backup, restore or CHECKDB is running now, no percent_complete. Whether a `command = 'BACKUP DATABASE'` literal passes the lint is unverified (`backup` is a banned whole word at `allowlist.go:293`; how the lint treats string literals was not checked). A safer shape is to record only the numeric `percent_complete` and a count of requests where it is not null, with no command text.
- **Cost:** add a count and max of `percent_complete` to the existing request read: L; no msdb. Full job history: BL-795 (M, owner go, needs msdb rights).

## 7. Antivirus scans

- **Symptom:** CPU and disk read spikes from MsMpEng or a third-party scanner, often after file drops or on a schedule; IIS and SQL file reads slow.
- **First signals:** % privileged and disk reads rise with no matching rise in requests; MsMpEng appears in the top-10 CPU list; file open latency rises in apps.
- **Isolate:** top-10 process list R (MsMpEng by name). A third-party scanner appears only if it ranks in the top 10.
- **Drill:** Defender performance recording (`New-MpPerformanceRecording`, ETW provider Microsoft-Antimalware-Engine; `Get-MpPerformanceReport`) lists top files, paths, processes and extensions by scan time (Microsoft Learn, needs platform 4.18.2108.7 or later). Event IDs for scan start and end are from recall, unverified.
- **Today:** process row only: R. Scan start/end events: N (the events allowlist has no Defender source). Exclusion list: N.
- **Gap:** no scan-in-progress marker and no scan-type or schedule signal.
- **Cost:** Defender scan start/end event IDs through the events allowlist (BL-804): L, but confirm the IDs on a real host first (unverified). The performance recording is H (ETW, disk writes) and on demand only; recommend never always-on.

## 8. Disk saturation and latency

- **Symptom:** queue length up, sec/read and sec/write up, everything that touches disk is slow.
- **First signals:** disk queue and sec/Read or sec/Write rise; split IO rises (fragmentation or misaligned IO); SQL PAGEIOLATCH, WRITELOG, IO completion waits rise; disk events (Disk 7/9/11/15/51/55/57, Ntfs 98, 129, 140, 153) may fire.
- **Isolate:** which volume (PhysicalDisk per instance); which process (`procIO` for selected targets; top 10 does not include IO); inside SQL `bb:filestats` (database_id and file_id stalls), `bb:pendingio`.
- **Drill:** process IO bytes/s for the heavy process; SQL file stall per file; free space of the volume (log or tempdb filling).
- **Today:** disk counters R (UK-01 verified); disk events R (but `events` group times out on UK-01, BL-604/BL-804); `procIO` selected targets R, NLV; filestats S; pendingio X + S; free space of the recordings volume only R.
- **Gap:** free space for every volume (BL-802, can build); IO by process for all processes (only selected targets today); events reader reliability on UK-01.
- **Cost:** BL-802: one `GetDiskFreeSpaceEx` per volume on the hourly or 60 s cadence: L. IO for all processes: a per-process IO counter read for 300+ instances is not cheap (counters are not designed for fast polling); keep selected targets and add the top disk-IO process only if measured cheap: M.

## 9. Network saturation

- **Symptom:** slow transfers, retransmits, client timeouts, Redis or SQL client delay.
- **First signals:** bytes in/out near link speed; NIC output queue length; Segments Retransmitted/s; Packets Received Discarded and Outbound Errors; TCP resets and connection failures; SQL ASYNC_NETWORK_IO waits (client slow to consume results).
- **Isolate:** host-level counters; whether the load is inbound or outbound; which remote (not recorded).
- **Drill:** per-process network use needs ETW (not collected). Socket counts per process come from the same `GetTcpTable2` buffer the recorder already reads (owning PID is a field in the row; the recorder reads only the state field today, `tcp.go:46`).
- **Today:** `host.tcp` and `sample.go` netIn/netOut: R, NLV (UK-01 verification of the tcp group not confirmed in the files read). Link speed or utilisation percent: not verified in code (not found). Per-process sockets: N.
- **Gap:** no link-utilisation percent (cannot tell "high" from "saturated"); no socket count per process; no per-process network bytes.
- **Cost:** socket count per owning PID, top 5 only: parse one more field from an already-fetched buffer: L (no new syscall, a few numbers per sample). Link speed once per hour: L. Per-process network bytes (ETW): H, not recommended.

## 10. TCP port or ephemeral exhaustion and connection backlog

- **Symptom:** outbound connections fail or stall, "address already in use", many TIME_WAIT sockets, app cannot reach SQL or Redis.
- **First signals:** TIME_WAIT count grows; connection failures rise; Tcpip event 4227 (an outgoing connection reused a local port) and 4231 appear (IDs from the Microsoft port-exhaustion article and recall; 4231 unverified). The default dynamic range is 49152 to 65535 (about 16,384 ports) and TIME_WAIT lasts about 4 minutes (Microsoft Learn); `netsh int ipv4 show dynamicport tcp` shows the range. Registry tuning advice for this is community-sourced.
- **Isolate:** which process holds the sockets, and to which remote port (SQL 1433, Redis 6379, Mongo 27017, HTTP 80/443).
- **Drill:** socket counts per owning PID and per remote port.
- **Today:** TCP state counts (TIME_WAIT, ESTABLISHED and so on): R, NLV. Connection failures and resets: R. Dynamic range: N. Owning PID: N (not read). Tcpip 4227/4231: N (not in the allowlist). Listen backlog: N. HTTP.sys queue and rejected requests: R (the inbound side).
- **Gap:** range size, TIME_WAIT as a share of the range, per-PID socket counts, and the 4227/4231 events.
- **Cost:** range read once per hour via facts: L. Ratio computed at read time: none. Per-PID counts: as scenario 9: L. Event IDs: L (BL-804 territory).

## 11. App-pool recycles and crashes

- **Symptom:** a burst of 5xx or slow first requests, session loss, warm-up spikes.
- **First signals:** worker PID or start time changes (recycle detected); WAS events (5002, 5009, 5011, 5013, 5021, 5057, 5074, 5079, 5080, 5117, 5186); Application Error 1000-1002; .NET Runtime 1026; ASP.NET Application Restarts; Resource-Exhaustion 2004; HTTP.sys rejected requests.
- **Isolate:** which pool (PID change per selected pool).
- **Drill:** the recycle reason: IIS logs a reason through `logEventOnRecycle` (flags: Time, Requests, Schedule, Memory, IsapiUnhealthy, OnDemand, ConfigChange, PrivateMemory; the IIS 10 default logs all of them), recorded as a WAS event; crash: Application Error plus a dump (list only).
- **Today:** PID/start-time change and the WAS and Application Error IDs: R, NLV; but on UK-01 the events group times out (`events:1000:timeout`, BL-604, BL-804) and the `aspnet` group did not open (BL-691, fixed in code, NLV), so the first signal is weak there. Dump files: listed only.
- **Gap:** the recycle reason in numbers (the WAS 5074/5079/5080 and related IDs are in the list; the reason is in the event text, which is not read by design); IIS per-pool recycle settings (BL-798, deferred); all pools are not covered (selected pools only).
- **Cost:** none new for the reason beyond the existing allowlist; fix the events timeout (BL-604, BL-804 – cite only). Pool settings: part of BL-798 hourly facts: L.

## 12. Certificate and DNS delays

- **Symptom:** intermittent first-connection delays, TLS failures, errors after a certificate expiry, slow name lookups.
- **First signals:** outbound connection failures; slow first request after idle; Schannel events (IDs from recall, unverified); in .NET Core, `System.Net.NameResolution` DNS lookup duration and `System.Net.Security` TLS handshake duration counters (Microsoft Learn, available counters).
- **Isolate:** time of the delay against the connection failure counter; which remote.
- **Drill:** which certificate (expiry list); DNS server and lookup time (needs a probe or the .NET counters).
- **Today:** certificate end dates, hourly, up to 200: R, NLV. Schannel events: N. DNS config, lookup time, time sync (w32tm): N (BL-801, deferred). .NET Core DNS and TLS counters: N (BL-799). SQL service port and certificate pin: BL-811, in progress, not duplicated.
- **Gap:** no DNS latency, no Schannel failures, no clock offset.
- **Cost:** Schannel IDs through the allowlist (BL-804): L. BL-801 hourly facts: L, owner go. DNS timing probe: M (a lookup per cadence to a known name; avoid unless asked).

## 13. Windows patching and reboots

- **Symptom:** unexplained restart, services down, sudden CPU and disk load after patching (TiWorker, trusted installer, compression), a pending reboot left for days.
- **First signals:** a gap in samples; process start times reset; Kernel-Power 41 (unexpected reboot), 6005/6006/6008 (event log start/stop, unclean shutdown) and Windows Update client events (IDs from recall, unverified); TiWorker or TrustedInstaller high in the top-10 list.
- **Isolate:** whole host restart vs a service restart (Service Control Manager 7031/7034, unverified IDs).
- **Drill:** hotfix list with install dates; the pending-reboot flag; last boot time.
- **Today:** pending-reboot flag, hourly: R, NLV. Gaps in samples and process start times can be inferred at read time. SCM, Kernel-Power, 6005/6006/6008, Windows Update events: N (not in the allowlist). Hotfix list: N (BL-801). Uptime or last boot time: not found in a grep of `internal/blackbox` (an unverified negative).
- **Gap:** no reboot cause, no uptime stamp, no patch install list.
- **Cost:** event IDs (BL-804): L. Last boot time: one `GetTickCount64` or one WMI-free read per hour: L. Hotfix list (BL-801): hourly, L, owner go.

## 14. Noisy neighbour on a VM (steal)

- **Symptom:** the guest is slow with low guest CPU use, queue length high, no process to blame.
- **First signals:** Processor Queue Length rises while guest CPU does not; context switches and DPC time change; on VMware, guest-visible stolen time rises; ballooning (`Memory Ballooned in MB`) rises under host memory pressure.
- **Isolate:** guest counters cannot tell you the neighbour; they can show that the guest lost CPU.
- **Drill:** hypervisor side (outside Blackbox).
- **Today:** ballooned memory only: R. `stealPct` exists in `groups_types.go:220` but is never written. `vmprobe.go` lists 18 candidate counters including VMware's `\VM Processor\CPU stolen time`.
- **Gap:** steal is not recorded (BL-803, can build, VMware only). Hyper-V: web search found no guest-visible steal counter (host-side counters such as `Hyper-V Hypervisor Virtual Processor\% Total Run Time` and `CPU Wait Time Per Dispatch` exist); this is a search result, not tested, and the VMware guest claim is also unverified. Propose no Hyper-V fix.
- **Cost:** BL-803: one counter on the existing 15 s read: L.

## 15. Redis (slowlog, big keys, evictions, persistence fork, memory)

All Redis items are NLV; the Linux guidance below is unverified for the Windows Redis build in use.

- **Symptom:** latency spikes on cache calls, timeouts, evictions, memory growth.
- **First signals:** used_memory climbs toward maxmemory; evicted_keys rises; rejected_connections rises; blocked_clients rises; latest_fork_usec is high or a background save runs (rdb_bgsave_in_progress, aof_rewrite_in_progress); ops/s drops while CPU of the redis process rises.
- **Isolate:** the redis process in top 10 (CPU, working set); INFO numbers.
- **Drill:** SLOWLOG GET returns id, timestamp, microseconds, args (truncated at 32 by `slowlog-max-argc`), client address and client name; execution time excludes IO and network; thresholds are `slowlog-log-slower-than` and `slowlog-max-len`. KEYS and SORT are the classic slow commands. Fork cost shows in `latest_fork_usec`; transparent huge pages, swap, AOF fsync and expire cycles are other causes (Redis latency docs, Linux semantics).
- **Today:** INFO 30 numbers and 6 words (including the fields above), commandstats top 32 per minute, SLOWLOG up to 64 entries (command name and duration; first argument opt-in), LATENCY LATEST and CLIENT LIST counts (opt-in): R, NLV. CONFIG GET (to know the slowlog threshold and maxmemory policy), Redis log content, RDB/AOF size and age, per-database keyspace, big keys, cluster/Sentinel, remote hosts: N (BL-796, deferred). Keys are never read, by design, so big keys cannot be named without a new rule.
- **Gap:** unknown slowlog threshold (an empty slowlog may mean "threshold too high"); no persistence file size or age; no big-key signal.
- **Cost:** BL-796: CONFIG GET of a few named keys once per hour: L. Big keys: a SCAN or MEMORY USAGE walk is server load and conflicts with "keys never read": H, not recommended; the proxy is used_memory growth plus commandstats shifts.

## 16. Mongo (slow ops, locks, connection storms)

- **Symptom:** slow queries, lock waits, connection count spikes.
- **First signals:** connections current and available; operation counters; queue lengths; mongod CPU and memory in the top-10 list.
- **Isolate:** the mongod process (top 10 R); the collection.
- **Drill:** `currentOp` fields: `secs_running`, `waitingForLock`, `locks`, `opid`, `ns`, `planSummary` (COLLSCAN or IXSCAN). It needs the `inprog` privilege, `$ownOps` works without it, and the command is deprecated from 6.2 in favour of the `$currentOp` aggregation stage. The profiler has levels 0, 1, 2, a default slow threshold of 100 ms, a capped `system.profile` collection (default 1 MB), and can degrade performance because it writes; the slow-op log in the mongod log is an alternative with no profiler writes, and `sampleRate` exists. The MongoDB page gave no overhead statement; the last part of the currentOp page was not read.
- **Today:** only the process row: R. No Mongo collector (BL-797, deferred). The main app has a one-off `dbhealth/lane_mongo.go`, which is not Blackbox.
- **Gap:** all Mongo signals.
- **Cost:** BL-797: `serverStatus` numbers once per 15 s to 60 s: M; `currentOp` with a row cap: M. It is a new collector and needs the owner's go. Do not turn the profiler on from Blackbox (write path, H).

## 17. Web API slow endpoint and 5xx bursts

- **Symptom:** one endpoint slow, or a burst of 500/502/503, while the host looks fine or only partly stressed.
- **First signals:** HTTP.sys queue size and rejected requests; IIS Active Requests; ASP.NET Requests Queued and Wait Time (Framework); thread count; GC time; SQL waits and blocking (scenario 5); recycles (scenario 11); .NET Core: `Microsoft.AspNetCore.Hosting` current-requests, failed-requests, requests-per-second, and Kestrel connection-queue-length and request-queue-length.
- **Isolate:** which site and pool (selected pools only); whether the wait is before IIS (HTTP.sys), inside the app (thread pool) or downstream (SQL, Redis, Mongo).
- **Drill:** per-request URL, time-taken and status: IIS logs (time-taken, status), IIS Failed Request Tracing (buffers a request trace and writes an XML file per failed request, keyed by status code or time taken; the page read is an archived IIS 7 article), or .NET EventPipe.
- **Today:** HTTP.sys and selected-pool IIS counters: R. Framework ASP.NET counters: R; the UK-01 failure (BL-691) is fixed in code, NLV. HTTPERR, IIS log and FREB: paths only, no content. Per-request timing and status codes: N (BL-800). Per-site counters, HTTPERR and IIS log counts, time-taken: N (BL-798). .NET Core counters: N (BL-799).
- **Gap:** cannot name the slow endpoint or count 5xx by status; cannot say which site was affected.
- **Cost:** BL-798: read IIS log files for status counts and slow time-taken counts: bounded by bytes read (tail the last window; no parsing of text into the recording, only counts per status class and per site): M, disk read cost on a busy host, owner go. BL-800: per-request EventPipe or ETW: H. BL-691 fix: L.

---

## Gap ranking

Value = how much it helps find the exact culprit. Cost = footprint (CPU, memory, disk, IO, server-side load); estimates only. Tier: core (always on) or optional-heavy (can back off on our own overspend, with a marker). "Owner go" = deferred item in `docs/BACKLOG.md` that the project rules say must not be built without the owner's go (any new collector or agent).

| # | Gap | Root-cause value | Footprint cost | Existing BL id | Tier | Owner go needed |
|---|---|---|---|---|---|---|
| G1 | Root blocker's session id and query hash in `bb:requests` | H | L | none | optional-heavy (SQL service) | no |
| G2 | `bb:qhash` ordered by per-interval delta so a newly hot query shows | H | L | none | optional-heavy | no |
| G3 | UK-01 `aspnet` group skipped (queue, wait time, restarts); code fix made, NLV | H | L | BL-691 | core | no |
| G4 | Widen the events allowlist (Kernel-Power 41, 6005/6006/6008, SCM 7031/7034, Windows Update, Defender scan, Schannel, Tcpip 4227/4231) and fix the UK-01 events timeout | H | L | BL-804 | core | no (listed "can build") |
| G5 | Socket counts per owning PID (top 5) from the existing TCP table | H | L | none | core | no |
| G6 | Dynamic port range hourly plus TIME_WAIT share (read-time) | M | L | none | core (hourly facts) | no |
| G7 | Backup/restore/CHECKDB running now: count and max `percent_complete` (no text, no msdb) | M | L | none (msdb part: BL-795) | optional-heavy | no |
| G8 | Free space of every volume | M | L | BL-802 | core | no (listed "can build") |
| G9 | VM steal (VMware); Hyper-V has no guest counter | M | L | BL-803 | core | no (listed "can build") |
| G10 | Hourly facts: scheduled tasks, hotfixes, w32tm, DNS, firewall | M | L | BL-801 | core (hourly) | yes |
| G11 | Last boot time or uptime stamp (not found in code; unverified) | M | L | none | core (hourly) | no |
| G12 | Link speed once per hour (to turn bytes/s into percent used) | M | L | none | core (hourly) | no |
| G13 | Redis CONFIG GET (slowlog threshold, maxmemory policy), log, RDB/AOF size and age | M | L | BL-796 | optional-heavy | yes |
| G14 | IIS bindings, per-site counters, HTTPERR and IIS log counts, time-taken | H | M | BL-798 | optional-heavy | yes |
| G15 | Query Store and missing-index counts (plan regression, sniffing) | H | M | BL-794 | optional-heavy | yes |
| G16 | SQL process CPU as SQL sees it (ring buffer scheduler monitor) | M | M | BL-793 | optional-heavy | yes |
| G17 | Deadlock detail through `event_file` (cheaper than `bb:health`) | M | M | BL-810 | optional-heavy | yes |
| G18 | .NET Core / .NET 10 runtime counters (GC pause, thread-pool queue, exceptions, lock contention, DNS and TLS timings) | H | M | BL-799 | optional-heavy | yes |
| G19 | Mongo collector (currentOp, serverStatus) | H | M | BL-797 | optional-heavy | yes |
| G20 | Per-request Web API timing and status codes | H | H | BL-800 | optional-heavy | yes |
| G21 | Plan identity: `query_plan_hash` is rejected by the lint substring `query_plan`; needs a lint decision or Query Store | M | M | none (see G15) | optional-heavy | yes (lint change) |
| G22 | Defender performance recording (on demand only) | M | H | none | optional-heavy | yes |
| G23 | Per-process network bytes (ETW) | M | H | none | optional-heavy | yes; not recommended |
| G24 | Prerequisites for all SQL rows: install the SQL service on UK-01 | H | L | BL-791 | gate | n/a |
| G25 | Prerequisites for all SQL rows: profile-switch verb | H | L | BL-808 | gate | n/a |
| G26 | Prerequisites for all SQL rows: read-back of the 17 extras | H | L (read-time) | BL-792 | gate | n/a |
| G27 | `sqlHost` possible false "Missing" in the matrix | L | L | BL-805 | n/a | no |
| G28 | SQL slow-is-not-failure rules | M | L | BL-812 | n/a | no |
| G29 | Remaining wrong timeouts | M | L | BL-814 | n/a | no |

Items in progress and not duplicated: BL-811 (SQL service port and certificate pin) and BL-813 (core tier and own-overspend back-off).

Gaps marked "none" have no BACKLOG entry yet; the caller needs to add them (G1, G2, G5, G6, G7, G11, G12, G21, G22, G23). This file did not edit the BACKLOG.

### Top-10 build order (value per footprint, gates first)

Do first, in parallel with the top 10: the gates G24, G25, G26 (BL-791, BL-808, BL-792). Without them the SQL rows (1, 4, 5 below) cannot be seen on UK-01.

1. G3 BL-691: make the `aspnet` and `clr` groups work on UK-01 (part 1 code fix done, live check outstanding) (queue, wait time, restarts for the Web API case).
2. G1 Root blocker session id and query hash in `bb:requests` (the missing link from "blocked" to "the query").
3. G4 BL-804: widen the events allowlist and fix the UK-01 events timeout (reboots, crashes, service stops, port exhaustion, Defender and Schannel).
4. G5 Socket counts per owning PID (top 5), from the buffer already fetched.
5. G2 `bb:qhash` ordered by interval delta (newly hot queries are no longer missed).
6. G6 Dynamic port range hourly plus TIME_WAIT share.
7. G7 Backup, restore and CHECKDB running now (`percent_complete` count and max, no text, no msdb).
8. G8 BL-802: free space of every volume.
9. G9 BL-803: VM steal (VMware only).
10. G10 BL-801: hourly facts (scheduled tasks, hotfixes, w32tm, DNS); needs the owner's go.

Next tier (higher value but cost M or more and the owner's go): G14 BL-798, G18 BL-799, G15 BL-794, G19 BL-797, G20 BL-800.

---

## Things not verified

- All Redis, Mongo, IIS, CLR and SQL behaviour above is NLV; only UK-01 items are live-verified.
- BL-811's own text is not in `docs`; only the brief names it.
- Whether the lint accepts a `command`/`percent_complete` read, a `blocking_session_id` or `query_hash` addition, or a string literal containing a banned word was not tested (only the banned list was read).
- Whether the extras have their own approved-FROM lists; whether `bb:waits` top 20 surfaces BACKUPIO.
- Event IDs for Kernel-Power 41, 6005/6006/6008, SCM 7031/7034, WindowsUpdateClient, Defender scan start/end, Schannel, and Tcpip 4231 are from recall, not looked up.
- Uptime recording: a grep of `internal/blackbox` found nothing; it may exist elsewhere.
- Redis guidance is Linux-based; the Windows Redis build in use was not checked. Defender, Hyper-V and VMware guest claims are from search results only.
- The Tcpip 4227 page returned 404 on direct fetch; the numbers come from the Learn port-exhaustion article in search results.
- The IIS Failed Request Tracing page is archived IIS 7 material. The last part of the MongoDB currentOp page was not read. The Brent Ozar wait-stats page does not cover THREADPOOL, RESOURCE_SEMAPHORE or CXCONSUMER.

## Sources (web pass)

1. sp_BlitzFirst: https://www.brentozar.com/askbrent/
2. Wait stats reference: https://www.brentozar.com/sql/wait-stats/
3. `sys.dm_exec_requests`: https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-exec-requests-transact-sql
4. Query Store: https://learn.microsoft.com/en-us/sql/relational-databases/performance/monitoring-performance-by-using-the-query-store
5. Redis SLOWLOG GET: https://redis.io/docs/latest/commands/slowlog-get/
6. Redis latency: https://redis.io/docs/latest/operate/oss_and_stack/management/optimization/latency/
7. MongoDB currentOp: https://www.mongodb.com/docs/manual/reference/command/currentOp/
8. MongoDB profiler: https://www.mongodb.com/docs/manual/tutorial/manage-the-database-profiler/
9. .NET available counters: https://learn.microsoft.com/en-us/dotnet/core/diagnostics/available-counters
10. Debug thread-pool starvation: https://learn.microsoft.com/en-us/dotnet/core/diagnostics/debug-threadpool-starvation
11. IIS Failed Request Tracing (archived IIS 7): https://learn.microsoft.com/en-us/previous-versions/troubleshoot/iis/troubleshoot-failed-requests-using-tracing-in-iis-7
12. IIS app pool recycling: https://learn.microsoft.com/en-us/iis/configuration/system.applicationhost/applicationpools/add/recycling/
13. Defender performance analyzer: https://learn.microsoft.com/en-us/defender-endpoint/tune-performance-defender-antivirus
14. Windows performance counters: https://learn.microsoft.com/en-us/windows/win32/perfctrs/about-performance-counters
15. TCP/IP port exhaustion: https://learn.microsoft.com/windows/client-management/troubleshoot-tcpip-port-exhaust
16. Hyper-V steal (web search, no single page cited)
17. Repo docs: `docs/blackbox/COVERAGE-MATRIX.md`, `docs/blackbox/LOAD-NOT-DURATION.md`, `docs/blackbox/bl790/RESEARCH.md`, `docs/blackbox/bl791-792/RESEARCH.md`, `docs/BACKLOG.md`
