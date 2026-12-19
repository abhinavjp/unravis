# Live check, 20 Dec 2026: historical Blackbox retrieval (BL-1211 H11) on a real recording

Where: the owner's development PC (DESKTOP-QQDVSD1), its own running recorder (service `UnravisBlackbox`, recorder 0.1.0-rc.96, interval 15 s, keepDays 7). This is a real recording, not a fixture, but it is **not a production server**: the backlog's "live read from a real server" is still open. Nothing was written to the recording, no retention was changed, no server was touched. Recorded values and paths are not copied here.

Recording at the time: 169 hour files, about 175 MB (about 1 MB an hour), oldest kept hour 2026-12-12 21:00 UTC; the manifest's removed-hours ledger (H1) holds 2026-12-12 11:00 to 21:00 UTC.

## 1. `unravis ops history` (the ops reader, the RC Agent's path), as a normal user

| Window (UTC) | Wall | Files / bytes read | Answer |
|---|---|---|---|
| 12 Dec 19:00 to 23:00 | 0.4 s | 2 / 2.1 MB | `complete:false`. 19:00 to 21:00 `expired`, reason `removed-by-housekeeping`, evidence `ledger` (proof, matches the manifest's ledger); 21:00 to 23:00 `data` |
| 18 Dec 21:00 to 19 Dec 21:00 | 0.8 s | 24 / 33 MB | `complete:false` (the collector words below); no cut |
| 19 Dec 10:00 to 12:00 | 1.6 s (first run, cold) | 2 / 2.8 MB | as above; `events` 10:00 to 11:00 `collection_failed` (the recorder wrote `missing` for it), 11:00 to 12:00 `data` |

Words checked against their evidence on this PC:
- `cpu`, `memory`, `disk`, `network`, `procs`, `tcp`, `http`, `volumes`, `facts`, `paths`: `data`, evidence `sample`.
- `iis`, `clr`: `collection_failed`, reason `collector-reported-missing`, evidence `sample.missing`. The recorder itself writes `"missing":["clr","events","iis"]` on every sample. IIS is not installed on this PC (no `W3SVC` service), so the recorder marks a collector that does not apply here as missing; the engine reports the recorder faithfully. That is a recorder-side wording issue, logged in the backlog, not changed here.
- `redis`, `mongo`, `aspnet`, `logs`, `iisLog`, `vm`, `sqlHost`, `sqlLog`, `extraCounters`: `collector_off`, reason `not-in-recorded-samples`.
- All `sqlDmv.*`: `collector_off`, reason `no-sql-file-for-hour`, `read.sql.missing` = hours asked, `locked` false. Correct for this PC: there is no SQL Server instance (no `MSSQL*` service, no `Microsoft SQL Server\Instance Names` key), so the SQL service writes no hour files. Opening a named hour file returns "file not found", not "access denied". **SQL retrieval was therefore not proven live** (only on fixtures).
- `sqlDmv.qtext`: `restricted`, reason `statement-text-not-served`, evidence `policy` (H10 not built).

## 2. Seven days through the engine (`TestLiveSevenDayRead`)

`UNRAVIS_LIVE_BB_DIR=D:\UnravisBlackbox go test ./internal/bbhistory -run TestLiveSevenDayRead -v` (skipped when the variable is unset, so CI never depends on a machine's recording). Same engine as the app route, the CLI, MCP and Code Mode; default budgets (128 MiB read, 40 s wall per server).

**Defect found and fixed in this change.** Before: the first page of a 7-day request read 134 files (128 MiB), stopped on `byte-budget` at 18 Dec 10:00, and called the last 35 hours `collection_failed` / `read-stopped-byte-budget`, which told the investigator the recorder had failed to record the most recent day and a half, though the files were there. Coverage is on the first page only, so no interface could get 7-day coverage of this PC at all.

After: hours the read never reached get no word. The server says `coverageTo` (here 2026-12-18 10:00), every collector is `complete:false`, and asking again from `coverageTo` gives the rest:

| Step | Wall | Hour files / bytes | Result |
|---|---|---|---|
| Coverage call 1, from 12 Dec 21:00 | 1.8 s | 134 / 134 MB | stopped `byte-budget`, `coverageTo` 18 Dec 10:00, no `read-stopped-*` span |
| Coverage call 2, from 18 Dec 10:00 | 0.6 s | 35 / 48 MB | read to the end |
| Stitched | 2.4 s | | all 168 hours for all 56 collectors, no hole and no overlap |
| Timeline, 7 days, pages of 5,000 | 18.5 s in all, slowest page 96 ms | 461 MB over 252 pages | 410,423 rows, strictly ordered across every cursor, last row in the last hour; at most 241 samples held at once; heap 3 MiB at the end |

Each page re-reads only from its cursor's hour (about 1.8 MB a page here). No page went over the read budget or the wall cap.

**Second defect, several servers, found and fixed.** The same recording under three server ids, 7 days, one request: the coverage of the first two spent the 256 MiB request budget, the third was answered `collection_failed` / `request-budget`, and the first page came back with **no rows and no cursor**: a dead end, no way to page the timeline. Now the unread server says `coverageTo` (the range start) and the first page hands a cursor at the range start; the second page gave rows of all three servers (1,724 rows) and a cursor onwards.

Scope of this measurement: this PC records about 1 MB an hour. The `all` process scope (about 20 MB an hour, `HISTORY-CONTRACT.md`) was not run; at that size 7 days would take about 27 coverage requests of 128 MiB each.

## 3. Not run here

- The app chain (CLI `blackbox history` / MCP / Code Mode through `POST /api/blackbox/history`): the app was not running, and the local recorder's web reader needs its read key (HTTP 401), which was not looked for. These share the engine measured above; their own wiring is fixture-verified.
- A production server, SQL on live data, and protected statement text (H10).
