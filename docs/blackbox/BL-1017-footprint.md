# BL-1017 footprint: processor speed (`% Processor Performance`)

Owner rule (negligible, number before and after). The `diskCpu` group now also reads
`\Processor Information(_Total)\% Processor Performance`: the processor's real speed as a percent of its normal speed.
Under 100 the processor ran slower than normal (power saving or heat); over 100 it boosted. It is recorded as
`diskCpu.cpu.perfPct`. It is one more fixed path on the PDH query `diskCpu` already opens every round: no new collector,
no new thread, no new query, no new handle other than the one counter handle. A host without the counter leaves it out
(same tolerant open as Processor Utility), never an error, never a 0.

## Budget

| Resource | Per recorded round (15 s) | Basis |
|---|---|---|
| CPU | one more formatted counter read on the existing `\Processor Information(_Total)` object, and one rate-gate step in the engine | PDH charges per object, not per counter (`FOOTPRINT-PASS-2.md`): this object was already read for Processor Utility |
| Memory | +400 bytes allocated, +1 allocation (`diskCpu` fixture: 3,516 to 3,916 bytes, 20 to 21 allocations; limit 7,000 / 40) | the engine's output map for the group grows past one more bucket |
| Disk | one optional number in the sample JSON, up to about 30 uncompressed bytes (`"perfPct":137.44815329184408,`) | the store compresses; an unread value is left out |
| I/O, SQL | none | same query, same sample write |

## Numbers (2026-12-09)

One number per collector: **`diskCpu` +400 bytes and +1 allocation per round on the fake source; about +0.3 ms wall per
real PDH read of the whole query (14.8 ms to 15.1 ms, 2 percent, inside the run-to-run spread).** No other collector
changed.

| What | Before | After | Real or fake |
|---|---|---|---|
| `TestPerGroupFootprintBudget`, `diskCpu` (original fixture, which seeded neither Utility nor Context Switches) | 3,500 bytes, 19 allocs | not measurable: the fixture did not seed the counter | fake counter source |
| Same test with Processor Utility seeded (the fixture now seeds Utility, as production does) | 3,516 bytes, 20 allocs (perf path in the query, no reading) | 3,916 bytes, 21 allocs (perf reading seeded at 93) | fake counter source |
| `TestCompositionFootprintGate` (all groups, 220 ticks, 3 runs each) | 390 allocs/tick, 74.2 to 75.5 KB/tick | 390 to 391 allocs/tick, 79.6 to 80.6 KB/tick | fake shared source, real store |
| Real PDH read of the machine counters only (`\Processor Information(_Total)`, 5 runs x 100 reads, wall, median of medians) | Utility alone 562 us | Utility + Performance 585 us (Performance alone 570 us) | real PDH on this PC (Windows 11) |
| Real PDH read of the whole `diskCpu` query as it ships, wall | 14,758 us without the counter | 15,065 us with it | real PDH on this PC |
| Retained heap growth over the composition run | 19.9 to 27.7 KB | 20.5 to 23.7 KB | fake sources |

Reading the table:

- The extra 5 KB per tick in the composition run is not `diskCpu` code. The allocation profile puts the whole rise in
  `compCounterSource.Collect`, the test's one shared fake source, which hands its whole path list to each group on
  every read. A production group reads only its own query. The `diskCpu` row above is the honest per-group number.
- The 14.8 ms is the `\System` object (Processor Queue Length, Context Switches/sec), as measured in
  `FOOTPRINT-PASS-2.md`, not the new counter. The wall figures are wall time of `PdhCollectQueryData` plus the formatted
  reads, not process CPU, and this PC is not the server.
- The composition CPU per tick (`windows self-stat` line) moved between 430 and 930 us per tick from run to run with no
  code change, so it is not used for this comparison.

## Tests that hold it

- `TestPerGroupFootprintBudget` (limit 7,000 bytes and 40 allocations for `diskCpu`) and `TestCompositionFootprintGate`
  (150,000 bytes per tick, retained growth under 128 KiB, flat goroutines) run with the new reading seeded: both
  fixtures now seed Processor Utility and Processor Performance, so the gate covers the counter from now on.
- `TestBL1017DiskCPUPerfPct` (61.5, 100 and 118.25: nothing capped, JSON field present),
  `TestDiskCPUPerfPctWaitsForTwoBaselines`, `TestDiskCPUPerfPctToleratedMissing` (path not opened, no reading, invalid
  status, NaN: no error, no 0, no JSON key) and `TestDiskCPUOpensWithoutProcessorPerformance` (the real tolerant PDH
  open over the PDH test seam, with the counter reported absent: the query opens and keeps the other counters).

## Not measured

- Only this PC read the real counter (137.4 percent, a boost, on a laptop-class CPU). No real server, VM or Windows
  Server edition was read, so which hosts lack the counter, and the counter's value on a host with fixed clocks, are
  unverified. Server CPU cost is unknown: this PC measured about 2 to 4 times cheaper than the server in
  `FOOTPRINT-PASS-2.md`.
- The permanent opt-in `TestGroupCPUProfile` (`UNRAVIS_GROUP_CPU=1`, every group over real native paths) was not run for
  this change; the wall figures above came from a throwaway test that was removed.
