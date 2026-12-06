# BL-798 and BL-800 IIS request-log reader footprint

Prototype measured on 2026-12-06. [Limit our load, not the server's duration](LOAD-NOT-DURATION.md).

## What is read

- One cursor per `W3SVC<id>` folder. The reader accepts daily `u_exYYMMDD.log` files and orders them by the date in the name. It reads file metadata and at most 256 entries per directory scan round. After discovery, it checks the directory stamp and probes the next day's filename, with a periodic rescan every 20 calls as a fallback.
- The first discovery attaches at the newest file's EOF. It reads at most 32,770 bytes to find `#Fields:` and the last newline near the cursor. A declaration in the tail window takes precedence. If a large file has a gap between the two windows and no complete declaration in the tail window, `LayoutUnverified` is set and rows are counted as skipped until a declaration is observed or the reader rolls to a new file. A historical layout change could place a private numeric column at the old status or duration position.
- Each later round reads up to 4 MiB per folder, including any incomplete-line reread. A normal partial line stays at the last newline and is retried on growth. Lines longer than 16 KiB are discarded in bounded chunks and counted once when their newline arrives. A rollover drains the old file's observed size first, then looks at that file's size once more before leaving it and reads any bytes added in between (same byte limit; if the limit stops that read, the rest comes next round and the new file waits), counts any abandoned partial line, then reads the next file from zero. The next discovered file contributes to `BehindBytes` if it must wait. A smaller file, a changed filesystem identity, or a changed start of file resets the cursor to zero. The start of file is the first up to 128 bytes, compared with what the cursor remembered on every round that finds the file (one 128-byte read per folder per round, not charged to the byte cap). Those bytes hold the log's `#Date:` line to the second, so an in-place rewrite that regrows to the old size or beyond is noticed. The remembered start only grows, so a file that began short and was appended to is never mistaken for a rewrite.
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

The first two weaknesses are fixed in the integrated build (see below): the start-of-file identity catches an in-place rewrite, and the old file is looked at once more before the reader leaves it. Rows written to the old file after that second look can still be missed.

## Integrated group (BL-798 and BL-800, step 1)

Built on 2026-12-06 as the optional recorder group `iisLog` (collector `web.iislog`, in `internal/blackbox/iislog.go`). Nothing here was run on a real IIS host: the figures are over fixture folders on a developer PC, and UK-01 is still unmeasured.

### What the group does

- **Where the folders are.** The same read of `applicationHost.config` as the sources manifest (`iisLogLayoutOf`, shared with `iisSources`; there is no second parser). Sites with logging off are left out. A central log mode (`CentralW3C`, `CentralBinary`) makes the group not applicable, with the reason shown in the recorder's own start-up lines. The list is read once when the group is built, then at most every 15 minutes (the manifest cadence) and, when the process set changes, at most every 5 minutes. A sample never reads the settings. No IIS, or logging off everywhere, is silence: no row, no `Missing` entry, no failure count.
- **What it reads.** Daily W3C logs only (`u_exYYMMDD.log`, the IIS default). Hourly, weekly, size-based, NCSA, IIS-format and central logs are not read.
- **Load.** One read in flight (the group's own worker slot; a read still running shows as `still-running`). A shared byte cap of 16 MiB per round, held to 4 MiB per folder. Each folder first gets an equal share (16 MiB divided by the sites, so 2 MiB each for 8 sites); the bytes the quiet folders did not use go in a second pass, equally, to the folders that stopped at their share. The first folder rotates each round. A backlog is carried: the cursor stays where it stopped, `behindBytes` says how much is left, the row says `behind`, the group says `readCapped` and the recorder writes the rate-limited `throttled` marker `read-cap:iisLog` (at most one per 10 minutes). One shared 64 KiB read buffer serves all folders. The group backs off only through the recorder's own CPU, heap and private-byte budget (the optional cadence ladder), never because the host is busy or a read is slow.
- **What a sample holds.** One row per site folder, written only for folders that exist: `name` (`W3SVC<id>`), `siteName` (the name from the configuration, cleaned and cut to 64 bytes), request count, 2xx, 3xx, 4xx and 5xx counts, exact 500, 502, 503 and 504 counts, requests slower than 1, 5 and 30 seconds, p50, p95 and p99 and the largest `time-taken` in ms (bucket upper edges, never above the maximum), lines skipped, `behindBytes` and `flags`. In a counted row, a count that is not written is zero. A row of a restart, a new folder or a replaced file carries `reset` and no counts. A row with counts but no `time-taken` column carries `noTimeTaken` and no durations. The group also has `coverSec` (seconds since its previous read, so a count under back-off is not misread as one interval), `omitted` and `readCapped`. At most 32 sites are read (the lowest ids with logging on); the rest are counted in `omitted` and not read. The group never writes a URL, query, address, user, referer, user agent or cookie, and the privacy test marshals a sample built from rows that contain all of them.
- **Cursors are in memory only.** After a recorder restart each folder attaches at the end of its newest file, so requests logged while the recorder was down are not counted. This is a stated limit. So is this one: a sample that the store fails to write loses that interval's counts, because the cursor has already moved.
- **Reading it.** The series route charts per site and per number (requests, 5xx, p95, slowest, over 1, 5 and 30 seconds, 4xx, p99, skipped, backlog) plus `iisLog.coverSec` and `iisLog.omitted`, in buckets of their own with their own cap of 400 lines, so many sites cannot push other groups' lines out. The same numbers are in `unravis blackbox series --group iisLog`, the MCP tool `blackbox_get_series` and Code mode. Counts are per sample window, not per second.

### Budget finally chosen

| Resource | Budget |
|---|---|
| Allocation per round, 8 sites | 44,000 bytes and 290 allocations (measured 21,958 bytes and 140 allocations; benchmark 17 to 27 kB and 169). Held by `TestPerGroupFootprintBudget`, row `iisLog`. |
| Recorder CPU per round | Target 40 ms at the extreme of 500 requests/s on each of 8 sites (4,000 requests/s), about 0.27% of one core; about 10 ms at 100 requests/s per site. No test compares CPU or time. |
| File I/O | 16 MiB per round across folders (4 MiB per folder), plus 128 bytes per folder for the identity check. |
| Sample size | At most 32 rows. Typical row about 170 bytes; the largest possible group (every number at its maximum, 64-byte site names) is about 24 kB, held by `TestIISLogWorstCaseSampleBytes` (limit 32 kB). 32 typical rows are about 5.3 kB. |
| Disk written by the reader | Zero bytes to the log folders. The samples grow the recording by the sample size above. |
| SQL load | Zero. |
| Folder-list read | One read of `applicationHost.config` (at most 4 MiB) every 15 minutes, or sooner on a process change (at most every 5 minutes). Not measured here. |

### Measured, integrated

Windows amd64, Go 1.27.4, Intel Core i9-14900K, median of three runs of 20 samples each. One operation is one sample: 15 seconds of 256-byte requests were appended to each site (outside the measured interval) and the group read them. The rates are workload assumptions per site; UK-01 traffic data was unavailable.

```powershell
go test ./internal/blackbox/ -run '^$' -bench BenchmarkIISLogGroup -benchmem -benchtime=20x -count=3
```

CPU is the process cycle counter (all threads, so GC counts), not the `GetProcessTimes` clock the prototype used, so the two columns are not directly comparable. Elapsed time is listed only to show it is not the limit: the appended bytes have just been written, so the first read pays for them, and a scanner on the PC can add to it.

| Requests/s per site | Sites | CPU ns/op | Elapsed ns/op | Allocated B/op | Allocs/op | Read B/op |
|---|---|---|---|---|---|---|
| 20 | 1 | 1,026,802 | 14,775,565 | 2,314 | 26 | 76,800 |
| 20 | 8 | 7,231,977 | 108,489,765 | 17,668 | 169 | 614,400 |
| 100 | 1 | 1,343,919 | 8,313,580 | 5,563 | 26 | 384,000 |
| 100 | 8 | 10,331,717 | 67,922,705 | 17,672 | 169 | 3,072,000 |
| 500 | 1 | 4,569,081 | 15,379,550 | 5,578 | 26 | 1,920,000 |
| 500 | 8 | 36,496,824 | 103,265,110 | 24,239 | 169 | 15,360,000 |

The 500 requests/s by 8 sites row is 36.5 ms, 4% over the prototype's 35 ms target and inside the 40 ms chosen above. That row reads 15.36 MB in a round, close to the 16 MiB cap, so a busier host would carry a backlog and say so. The allocation figures are the same order as the prototype's (16.5 kB and 139 allocations for 8 sites idle); the group adds the row slice and the counts and times structs.

### Tests that hold it

`internal/blackbox/iislog_test.go`: counts and attach, site isolation, absent IIS, logging off, central log, no `time-taken`, missing and unreadable folders (no group error, no back-off), every folder missing, restart reset, rollover, byte cap with fair share and backlog carried exactly, the `read-cap:iisLog` marker through the recorder, the 32-site cap, privacy (a sample built from rows with a URL, query, address, user and cookie), hostile log content, in-place rewrite, folder list refreshed on the manifest cadence and not per tick, folder list changes, name cleaning, bad ids, clock step back, worst-case sample size, and the sources-manifest parser shared. `internal/blackbox/budget_pergroup_test.go`: the `iisLog` row. `internal/iislog/reader_test.go`: late rows at rollover, the byte limit on them, in-place rewrite (same size and larger), identity growth of a short file, byte-limited rounds, a trailing partial line is not a cap, a shared buffer is cleared, `Stats.Add`. `internal/server/blackbox_series_iislog_test.go`: keys, labels, units, order, no zeros for what was not measured, no crowding out of other groups, hostile names.

### Not measured

- Real IIS on BG-SRV-UK-01 was not run. Live logging rates, line lengths, field layouts at service startup, rollover timing, file retention during active writes, the cost of the folder-list read and permissions of the recorder account on the log folders are unverified.
- Nothing was measured end to end (a recorder run writing samples) or on physical storage traffic and filesystem read-ahead.
- Rows written to the old file after the second look at a rollover can still be missed.
- The Unravis timeline importer (`internal/importer/bbsource`) does not read this group yet, and the Blackbox screens do not list it (no approved prototype); it is read through the series route (`--group iisLog`).
