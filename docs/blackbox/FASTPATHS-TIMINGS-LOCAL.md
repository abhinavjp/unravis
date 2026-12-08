# BL-1009 P-01: read timings on this PC (measured)

Measured on 2026-12-08 between 17:53 and 17:57 UTC, on DESKTOP-QQDVSD1 (the owner's PC), with `unravis` v0.1.0-rc.83 and the recorder from `manifest.json` (version 0.1.0-rc.83, interval 15 s, state running, first sample 2026-12-01T17:00:11Z, last 2026-12-08T17:51:57Z). Everything here is read-only: no recorder setting, no restart, nothing written into `D:\UnravisBlackbox`. Other agents were building and testing on the same PC at the same time, so the wall times are noisy; the first run of each window is a cold read (files not yet in the Windows file cache) and the later runs are warm.

What is measured and what is not:

- Measured: section 1 (sizes), section 2 (figures per sample), section 3 (`unravis ops blackbox --summary`, 1 h, 24 h and 7 d, three runs each, plus one extra 7 d run because one run crashed).
- Not measured: section 4 (`unravis blackbox series`) and section 5 (audit read). Both need the running Unravis app, and the app is not running on this PC (`unravis doctor`: `app not_running`; `unravis blackbox status -o json` answered `APP_NOT_RUNNING`). Starting the app (`unravis app start`) would also start its connections to sources, which the packet does not allow, so it was not done. What is left: run sections 4 and 5 once the owner has the app open on this PC.

## 1. Sizes of the recording folder

Folder and file pattern confirmed on this machine: `D:\UnravisBlackbox`, files `bb-YYYYMMDD-HH.ndjson` (UTC hour), plus `manifest.json`, `sources.json`, `diagnostics.log` and two folders the reader may not list (`sql`, `crash`; access denied to a plain listing, not touched).

Command as run: `Get-ChildItem D:\UnravisBlackbox -Filter 'bb-*.ndjson' | Measure-Object Length -Sum -Average -Maximum`

| What | Value |
|---|---|
| Hourly files (count) | 169 (2026-12-01 17h to 2026-12-08 17h UTC) |
| Total bytes | 154,357,273 (147.2 MiB, 154.4 MB) |
| Mean hour (bytes) | 913,357 |
| Largest hour (bytes) | 1,013,872 (`bb-20261208-02.ndjson`) |
| Newest full hour (bytes) | 925,896 (`bb-20261208-16.ndjson`, 240 lines, mean 3,858 bytes per line) |
| Full days (bytes per day) | 21.4 to 22.2 MB for 2 to 7 Dec (24 files each); 6.2 MB for 1 Dec (7 files); 17.2 MB so far on 8 Dec (18 files) |

## 2. Figures per sample

Command as run (one real line, here the last line of a file; `node` is on PATH):
`Get-Content D:\UnravisBlackbox\bb-20261208-17.ndjson -Tail 1 | node -e "let s=JSON.parse(require('fs').readFileSync(0,'utf8')); let n=0; (function w(v){ if(typeof v==='number') n++; else if(v&&typeof v==='object') for(const k in v) w(v[k]); })(s); console.log(n)"`

The count includes the two bookkeeping numbers `v` and `seq` and every number inside the lists (volumes, procs, tcp and so on). Bytes per line is the UTF-8 line plus its newline.

| Sample (last line of file) | Line bytes | Numeric figures | Bytes per figure |
|---|---|---|---|
| `bb-20261208-17` (newest, still open) | 3,503 | 154 | 22.75 |
| `bb-20261208-16` | 5,205 | 196 | 26.56 |
| `bb-20261208-08` | 3,360 | 146 | 23.01 |
| `bb-20261205-12` | 3,184 | 138 | 23.07 |
| `bb-20261202-03` | 3,437 | 150 | 22.91 |
| All 240 lines of `bb-20261208-16` (mean, min, max) | 3,858 (mean) | 160.3 mean (138 to 209) | 24.07 |

Result: about 24 bytes per numeric figure and about 160 numeric figures per 15-second sample on this PC (138 to 209; the larger lines carry the optional `http`, `proc10`, `procIO` and `dumps` groups). 240 samples per full hour.

## 3. Summaries with `unravis ops blackbox --summary`

The window ends now rounded down to the whole minute: T = 2026-12-08T17:54:00Z for the first 9 runs, 17:56:00Z for the extra 7 d run. From = T minus the window. Command as run, wrapped so the wall time and the exit code are kept (PowerShell 7; output went to a file, so printed bytes is the file size; the 1 h and 24 h answers had no rows, only the summary):

`$d = Measure-Command { unravis ops blackbox --from <T-w> --to <T> --group cpu --group memory --group disk --group network --summary --json > $out 2> $err; $script:ec=$LASTEXITCODE }`

with `<T-w>` and `<T>` as in the table. The answer carries no "bytes read" field (`meta` has only `coverage`, `identifiers`, `truncated`, `warnings`), so bytes read is "not shown by the answer"; the size of the files that the window touches is in section 1.

| Window | Run | Wall seconds (Measure-Command) | Exit code | meta.coverage | meta.truncated | data.caps | data.truncated | Printed bytes | Samples counted (cpu / memAvail / diskFreePct) |
|---|---|---|---|---|---|---|---|---|---|
| 1 h (`2026-12-08T16:54:00Z` to `17:54:00Z`) | 1 (cold) | 9.65 | 0 | complete | null | none | false | 1,379 | 239 / 239 / 240 |
| 1 h | 2 | 1.69 | 0 | complete | null | none | false | 1,379 | 239 / 239 / 240 |
| 1 h | 3 | 1.85 | 0 | complete | null | none | false | 1,379 | 239 / 239 / 240 |
| 24 h (`2026-12-07T17:54:00Z` to `2026-12-08T17:54:00Z`) | 1 (cold) | 22.21 | 0 | complete | null | none | false | 1,359 | 5,750 / 5,754 / 5,762 |
| 24 h | 2 | 2.12 | 0 | complete | null | none | false | 1,359 | 5,750 / 5,754 / 5,762 |
| 24 h | 3 | 2.22 | 0 | complete | null | none | false | 1,359 | 5,750 / 5,754 / 5,762 |
| 7 d (168 h, `2026-12-01T17:54:00Z` to `2026-12-08T17:54:00Z`) | 1 (cold) | 59.96 | 0 | complete | null | none | false | 11,154 | 40,107 / 40,121 / 40,198 |
| 7 d | 2 | 5.86 (crashed) | 2 (Go runtime "fatal error: out of memory", `VirtualAlloc ... errno=1455`; no answer, 0 bytes printed) | not applicable | not applicable | not applicable | not applicable | 0 | not applicable |
| 7 d | 3 | 17.60 | 0 | complete | null | none | false | 11,154 | 40,107 / 40,121 / 40,198 |
| 7 d (`2026-12-01T17:56:00Z` to `2026-12-08T17:56:00Z`, extra run) | 4 | 15.30 | 0 | complete | null | none | false | 11,154 | not read (same size as runs 1 and 3) |

Other facts from the answers: the 1 h and 24 h answers have no gaps; the 7 d answer lists 77 gaps (the recorder was off or busy for short stretches, for example 35 s on 2026-12-01T18:05:56Z); each answer holds only `summary` (4 groups, 7 figures) and `gaps`, no rows. Expected samples for 7 d at 15 s are 40,320; 40,107 to 40,198 were counted, so the rest are the gaps and the readings a figure did not have.

Findings that matter for P-04:

- The cold 7 d read took 59.96 s, which is 0.04 s under the 60-second wall cap (`--max-wall` default). On this PC the 154 MB of files fit under the 256 MiB read cap and the read still finished complete, but a slower disk or a busy PC would hit the 60-second cap and give `meta.coverage` "partial" and exit 7. A warm 7 d read takes 15 to 18 s.
- One 7 d read died with a Go out-of-memory crash (exit 2, errno 1455: the Windows commit limit was reached; at that moment other agents were using memory on this PC, free virtual memory was about 21 GB of 93 GB afterwards). The reader holds the 7 d read in memory; a smaller window or a per-minute summary would lower the memory need. This is one crash in four 7 d runs, not a repeatable number.
- The answers are tiny (1.4 KB for 1 h and 24 h, 11 KB for 7 d with its 77 gaps), so the cost is all reading and parsing the hourly files, not printing.

## 4. Series read (`unravis blackbox series`)

Not measured: the Unravis app is not running on this PC, so the read cannot answer (`APP_NOT_RUNNING`). Command to run later, once the app is open (name taken from the host label `DESKTOP-QQDVSD1` in `manifest.json`; check it with `unravis blackbox status -o json` first):

| Read | Wall seconds (Measure-Command) | Exit code | Answer bytes | read.files | read.samples | truncated |
|---|---|---|---|---|---|---|
| `unravis blackbox series --host DESKTOP-QQDVSD1 --start <T-1h> --end <T> --group host --points 120 -o json` | not measured: app not running | not measured: app not running | not measured: app not running | not measured: app not running | not measured: app not running | not measured: app not running |
| `unravis blackbox series --host DESKTOP-QQDVSD1 --start <T-24h> --end <T> --group host --points 120 -o json` | not measured: app not running | not measured: app not running | not measured: app not running | not measured: app not running | not measured: app not running | not measured: app not running |

## 5. Audit half of the first look

| Read | Wall seconds (Measure-Command) | Exact command |
|---|---|---|
| Audit compare for a 2-hour window | not measured: no source (the app is not running, so the connected sources cannot be listed, and no audit source was started) | not run |

## 6. UK-01 estimate

| Item | Value |
|---|---|
| UK-01 estimate | 45 MB a day times 7 days equals 315 MB, against 256 MiB (268 MB) of `ops` read cap: derived from RETENTION-LIVE.md, not measured. |
| This PC for comparison | measured above: 21.4 to 22.2 MB a day (154 MB for 7 days), which fits under the cap; UK-01 at 315 MB would not. |
