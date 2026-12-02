# BL-813 recorder cadence

The recorder takes host samples on the configured interval. The own-load budget reads CPU as a percentage of one core, Go heap in use, and private committed bytes from `SelfReading`. Host utilization and provider wall time contribute no strikes. An in-flight read keeps its slot and may finish after the recorder has moved on to other sources.

## Core tier

| Group ID | Reading kept on the configured cadence |
| --- | --- |
| `host` | Fixed machine counters for CPU, memory, disk and network, and the busiest-process list when process recording is enabled. |
| `diskCpu` | Per-disk latency and throughput, CPU queue and scheduler activity. |
| `memPressure` | Paging, fault and kernel-pool counters. |
| `iis` | IIS site and app-pool counters, including active requests and worker ping latency. |
| `redis` | Existing Redis service counters from the local Redis collector. |
| `mongo` | MongoDB server status, WiredTiger cache and replica set state from the local Mongo collector. |
| `sqlHost` | SQL Server's existing Windows counters, including batch rate, locks and buffer activity. |

Core groups are never thinned, widened or skipped, and they never enter the retry back-off below. If a core sampler returns errors, it is attempted on every round and no `failing` marker is written for it, because those readings are what root cause needs under host stress.

`HostCollector.topProcesses` builds `Sample.Procs` directly from the host process snapshot. `proc10` and `procIO` publish separate, targeted CPU, memory and I/O detail and remain optional. `http` covers separate HTTP request queue counters. `sqlLog` tails ERRORLOG rather than reading SQL counters. `aspnet` supplies optional classic ASP.NET detail. Existing collector settings, target selection, and applicability rules still govern which sources are enabled and when a source is due.

After two over-budget self windows the optional cadence steps through 15, 30 and 60 seconds, using the configured interval as its floor. An optional source with an equal or slower configured cadence keeps its existing pace. Five calm windows step the ladder back. The sample cadence, gap detection, and running-late threshold use the configured interval. Optional cadence is restored only when the saved state identifies an own-load reason at the same configured interval. Legacy wall-time probation and saved intervals without a measured reason are ignored.

## In-flight reads and failures

A read gets a serial wait before siblings can proceed. The recorder keeps the result if it is available by the round boundary. A read that crosses that boundary remains in flight, and the next round does not launch a replacement while the slot is occupied. A completed result from an earlier round is recorded once in the round that receives it. The sample format has one timestamp per row, so a received late result shares that round's timestamp. Each source retains its own interval between read attempts. Dormant providers keep their silent applicability probes.

For optional samplers, an actual sampler error, including a timeout returned by the provider, counts toward a three-error streak. Core-tier samplers (`host`, `diskCpu`, `memPressure`, `iis`, `redis`, `sqlHost`) are never put on retry back-off: their errors are recorded as missing readings and they are read again on the next round. After the third error the sampler waits twice its normal cadence and then doubles on each failed retry up to 15 minutes. A successful read, including an empty result, clears the streak. The back-off is per optional sampler and independent of the own-load budget. The fixed host read keeps the base cadence and reports actual host errors through its existing collect-failure path. Failure streaks reset on process restart. The old outer one-second Event Log diagnostic reported elapsed wait. Elapsed wait alone does not count as an error now. The Event Log's existing row cap and cooperative partial-batch budget remain in place.

## Recording markers

Manifest events use kind `throttled` and detail `<reason>:<groupID>` with no spaces. `parseThrottleDetail` validates the closed reason set and the group ID syntax for the rate limiter. The recorder uses its group IDs, including `host`. No provider messages or data are written in the detail.

| Reason | Decision |
| --- | --- |
| `own-cpu` | An optional read is held by a widened cadence caused by the recorder's own CPU. |
| `own-heap` | An optional read is held by a widened cadence caused by the recorder's own heap. |
| `own-private` | An optional read is held by a widened cadence caused by the recorder's own private bytes. |
| `still-running` | A reading is absent because the source still has an outstanding worker. |
| `failing` | Optional groups only: three consecutive errors start a retry delay, another error extends it, or a sample is held by that delay. |

One marker is allowed per group and reason every ten minutes. A restart seeds the limiter from the retained manifest events. The existing 200-event cap still applies. An in-flight read also appears as `<groupID>: busy` in sample coverage. Own-load and failure back-off use the group ID in `Missing` and put the reason in the marker. The series response forwards the stored kind and detail.

The timeline will show **Recorder note: throttled**. Reason-specific timeline wording is a separate UI follow-up that requires a prototype.

## Footprint

| Resource | Budget for this change |
| --- | --- |
| CPU | Keep the existing own-CPU target of 1% of one core. Constant-time scheduling checks per source and rates from the existing self reading. |
| Memory | One bounded worker slot and result per source, a reused marker slice and the latest timestamp per group and reason. Steady scheduling and suppressed-marker bookkeeping target zero new allocations per tick. |
| Disk | Keep the current configured core sample volume and the existing 200-event manifest cap. A compact marker adds roughly 70–100 JSON bytes, including its timestamp and field names. |
| I/O and network | Zero added provider reads. Markers admitted in the same round share one existing-style atomic manifest rewrite. Suppressed markers cause no writes. |
| SQL load | Zero added SQL statements, SQL connections or Windows-counter reads. The existing `sqlHost` read stays on the configured cadence. |

The baseline for live validation is UK-01, where the recorder was measured at 1.0–1.4% of one core against its 1.0% target. BL-813 stays unticked until before and after figures and marker behavior have been confirmed there.
