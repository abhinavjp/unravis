# Footprint of the ops reader

Measured on the owner PC (Windows 11), 2026-12-06, built binary, `unravis ops version -o json`, five runs at the same time.

| Measure | Value |
|---|---|
| CPU time per run | 16 to 31 ms |
| Wall time per run | about 120 ms |
| Peak memory (working set, sampled) | 2.6 to 18.5 MB |
| Bytes read | 0 (version reads no file) |
| Recorder CPU delta | not measured (the recorder was not running for this run) |

Hard limits the reader enforces, whatever the data: process commit limit 256 MiB, soft GC limit 192 MiB, two reader slots at once (a third call waits 10 s and then answers busy), background CPU and I/O priority, 5000 rows, 4 groups, 256 MiB read, 2 MiB written, 60 s wall.

## ops blackbox and ops coverage (OPS-R2)

Measured on the owner PC, 2026-12-06, against the real running recorder (D:/UnravisBlackbox, one sample every 15 s, 7 days kept, about 40,000 samples in 7 days), read-only.

| Run | CPU time | Wall time | Peak memory | Printed | Result |
|---|---|---|---|---|---|
| 5 at once, `ops blackbox` 24 h, 4 groups (largest rows window) | 0.92 to 1.14 s each | 1.2 to 3.0 s each (later ones wait for a slot) | 32 MB each | 1.66 MB each | rows cap hit: partial, exit 7 |
| 1 run, `ops blackbox --summary` 7 days, 4 groups | 5.1 s | 7.7 s | not sampled | small | complete, exit 0 |
| `ops coverage` 1 h | under 1 s | under 1 s | not sampled | 1.8 KB | complete, exit 0 |

Recorder CPU delta during the 5-run burst (about 3 s): 0 ms measured (the recorder process CPU time did not move by one 15 ms tick), so the reader did not slow it. Recorder files are opened with read, write and delete sharing, so an append or a rotate is never blocked.

Check against the raw files: a 59-minute window answered 235 samples and 1 gap; counting the same window in the raw `bb-*.ndjson` files gives 235.

Not yet measured: any run as SYSTEM through Salt (OPS-R7), a busy server, and the recorder CPU delta during the long 7-day summary read.

## ops case list and ops case show (OPS-R3)

Measured on the owner PC, 2026-12-06, with an earlier build that read the real per-user case folder (10 cases, all `dpapi`), read-only. The final rule reads only the shared install, which this PC does not have, so the same reads are now refused here (exit 4); the file-reading cost below is what a reader pays on a folder of this size.

| Run | CPU time | Wall time | Printed |
|---|---|---|---|
| `ops case list` | 109 ms | 143 ms | 2.1 KB |
| `ops case show ID` | 94 ms | 157 ms | 470 bytes |

Bytes read from disk: the 10 manifests and key headers only (a few KB). Nothing is written except the audit line. After both runs a snapshot of the whole case folder (path, size, last-write time, attributes of 44 entries) and the root ACL were identical to the one taken before.
