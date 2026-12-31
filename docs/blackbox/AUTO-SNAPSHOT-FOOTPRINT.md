# Log tails and automatic snapshots: footprint record

BL-697, inventory rows 107 and 108. Design: `WHOLE-STACK.md` section 4.5. Measured 26 Dec 2026 in a Linux container (Xeon 2.10 GHz, 4 shared cores) with fakes and temp files. Nothing here ran on Windows, or beside a real SQL Server, Redis or MongoDB.

## Automatic snapshots

Off by default. With every trigger off the recorder makes none.

| Cost | Measured | Command |
|---|---|---|
| One sampling round, all four triggers on, 200 dumps, 16 services, 16 drives, nothing new | 1,068 ns, 0 bytes, 0 allocations | `go test ./internal/blackbox -run xxx -bench BL697AutoSnapshotTick -benchtime 2s` |
| One bundle near the size limit (98 MB unpacked, two made-up hour files), without the pace limit | 0.62 s, 0.89 MB allocated, 12.6 MB zip | `go test ./internal/blackbox -run xxx -bench BL697LargestAutoBundle -benchtime 2s` |

The triggers read what the recorder already collected. They add no query, no process and no file scan to a round. The bundle is made on one goroutine of its own, never on the sampling path.

Limits in `internal/blackbox/autosnapshot.go`:

| Limit | Value |
|---|---|
| Reading speed while making a bundle | 4 MB a second, so 98 MB should take about 25 s (calculated, not measured) |
| Covered time and unpacked size of one | last hour, 100 MB |
| Wait after the first trigger, so triggers that come together share one bundle | 1 minute |
| Quiet time after one (later triggers are counted, not acted on) | 30 minutes |
| Kept on disk | 5 bundles and 500 MB; the oldest automatic one goes first |
| Free space | must stay at least 1 point above `minFreePercent`, or it is skipped with the reason |
| List in status | last 10 results, 6 triggers each |

The 500 MB is outside `maxGB`.

## Log tails in a bundle

Read only while a bundle is being made, never in a sampling round.

| Limit | Value |
|---|---|
| Read from the end of each log | 512 KB (SQL Server: shared by the live log and the one before it) |
| Lines kept for each log | 500 |
| Logs in one bundle | 8 |

The time a tail adds to a bundle was not measured.

## Not measured

- CPU, disk and memory of the recorder process on a real server while a bundle is made.
- The effect of the pace limit on a busy disk.
