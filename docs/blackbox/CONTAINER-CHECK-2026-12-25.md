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

## Repeated on 27 December 2026 under insert load (BL-1310)

The load was not the cause, and neither was the role. MongoDB 7, the product's own read-only role, `mongo.sh` with inserts, scans and
sorts running the whole time:

| Build | Slow count in the 8 samples |
|---|---|
| Fixed | 61, 69, 70, 68, 69, 81, 57, 82 (nothing skipped) |
| The same build with the second `maxTimeMS` put back | none, every sample skipped |

The server's own answer to the old command, which the recorder had shown as a cancelled count, was code 40413, `IDLDuplicateField`:
"BSON field 'aggregate.maxTimeMS' is a duplicate field", after 0.4 ms. It worked from mongosh because nothing adds a second limit there.

The word was wrong too: every failure read `slow-cancelled`. Now only a count stopped at its 500 ms limit does; any other failure reads
`slow-failed`, and a missing right stays under `denied`. `mongo.sh` fails unless every sample after the first has a count above zero.

Cost of the count (it scans `system.profile`, which has no index): 1 to 2 ms on the default profile under load; 176 to 290 ms on a 1 GB
profile holding 149,000 entries, so the limit was not raised.
