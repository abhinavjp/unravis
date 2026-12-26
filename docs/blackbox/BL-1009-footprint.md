# BL-1009 per-minute summaries: footprint

Status: built 26 December 2026, **not run on a real server**. Every number below is a **container number**
(Linux container, 4 shared cores, go1.27.5, synthetic recording). No Windows or BG-SRV-UK-01 timing exists yet;
the sizes below are set from these container numbers and must be checked again on a server before the item is ticked.

## What it is

The recorder writes one `bb-YYYYMMDD-HH.minute` file beside each finished hourly recording: per minute and per
figure the count, sum, minimum, maximum, first and last value, and one short list of the busiest programs of the
hour (owner decision D-6: at most 8 by highest CPU reading plus at most 5 by memory, image names and numbers only;
no per-minute process lines). This is on by default (owner decision D-1 A, 23 December 2026) and is switched off
with `"summaries": {"minute": false}` in `blackbox.json`. A server gets it only when its recorder is updated,
which stays the owner's step. The hourly recordings are not changed. A summary is rebuilt when it is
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
A pass is skipped while the recorder is slowed by its own budget or paused for low disk space, and an hour is
held (not failed) while the folder or the drive has no room for its summary.

## Measured (container, synthetic)

Recording: one sample every 15 s, 3,111 bytes a sample, 66 figures, 168 hours = 40,320 samples = 119.6 MiB.
Command: `UNRAVIS_BL1009_MEASURE=1 go test ./internal/blackbox/ -run TestBL1009Measure -v`.

| | Raw recordings | Per-minute summaries |
| --- | --- | --- |
| Disk, 7 days | 119.6 MiB | 18.36 MiB (15.35% on top of the raw; about 112 KiB an hour) |
| Read 1 hour | 0.7 MiB, 24 ms | 0.11 MiB, 3 ms |
| Read 24 hours | 17.1 MiB, 578 ms | 2.62 MiB, 74 ms |
| Read 7 days | 119.6 MiB, 4.0 s | 18.36 MiB, 541 ms |

Re-measured 26 December 2026 with the busiest-processes list in each summary (one run, same container):

| Part | Bytes an hour | Share of the raw hour |
| --- | --- | --- |
| Per-minute figures (66 figures) | about 111 KiB | 15.19% |
| Busiest-processes list (10 programs in this recording; 13 at most) | 1,163 bytes (about 1.5 KiB at 13) | 0.16% (about 0.2% at 13) |
| Whole summary | about 112 KiB | **15.35%** |

**The total does not pass 25% of raw** (the target of decision D-1b): it is 15.35% in this synthetic recording.
That is a container number for one synthetic server shape. A real server with many more figures per sample and
few process rows could come out higher; the share must be measured on a real recording before it is relied on.

Building one hour: 29 ms of work and 8.1 MiB allocated without the rests; with the rests about 0.1 to 0.15 s
of wall time. The 7 day raw read is just under the 128 MiB read limit, so on a larger recording the raw path
refuses where the summary path still answers.

## Disk and retention

Decision D-1b (how much disk the summaries may use) is still open; the owner has the measured 15% in front of him.
Whatever the answer, one rule is built and tested (`TestBL1009RollupsGoBeforeRaw`,
`TestBL1009BackfillSkipsWhenOverSize`): **summaries go first and real readings last.**

- Summary files count toward the recorder's size limit (`keep.maxGB`) and a summary goes with its hour.
- When the folder is over the size limit, or the drive is under its free-space limit, housekeeping removes
  summaries first, oldest hour first, and removes a recording only when no summary is left to give.
- A summary is built only while the folder has room for it and for one more hour of recording, and not while the
  drive is within 1 percent point of its free-space limit. So nothing is built just to be removed.
- **Raw days kept before and after: the same.** At the default size limit a folder with summaries keeps exactly
  the hours of raw readings it would keep with no summaries (the test compares two folders at five size limits and
  two free-space shortfalls). The number of days of raw readings never falls because summaries exist.
- What that costs: on a server whose recordings fill the size limit (the limit, not the keep days, decides what is
  kept), the summaries are given up, oldest first, until none is left, and long reads there fall back to the raw
  recordings (named hour by hour in the answer). Summaries stay only where the folder has spare room: room for
  about 15% more than the raw recordings. Whether to give the summaries their own room is the open decision D-1b.
- One exception, said plainly: a summary file a reader holds open (Windows) cannot be removed in that pass; it is
  tried again at the next pass, and that pass may take a recording first.
- Not built: the summary bytes are not shown separately in the status document's total.

## Not proven

- Nothing here ran on Windows or on a real server. Real samples have more figures (more sites, pools, processes
  are not folded) and the ratio will differ.
- Time on a busy server, antivirus on the recording folder, and a recording of 1 s samples.
