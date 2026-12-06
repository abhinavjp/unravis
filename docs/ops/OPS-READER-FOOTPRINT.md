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

Not yet measured: `ops blackbox` and `ops coverage` (OPS-R2), and any run as SYSTEM through Salt (OPS-R7).
