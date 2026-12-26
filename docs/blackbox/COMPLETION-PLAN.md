# Blackbox completion plan

What is left, who holds it, the next step, what it waits for, and how to pick it up again. `TestCompletionPlanCoversEveryUnfinishedItem`
fails when a collection that is not proven on a real recording, a planned row or a stage gap has no line here. "Factory queue" means the
backlog item is durable work any session can claim (`node tools/factory/factory.mjs queue`); it does not depend on a chat.

## Why the planned count moved (95, 92, 90)

The matrix counts collections, the status table counts features (109 rows). On 25 December the matrix listed 95 = 80 built + 15 planned.
PR 1472 removed planned rows 60, 62 and 63 because they were built inside the existing `group:redis` collection, so "built" stayed 80 and the
total fell to 92. Rows 64 and 68 (Redis and MongoDB on another server) were already built (#1179, #913) and are now counted inside
`group:redis` and `group:mongo`: 90 = 80 built + 10 planned. Nothing was dropped; "built" counts collections, not features.

## Built but not proven on a real recording

Built and unproven is a verification gap, not a build gap. Container proof is in `live-verified.json` (`container`) and
`CONTAINER-CHECK-2026-12-25.md`. A container result never counts as verified.

| Work | Covers | Owner | Next action | Depends on | Recovery |
|---|---|---|---|---|---|
| SQL Server readings on a real server | sqlkind:*, sqlselector:*, group:sqlHost, group:sqlLog | Factory queue, BL-1382 | Run the released recorder on a PC or server that has SQL Server and read the recording back | Abhinav's choice of SQL Server (asked in the thread) | Container proof: `tools/blackbox/container-verify/sql.sh` and `dblogs.sh` |
| IIS, ASP.NET and CLR | group:iis, group:iisLog, group:iisSites, group:aspnet, group:clr | Factory queue, BL-1382 | Read a recording from a Windows server that runs IIS | A Windows server with IIS and the current recorder | Status `LIVE-CHECK` documents say what each check needs |
| Redis | group:redis, group:redisLog | Factory queue, BL-1382 | Read a recording from a real Redis or Memurai | A real Redis | `dblogs.sh` and `tools/live-verify` |
| MongoDB | group:mongo, group:mongoOps, group:mongoLog, catalogue:mongo.slow | Factory queue, BL-1382 | Read a recording from a real MongoDB | A real MongoDB | `tools/blackbox/container-verify/mongo.sh` and `dblogs.sh` |
| .NET Core figures | group:netCore | Factory queue, BL-1382 | Run a temporary recorder elevated, or with a watched .NET program it can read (25 Dec unelevated run recorded none) | A Windows PC with a .NET service | Delete the temporary folder; repeat |
| Virtual machine counters | group:vm | Factory queue, BL-1382 | Read a recording from a virtual machine | A virtual machine with the recorder | None needed |
| Chart shown on a real recording (39 charts) | chart follows each collection above | Factory queue, BL-1382 | Look at the chart when the collection is read | The collection's own dependency | Same as the collection |

## Planned, not built

| Work | Covers | Owner | Next action | Depends on | Recovery |
|---|---|---|---|---|---|
| SQL missing index counts | planned:56 | Closed by decision 23 Dec (no duplicate collection) | Nothing to build | None | Reopen only with a new owner message |
| SQL trace flags | planned:59 | Thread "Make screen checks fast and resumable" | Land the prepared change after the screen check | The screen check passing | Patch kept at `/mnt/project-files/handoff/2026-12-25-bl1381-trace-flags-only.patch` |
| API timing per route | planned:72 | Factory queue, BL-800 | Keep as is; per-site timing exists in `iisLog` | Owner go and an IIS server; route names are sensitive | Nothing running |
| Dynamic port range and TIME_WAIT share | planned:90 | Closed by decision 1 Dec (BL-818) | Nothing to build | None | Reopen only with a new owner message |
| Virtual machine CPU steal | planned:91 | Factory queue, BL-803 | Read a real VMware guest's unit, then build | A VMware guest | Nothing running |
| Per-minute summaries | planned:94 | Factory queue, BL-1009 | Measure sizes on UK-01, then fix numbers | Real timings from UK-01 | Raw recordings stay as they are |
| Log tails in the bundle | planned:107 | Factory queue, BL-697 | Design what may leave the server: log lines can hold statement text | Owner decision on log text | Nothing running |
| Automatic snapshots on a trigger | planned:108 | Factory queue, BL-697 | Ask which triggers | Owner decision | Nothing running |

Rows 92 (Defender scan cost) and 93 (network bytes per program) were built on 26 December (BL-823, BL-824) and left this table: they are
on-demand captures, not recorder collections, so the total falls with them. An administrator starts one on the server with
`unravis-blackbox capture defender` or `unravis-blackbox capture network`; every door reads the saved results. Still owed: a run on a
real Windows server, elevated, with Defender on (the Windows tests are written and have not run).

## Investigation stages (27 open: 9 collection classes, 3 stages)

| Work | Covers | Owner | Next action | Depends on | Recovery |
|---|---|---|---|---|---|
| Investigation: correlate and name a suspect | BL-1172 | Factory queue | Plain chart names for the blocking and plan lines, then a live read | Screen check, then SQL Server | `unravis ops suspects` on a recording |
| Diagnosis: doctor for every class | BL-1173 | Factory queue, rest in BL-1177 | Prove the per-class states on live data | A recording with the classes in it | `unravis blackbox doctor` |
| Recovery: show the fix on every door | BL-1174 | Factory queue | The status screen part; command line and AI tools show the fix and run nothing (decision D6) | Prototype pipeline for the screen | Copy-paste lines from the doctor |
