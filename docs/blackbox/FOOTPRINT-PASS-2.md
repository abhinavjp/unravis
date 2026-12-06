# Footprint pass 2: real CPU per recorder group (packet FP2-A, measurement only)

Why: on the live 24-core server the recorder (15 s interval) uses 1.0 to 2.0 % of one core against a 1.0 % budget, and the optional interval is already at its 60 s ceiling. The per-group allocation budgets (`budget_pergroup_test.go`, `LOAD-NOT-DURATION.md`) run over fakes, so they cannot say where the CPU goes. This pass measures the real Windows native paths.

Nothing in the recorder was changed. Rules for every idea below: never lower the owner's interval, never thin the core tier, never skip data; each idea only makes the same read cheaper.

## How it was measured

`internal/blackbox/groups_cpu_windows_test.go` (`TestGroupCPUProfile`, Windows only, skipped unless `UNRAVIS_GROUP_CPU=1`, so CI never runs it):

```
UNRAVIS_GROUP_CPU=1 go test ./internal/blackbox -run TestGroupCPUProfile -count=1 -v
```

- Every registered group is built by its production factory with no fakes and no `BuildGroups` wrappers (so `facts` and `paths`, which run once an hour in production, run on every call here). `deps.Source` stays nil, so each group opens its own real PDH query, as it does in the recorder. The host collector (core, not a catalogue group) is measured too.
- Targets: this test process and the first `svchost.exe`, both with their real creation identity. The per-process groups only do their per-target work for such targets (see "What is not covered").
- Config: defaults, plus ten real `extraCounters` paths (an owner adds a handful) and the SQL errlog item so `sqlLog` builds.
- One group at a time: 3 warm-up calls, a GC, then 40 calls with 15 s of simulated time between them (`dt` = 15) and a 50 ms real sleep so rate counters see a real interval. Sleeps are outside the measured span.
- CPU is the whole process's CPU (GC and runtime helper threads count). The table gives two figures: `GetProcessTimes` kernel+user (the asked-for one) and `QueryProcessCycleTime` converted to ms by a one-off calibration (`calibrateCycles`, the same helper `perf_harness_windows_test.go` uses). `GetProcessTimes` only moves in 15.6 ms steps, so its per-call p95 is meaningless and its mean is noisy; **the cycles figure is the one used below**.
- Allocations come from `runtime.MemStats` around the call. A CPU profile per group is in `D:\Scratch\fp-out\<group>.pprof` (1 ms sampling) and the top functions are in the run log, `D:\Scratch\fp-out\run1.txt`. On Windows the Go profiler also samples a thread that is blocked inside a native call, so flat time is almost all `runtime.cgocall`; the cumulative list of recorder functions is the useful part.
- An experiment block reads single PDH queries (object by object) to find what inside a group is expensive.

## Where it ran

An ordinary Windows 11 PC, **not the 24-core server**: 32 logical cores, 724 processes, other work running (this PC is not quiet; five runs of the test gave means within about +/-25 % of each other, the ranking never changed). Numbers below are from the last run (`run1.txt`). It has no IIS, ASP.NET, Redis, MongoDB, SQL Server or VMware Tools, so `iis`, `aspnet`, `redis`, `mongo`, `mongoOps`, `vm` did not build and `sqlHost`, `sqlLog`, `clr` and `events` returned nothing (their idle cost is measured, their real read is not).

## Measured table (this PC, ms of process CPU per call, 40 calls)

| Group | Tier | CPU ms, cycles (p95) | CPU ms, GetProcessTimes (coarse) | Wall ms | Allocs/call | Bytes/call | Runs |
|---|---|---|---|---|---|---|---|
| `procIO` | optional | **27.4** (32.0) | 27.3 | 26.2 | 8,740 | 475,934 | every sample |
| `proc10` | optional | **25.5** (30.2) | 21.9 | 24.2 | 7,302 | 425,567 | every sample |
| `extraCounters` | optional | **13.1** (16.1) | 15.6 | 13.3 | 51 | 4,072 | every sample (only when the owner lists counters) |
| `diskCpu` | core | **12.3** (14.7) | 12.9 | 13.0 | 72 | 4,973 | every sample |
| `host` | core | **5.0** (15.7) | 2.7 | 5.8 | 87 | 3,546 | every sample |
| `tcp` | optional | 4.0 (5.3) | 3.5 | 4.1 | 85 | 46,064 | every sample |
| `facts` | optional | 3.4 (6.0) | 2.7 | 8.0 | 707 | 118,173 | once an hour in production |
| `paths` | optional | 1.6 (2.0) | 1.2 | 1.3 | 76 | 5,739 | once an hour in production |
| `memPressure` | core | 0.22 | 0 | 0.0 | 43 | 1,867 | every sample |
| `http` | optional | 0.11 | 0 | 0.0 | 36 | 1,286 | every sample |
| `dumps` | optional | 0.09 | 0 | 0.1 | 13 | 1,393 | every sample |
| `events` | optional | 0.03 (idle, nothing new) | 0 | 0.0 | 5 | 113 | every sample |
| `clr` | optional | 0.02 (nothing to read here) | 0 | 0.0 | 4 | 77 | every sample |
| `sqlHost`, `sqlLog` | core, optional | 0.13, 0.12 (not applicable here) | 0 | 0.0 | 4 | 106 | every sample |
| `iis`, `aspnet`, `redis`, `mongo`, `mongoOps`, `vm` | | not built on this PC | | | | | |

Steady-state sum of the every-sample groups that ran here: about 75 ms per 15 s round, **about 0.5 % of one core** (0.6 % with the ten `extraCounters`). The server uses 1.0 to 2.0 %, so the server is 2 to 4 times more expensive than this PC, from the groups not measured here (`iis`, `redis`, `mongo`, `sqlHost`, a real `events` read, `sqlLog`), the work outside the groups (store write, JSON, status server) and a different process, thread and disk count. **Which of these dominate on the server is unknown**; this pass cannot say. The ranking inside the groups that did run is solid.

### What `extraCounters`, `diskCpu` and `\Process` really cost (experiment block, one PDH query each)

| One PDH query | CPU ms |
|---|---|
| `\Process(*)` with one counter (724 instances) | 16.0 (11.7 in the previous run) |
| proc10's five counters | 22.1 |
| procIO's six counters | 24.2 |
| proc10 + procIO merged into one query | 39.6 (the sum of the two is 46.3) |
| `\System\Processor Queue Length` alone | 15.9 (10.9 for both System counters in the run before) |
| `\System\Context Switches/sec` alone | 15.6 |
| `\Processor(_Total)` three counters | 0.5 to 1.2 |
| `\Processor Information(_Total)` three of the same counters | 0.3 |
| `\PhysicalDisk(*)` five counters | 0.25 |
| `diskCpu` complete | 12.2 |
| `extraCounters` (10 paths, two of them `\System`) | 16.2 |
| `diskCpu` + `extraCounters` merged into one query | 16.3 (the sum is 28.4) |
| `tcp` rate counters | 2.3 |

PDH charges **per object, not per counter**: the whole `\System` object costs 11 to 16 ms whichever counter is asked for (the same two counters in `diskCpu` and `extraCounters` pay it twice), and `\Process` costs about 8 to 12 ms for the object plus about 3 ms for each further counter over 724 instances. Everything else the groups read (Processor, Processor Information, PhysicalDisk, Memory) is under 1.3 ms. Why `\System` is slow was not isolated: Processor Queue Length is the likely cause, because it has to look at every thread, but the experiment only shows that both counters cost the same.

## Ranked top costs (this PC)

1. `procIO` 27.4 ms and 2. `proc10` 25.5 ms: together 53 ms, **70 % of everything measured**. Both read `\Process(*)` over every process, formatting 5 to 6 counters x 724 instances through one `PdhGetFormattedCounterValue` call each, every 15 s, to follow a handful of target processes. They return nothing in this run (see "What is not covered"), so this is the pure read cost.
3. `extraCounters` 13.1 ms: owner-chosen; dominated by the `\System` counters in the sample list, not by the number of paths.
4. `diskCpu` 12.3 ms (core): about 10 to 11 ms of it is the `\System` object (Processor Queue Length, Context Switches/sec). The disk and processor counters cost 1 ms together.
5. `host` 5.0 ms (core): about 3 ms is `winExtras.Network` (`GetIfTable2Ex` copies the whole interface table; 127 of 297 ms of profile time over 40 calls in the first run), about 2 ms `procTable.query` (`NtQuerySystemInformation`) and about 2 ms `winSource.Host`.
6. `tcp` 4.0 ms (2.3 ms PDH, the rest the TCP table walk and 46 KB of allocation per call).
7. `facts` 3.4 ms and `paths` 1.6 ms: once an hour in production, so negligible per round.

`allocs/bytes` point at the same two groups: `procIO` and `proc10` allocate 425 to 476 KB and 7,000 to 8,700 objects per call (a reading per instance counter), 100 times more than any other group; part of their CPU is the garbage collector.

## Efficiency ideas for the top five (read the same data, cheaper)

Expected savings are on this PC unless marked; the server figure scales with the process count and is unknown.

### 1. `procIO` (27.4 ms): take the per-process figures from the process table the host already reads

- Where: `internal/blackbox/procio.go` (`procIOPaths`, `newProcIOGroup`, `procIOGroup.Collect`, `procIOIdentity`), `internal/sampler/proctable_windows.go` (`procTable.parse` keeps only CPU, working set, private bytes, handles and start today), `HostCollector.SnapshotProcesses` (already shared with the resolver).
- Idea: `NtQuerySystemInformation(SystemProcessInformation)` is already called once per round by the host collector (profile: `procTable.query`, about 2 ms for all 724 processes). The same buffer holds `ReadTransferCount`/`WriteTransferCount` (IO bytes, the rate is the delta over `dt`), `PagefileUsage` (Page File Bytes), `VirtualSize` and `CreateTime` (the identity/Elapsed Time join). Keep those four extra fields in `ProcSample` and have `procIO` read the selected targets from that snapshot instead of its own `\Process(*)` query.
- Expected saving: about 25 ms per round (almost all of the group), and the 475 KB/call allocation goes away.
- Check before it ships: the figures must match PDH side by side on a live host for a day (PDH IO Read Bytes/sec and the delta of `ReadTransferCount` over the same interval; Page File Bytes against `PagefileUsage`). Same data, same keys, same cadence.

### 2. `proc10` (25.5 ms): same table for CPU, working set and private bytes

- Where: `internal/blackbox/proc10.go` (`proc10Paths`, `proc10Group.Collect`), the same `procTable.parse` fields.
- Idea: `ProcSample` already has CPU seconds (kernel+user: % Processor Time is the delta over `dt` divided by the core count, with the two-baseline gate the engine does today), `WorkingSet` and `PrivateBytes` (the same fields PDH `Working Set` and `Private Bytes` report) and `Start`.
- Expected saving: about 24 ms. Together with idea 1 the two groups go from 53 ms to about 1 ms of parsing.
- Lower-risk interim if the swap is not wanted yet: keep PDH but, once the targets' instances are known, add only their `#N` counters to the query and run the machine-wide `ID Process`/`Elapsed Time` read only when `ProcessSetChanged()` is true (it already marks a changed process set). That removes the per-instance format calls (about 3 ms per 724 instances per counter, about 14 ms for proc10) and keeps the object read (about 8 to 12 ms). Expected saving about 12 ms for proc10 and about 14 ms for procIO. Merging the two into one query is not worth it: it saved only 7 ms, and 5 + 6 counters x 724 instances is already close to the 8,192-counter cap (`pdhMaxCountersPerSource`; one measured run could not build the merged query at 706 processes, a host with more than about 740 processes cannot).

### 3. `extraCounters` (13.1 ms, owner-dependent): one read per PDH object across groups

- Where: `internal/blackbox/extracounters.go` (`newExtraCountersGroup`: creates its own source), `internal/blackbox/diskcpu.go` (`diskCPUPaths`), `PDHSource` in `pdh_windows.go`.
- Idea: when an extra counter is already read by another group in the same round (here `\System\Processor Queue Length` and `\System\Context Switches/sec`, both in `diskCpu`), serve it from that group's reading instead of a second query, or let both groups add their paths to one shared query. Measured: `diskCpu` + `extraCounters` in one query cost 16.3 ms against 28.4 ms separately.
- Expected saving: up to 12 ms when the owner lists any `\System` or `\Process` counter; nothing when the owner lists cheap objects (Memory, PhysicalDisk, Network Interface cost under 1 ms each). This cannot make an extra counter read less often or be dropped.

### 4. `diskCpu` (12.3 ms, core): replace the `\System` object with direct reads

- Where: `internal/blackbox/diskcpu.go` (`diskCPUPaths`, `newDiskCPUGroup`, `diskCPUGroup.Collect`), `internal/sampler/proctable_windows.go`.
- Idea: Context Switches/sec is the delta of `SystemPerformanceInformation.ContextSwitches` (`NtQuerySystemInformation` class 2, a single cheap call). Processor Queue Length is the number of threads in the Ready state, which the `SystemProcessInformation` buffer the host already reads contains (the thread entries follow each process entry; the table parse needs a counting pass over them). The `\PhysicalDisk(*)` and `\Processor` counters stay in PDH (1 ms).
- Expected saving: about 10 to 11 ms (85 % of the group), core data unchanged and still every round.
- Check before it ships: compare against PDH side by side on a live host (Ready-thread count against Processor Queue Length), and keep the PDH read as a fallback for a failed native read. This is the only idea that touches a core group, so it needs the owner's go and the side-by-side proof first.

### 5. `host` (5.0 ms, core): stop copying the whole interface table

- Where: `internal/blackbox/extras_windows.go` (`winExtras.Network`), `internal/sampler/proctable_windows.go` and `source_windows.go` (`winSource.Host`) for the rest.
- Idea: `GetIfTable2Ex` returns every interface (this PC has many virtual adapters) and the code sums only the up, hardware, non-loopback ones. Keep the list of qualifying interface LUIDs and read just those with `GetIfEntry2`, rebuilding the list every `wildcardRefreshEvery` (5 min, the same rule the PDH wildcards use) or when a read fails. About 3 of the 5 ms in the profile is this call.
- Expected saving: about 2 ms on this PC (unverified: it depends on how many adapters the server has; a server with two NICs may gain little). The process table read (about 2 ms) and the host read (about 2 ms) are single system calls and have no cheaper form.

Also seen, not in the top five: `tcp` (4.0 ms) could cache the `GetExtendedTcpTable` buffer size (`tcpNativeSize` took 16 of 180 ms profile time per 40 calls, a size probe every round) and reuse the buffer that is allocated each round (46 KB/call).

## What is not covered, and unknown for the server

- Measured on this PC: everything in the tables above. Not measured on the server: all of it. The server has 24 cores (this PC 32, so the per-core objects are about the same size), and a different number of processes, threads, disks, adapters and TCP connections.
- `iis`, `redis`, `mongo`, `mongoOps`, `sqlHost` (real read), `sqlLog` (real ERRORLOG read), `vm`, `aspnet`, `clr` (real counters) and a busy `events` read were not built or had nothing to read on this PC. They may carry the missing 0.5 to 1.5 % on the server. The next pass should be a run of the same test (or the perf harness) on the server itself.
- `proc10` and `procIO` found no matching process (`no-matching-process`) for the two targets, so the identity join and engine work for matched targets is not in their figures. It is small next to the read (the engine handles a few instances), but it is unmeasured. Why the test's targets did not confirm (the creation-time join of the Toolhelp start against PDH `Elapsed Time`) was not looked into; it is a test-fixture question, not a finding about the recorder.
- Groups that scale: `procIO` and `proc10` with the process count (about 3 ms per counter per 724 processes, plus the object read); `diskCpu` and `extraCounters` with the `\System` object (thread count, probably); `diskCpu` also with disk count (small); `host` with the interface count and process count; `tcp` with the TCP table size; `facts` with services and certificates (once an hour); `paths` with the number of paths and path depth (once an hour).
- One more thing noticed and not investigated: `procIO`'s factory failed once in the first run with `PdhExpandWildCardPath ... 0x800007d2` (`PDH_MORE_DATA`, the process list changed between the size and the read call). The test retries; the recorder's lazy group retry (15 s up to 5 min) covers it, but each failed build repeats the 724-instance expansion.
- Profiles and the full table are in `D:\Scratch\fp-out` (`run1.txt`, `<group>.pprof`, `exp-N.pprof`); they are not committed.
