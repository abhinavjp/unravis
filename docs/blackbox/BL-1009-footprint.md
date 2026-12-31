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
| `summaryPassWork`, `summarySlowRestFactor` | 150 ms, 250x | work of one pass at the normal pace; past it no further hour is started and the rest goes at 0.4% of a core |
| `summarySlowInterval` | 30 s | at this interval or slower no summary is built (`slow-sampling`) |
| `summaryMaxShare` | 4 | a summary over a quarter of its recording is not kept (`over-quarter`) |
| `summaryWorkSlice`, `summaryRestFactor`, `summaryMaxRest` | 10 ms, 4x, 200 ms | after each 10 ms of work the builder rests 4 times as long (about 20% of one core at most), until the pass has done its work |
| `summaryMaxWork` | 100 ms | the most one rest counts as work: work is measured on the wall clock, so a stall on the disk or for a processor would otherwise rest the pass for many minutes (longest rest 25 s) |
| `summaryMaxFigures` | 4,000 | an hour with more figures is marked "too many", not summarised |
| `summaryMaxBytes` | 8 MiB | largest summary file written or read |
| `summaryMaxSourceBytes` | 512 MiB | largest hourly recording the builder reads |
| `MaxMinuteRawHours` | 26 | most hours without a summary that one minute read folds from the raw recording |

One pass at a time, on the recorder's low-priority thread, never on the sampling path, no child process.
A pass is skipped while the recorder is slowed by its own budget or paused for low disk space, and an hour is
held (not failed) while the folder or the drive has no room for its summary.

## Space: at most a quarter of the recording, hour by hour

The target of decision D-1b is at most 25% on top of the raw recordings. Two rules in the recorder keep it:

- **`slow-sampling`:** no summary is built when readings come every 30 s or slower. A recorder set to 30 or 60 s runs no
  summary pass; an hour that was recorded that slowly is recognised from the hour itself (most readings 30 s or more
  apart; a stop inside the hour does not count). Such an hour is read from the raw recording, as before.
- **`over-quarter`:** a summary larger than a quarter of its recording is not kept. That hour is read from raw too.

Both words are in `summary.rawHours` of the answer (CLI, MCP, Code mode), beside the older reasons. A refused hour leaves a
file of about 0.3 to 1 KB that holds only the reason, so the work is not repeated. That file is the one exception to the
quarter: it can be more than a quarter of an hour that holds only one or two readings.

Measured share of one hour, before the two rules (one run, 26 December 2026):
`UNRAVIS_BL1009_MEASURE=1 go test ./internal/blackbox -run TestBL1009MeasureShare -count=1 -v`
(`internal/blackbox/summary_share_test.go`). Small is 3 application pools, 1 site, 15 process rows (130 figures, about 5.6 KB
a sample); busy is 30 pools, 20 sites, 25 process rows (956 figures, about 23 KB a sample). Quiet: 4 in 10 of the pool, site
and SQL figures move; moving: all of them do.

| Shape | 5 s | 15 s | 30 s (not built) | 60 s (not built) | Work to build, 15 s | 5 s |
| --- | --- | --- | --- | --- | --- | --- |
| Small, quiet | 4.3% | 12.0% | 23.9% | 33.5% | 55 ms | 118 ms |
| Small, moving | 6.3% | 18.1% | 35.9% | 39.9% | 54 ms | 129 ms |
| Busy, quiet | 6.7% | 18.3% | 36.3% | 51.0% | 262 ms | 614 ms |
| Busy, moving | 9.6% | **27.2%, not kept** (`over-quarter`) | 53.6% | 59.1% | 244 ms | 687 ms |

So at 5 s a summary took **4 to 10%**, and at the default 15 s **12 to 27%**; the hours over 25% are not kept. On a server
like the last row at 15 s the summaries therefore save nothing: every hour is read from raw. How many process rows a
sample carries matters: they are in the recording and not in the summary, so fewer rows mean a higher share.

## Measured: reading and building (container, synthetic)

Recording: one sample every 15 s, 3,015 bytes a sample, 66 figures, 168 hours = 40,320 samples = 115.9 MiB.
Command: `UNRAVIS_BL1009_MEASURE=1 go test ./internal/blackbox/ -run 'TestBL1009Measure$' -count=1 -v`.

| | Raw recordings | Per-minute summaries |
| --- | --- | --- |
| Disk, 7 days | 115.9 MiB | 18.38 MiB (15.9% on top of the raw; about 112 KiB an hour) |
| Read 1 hour | 0.7 MiB, 28 ms | 0.11 MiB, 4 ms |
| Read 24 hours | 16.6 MiB, 596 ms | 2.63 MiB, 75 ms |
| Read 7 days | 115.9 MiB, 4.5 s | 18.38 MiB, 566 ms |

The busiest-processes list is 1,133 bytes an hour of that (0.16% of raw). Building one hour of this recording takes 32 ms
of work and 8.1 MiB allocated. The 7 day raw read is just under the 128 MiB read limit, so on a larger recording the raw
path refuses where the summary path still answers.

## Load and catch-up

The recorder's own limit is 1% of one core over about 60 s. A pass (one every 5 minutes) works 150 ms at 20% of a core, then
starts no further hour, and what is left of the hour in hand goes at 0.4% of a core. So in any 60 s a pass works at most
about 0.4 s, 0.65% of one core. The first pass after a start also checks every summary there is; that is paced the same way.

One hour is built in every pass, up to 4 when they are small. **30 days (720 hours) are caught up in 15 to 60 hours**, newest
first, on these numbers. An hour that takes more than about 1.3 s of work does not fit one 5-minute gap and takes
proportionally longer; none measured here did, a slow server with a busy 5 s recording might.

## Disk and retention

Decision D-1b (how much disk the summaries may use) was answered on 26 December 2026: yes, use the extra space, at most a
quarter of the recordings. One rule keeps that space from costing history, built and tested (`TestBL1009RollupsGoBeforeRaw`,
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
  up to 25% more than the raw recordings.
- A summary file a reader holds open (Windows) cannot be removed in that pass. Its bytes are left out of both limits for
  that pass, so no recording goes in its place; it is tried again at the next pass. Until then the folder or the drive
  can be over its limit by the size of the held summaries.
- After a rollback to an older recorder the `.minute` files stay: an older recorder does not know them, so it neither
  counts them toward the size limit nor removes them, not even with their recording. Delete `*.minute` from the recordings
  folder by hand after a rollback; the newer recorder builds what it needs again.
- Not built: the summary bytes are not shown separately in the status document's total.

## Not proven

- Nothing here ran on Windows or on a real server. Real samples have more figures (more sites, pools, processes
  are not folded) and the ratio will differ.
- Time on a busy server, antivirus on the recording folder, and a recording of 1 s samples.

## The charts ask the stored summaries first (P-18, 26 December 2026)

On a range over 2 hours the charts ask the series route with `"resolution": "auto", "storedOnly": true` before the full
read, draw those lines, and then read every reading in parts of a day as before. `storedOnly` works out at most 2 hours
that have no stored summary (the hour being written, and the one before it while it is inside its grace time) and stops at
the next one, so the answer says from when it is complete and a recorder with no summaries is not folded for a day beside
the full read. The two reads never run together; a summary that has not answered after 3 seconds is dropped.

Measured in the container (4 shared cores, a folder source, the 7-day synthetic recording at 15 s, 372 lines; route time,
best of 3; not a real server): `SYNTH_PERF=1 go test ./internal/server -run TestSynthChartsSummaryFirstRead -count=1 -v`.

| Range | First lines before | First lines now | Everything loaded before | Everything loaded now |
|---|---|---|---|---|
| Last 24 hours, summaries stored | 4.4 s | 0.4 s | 4.4 s | 4.8 s |
| Last 7 days, summaries stored | 3.7 to 4.2 s (the newest day only) | 1.3 to 1.6 s (the newest 116 of 168 hours) | 26.6 s (8 reads) | 27.9 to 28.2 s |
| Last 24 hours or 7 days, no summary stored | 4.2 to 4.9 s | the same plus 0.2 s (nothing is drawn from the summary ask) | 4.9 s and 30.7 s | the same plus 0.2 s |

"Now" is the measured time of the summary ask alone and, for everything loaded, that time added to the full read (the reads
run one after the other). The time the browser takes to draw is not in these numbers.
