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
