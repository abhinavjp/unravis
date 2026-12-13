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

## ops case series, ops case events, ops audit (OPS-R3b)

Measured on the owner PC, 2026-12-06, on the REAL per-user case folder (10 cases, all `dpapi`; the library path, because this PC has no installer record for the shared rule), read only. CPU is the process time (user plus kernel) of one read. The window was "everything" (the verbs themselves cap it at 24 hours).

| Case (database size) | Read | Rows or cells | Wall | CPU |
|---|---|---|---|---|
| 140 KB | up to 5000 rows | 119 | 8 ms | under 15 ms |
| 1.2 MB | up to 5000 rows | 3,080 | 25 ms | 31 ms |
| 1.2 MB | series, 1 h buckets | 66 cells | 13 ms | 16 ms |
| 18 MB (31,934 events) | up to 5000 rows | 5,000 (cut) | 94 to 105 ms | 109 to 141 ms |
| 18 MB (31,934 events) | series, 1 h buckets | 172 cells | 337 to 367 ms | 328 to 344 ms |

Memory: 13 MB allocated for 5000 rows, under 1 MB for a series. Disk read: at most the database file (the series scan reads it all). Nothing is written: a snapshot of the whole case folder (45 entries: names, sizes, times, hashes, folder ACLs) was identical afterwards. Correctness: on copies of two real cases the reader gave exactly the rows (same ids, order, kind, source) that the production store's own `Events` gives (119 of 119 and 3,080 of 3,080). The folder lock is held for the read, up to 15 seconds. Not measured: running as SYSTEM or through Salt, a busy server, a case the app is writing to.

## SQL service files: ops blackbox --group sqlDmv*, and the sql row of ops coverage (GAP-05, OPS-R2)

No new collector, agent or service: the reader opens the SQL service's existing hourly files (`<recordings>\sql\bb-sql-<hour>.ndjson`, a few MB a busy hour) read-only, with the same share-flag opener, containment rules (a link or reparse point anywhere on the way is refused) and caps as the host files. Added load, by design:

- One hourly file at a time is decoded and dropped (never the whole window in memory); a window of 24 hours is at most 25 files, 7 days at most 169.
- Every byte counts against the 256 MiB read cap and the wall cap; every row against the 5000 row cap; the 4 group cap counts SQL groups too. A cap that cuts the answer is partial (exit 7), as for host groups.
- A call for SQL groups alone never opens the host recording files. `ops coverage` now reads the SQL files after the host files (one extra pass of the same size class), and only when the host read was not cut.
- A line is accepted only if the SQL service's own strict decoder accepts it (known kind, no field the writer does not have, validated wait types, row caps); the rest is counted and told in warnings, never printed. Output is numbers only; names are the fixed wait types, fingerprints and ids already in the files.
- The folder is readable only by SYSTEM, administrators and the service account. Run as an ordinary user the reader answers a warning ("locked to this account") and no row.

Measured: not yet. Not measured on a real server through Salt (OPS-R7). Locally on the owner PC (2026-12-13), read-only against the running recorder files: see the pull request.
