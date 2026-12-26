# Container check, 25 December 2026

Disposable servers in containers on Linux, read through the recorder's own code in a test. This is not the Windows service and not a
live server: none of it counts as verified on a real recording (`live-verified.json` keeps it under `container`).

| What | How to run it again | Result |
|---|---|---|
| SQL Server 2022: every extra SQL kind, including backups, checkdb, cpusplit, suspect, jobfails, jobsrunning and querystore | `tools/blackbox/container-verify/sql.sh` | Every kind was sampled and read back, 0 corrupt lines. jobfails and jobsrunning had rows after the jobs grant; suspect was read with no rows (a healthy database has none). |
| SQL Server 2022 error log | `tools/blackbox/container-verify/dblogs.sh` | A restart and three refused sign-ins were counted as one startup and error 18456 three times. |
| MongoDB 7: slow operation count | `tools/blackbox/container-verify/mongo.sh` | Counted. Before the fix below it never could. |
| Redis 7 and MongoDB 7 logs | `tools/blackbox/container-verify/dblogs.sh` | Real log lines counted by kind: warnings, restart, failed save (Redis), slow operations (MongoDB). No log text is kept. |

## Found and fixed: the slow operation count never worked

The recorder sent `maxTimeMS` in the command, and the MongoDB driver adds its own from the deadline. The server refused the duplicate
(`IDLDuplicateField`), so every reading ended `slow-cancelled` on any real MongoDB. The limit now travels only as the request deadline
(`TestBL797ProfileCountIsBoundedByItsDeadline`).
