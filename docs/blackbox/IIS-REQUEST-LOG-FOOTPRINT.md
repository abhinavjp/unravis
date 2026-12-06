# BL-798 and BL-800 IIS request-log reader footprint

Prototype measured on 2026-12-06. [Limit our load, not the server's duration](LOAD-NOT-DURATION.md).

## What is read

- One cursor per `W3SVC<id>` folder. The reader accepts daily `u_exYYMMDD.log` files and orders them by the date in the name. It reads file metadata and at most 256 entries per directory scan round. After discovery, it checks the directory stamp and probes the next day's filename, with a periodic rescan every 20 calls as a fallback.
- The first discovery attaches at the newest file's EOF. It reads at most 32,770 bytes to find `#Fields:` and the last newline near the cursor. A declaration in the tail window takes precedence. If a large file has a gap between the two windows and no complete declaration in the tail window, `LayoutUnverified` is set and rows are counted as skipped until a declaration is observed or the reader rolls to a new file. A historical layout change could place a private numeric column at the old status or duration position.
- Each later round reads up to 4 MiB per folder, including any incomplete-line reread. A normal partial line stays at the last newline and is retried on growth. Lines longer than 16 KiB are discarded in bounded chunks and counted once when their newline arrives. A rollover drains the old file's observed size first, counts any abandoned partial line, then reads the next file from zero. The next discovered file contributes to `BehindBytes` if it must wait. A smaller file or changed filesystem identity resets the cursor to zero.
- The parser validates the W3C date and time as UTC and aggregates status and `time-taken` in milliseconds. It shares the importer's case-insensitive `#Fields:` and original column-position conventions. In `Stats`, `Requests` includes 1xx, the class counts cover 2xx through 5xx, and exact counts cover 500, 502, 503 and 504. Slow counts use strict thresholds above 1, 5 and 30 seconds. The 33 histogram buckets have inclusive upper edges of 0, 1, 3, 7, and so on through 4,294,967,295 ms. p50, p95 and p99 are nearest-rank bucket upper edges capped by the observed maximum. `NoTimeTaken` marks a layout without the field. A row with a `-` duration contributes only to status and request counts.
- Private columns are used only to advance through the input row. The reusable read buffer is cleared when the round finishes. Output contains numeric counts, durations, byte counts and flags. There are no per-request strings, identifiers, timestamps or writes to the log folder.

## Budget

Proposed cadence is 15 seconds, or 5,760 rounds per day. The table gives prototype limits and targets for a future group of up to eight sites. Per-day CPU and I/O are extrapolations for a full day at the stated rate.

| Resource | Per round | Per day |
|---|---|---|
| CPU | Proposed steady-state target of 35 ms of recorder process CPU across eight sites. The byte and directory-entry caps bound work. | About 202 CPU seconds at that target, or 0.24% of one core. |
| Memory | One 64 KiB reusable byte buffer plus cursor metadata per site. Eight site buffers use 512 KiB. Proposed steady-state allocation budget of 32 KiB and 256 allocations across eight sites. Directory discovery is bounded separately by entries per round. | Same retained buffers. At the allocation target, at most 180 MiB allocated and reclaimed over 5,760 steady-state rounds. |
| Disk storage | Zero bytes written by the reader. | Zero bytes written. |
| File I/O | Hard limit of 4 MiB per folder. Propose a shared limit of 16 MiB across eight sites in the future group, with any backlog carried forward. | Up to 22.5 GiB logical file reads per folder, or 90 GiB at the proposed shared limit. |
| Directory I/O | Metadata probes per folder, with a ceiling of 256 entries per folder when a scan runs. | A fallback rescan every 5 minutes at the proposed cadence, plus scans for directory changes and rollover. |
| SQL load | Zero statements and zero rows. | Zero statements and zero rows. |

The shared limit needs a fair share across folders so a busy site cannot hold up its siblings. Serialize file reads and keep one group read in flight. If it crosses a round boundary, keep it running, let the other groups continue and record its result once it returns. Use `throttled` with the existing rate-limited reason `still-running` for in-flight skips and `own-cpu`, `own-heap` or `own-private` for optional-group back-off. When a byte cap leaves work queued, use `read-cap` with `BehindBytes` and continue from the cursor at the next scheduled round. Host saturation and elapsed read time leave the cadence alone. [BL-813 recorder cadence](bl813/SPEC.md)

## Measurements

Windows amd64, Go 1.27.4, Intel Core i9-14900K, `-cpu=1`. The fixture uses 256-byte W3C rows with a synthetic URL path, query, client IP, username and user agent. Each site has 30 older file entries. The rates of 20, 100 and 500 requests/s **per site** are workload assumptions for this experiment. UK-01 traffic data was unavailable. Each operation represents 15 seconds of arrivals at all sites. Fixture generation and append writes are outside the measured interval.

```powershell
go test ./internal/iislog/ -run '^$' -bench '^BenchmarkRound$' -benchmem -benchtime=1s -count=3 -cpu=1
go test ./internal/iislog/ -run '^$' -bench '^BenchmarkColdRound$' -benchmem -benchtime=1x -count=1 -cpu=1
```

`ns/op` is elapsed time and `cpu-ns/op` is user plus kernel CPU from Windows `GetProcessTimes`. Read rates use the bytes returned by file reads. The benchmark rate divides by elapsed benchmark time and the cadence rate divides by 15 seconds.

The steady-state table uses the median of three runs for each metric.

| Requests/s per site | Sites | Elapsed ns/op | CPU ns/op | Allocated B/op | Allocs/op | Read B/op | Read B/s during op | Read B/s at cadence |
|---|---|---|---|---|---|---|---|---|
| 0 | 1 | 45,843 | 45,867 | 2,062 | 17 | 0 | 0 | 0 |
| 0 | 8 | 379,064 | 378,359 | 16,499 | 139 | 0 | 0 | 0 |
| 20 | 1 | 103,358 | 102,142 | 1,829 | 15 | 76,800 | 743,047,413 | 5,120 |
| 20 | 8 | 1,018,958 | 1,023,271 | 14,606 | 123 | 614,400 | 602,969,125 | 40,960 |
| 100 | 1 | 403,125 | 401,894 | 2,203 | 17 | 384,000 | 952,557,832 | 25,600 |
| 100 | 8 | 3,308,449 | 3,322,557 | 17,586 | 138 | 3,072,000 | 928,531,679 | 204,800 |
| 500 | 1 | 1,684,181 | 1,671,231 | 2,198 | 17 | 1,920,000 | 1,140,020,035 | 128,000 |
| 500 | 8 | 13,837,847 | 14,008,621 | 17,472 | 137 | 15,360,000 | 1,109,999,255 | 1,024,000 |

At 20, 100 and 500 requests/s per site, eight sites would respectively read about 3.30, 16.48 and 82.40 GiB of log data per day at a sustained rate. The busiest fixture used about 81 CPU seconds per day at that cadence, or 0.093% of one core. Its three CPU results ranged from 12.6 to 16.0 ms per round. The steady-state benchmark replays the same tail and measures cached reads plus parsing.

### First read of a cold tail

The Windows benchmark created a 196 MiB file with unbuffered, write-through fixture I/O, held a recent `#Fields:` declaration near EOF, and attached using 32,770 bytes of layout probes. It then appended 4 MiB with unbuffered, write-through I/O. The timed reader used its ordinary buffered file reads for the first access to those appended bytes. It parsed 16,384 requests and went straight to the tail of the resulting 200 MiB file.

| Elapsed ns/op | CPU ns/op | Allocated B/op | Allocs/op | Read B/op | Read B/s during op | Read B/s at cadence |
|---|---|---|---|---|---|---|
| 15,225,600 | Clock did not advance in this single round | 1,840 | 18 | 4,194,304 | 275,477,091 | 279,620 |

## Tests that hold the limits

`internal/iislog/reader_test.go` covers attachment at EOF, rollover, reset on shrink and replacement, partial lines and CRLF, BOM, layout changes, missing durations, malformed rows, oversized lines, byte-cap catch-up, directory entry limits, status and histogram edges, and numeric-only output. The parser allocation test enforces zero allocations for a declaration and two rows, including a malformed row.

## Not measured

Real IIS on BG-SRV-UK-01 was not run. Live logging rates, line lengths, field layouts at service startup, rollover timing and file retention during active writes are unverified. There is no measurement of physical storage traffic, filesystem read-ahead, recorder integration or end-to-end recording cost. This prototype holds its cursor in memory. An in-place rewrite that regrows to the previous size between rounds can evade the size and filesystem identity check. The rollover reader uses the old file's size snapshot and can miss writes to that file after advancing. Support for size-based, hourly and non-daily names is outside this daily-file prototype.
