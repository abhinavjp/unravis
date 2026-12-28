# Container check of the Blackbox SQL, MongoDB and Redis collections, 2026-12-23

This is **container evidence**. It is not the owner's PC, not the Windows service and not production. The Windows-only parts (service identity, folder rights, the listener-owner check) are not exercised.

Run again: `tools/blackbox/container-verify/sql.sh`, `tools/blackbox/container-verify/mongo.sh`, `node tools/live-verify/run.mjs --provider binary --server-bin <redis-server> --server-sha256 <hash>`.

## SQL Server (Microsoft SQL Server 2022 (RTM-CU28-GDR) (KB5133578) - 16.0.4335.5 (X64))

The recorder's SQL runner ran for 7 minutes with every extra and query text on, signed in as a login holding only the product's own grant, under generated blocking, deadlocks, tempdb use and an availability group without a cluster. One more pass dated an hour on read the hourly items. Reader: 185 samples, 0 corrupt, 0 missing. Chart route: 396 SQL lines, 15 heaviest statements, 32 deadlock markers.

| Kind | Samples | Rows |
| --- | --- | --- |
| ag | 8 | 8 |
| agdetail | 8 | 8 |
| blocking | 28 | 202 |
| conns | 8 | 8 |
| deadlocks | 2 | 32 |
| facts | 1 | 1 |
| factscfg | 1 | 97 |
| factsdb | 1 | 5 |
| filestats | 8 | 21 |
| grants | 28 | 28 |
| latches | 8 | 6 |
| locks | 8 | 163 |
| mem | 8 | 8 |
| memclerks | 8 | 80 |
| pendingio | 28 | 28 |
| perfctr | 15 | 1834 |
| qhash | 3 | 15 |
| qtext | 3 | 59 |
| requests | 28 | 772 |
| rg | 8 | 16 |
| schedulers | 28 | 28 |
| semaphores | 28 | 104 |
| tempdb | 8 | 8 |
| trans | 8 | 8 |
| waiting | 28 | 171 |
| waits | 8 | 60 |
| workers | 28 | 28 |

Rows count samples and entries, not whether each figure inside is non-zero. `qtext` is written to its own file and the reader does not serve it (by design), so `sqlkind:qtext` is recorded but not listed as read back. On the single-replica group the `agDetail` selector drew only its two totals.

`health` has no current sampler (the hourly `deadlocks` read replaced it), so `sqlkind:health` is not listed.

## MongoDB 7

`mongo` and `mongoOps` recorded with state ok. The slow-statement count inside `mongoOps` read `slow-cancelled` while the load ran, so `catalogue:mongo.slow` stayed unverified. The cause was found and fixed later: `CONTAINER-CHECK-2026-12-25.md`.

## Redis 7.0.15

12 of 12 checks of `tools/live-verify/run.mjs` with the real binary. The real server was idle, so the time-window checks prove sample counts, not values.
