# Live check 2026-12-22: CLI, MCP and Code Mode parity items

Items: BL-1047, 1050, 1051, 1052, 1053, 1054, 1055, 1056, 1058, 1062, 1063, 1074, 1075.

## Result

No item is ticked. All of them name Code Mode, and no build can run a Code Mode script yet: `cmd/audit-explorer/codemode.go` leaves the
spawner nil, so `unravis code run` answers ENDPOINT_UNAVAILABLE ("the safe runner that runs scripts is not available on this computer").
The confined Windows spawner is BL-366 and BL-367. The CLI and MCP results below stand on their own.

## Setup

- Binaries built from this branch (develop `fa5058316` plus the fixes below): app, CLI, recorder.
- The app ran as a separate instance with its own scratch data folders. The installed app, its settings and its services were not changed.
  Copies of the saved connection and recorder files were used and deleted afterwards.
- Real recorder files of this PC, read only.
- A second recorder, run in the foreground into a scratch folder, reading Garnet 2.2.15 (portable, loopback). The workload was generated
  for this check (100,000 SET and 12 `KEYS *`); it is real server output but not production traffic.

## Passed

| Item | Doors | What was compared |
| --- | --- | --- |
| BL-1055 | CLI, MCP | Host facts and watched paths against the raw records (24 readings): OS, .NET release, boot time, zone, three services, one certificate end date, ten path states. No certificate subject in the answer. |
| BL-1056 | CLI, MCP | `volumes` group: 4 lines, 240 points over 24 hours; average, lowest and highest equal the raw samples. |
| BL-1074 (part) | CLI, MCP for the groups; values compared through the CLI | `redis` 16 lines and 406 points, `extraCounters` 2 lines and `volumes` 4 lines, each point equal to the raw samples. |
| BL-1051 (part) | CLI, MCP | `slowCommands` against a direct `SLOWLOG GET`: all 12 KEYS commands, same durations, longest first, at most 50 rows, no argument or key text (the key prefix of the workload is in neither the recording nor the answers). |
| BL-1062 (scratch case) | CLI, MCP | `sources`, `imports`, `environments`, `sampler` equal the app's routes; 266 imported rows equal the data lines of the real HTTPERR log; no user name, computer name or folder path in the answers. |
| BL-1063 (part) | CLI, MCP | Empty health run list on both doors; idle file check, the same as the app's route. |

## Defects found and fixed

1. Redis slow commands on Garnet never appeared. Garnet stamps a SLOWLOG entry with seconds since the computer started, so every row fell
   outside every window. An entry that is new on a later read now gets the time it was read. Entries already in the log at the first read
   after a recorder start are not recorded, because their age is unknown.
2. A performance counter named "... MBytes" or "... KBytes" was served with the unit `bytes`. It is now `count`.

## Not verified, and why

| What | Reason |
| --- | --- |
| Code Mode, every item | No script runner (above). |
| BL-1047, 1050, 1052, 1053, 1054, 1058, 1075 | The two saved audit sources are on a private network and did not answer a TCP connect (VPN off; not connected by this check). |
| `mongo`, `mongoOps`, `mongoOperations` | The recorder sends the Mongo login only to a listener run by a trusted service account (`bbredis.ConnTrusted`). A portable `mongod` run by a user is refused (`not-trusted`), as designed. No service was installed. |
| `latencySpikes` | This Garnet does not support LATENCY. |
| `sqlLog` | No data: the SQL error log reader is off on this PC's recorder. |
| A server recorder (BL-1055) | None was used. |
| A saved health run with findings, and a running or passed file check (BL-1063) | No database was reachable; a file check needs an archived case. |

Left open and unchanged: the "Server facts" card, the chart picker names, the panel help lines, the row list on screen (BL-1120) and the
privacy review of BL-1051.
