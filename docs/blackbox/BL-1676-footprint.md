# BL-1676: recorder footprint

Synthetic, on Linux (4-core Xeon 2.1 GHz, Go 1.27.5). No Windows call runs, so these figures are the recorder's Go-side work only. Nothing here is verified on a live server.

| Workload | Before | After |
|---|---|---|
| Resolve tick, 650 processes, unchanged set | 146 to 161 us, 178 KB, 22 allocs | 46 to 48 us, 50 KB, 15 allocs |
| TCP table, 2000 rows, 200 owners | 62 to 70 us, 75 KB, 21 allocs | 29 to 37 us, 0.18 KB, 2 allocs |
| Manifest writes, one quiet day, 700 hour files | 289 writes, 31.8 MB | 145 writes, 16.0 MB |

Run: `go test ./internal/blackbox -run xxx -bench BL1676 -benchmem`.

## What changed

- Resolver: an unchanged process set reuses the last identity keys and skips the cache prune; only the selected PIDs are indexed for matching.
- TCP: the table buffer and owner index are reused. The buffer is wiped after every read, so no address or port stays in memory between samples.
- Manifest: the periodic write is every 10 minutes (was 5). Events, gaps, hour rolls, interval changes and stop still write at once. Samples are in the hour files and are read again at start when the manifest is behind them. Cost: a reader of the folder or a share can see per-file sample counts, and the run's own peak figures, up to 10 minutes old (5 before); a crash loses at most that much of the run's own peak figures. The newest sample time is still read from the file.
- Processors: the recorder runs Go on at most 4 (a `GOMAXPROCS` in the environment wins). The effect on a 32-core server is NOT measured: it needs a Windows before and after of CPU and private bytes, and of report read time.

## Not changed

- The system process read (most of the resolve tick live): it is one system call, already shared with the host read.
- Disk and processor counters: the cost is inside Windows PDH. Reading the per-processor counters as arrays could be tried, on Windows only.
- Sample format: the process list is recorded data.
- The over-budget windows just after a restart, and the 55 MB process baseline: both need a Windows profile.

## Second pass, 2026-12-31

### What starts unravis-blackbox

| Starter | Command | How often | Limit |
|---|---|---|---|
| Windows service | the recorder, the SQL service | at boot, after an update, after a settings change, after a failure | runs until stopped |
| App, Blackbox list and This PC | `sql-status`, `redis-status`, `mongo-status` | on a page load, reused for 15 s; every 2 s load only while a restart is shown, when none is started before the grace time ends | 5 s, then ended |
| App, once per program file | `version` | once | 10 s |
| App, doctor | `doctor` | when a person runs or re-checks it | 10 s |
| App, elevated | install, update, apply, SQL, Redis, Mongo set-up | when a person approves | 5 minutes |
| Recorder's own updater | the downloaded new program with `update` | once per new release | up to 10 minutes of waiting for the new recorder to answer |
| `capture` | its own `capture watchdog` | with a capture a person starts | the capture |
| Remote (Salt) reads, a person | any read command | on request | the caller's |

No scheduled task, CLI, MCP or ops command starts it: those read files or ask the app.

### What each command costs (Linux, 7 days of synthetic recordings, 277 MB, CPU seconds)

| Command | CPU |
|---|---|
| `version` | 0.04 |
| `status`, `doctor`, `sql-status`, `redis-status`, `mongo-status`, `config show` | 0.03 to 0.04 |
| `snapshot` | 0.14 |
| `bundle --since 2h` / `1d` / `7d` | 0.28 / 2.9 / 19.9 |

None of the status commands reads the recordings, rebuilds the manifest or runs a removal pass. They read the manifest and the last 64 KB of the newest file.

So processes of 6 to 24 s cannot be status commands. The recorder service at 0.2 % of one core uses 6 s in 50 minutes and 24 s in 3.3 hours, and the release commits of rc.116 to rc.125 are 2 to 10 hours apart; an installed one replaces the service. That is an inference, not a measurement. The update helper (the new program run once with `update`) runs without a 10 s limit and needs Windows, so its cost is not measured and it is not ruled out.

### Changed

- Manifest: between two events only the newest file's figures, the newest sample time, the run's own figures and the budget move. The 10 minute write now puts those in `manifest.json.progress` (under 1 KB). The whole manifest is still written on every event, gap, hour roll, start and stop, and whenever anything else in it changed. A start and a folder reader read both, so a crash loses no more than before. In a folder with 720 hours, 200 runs and 500 gaps a quiet day is 25 whole and 120 small writes: 5.0 MB instead of 29.2 MB.
- Cost: an older Unravis, or a copy pulled without the small file, can see the newest hour's sample count and size up to an hour old (10 minutes before). The newest sample time is still read from the recording file.
- A status ask that failed is reused for 15 s, as an answer is, so a program that cannot answer is not started on every page load. Check again still asks.
- The `beat` line of the diag log (every 5 minutes and at the stop) carries `cpuSec`, `manifestWrites` and `manifestKB`, totals of the run. `cpuSec` counts from the first self reading, so the start itself is not in it.

### Only the installed recorder can show

- Whether the 6 to 24 s processes were service runs: compare `cpuSec` of the last `beat` before each `stop`.
- The real MB a day: `manifestKB` over a day. A folder with many throttle or gap events still writes the whole file for each.
- The cost of the Windows counters and the process read, and whether the over-budget windows are gone.
