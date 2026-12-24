# Live check 2026-12-23: backlog ticks, recorder batch

Real data only. Source: this PC's installed Blackbox recorder (0.1.0-rc.98, 15 s interval), read read-only from its recording
folder and through an isolated copy of the app built from develop (631fad3d8). The check build differs from develop in two
places, both only so it can run beside the installed app: its single-instance name, and the run folder its CLI reads.
Counts, shapes and ids only: no names, paths, addresses or payloads.

This PC has one physical disk, no IIS, no SQL Server and no Redis. Nothing here is a server recording.

BL-1230 is ticked; its named test (internal/bbhistory/absent_test.go) drives the history engine, not the CLI command,
which was run by hand as below. BL-112, BL-115, BL-116 and BL-120 pass the live check but stay open: the completeness gate wants a test
that names the item and follows its path, and none does yet.

| Item | What was read | Result |
|---|---|---|
| BL-112 | `blackbox series --group tcp`, 2 hours: retransmits, resets, connection failures and state counts have non-zero values; discarded, send errors and outbound queue are read and were 0. Raw files over two days (6,520 samples): no IPv4 address anywhere in the TCP block | PASS |
| BL-115 | `blackbox series --group memPressure`, 2 hours: hard page faults, paged and non-paged pool bytes, pagefile usage and peak, each non-zero in all 60 buckets | PASS |
| BL-116 | `blackbox series --group procIO`, 2 hours: read and write bytes per second, pagefile bytes, virtual bytes, elapsed seconds for the selected target | PASS |
| BL-120 | `blackbox inspect --offline --group dumps`, 30 minutes: 1,200 entries, each with name, size, time and target only. `blackbox events` lists none for a recent window because no dump was made while the recorder ran | PASS |
| BL-1230 | `blackbox history` for one hour: aspnet, clr, iis, iisLog, mongo, mongoOps, redis, sqlHost and vm read `not-applicable`, not `collection_failed`; new samples list them under `absent` | PASS |

Found while checking BL-1230, a different defect (not fixed): the `events` group writes itself into `missing` when there was
simply no new event, so history says `collection_failed` for a quiet hour. Filed as BL-1281.

## Checked, not ticked

- BL-111: `blackbox events` shows ids, levels and counts for volume check, port exhaustion, crash and hang, with no message text.
  No commit exhaustion (2004) or WAS recycle event exists anywhere in the recording (12-16 onward), and WAS needs IIS.
- BL-1017: perfPct is real in 468 of 480 samples and the series answer labels it, but no Record step text in the web app
  mentions processor speed.
- BL-1019: total read and write times are real and labelled, but the "Is the disk slow?" quick question does not put the
  total first (per-disk `readMs` sorts before `total.readMs`). One disk here, so total equals that disk.
- BL-125: list holds at most 15 rows, no duplicates, no Idle; its "Step 5 still finds the web-server row" clause needs IIS.
- BL-105: needs IIS.

## Second pass, same day

Check build of develop on loopback with its own config folder (copies of the saved settings). The installed app was not touched.

- BL-961 PASS (real recorder on this PC). `blackbox status`, `series` and `events` returned a table and JSON. A 23 hour window worked; more than 24 hours, more than 120 points, an unknown group and a seventh call in a minute were refused. No full paths, keys or secrets in the output. `status` does name the recorder's listen address (loopback), port, folder by its last name and drive letter; that is what the later recorder line is meant to show (blackbox_recorder_gap31_test.go), an exception to the item's "no host paths, addresses or keys". The named test passes.
- RV-DAT-1 PASS, not ticked, no test function is named for it (stand-in: a copy of this PC's real connections.dat with 8 bytes flipped). The page offered "Set aside and start a new list"; after confirming, the file was renamed to connections.dat.unreadable-<time> and kept. A new connection to localhost without a password was then saved and listed. It was saved only, not tested against a server.
- RV-SEC-5 PASS, not ticked for the same reason. A probe error injected into the running page reached the log through the client-log route. An unknown field (single and batch) and trailing text were refused with 400. Long letter-and-digit runs in screen, action, code, stage and reqId were written as [redacted].

Also checked, not ticked:

- BL-962: dry run on the real saved connection gave the expected valid and invalid rows. Nothing was saved, and 30 distinct real collections are not available here.
- BL-122: fails. The recorder process working set was 92.7 MB against a target under 50 MB.
- BL-619: the live agent did run an owner-opened pull request into develop (PR 1359), but on the collaborator path, because not every commit is written and committed by the owner. Left open for the owner to decide whether that counts. RV-SEC-3: no run in this PC's run store took the owner path.

Update 2026-12-23: the owner approved naming BL-115, BL-116 and RV-SEC-5 on their tests; BL-115 and BL-116 are now ticked. RV-SEC-5 has no click path or CLI command, and BL-112, BL-120 and RV-DAT-1 have no test that proves the whole item, so they stay open.
