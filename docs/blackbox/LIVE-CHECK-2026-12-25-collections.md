# Live check, 25 December 2026: collections and charts on a real recording

- **Where:** the owner's development PC, its own recording, last 24 hours to about 08:41 UTC.
- **Versions:** recorder 0.1.0-rc.103, installed app 0.1.0-rc.95, data and charts read through the local API of a build from develop `0fcda346e`.
- **Read only:** no recorder setting was changed.

| Collection | Rows | Chart drawn from this recording |
|---|---|---|
| diskCpu, http, httpErr, services, tcp | 4391 each | yes |
| proc10, procIO | 4391 each (1 program) | yes |
| memPressure | 4390 | yes |
| events | 6 records, 8 events | yes |
| dumps | 4391 | no: every dump file is older than the window |
| facts, paths | 20 each | the matrix gives them no chart |

Not proven here: aspnet, clr, iis, iisLog, iisSites, mongo, mongoLog, mongoOps, redis, redisLog, sqlHost, vm (not installed on this PC), netCore (off by default),
extraCounters, sqlLog, mongo.slow (nothing recorded), and every SQL Server reading (the SQL files are readable only by an administrator).

Defects found: BL-1360, BL-1361, BL-1362, BL-1363.

## Second check, the same day: a temporary recorder (13 samples over 3 minutes)

A recorder built from develop `b7d412f26` ran unelevated into a temporary folder with `netCore` and one extra counter switched on. The
installed app and services were not touched.

| What | Result |
|---|---|
| extraCounters (`\System\Processes`) | Verified: values in 13 of 13 samples (596 to 672), no error words. |
| netCore | Not verified: 0 of 13 samples had values, each listed it as missing. No .NET program was visible to an unelevated process. |
| iisLog on a PC without IIS (BL-1360) | Correct in the judging function: not applicable and absent. The `ops coverage` command reads the installed recordings and was not run. |
| Network peak (BL-1361) | 0.92 MB/s at most, no spike. No adapter dropped in the window, so the fix is not proven. |

