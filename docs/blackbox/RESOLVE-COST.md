# Blackbox resolve stage: what a round costs, and what changed

Branch `claude/bb-resolve-cost`, cut from `origin/develop` at `5194da57`. Written by the builder of this packet.

Asked: the `resolve` stage cost 0.8 to 1.0 s of a 15 s round on BG-SRV-UK-01 (profile Everything), about 6 percent of every round. Cut it with no loss of recorded data. Target: the recorder's own CPU nearer 1.0 percent of one core.

## What `resolve` is, and where it shows in the logs

- It is the wall time of `Resolver.resolveTick` (`internal/blackbox/resolve_map.go`), measured by `processChangeGate.resolve` (`host.go:254`) and read back as `ResolveTime()` (`host.go:282`).
- It appears as `resolve=<duration>` on the `round` line of the diag log (`recorder_diag.go:67`; read by `diagnose.go:160`). It is not a group, so it is not in the `groups=` list.
- `round` lines are written only for notable rounds (1 s or more, or lag, a missed tick, a timeout). The `beat` line every 5 minutes carries `cpu=`.
- It includes the one machine-wide process read of the round. The host collector reuses that read for 250 ms, so the resolver pays it first and the rest of the round gets it free.

## What each round costs (before)

All native calls the resolver can make go through four seams, so they are counted by fakes in `resolve_cost_test.go`.

| Call | What it is | Cost | When it ran (before) |
|---|---|---|---|
| process read (`snap`) | one NtQuerySystemInformation, shared with the host collector | paid once per round by someone | every round |
| instance listing (`inst`) | `PdhEnumObjectsW` with refresh (twice, in the old code), then `PdhEnumObjectItemsW` for `W3SVC_W3WP` | by far the largest; measured on this dev PC (Windows 11, no IIS, about 507 process instances): 140 to 150 ms per refresh call, 258 ms for the pair | on EVERY change of the process set, including a short-lived unrelated process |
| service listing (`svc`) | one SCM enumeration | a few ms | on every change of the process set |
| module read (`mods`) | one Toolhelp module snapshot of ONE process | measured on this dev PC, best of 5 over 363 readable processes: median 0.6 ms, mean 1.4 ms, 7 ms for a 392-module explorer.exe, worst 28 ms (a shell host, noisy). About 1 to 10 ms per pending target per round, so it is not what the 0.8 to 1.0 s is made of | only for the selected targets and their children, once each when the runtime is known; every round while a selected target's runtime is still pending |

On a server with many processes, something starts or exits in almost every 15 s round (conhost, WerFault, scheduled tasks, SQL Agent jobs). So the PDH refresh ran in nearly every round, which is the best match for the 0.8 to 1.0 s seen on UK-01. The PDH time on UK-01 itself was not measured here; only the dev PC numbers above were.

## What changed

1. **The instance listing runs only when it can show something new** (`instRefreshNeeded`, `resolve_map.go`). It still runs on the first round, on a due failure retry, and on a process-set change that matters: a `w3wp.exe` that was not there last round, or a process a cached instance was bound to is gone (exited, or its PID was reused). An unrelated process coming or going no longer triggers it. Every cached mapping is still bound to the (PID, creation ticks) identity and checked against the live table every round, so a reused PID never inherits a mapping (unchanged).
2. **An unmapped worker is retried on a bounded ladder.** A `w3wp.exe` can appear in the process table a moment before IIS registers its counter instance. Before, a later unrelated change would incidentally list again; now it would not, so a live `w3wp.exe` with no instance is retried at 15 s, 30 s, 60 s, then every 2 minutes (the existing `mapRetryDelay`), until it is mapped. This is a retry for data that is not yet known, not a back-off of a read, and it never skips a read of something that is there. No new throttle reason was added (the stored vocabulary is unchanged).
3. **One PDH refresh instead of two** (`refreshW3WPObjectCache`, `resolve_map_windows.go`): the size call refreshes, the buffered call reads the fresh cache without refreshing, the same pattern `sqlhost` already uses. Measured on the dev PC: pair (refresh, refresh) 258 ms, (refresh, no refresh) 144 ms, (no refresh, no refresh) 0.
4. **No instance listing when no app pool is selected** (`hasPoolTarget`, `resolve_map.go`): the list is read only by `selectedPIDs` and `matchPool` for `appPool` targets. A host with only service targets (no IIS) no longer runs a failing PDH refresh on the retry ladder.
5. The baseline the process set is compared against moves every round in which an app pool target is selected, so "changed" means changed since the last round. A worker that never gets a counter instance costs one listing per 2 minutes (the ladder cap) for as long as it lives; a different new worker restarts the ladder at the short step.

Not changed on purpose:

- The process read: shared and needed every round.
- The service listing: left as is: it costs a few ms, so gating it would save little and add risk of hiding a service restart.
- Module reads: already limited to selected identities and their children. The only recurring read left is the **pending runtime retry**: a selected target whose modules show no runtime yet is re-read every 15 s round (one Toolhelp snapshot of that one process). Stretching it would be a back-off of a read and would need a `throttled` marker with a reason, so it is deferred to the owner (see below).
- Merging the proc10 and procIO `\Process(*)` PDH queries: not small and safe (two collectors with different columns and failure modes). Reported only.
- The core tier is untouched. No data is dropped: nothing recorded is removed.

## Native calls per round, before and after

Counting fakes, 300 filler processes plus one pool worker and one service, targets: one app pool, one service (`resolve_cost_test.go`).

| Round | before | after |
|---|---|---|
| first round | snap 1, inst 1, svc 1, mods 2 | same |
| steady (nothing changed) | snap 1 | snap 1 (the budget N = 1: only the process read) |
| unrelated process churn, per round | snap 1, **inst 1**, svc 1 | snap 1, **inst 0**, svc 1 |
| over 20 churn rounds | snap 20, **inst 20**, svc 20, mods 0 | snap 20, **inst 0**, svc 20, mods 0 |
| one pool worker recycled | snap 1, inst 1, svc 1, mods 1 (the new worker only) | same |
| unmapped new worker, rounds 1 to 4 | inst 1, 0, 0, 0 (stuck unmapped until some later change) | inst 1, 1, 0, 1 (the ladder) |

Per 15 s round on a busy server, the instance listing (about 258 ms on the dev PC, more on a loaded server) goes from "nearly every round" to "when a worker really comes or goes". With the second refresh gone, each listing that does run costs about 40 percent less.

## The enforcing tests (`internal/blackbox/resolve_cost_test.go`)

- Two budgets. **Quiet round: N = 1**, the process read: the only call that cannot be skipped, shared with the host collector. **Churn round (an unrelated process came or went; most rounds on a server): N = 2**, the process read plus the cheap SCM service listing (a few ms); the instance listing and module reads stay at zero.
- `TestResolveCostSteadyState`: after the first round, a quiet round makes at most 1 native call.
- `TestResolveCostUnrelatedChurn`: 20 rounds of an unrelated process changing: at most 2 calls a round, zero instance listings, zero module reads, one process read per round. **This test fails on the old code (20 listings).**
- `TestResolveCostNewWorkerReadsOnlyIt`: one worker recycled costs one instance listing and one module read, of the new worker only, and the next round is quiet.
- `TestResolveCostOverlappedRecycle` and `TestResolveCostReusedPIDNeverInherits`: an overlapped recycle stays ambiguous, then moves to the new worker; a reused PID never inherits the binding.
- `TestResolveCostUnmappedWorkerRetriesOnALadder`: the ladder above. **Fails on the old code** (only one listing, then stuck).
- `TestResolveCostPendingRuntimeRetryIsTheOnlyRecurringRead`: documents what is left (one module read per round for a pending target; never for non-targets).
- `TestResolveCostServiceOnlyTargetsNeverListIIS`: no app pool selected, no instance listing.
- `BenchmarkResolveTickSteady` and `BenchmarkResolveTickChurn`: the resolver's own Go work with free fakes: about 45 microseconds and 90 KB per steady round, about 109 microseconds per churn round on an i9-14900K. Negligible next to the native calls.

`resolve_map_test.go` was updated for the new meaning of "changed" in two tests (an unrelated process no longer re-lists the instances; a new `w3wp.exe` does).

## The four named cost drivers

- **Cache by identity**: already in place (`runtimeState` per `procKey`, `instBinding`/`svcProc` bindings). A confirmed runtime is never re-read for the identity's life. Unchanged.
- **Retry only needed identities**: `selectedPIDs` (`resolve_map.go`) limits fresh module reads to the selected pool/service PIDs and their direct children, and `classifyLocked` (`resolve.go:326-340`) re-reads only pending ones. I left it as is: a pool worker whose runtime is 0 (an out-of-process .NET 10 host) is still re-read each round although a confirmed child is the emitted target, because `matchPool` switches to the worker itself if the worker's runtime later becomes known (a w3wp can load an in-process runtime for another app late). Cutting that read could change the emitted target, so it is not provably redundant. Cost: about 1 ms per round.
- **Share the per-tick view**: already in place (`host.go:127-136`, `wireResolverSnapshot` at `host.go:188`): one process read per tick, one immutable `tickView` for the collector and all groups.
- **No module reads for non-targets**: already in place; proven by the churn test (`mods=0` over 20 churn rounds).

## Not verified live

- Nothing here was run on BG-SRV-UK-01 or any IIS host. The numbers for the PDH calls are from a dev PC with no IIS (the W3SVC_W3WP object does not exist there, so the item listing itself returns an error that was not measured).
- That the buffered `PdhEnumObjectsW` call with `bRefresh=FALSE` after a refreshing size call leaves the W3SVC_W3WP list fresh on IIS: it follows the `sqlhost` pattern and the probe on the dev PC showed the process objects are seen without any refresh, but on a live IIS host it is unconfirmed. If a new worker is ever seen late, the ladder in point 2 recovers it within 2 minutes.
- The module-read timings are from this dev PC, not from UK-01 (a server with larger processes may be slower per read; the count is still one per pending selected target per round).
- The actual drop in `resolve=` and in `cpu=` on UK-01. After the next release candidate is installed there, read `resolve=` from the `round` lines and `cpu=` from the `beat` lines for an hour and compare them with the figures at the top.
- A live w3wp that stays alive but disappears from the counters is no longer dropped by incidental churn. It is dropped when the process exits (its bound identity vanishes), which is the normal case.

## Deferred for the owner

- The pending runtime retry (one module snapshot per pending selected target per round, about 1 to 10 ms each on the dev PC). To cut it, it would back off (for example 15 s, 30 s, 60 s, 2 min) and must leave a visible `throttled` marker with a reason; that needs a new reason in the stored vocabulary. Not done, as the owner rules require a marker and the vocabulary should not change in this packet.
- Merging the proc10 and procIO `\Process(*)` queries.
