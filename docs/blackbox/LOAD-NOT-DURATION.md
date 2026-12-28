# Limit our load, not the server's duration (owner rule, 2026-11-29)

Blackbox and Unravis are performance tools. Two rules, from nachi:

1. **Do not enforce time on things we do not control.** How long a server takes to answer a light read (SQL, Salt, status reads, Unravis pulls, Servers) depends on the server, not on us. Never fail, cancel or time out a pull or read only because it is slow. Show progress, keep waiting, retry only on a real error. A sane network guard (a connection that never opens) is not a duration limit.
2. **Limit the load we put on the host.** CPU, memory and network of Blackbox must stay small so it cannot slow the client's APIs and databases. Reads are light, low priority, serialized (one in flight; if one is still running, the next round skips it), and bounded in bytes and rows, not in time.

## Limit own load, not host-condition recording

The recorder keeps the fixed host counters and busiest-process list, disk and CPU detail, memory pressure, and the existing SQL Server, IIS and Redis counters on the configured cadence. The recorder's own CPU, heap and private-byte windows can widen optional sampling. A busy host or a slow response leaves the cadence alone.

Each source has one read in flight. Other sources keep recording if that read is still pending. A returned provider error, including a provider timeout, counts toward that sampler's retry back-off. A completed slow read remains valid. Back-off and in-flight skips emit rate-limited `throttled` manifest markers. See [BL-813 recorder cadence](bl813/SPEC.md) for the core groups, marker details and footprint.

## The bb:health removal is a load decision, not a timeout rule

`bb:health` (BL-790) is off (`healthEnabled = false`) because it casts the `system_health` ring buffer (up to 4 MB of text) to XML and walks every event with an XQuery on the SQL engine, on every run. That is heavy CPU and memory work on the server being investigated. It ran past 30 s on the live host, but waiting is not why it is off. Do not read it as "statements over N seconds are removed". A cheaper read is BL-810.

## Events group

The Windows event log tailer (`internal/blackbox/events.go`, `events_source.go`, `events_windows.go`) used to run an `EvtQuery` every round with an allowlist plus `EventRecordID > N` filter. The event service evaluates that filter by scanning the whole log: 6.4 to 6.7 s of work per round on BG-SRV-UK-01 (System + Application, every 15 s), the biggest own-load item. The interval stays at 15 s; each round now does less work.

- One persistent pull-mode subscription per channel (allowlist query, no record-ID or time term), opened on the first round at the end of the log (no historical backfill) and closed with the group.
- Idle round: 2 non-blocking reads (one per channel) and no log scan. A drained subscription is checked with a zero-timeout wait on its signal event; `EvtNext` runs again only after the service signals. Once a channel has a cursor above zero, an idle round also does the log-clear probe below: one unfiltered, reverse, one-record read per channel (it starts at the end of the log, no filter, no scan).
- Busy round: at most 256 events attempted across both channels (`maxEventsPerTick`, fair share per channel), read in batches of 64. There is no elapsed-time cut: a slow read is delivered late, never dropped (BL-804). Events not delivered stay queued for the next round and the batch says `truncated`; nothing is lost.
- The one-record newest-ID read that detects a log clear runs only when a round fetched nothing and the channel cursor is above zero.
- A failed read is returned for that round (group omitted, never 0). The next round re-creates the subscription once, from a bookmark at the last acknowledged record (or, while nothing is acknowledged yet, from the newest record the source saw when it opened). Only a "record no longer exists" answer falls back; any other failure is retried next round. If the bookmark cannot be used, the subscription restarts at the end of the log and the batch carries the `reset` and `lost` markers.
- Wire format, caps and the acknowledge-after-store contract are unchanged.

Enforced by `TestEventsIdleRoundIsOneReadPerChannel` (cursor at zero: 50 idle rounds make exactly 100 reads, no re-create, no newest-ID read; the probe with a cursor above zero is covered by `TestEventsLogClearProbe`). The 6.4 to 6.7 s figure is the measured before number; the after number has not been measured on UK-01 yet.

## Rules for new code

- A statement is allowed only with a stated server-load note and a row cap (`internal/bbsql/cost_budget_test.go`). The gate compares nothing with a time.
- A timeout may only exist where cancelling protects the server or stops pile-up. A stuck sampler is never retried every round at full cost: one in flight, skip the next round, back off, and leave a marker in the recording.
- Slow wall time is not a failure and never widens the sampling interval or puts a group on probation (BL-813: back-off depends only on the recorder's own CPU, heap and private bytes).
- Record host conditions. When the host is stressed the recording matters most: core sampling is never thinned or stopped because the host is busy; only optional heavy collectors back off, and only on the recorder's own overspend, always with a visible marker.

## Timeout audit (2026-11-29, read-only; line numbers as of develop 78948547)

WRONG = treats slowness as failure and is safe to change. KEEP = a real load or network guard. NEEDS-DESIGN = cancelling also protects the server, so a load guard comes first. Order is by how likely it hits a busy live server.

| Where | Limit | What slowness does today | Verdict |
|---|---|---|---|
| SQL sampler statements (`bbsql/runner.go:24-26,468-469`) | 3 s quick, 5 s long | `query-timeout` counts as failure, interval doubles, 10 failures latch AutoOff | fixed in BL-812 |
| SQL rights proof (`bbsql/ceiling.go:27`) | 3 s | one slow check latches "denied" at once | fixed in BL-812 |
| SQL slow demotion (`bbsql/backoff.go:96`) | over half the limit, 3 strikes | demoted to a 60 s interval by duration | fixed in BL-812 |
| Recorder groups and host read (`blackbox/groups.go`, `budget.go`) | 1 s | sample dropped, probation 10 min, mandatory slow widens the interval | WRONG (BL-813) |
| Recorder reader / keeper HTTP (`reader.go` 15 s, `keeper/backend.go` 30 s Client.Timeout incl. body) | 15 to 30 s | file read cut as "did not answer" | fixed in BL-814 (ends after silence only) |
| Salt reads (`saltmaster.go` `-t` 30 s, `Invoke-RemoteSalt.ps1` 45 to 60 s) | 30 to 60 s | slow minion shown as offline / "timed out" | KEEP: `salt` prints only at the end, no progress to follow (BL-814) |
| Server reads: probe 8 s, multi-file 40 s, Servers browse and plan 90 s, health checks 20 s / 60 s / 150 s | 8 to 150 s | read fails | probe, multi-file, browse and plan fixed in BL-814 (ends after silence only); health checks NEEDS-DESIGN |
| Web read limit (`web/src/lib/requestTimeout.ts`) | 150 s | aborts the client while the server keeps working | KEEP: nothing arrives until the server has finished (BL-814) |
| Mongo `maxTimeMS` 10 s / 60 s, keeper `auditReadCap` 90 s, `OperationTimeout` 5 min | | server cancels the query (protects the server) | NEEDS-DESIGN |
| `tickBudget` 5 s (SQL) | | cap on work per tick; the Event Log cursor continues, nothing lost | KEEP (Event Log read: record caps only, BL-804) |
| One read in flight, row and byte caps, `LOCK_TIMEOUT 1000`, dial and handshake timeouts, 25 MB/s pull throttle | | real load or network guards | KEEP |

Unconfirmed in the audit: a Redis timeout, whether the Go Salt master retries `ErrNoMinion`, and whether `sampler.maxReadFailures` counts slow reads.

## BL-812: SQL sampler timeout fix

The SQL sampler now treats a statement timeout (CodeTimeout) as a slow read marker, not a failure. The sampler skips the next round for that sampler (breaks continuity, sets lastRun to skip the next tick), increments `slowReads` in the status file, and keeps the connection. The interval does not double, Failures does not increment, and AutoOff does not latch. A rights-proof timeout is "unproven this tick", not "denied": the connection state stays as-is (not connected) so the proof runs again next tick, and no latch occurs. Slow demotion by duration is removed: OnSlow no longer changes the interval, and OnSuccess has no slow floor (always recovers toward BaseInterval). An old state.json with `slowStrikes` still loads, but the field is no longer used.

## Per-group footprint budgets (enforced in CI)

The recorder must cost the server almost nothing, and each group has to stay that way on its own. The whole-tick gate (`budget_composition_test.go`) cannot say which group got more expensive, so every group in the collector catalogue has its own row below. `internal/blackbox/budget_pergroup_test.go` fails when a group allocates more bytes or more objects in a round than its row allows. It compares nothing with wall time: a slow read is never a failure, only memory and allocations are limited. The test is skipped under the race detector (it changes allocation sizes and counts, and the sqlLog figure moved past its row); the normal `go test` run enforces it.

| Group | Tier | Cadence | Max bytes per round | Max allocs per round | Measured (bytes, allocs) |
|---|---|---|---|---|---|
| `host` | core | every sample | not in this gate (see note 1) | | |
| `redis` | core | every sample | 6,000 | 90 | 2,897 and 44 |
| `diskCpu` | core | every sample | 7,000 | 40 | 3,482 and 19 |
| `memPressure` | core | every sample | 5,500 | 20 | 2,688 and 10 |
| `iis` | core | every sample | 11,500 | 46 | 5,728 and 23 |
| `sqlHost` | core | every sample | 3,900 | 46 | 1,936 and 23 |
| `tcp` | optional | every sample | 6,000 | 25 | 2,935 and 11 |
| `vm` | optional | every sample | 5,200 | 10 | 2,592 and 5 |
| `httpErr` | optional | every sample | 600,000 | 4,000 | 213,088 and 523 (500 new rows a round) |
| `redisLog` | optional | every sample | 320,000 | 1,100 | 153,448 and 507 (500 new lines a round) |
| `mongoLog` | optional | every sample | 130,000 | 1,100 | 58,723 and 507 (500 new lines a round) |
| `saltLog` | optional | every sample | 130,000 | 1,100 | 88,701 and 1,008 (500 new lines a round) |
| `iisSites` | optional | every sample | 20,000 | 90 | 5,192 and 22 (2 sites, fake counter source; a real IIS has not been measured) |
| `netCore` | optional, off by default | every sample | not budgeted | not budgeted | one open session per watched program, 8 at most; on Linux an idle .NET 8 program used 3 CPU ticks a minute with a session and 2 without |
| `services` | optional | every sample | 2,000 | 10 | 928 and 4 (12 watched services of 200 installed, one state change a round; a normal round reads each watched service once and lists nothing; the Windows reads are not in this figure, see BL-1008 P-03) |
| `events` | optional | every sample | 1,400 | 25 | 670 and 12 |
| `dumps` | optional | every sample | 200 | 4 | 51 and 1 (loose on purpose: at one allocation a tight limit would fail on a stray one) |
| `proc10` | optional | every sample | 11,000 | 33 | 5,520 and 16 |
| `procIO` | optional | every sample | 13,000 | 55 | 6,288 and 26 |
| `http` | optional | every sample | 5,700 | 30 | 2,840 and 15 |
| `iisLog` | optional | every sample | 44,000 | 290 | 21,958 and 140 (8 sites, 200 new requests a site a round; [details](IIS-REQUEST-LOG-FOOTPRINT.md#integrated-group-bl-798-and-bl-800-step-1)) |
| `aspnet` | optional | every sample | 5,400 | 18 | 2,656 and 9 |
| `clr` | optional | every sample | 14,000 | 56 | 6,768 and 28 |
| `extraCounters` | optional | every sample | 11,000 | 45 | 5,400 and 21 |
| `facts` | optional | once an hour (catalogue default) | 68,000 | 450 | about 33,700 and 222 |
| `paths` | optional | once an hour (catalogue default) | 10,000 | 260 | 8,280 and 204 (was 2,456 and 22 before the SWP-1126-3 link walk; see `SWP-1129-1-footprint.md`) |
| `sqlLog` | optional | once a minute (the group polls itself) | 7,500 | 35 | 3,731 and 17 (see note 2) |

Limits are about twice the measured figure, rounded up to a clean number. Nothing is near 1 MB: the most expensive group is `facts` at about 34 KB, once an hour. Figures are per round in which the group runs, over fakes, on the day the row was set; they are not a promise for live servers.

Notes.

1. `host` (processor, memory, process list) is the recorder's own host collector, not a catalogue group, so it has no row here. The whole-tick gate and the host collector tests cover it.
2. `sqlLog` answers "not applicable" between its once-a-minute polls, so its figure is the average over every 15 s sample. One poll costs about four times that (roughly 12 KB and 70 allocations).
3. `proc10` and `procIO` rows stay as they are: the rig reads them through a fake counter source, so the allocation saving of the target-only PDH read (about 60 % fewer objects and 45 % fewer bytes per call on a real PDH query, 726 processes, two targets) is not visible here and the limits were not tightened. The live figures are in `FOOTPRINT-PASS-2-PROC.md`.

### Method

- The groups come out of the same rig as the whole-tick gate, so they are the real production groups wrapped by the real `BuildGroups` (tracked, once-an-hour wrapper, retry wrapper). Groups that cannot run off Windows are measured through their fakes: redis over an in-memory connection (no socket), `facts` over a fake read, `paths` over a fake file stat and a fake Lstat, `extraCounters` over a fake counter source with 20 paths, `sqlLog` over a temporary ERRORLOG that gets three new lines a minute, and the others over the rig's counter source and process list.
- After a warm-up of 8 rounds, each group runs 64 measured rounds (16 minutes of simulated time, so every cycle repeats). The test runs the garbage collector once, then reads `runtime.MemStats` before and after each `Collect` and adds up the `TotalAlloc` and `Mallocs` differences. Only the group's own work is counted. Groups that run less often than every sample are stepped by their own period, so each measured round is a round in which they run.
- A group that produced no reading in the 64 rounds fails the test, so a figure always comes from a group that did its work.
- The same test checks the cadence. A group held back by a slower cadence must have its cadence in the table, the table must match the collector catalogue and `config show`, and what the held-back rounds leave in the recording must match the `marker` declared in the row.
- A calm run of the real recorder checks the core tier named in `docs/blackbox/bl813/SPEC.md`: every core group is in every sample (after the first few rounds that rate counters need) and no `throttled` marker is written.

### Slower cadence and visible markers

Three groups run less often than every sample: `facts` and `paths` (once an hour by default, or whatever "collectors" in `blackbox.json` says), and `sqlLog` (once a minute). None of them leaves a `throttled` marker, a Missing entry or any other trace in the recording when it is held back. The slower cadence is declared only in `config show` (and `CollectorStates`). The row says so with `marker: markerNone`, and the test fails if that ever changes without the row and this section changing too. If the owner wants the cadence visible in the recording, that needs a new design (the closed set of `throttled` reasons must not grow for it); this section does not change recorder behaviour.

### What this gate does not prove

- No live CPU. The figures are allocations over fakes. The native work of a group (performance counters, registry, Windows event log, the TCP table, file reads) is not measured, and the fake counter source returns every fixture reading on each call, which adds the same small fixture cost to every counter group.
- Live numbers come from the recorder on UK-01 (its own CPU, heap and private bytes in `status`).
- It does not measure the Windows API cost of `facts`, `events` or `sqlLog`, only what the group allocates around it.

### Footprint budget numbers

Packet FPT tightened the deterministic limits (allocation counts, bytes allocated, retained heap) to about twice the measured cost, so a collector that gets twice as expensive fails CI. Wall-time and CPU-time limits and the 32 MiB heap and 128 MiB private-bytes caps were left alone on purpose. These numbers are measured over fakes on a developer PC, not on a live server. Retained-heap growth depends on the garbage collector, so it gets about 5x (128 KiB against 19 to 24 KiB measured); counts and bytes allocated do not depend on timing, so they get about 2x, except `dumps`, which is floored. The allocation checks are skipped under the race detector (it changes counts and sizes); the normal `go test` run enforces them. The per-group rows are in the table above.

| Test | What it measures | Measured | Limit | Headroom |
|---|---|---|---|---|
| `TestCompositionFootprintGate` (bytes) | bytes allocated per tick, whole recorder over fakes | about 73,500 | 150,000 | about 2.0x |
| `TestCompositionFootprintGate` (retained) | retained heap growth over the run | about 19,300 | 65,536 | about 3.4x |
| `TestBudgetTickStaysInTheBudget` (allocs) | allocations per tick, six fake counter groups | about 124 | 250 | about 2.0x |
| `TestBudgetTickStaysInTheBudget` (bytes) | bytes allocated per tick, same rig (now enforced, was only logged) | about 24,400 | 50,000 | about 2.0x |
| `TestSQLBudget` | bytes allocated per SQL tick, realistic tier | about 245,500 | 524,288 | about 2.1x |
| `TestBigStatusStaysUnderCaps` | allocations to parse the big Mongo serverStatus reply | 19 | 40 | about 2.1x |
| `TestRepl40Members` | allocations to parse the 40-member reply | 81 | 170 | about 2.1x |

Not changed: the SQL per-sample 2 KB bound (already reported and failed as designed), the at-cap SQL tick cap (128 KiB against 71 KB measured, under 2x), the SQL working-set growth cap (real RSS, timing and GC dependent). The Mongo round test in `mongo_test.go` was set to 27,000 B and 240 allocations to match the `mongo` row.

### Rule for a new group

A new group needs a row in `pgBudgets` in `budget_pergroup_test.go` (or an entry in `pgUnmeasured` with a one-line reason) and a row in the table above. `TestPerGroupTableCoversCatalogue` fails when a catalogue group has neither, when a row names a group that is not in the catalogue, and when the core flag of a row differs from the recorder's core tier. A group with a slower cadence must also declare it (and what it leaves in the recording when held back).

## Pass 2, spikes (sqlHost and dumps)

- `sqlHost`: the safety-net re-discovery (`sqlRediscoverEvery`) is 30 minutes, was 5. It calls `PdhEnumObjectsW` with refresh, which re-reads every performance library. Signature change, recheck ticks and due retries are unchanged. Per-group table row `sqlHost` is unchanged (steady-state rounds do not discover).
- `dumps`: an unchanged-folder round skips the catalogue scan (one `Lstat` per watched folder instead of a listing plus a stat per dump). Never skipped when the scan was incomplete, a listed dump is under 10 minutes old, or an hour has passed. Per-group row `dumps` limits stay as they are (the fake scan path is unchanged).

See `FOOTPRINT-PASS-2-SPIKES.md`.
