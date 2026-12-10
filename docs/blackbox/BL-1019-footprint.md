# BL-1019 footprint: all disks together (`PhysicalDisk(_Total)` read and write time)

Owner rule (negligible, number before and after). The `diskCpu` group already opened `\PhysicalDisk(*)\Avg. Disk sec/Read`
and `Avg. Disk sec/Write` as wildcards. PDH expands `*` to every disk **and** the `_Total` instance, so the aggregate was
already read, formatted and passed through the engine every round, and then thrown away. It is now kept in a small
`total` block (`diskCpu.total.readMs`, `diskCpu.total.writeMs`, milliseconds) and is never a row of the disk list.
No new path, no new query, no new handle, no new collector or thread: **zero extra PDH work**. The only new work is two
seconds-to-milliseconds conversions and one small struct per round. A host with no `_Total` instance leaves it out
(no error, no 0, no JSON key).

## Budget

| Resource | Per recorded round (15 s) | Basis |
|---|---|---|
| PDH CPU and I/O | none | the `_Total` counters were already in the query |
| Memory | +16 bytes, +2 allocations (`diskCpu` fixture: 3,948 to 3,964 bytes, 22 to 24 allocations; limit 7,000 / 40) | a `DiskTotal` struct and two float pointers |
| Disk | up to about 55 uncompressed bytes in the sample JSON (`"total":{"readMs":0.2731335766423358,"writeMs":0.03429499011206328},`) | the store compresses; an unread value is left out |
| SQL | none | |

## Numbers (2026-12-09)

One number per collector: **`diskCpu` +16 bytes and +2 allocations per round on the fake source; PDH cost unchanged
(no new counter).** No other collector changed.

Method: both fixtures (`budget_composition_test.go`, which feeds `TestPerGroupFootprintBudget` and
`TestCompositionFootprintGate`) now seed `\PhysicalDisk(_Total)\Avg. Disk sec/Read` and `Write`. "Before" is the old
collection logic (the `_Total` reading discarded) run on those same seeded fixtures, by temporarily making the `_Total`
branch `continue`; "after" is the shipped code. 3 runs each, results identical run to run.

| What | Before | After | Real or fake |
|---|---|---|---|
| `TestPerGroupFootprintBudget`, `diskCpu` | 3,948 bytes, 22 allocs | 3,964 bytes, 24 allocs | fake counter source |
| `TestCompositionFootprintGate` (all groups, 220 ticks) | 391 to 392 allocs/tick, 80.3 to 81.0 KB/tick | 394 allocs/tick, 81.3 to 81.4 KB/tick | fake shared source, real store |
| Real PDH | the same `\PhysicalDisk(*)` read as before | the same | real PDH on this PC, unchanged by construction |

For reference, the fixture before BL-1019 and without any `_Total` seed was 3,916 bytes and 21 allocs (BL-1017 doc). The
seed itself costs the engine two more readings, which is why "before" above is higher than that. One composition run
showed 5.2 ms per tick average (451 ms worst tick) from machine load on this PC; allocation numbers are not affected and
the other two runs were 0.62 ms per tick.

## Tests that hold it

- `TestPerGroupFootprintBudget` and `TestCompositionFootprintGate` run with the aggregate seeded from now on.
- `TestBL1019DiskCPUTotalLatencies` (seconds become milliseconds, two real disks stay two rows, JSON `total` block),
  `TestDiskCPUTotalToleratedMissing` (no path, no reading, invalid, NaN: no total and no JSON key; total only; nothing
  valid leaves the group out), and the existing `TestDiskCPUPerDisk` (the aggregate is not a disk row).

## Not measured

- This PC has one disk, so the total equals that disk (read 0.27 ms both in the real read). A real multi-disk server,
  where the total is the average over several disks, was not read.
- Server CPU cost not measured (none expected: no PDH change).
