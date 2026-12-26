# BL-798 and BL-800 IIS request-log reader footprint

Prototype measured on 2026-12-06. [Limit our load, not the server's duration](LOAD-NOT-DURATION.md).

## What is read

- One cursor per `W3SVC<id>` folder. The reader accepts daily `u_exYYMMDD.log` files and orders them by the date in the name. It reads file metadata and at most 256 new directory entries per scan round. A folder with more entries is listed over several rounds by position (the number of entries already seen), never by an open directory handle. A later round steps over the names it has already seen (names only, no per-entry metadata, in 256-name batches) before it reads its 256 new entries, so the work is not flat at 256: a listing of n entries reads about n*n/512 names in all (5,000 daily files, which IIS keeps forever by default, is about 50,000 names spread over 20 rounds, once per rescan and only when the folder's write time has changed or the 5-minute fallback is due). A folder of 256 entries or fewer is read in one round at 256 names. The folder is opened and closed inside each round: the folder is opened and closed inside each round, so it can be renamed or deleted between rounds (if its write time changes between two rounds the listing starts again from the top). After discovery, it checks the directory stamp and probes the next day's filename, with a periodic rescan every 20 calls as a fallback.
- The first discovery attaches at the newest file's EOF. It reads 32,770 bytes to find `#Fields:` and the last newline near the cursor: the first 16 KiB and the last 16 KiB. A declaration in the tail window takes precedence.
- **One-time backward search (attach only).** On a file larger than the two windows (about 32 KB) whose tail window has no declaration, the attach looks backward for the last `#Fields:` line before the tail: it reads 64 KiB chunks one after another into the reader's own 64 KiB buffer (no other allocation), over at most 1 MiB of the file (each chunk starts at a line start, so the reads add up to a little over 1 MiB, one overlapping line per chunk), and stops at the first declaration it finds. A declaration line longer than 64 KiB would be skipped, which IIS never writes. This is a one-time cost per folder per recorder start (and per new folder), counted in `BytesRead` of that round and outside the round's byte cap like the other attach probes: at most 1 MiB per folder, so up to 32 MiB once for 32 sites that all restart with a busy log and no declaration in the last 16 KiB; IIS writes a `#Fields:` line when it creates a file and again when the site's logging restarts, so a big file whose last 16 KiB has none is the usual case after a recorder restart. A declaration found this way makes the layout verified; a search that reaches the start of the file without finding one also verifies it (the layout from the first 16 KiB, if any, is then the last one). It is never repeated by later rounds.
- **Layout still unverified.** If the file is larger than the search and the search finds no declaration, the layout from the start of the file may be out of date (a declaration in the unsearched gap could have moved the columns), so `LayoutUnverified` is set. Rows that fit the layout from the start and validate (date, time, a three-digit status, and a numeric or `-` duration) are still counted as requests and in their status class, but their `time-taken` is NOT recorded (no duration counts, no percentiles) and the flag stays until a `#Fields:` line is read or the reader rolls to a new file. Rows that do not fit are counted as skipped. No request is dropped just because a layout is unproven.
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
| File I/O | Hard limit of 4 MiB per folder. Once per folder at attach: 32,770 bytes of layout probes, and up to about 1 MiB backward when the tail window has no `#Fields:` (not part of the cap; see "One-time backward search"). Propose a shared limit of 16 MiB across eight sites in the future group, with any backlog carried forward. | Up to 22.5 GiB logical file reads per folder, or 90 GiB at the proposed shared limit. |
| Directory I/O | Metadata probes per folder. When a scan runs, 256 new entries per round, plus the names already seen on an earlier round of the same listing (names only; about n*n/512 names for a listing of n entries over several rounds). | A fallback rescan every 5 minutes at the proposed cadence, plus scans for directory changes and rollover. |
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

- **Where the folders are.** The same read of `applicationHost.config` as the sources manifest (`iisLogLayoutOf`, shared with `iisSources`; there is no second parser). Sites with logging off are left out, and so are sites that do not write daily W3C files: `logFormat` other than `W3C` (NCSA, IIS, custom) or `period` other than `Daily` (hourly, weekly, monthly, size-based), each read from the site's own `logFile` element, else from `siteDefaults`, else the IIS defaults (W3C, daily). `enabled="false"` is inherited from `siteDefaults` the same way. These skips are silent (no row, no marker, no count: the file names such sites write, for example `u_ex26120612.log`, are not daily names, so there is nothing to read). If no site is left the group is not applicable with a reason ("no IIS site writes daily W3C logs ..." or "switched off for every site"). A central log mode (`CentralW3C`, `CentralBinary`) makes the group not applicable, with the reason shown in the recorder's own start-up lines. The list is read once when the group is built, then at most every 15 minutes (the manifest cadence) and, when the process set changes, at most every 5 minutes. A sample never reads the settings. No IIS, or logging off everywhere, is silence: no row, no `Missing` entry, no failure count. **A failed read is not "no sites".** If `applicationHost.config` is there but cannot be read (sharing violation, access denied, an empty read mid-write) or does not parse, the group keeps the folders and cursors it has (no reset, no lost counts) and asks again after 5 minutes (never sooner, whatever the process set does), not after a whole refresh period; only a successful read that lists no site drops them. A file that does not exist (IIS not installed) is a successful "no IIS". At the very first read a failure makes the group not applicable with the reason, as before; the recorder's own re-check of a not-applicable group is every 30 minutes, so a failure at recorder start can delay the IIS counts by up to that long.
- **What it reads.** Daily W3C logs only (`u_exYYMMDD.log`, the IIS default). Hourly, weekly, size-based, NCSA, IIS-format and central logs are not read. Files are opened with every share mode (read, write and delete) through the Windows API, because Go's own open leaves out delete sharing, which would have blocked IIS rolling a file over and an administrator renaming or deleting it for as long as a round held it. The folder is opened the same way, only inside a round.
- **When a row exists.** A row is written only for a folder, and counts only while the cursor holds a daily file in it and opened it this round (a log that cannot be opened, for example one another program holds with no sharing, gives an `unreadable` row with no counts; the cursor does not move, so nothing is lost when it opens again). A folder with no readable daily file (empty, only hourly or size-based names, only stray files) has no row at any round, never zeros, and the whole group is silent if no folder has a row. A folder with no file is looked at again only when its write time changes or every 20 rounds (5 minutes at 15 s), not by listing it every round; a first daily file found then is read from its first byte. A file or folder that disappears after attach gives one row with the `reset` flag and no counts, then no row until a file is back (a returning file is read from its start and flagged `reset`). An unreadable folder (not a folder, access denied) is a row with `unreadable` and no counts.
- **Load.** One read in flight (the group's own worker slot; a read still running shows as `still-running`). A shared byte cap of 16 MiB per round, held to 4 MiB per folder. Each folder first gets an equal share (16 MiB divided by the sites, so 2 MiB each for 8 sites); the bytes the quiet folders did not use go in a second pass, equally, to the folders that stopped at their share. The first folder rotates each round. A backlog is carried: the cursor stays where it stopped, `behindBytes` says how much is left, the row says `behind`, the group says `readCapped` and the recorder writes the rate-limited `throttled` marker `read-cap:iisLog` (at most one per 10 minutes). One shared 64 KiB read buffer serves all folders. The group backs off only through the recorder's own CPU, heap and private-byte budget (the optional cadence ladder), never because the host is busy or a read is slow.
- **What a sample holds.** One row per site folder, written only for folders that exist: `name` (`W3SVC<id>`), `siteName` (the name from the configuration, cleaned and cut to 64 bytes), request count, 2xx, 3xx, 4xx and 5xx counts, exact 500, 502, 503 and 504 counts, requests slower than 1, 5 and 30 seconds, p50, p95 and p99 and the largest `time-taken` in ms (bucket upper edges, never above the maximum), lines skipped, `behindBytes` and `flags`. In a counted row, a count that is not written is zero. A row of a restart, a new folder or a replaced file carries `reset` and no counts. A row with counts but no `time-taken` column carries `noTimeTaken` and no durations. A row whose layout could not be proved carries `layoutUnverified`: requests and status classes are counted, durations are not. The group also has `coverSec` (seconds since its previous read, so a count under back-off is not misread as one interval), `omitted` and `readCapped`. At most 32 sites are read (the lowest ids with logging on); the rest are counted in `omitted` and not read. The group never writes a URL, query, address, user, referer, user agent or cookie, and the privacy test marshals a sample built from rows that contain all of them.
- **Cursors are in memory only.** After a recorder restart each folder attaches at the end of its newest file, so requests logged while the recorder was down are not counted. This is a stated limit. So is this one: a sample that the store fails to write loses that interval's counts, because the cursor has already moved.
- **Reading it.** The series route charts per site and per number (requests, 5xx, p95, slowest, over 1, 5 and 30 seconds, 4xx, p99, skipped, backlog) plus `iisLog.coverSec` and `iisLog.omitted`, in buckets of their own with their own cap of 400 lines, so many sites cannot push other groups' lines out. The same numbers are in `unravis blackbox series --group iisLog`, the MCP tool `blackbox_get_series` and Code mode. Counts are per sample window, not per second.

### Budget finally chosen

| Resource | Budget |
|---|---|
| Allocation per round, 8 sites | 44,000 bytes and 290 allocations (measured 21,958 bytes and 140 allocations; benchmark 17 to 27 kB and 169). Held by `TestPerGroupFootprintBudget`, row `iisLog`. |
| Recorder CPU per round | Target 40 ms at the extreme of 500 requests/s on each of 8 sites (4,000 requests/s), about 0.27% of one core; about 10 ms at 100 requests/s per site. No test compares CPU or time. |
| File I/O | 16 MiB per round across folders (4 MiB per folder), plus 128 bytes per folder for the identity check. Once per folder at attach, outside the cap: 32,770 bytes of probes and up to 1 MiB of backward search for the layout (see "One-time backward search" above). No handle is kept open between rounds. |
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

`internal/blackbox/iislog_test.go`: counts and attach, site isolation, absent IIS, logging off, central log, no `time-taken`, missing and unreadable folders (no group error, no back-off), every folder missing, restart reset, rollover, byte cap with fair share and backlog carried exactly, the `read-cap:iisLog` marker through the recorder, the 32-site cap, privacy (a sample built from rows with a URL, query, address, user and cookie), hostile log content, in-place rewrite, folder list refreshed on the manifest cadence and not per tick, folder list changes, name cleaning, bad ids, clock step back, worst-case sample size, and the sources-manifest parser shared. `internal/blackbox/iislog_review_test.go`: daily W3C only and `siteDefaults` inheritance of format, period and enabled, a failed read of the settings against no IIS, folders and cursors kept across a failed read with the 5-minute retry, a folder with no readable daily file silent at every round, the first file of an empty folder counted from its start, a file or folder gone after attach never zero counts, the folder cap with nothing left for a second pass (no zero-byte read), a failed settings read retried at most every 5 minutes even when the process set keeps changing, and (Windows, `iislog_share_windows_test.go`) a log that another program holds with no sharing gives an `unreadable` row with no counts and loses none once released. `internal/blackbox/budget_pergroup_test.go`: the `iisLog` row. `internal/iislog/reader_test.go`: late rows at rollover, the byte limit on them, in-place rewrite (same size and larger), identity growth of a short file, byte-limited rounds, a trailing partial line is not a cap, a shared buffer is cleared, `Stats.Add`; the backward layout search (directive in the tail, found by looking back and the last one wins, straddling a chunk edge, absent everywhere in a small file against a large one, a giant line across the tail window), the unverified layout counting requests and not durations until a declaration, a layout change after attach, `Attached`, the empty-folder backoff, a listing over several rounds that keeps no handle and restarts when the folder changes; on Windows (`open_windows_test.go`) a file read mid-round can be renamed and deleted by another handle, and a 300-entry folder listed across rounds can be renamed between rounds. `internal/server/blackbox_series_iislog_test.go`: keys, labels, units, order, no zeros for what was not measured, no crowding out of other groups, hostile names.

### Not measured

- The one-time backward search for the layout (at most 1 MiB in 16 reads of 64 KiB per folder at attach, no allocation) was tested for correctness and its byte bound; its CPU and disk cost were not measured on a real big log or on UK-01.
- The share-delete open and the position-based directory listing were exercised on a Windows developer PC only (rename and delete of a file read mid-round, rename of a 300-entry folder between rounds), not against IIS itself rolling a file over while a round has it open.
- Real IIS on BG-SRV-UK-01 was not run. Live logging rates, line lengths, field layouts at service startup, rollover timing, file retention during active writes, the cost of the folder-list read and permissions of the recorder account on the log folders are unverified.
- Nothing was measured end to end (a recorder run writing samples) or on physical storage traffic and filesystem read-ahead.
- Rows written to the old file after the second look at a rollover can still be missed.
- The Unravis timeline importer (`internal/importer/bbsource`) does not read this group yet, and the Blackbox screens do not list it (no approved prototype); it is read through the series route (`--group iisLog`).

## Left-out numbers (BL-1002)

The recorder writes `leftOut` with site counts for non-daily W3C logs (`notDaily`), disabled logging (`off`) and central logging (`central`). When every site is excluded by its logging settings, the group records the counts without site rows. Samples omit `leftOut` when there are no exclusions.

The `leftOut` budget is at most 64 added bytes per marshalled sample and zero additional allocations per round on the steady path with no exclusions. `TestIISLogLeftOutSampleBytes` measured 60 added bytes using the largest count width permitted by the configuration file size. The `iisLog` row of `TestPerGroupFootprintBudget` measured the following on Windows amd64 with Go 1.27.4:

| Revision | Bytes per round | Allocations per round |
|---|---:|---:|
| Base (`d3827fab656a4cb9a269768e1714c87255d096c1`) | 24,520 | 140 |
| With BL-1002 left-out counts | 23,493 | 140 |

A second post-change measurement recorded 22,473 bytes and 140 allocations per round. The packet's 24,200-byte check also failed on one post-change run. The standing budget is 44,000 bytes and 290 allocations per round.

The read cap still applies, and the `throttled` marker behaviour is unchanged.

## Per-route split (BL-800, collector `web.iisroutes`, off by default)

Switch it on with `unravis-blackbox config set web.iisroutes on`; `web.iislog` must be on too. There is no second reader: the row that adds to the site's counts is counted per route in the same call (`RouteTable.observe` in `internal/iislog/routes.go`), and no byte more is read.

### What is stored

Per site row, `routes.list[]`: method, path pattern, the site row's own figures (requests, 2xx to 5xx, exact 500, 502, 503 and 504, over 1, 5 and 30 s, p50, p95, p99 and max), `slowMs` (total time of the requests slower than one second) and `hist`, the duration bucket counts. `routes.other` holds the same figures for every request with no listed route. The list and `other` add up to the site row exactly, buckets included. Percentiles of a longer window come from the added buckets with the same nearest-rank rule, so they are upper bounds and never an average.

### What a pattern can say

The rules hold for every request. None of them depends on how often something was asked for (review of 26 December 2026: frequency does not separate a word from a name, and `nino`, `rota`, `maygroup` were shown).

- **One word list.** A path part is text only if all of it is made of words from one list in the program (`internal/iislog/routewords.go`, about 660 words), joined directly or by `-`, `_` or `.`. The list holds no plausible given name, surname, company word, place or month. `TestBL800RouteWordsHoldNoNames` holds it against 3,732 names written for the test (`internal/iislog/testdata/names.txt`: UK, Irish, Indian, Pakistani, Arabic, African, Chinese, European, and words that are also names) and fails if a listed word is a name, if a name can be cut into listed words, or if a name joined to any listed word can. That check removed `count`, `success`, `id`, `single`, `scope`, `state`, `info`, `grid`, `erp` and others. Every word the review named is gone, and there is no longer a second list of words allowed "inside".
- **First part.** Text only if it is a known root (`api`, `rest`, `odata`, `scripts`, `account`, ... `routeRoots`) or a version; else `{app}`. A client's virtual directory is never shown.
- **Versions.** `v1` to `v99` only in the first three parts, and never at a closed place.
- **Closed places.** The place directly after a collection noun (`employees`, `users`, `companies`, `clients`, `documents`, ... `routeNouns`; any part that holds the letters of one) shows only an action from `routeVerbs` (`search`, `export`, `list`, ...); else `{id}`. A place that has taken one value that is not made of listed words (a number, an encoded value, an email, an unknown word, an over-long part) is closed in the same way. It never opens again while the recorder runs, whatever traffic follows, and a full table does not forget it.
- **Held back.** A listed word is shown only after 20 successful requests for it and 60 through its place.
- **Named routes.** `iisRouteTemplates` in `blackbox.json` (at most 64, at most 120 characters, validated: `CheckRouteTemplate`). A request that matches one is stored under exactly that text, whatever it was answered. That is the administrator's own choice of words; nothing of the request is stored.
- **Reader.** `IISRouteRanker` holds every stored route to the same rules again (`iislog.ShownRoute`) and repeats only a template of its own configuration as written. A recording changed by hand shows `{id}` or `{app}`, not `/employees/smith`.
- Requests answered 3xx (but 304) or 4xx teach nothing and never add a place: they are counted at a place that exists, else in `other`. A scanner cannot shape, close or fill the table.
- What was learnt is in memory only: after a recorder restart every word is hidden again until it and its place are proven.
- A file with a static extension is `{file}`; parts after the eighth are `{more}`.

The price is readability. A product's own words show as `{id}`, routes below a collection are counted together unless they end in an action, and one stray value closes a place for good. Named routes are the way back.

### Flags

`reset` (attach): no counts, so no routes. `rollover`, `behind`: the split follows the rows that were read. `noTimeTaken`: counts without times. `layoutUnverified`: the path column could be another column, so every request goes to `other`. No `cs-uri-stem` column: the same, with `noPath`. `unreadable`: no counts, no routes.

### Limits

256 places per site; a full table forgets places idle for 240 rounds (one hour). 40 routes per site and sample, sharing 240 between the sites (at least 5 each), picked in turn by slow time, errors and requests; the rest goes to `other`. So a route's figures over a window are at least what is shown.

### Measured

Synthetic log of 1,000 requests a second in all (15,000 rows of about 220 bytes a round, 11 patterns, ids in half of the paths, one request in ten from a scanner). Linux amd64, Intel Xeon 2.10 GHz, `-cpu=1`, median of three runs of 60 rounds (re-measured on 26 December 2026 after the rules became strict) on a machine shared with other work, so times vary by about a quarter. `ns/op` is elapsed time of one 15 second round.

```
go test ./internal/blackbox/ -run '^$' -bench BenchmarkIISLogRoutes -benchmem -benchtime=60x -count=3 -cpu=1
```

| Sites | Split | Elapsed per round | Allocated | Allocs |
|---|---|---:|---:|---:|
| 1 | off | 4.53 ms | 1,820 B | 17 |
| 1 | on | 7.45 ms | 23,042 B | 85 |
| 8 | off | 4.67 ms | 14,356 B | 123 |
| 8 | on | 7.62 ms | 184,140 B | 667 |

The split adds about 3 ms a round, 0.02% of one core, or about 200 ns a request (2 to 2.5 ms and 160 ns before the strict rules; the runs vary by about a quarter). One row alone, `BenchmarkRouteObserve` in `internal/iislog`: about 150 ns and no allocation without named routes, about 320 ns with a full list of 64 that the path does not match, so a full list about doubles the cost of the split. The sample sizes below were measured before the strict rules and were not measured again; the same log now gives fewer different routes, not more. With the split off the new code cost nothing measurable: `BenchmarkIISLogGroup` at 100 and 500 requests a second on 8 sites ran in the same range before and after (149 allocations both; medians 3.8 and 17.9 ms before, 3.9 and 19.8 ms after, inside the spread of the runs), with 128 B more a round.

| Resource | Measured | Held by |
|---|---|---|
| Sample size, this log | 2.4 kB for 1 site (11 routes), 18.7 kB for 8 sites (88 routes) | not bounded by itself |
| Sample size, worst case tried | 86 kB for 32 sites, 82 kB for 8 sites (240 routes) | `TestIISRoutesWorstCaseSampleBytes`, 110 KiB |
| Memory kept, 32 sites with full tables | 4.9 MB | `routeMaxNodes` |
| Allocations added a round, 8 sites | 544 | `TestIISRoutesAllocationBudget`, 1,500 |

Disk is the real cost, and the reason it is off by default: at one sample every 15 s, 2.4 kB is about 14 MB a day of plain text and 18.7 kB about 107 MB a day. The recording limits (`maxGB`, `keepDays`) still hold, so a busy server with many sites keeps fewer days.

### Not measured or not proven

Nothing was run against real IIS or a real log; the paths above are invented. CPU on Windows was not measured. How many of the owner's own routes the word list shows is unknown until it is switched on; expect few without named routes. The name list is written from memory, not a census: a rare name that is also a listed word is not excluded by the test. A place can show listed words for a while and close later, so earlier samples keep those words (listed words only). A site that answers 200 to every address lets a scanner close places, which hides words but shows nothing. There is no chart (it needs an approved prototype).
