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
