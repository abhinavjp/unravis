# BL-1009 per-minute summaries: footprint

Status: built 26 December 2026, **not run on a real server**. Every number below is a **container number**
(Linux container, 4 shared cores, go1.27.5, synthetic recording). No Windows or BG-SRV-UK-01 timing exists yet;
the sizes below are set from these container numbers and must be checked again on a server before the item is ticked.

## What it is

When `"summaries": {"minute": true}` is in `blackbox.json` (off when missing or unknown), the recorder writes one
`bb-YYYYMMDD-HH.minute` file beside each finished hourly recording: per minute and per figure the count, sum,
minimum, maximum, first and last value. The hourly recordings are not changed. A summary is rebuilt when it is
missing, damaged (bad checksum, cut short) or older than its recording (the recording grew after it was written).

## Fixed sizes (one place: the constant block at the top of `internal/blackbox/summary.go`)

| Constant | Value | Meaning |
| --- | --- | --- |
| `SummaryGrace` | 2 min | an hour is summarised only this long after it ended |
| `summaryFirstDelay` / `summaryPassEvery` | 1 min / 5 min | first pass after start, then one pass every 5 minutes |
| `summaryMaxPerPass` | 4 hours | most hours built in one pass, newest first |
| `summaryWorkSlice`, `summaryRestFactor`, `summaryMaxRest` | 10 ms, 4x, 200 ms | after each 10 ms of work the builder rests 4 times as long (about 20% of one core at most) |
| `summaryMaxFigures` | 4,000 | an hour with more figures is marked "too many", not summarised |
| `summaryMaxBytes` | 8 MiB | largest summary file written or read |
| `summaryMaxSourceBytes` | 512 MiB | largest hourly recording the builder reads |
| `MaxMinuteRawHours` | 26 | most hours without a summary that one minute read folds from the raw recording |

One pass at a time, on the recorder's low-priority thread, never on the sampling path, no child process.
A pass is skipped while the recorder is slowed by its own budget or paused for low disk space.

## Measured (container, synthetic)

Recording: one sample every 15 s, 3,111 bytes a sample, 66 figures, 168 hours = 40,320 samples = 119.6 MiB.
Command: `UNRAVIS_BL1009_MEASURE=1 go test ./internal/blackbox/ -run TestBL1009Measure -v`.

| | Raw recordings | Per-minute summaries |
| --- | --- | --- |
| Disk, 7 days | 119.6 MiB | 18.17 MiB (15.2% on top of the raw; about 111 KiB an hour) |
| Read 1 hour | 0.7 MiB, 22 to 29 ms | 0.11 MiB, 2 to 3 ms |
| Read 24 hours | 17.1 MiB, 555 to 584 ms | 2.60 MiB, 60 to 65 ms |
| Read 7 days | 119.6 MiB, 3.9 s | 18.17 MiB, 445 to 450 ms |

Building one hour: 27 to 29 ms of work and 7.6 MiB allocated without the rests; with the rests about 0.1 to 0.15 s
of wall time. The 7 day raw read is just under the 128 MiB read limit, so on a larger recording the raw path
refuses where the summary path still answers.

## Disk and retention

Summary files count toward the recorder's size limit and are removed with their hour (housekeeping, the
"remove recordings" action and the size limit all know them). They are extra: with the limit reached, about 15%
of the kept history (synthetic case) is given to summaries. Not built: removing summaries before raw hours when
space is short; the summary bytes are not shown in the status document's total.

## Not proven

- Nothing here ran on Windows or on a real server. Real samples have more figures (more sites, pools, processes
  are not folded) and the ratio will differ.
- Time on a busy server, antivirus on the recording folder, and a recording of 1 s samples.
