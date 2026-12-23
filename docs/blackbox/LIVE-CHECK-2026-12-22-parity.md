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

## Audit source checks (second pass, VPN connected)

The items left out of the first pass, run against the saved MongoDB audit source (live, about 870,000 documents) from a second isolated
instance built from this branch. The saved SQL Server connection is a Blackbox recording connection, not an audit source, so none of these
items reads it. Read only; the copied connection files were deleted afterwards. Comparison windows of 1045 and 1376 events.

| Item | Doors passed | What was compared |
| --- | --- | --- |
| BL-1047 | CLI, MCP | Default sort equals `--sort impact` and differs from the count sort; same order on both doors and as ranked from the screen route (29 groups, 2 with a computable impact). |
| BL-1050 | CLI, MCP | overview, rollups, loadWindows, requestVolume, warnings, quality and sources equal on both (`timings` differs in `readMs`); values agree with `/api/analyze`. |
| BL-1052 | CLI, MCP, screen route | One group with a correlation and one without: same figure and reading on all three. |
| BL-1053 | CLI, MCP | `pending`, oldest first, pages of 3: 7 rows, ascending, unique, same ids; no API key: 1376 rows over 61 APIs; oldest without a state refused. |
| BL-1054 | CLI, MCP, screen route (hourOfDay, size) | Rows equal, totals equal the recorded count, zone shift correct, unknown zone refused. |
| BL-1058 | CLI, MCP | Operation filter: 144 of 166 rows, all matching, same rows on both. User filter: CLI only, 5 rows, equal to the breakdown count; MCP with identifiers on not run, refused with them off. Stall minutes by start and end equal a recount from the activity rows; `--around` compared between doors, not recounted. |
| BL-1075 (part) | CLI, MCP | Stall limit lowered to 500 ms (default 45 s: 0 stalls, 1 finding): 231 stalls (200 returned), 12 episodes, 1 volley, 6 findings, 7 onset minutes; equal apart from the hidden user labels on MCP; idle-gap bands equal. |

Limits seen, not changed:

- `audit_compare` halves its longest lists when the six added fields pass 48 KB (57 of 114 load windows, 100 of 228 volume points on a
  19-hour window; the latest rows are the ones dropped). `answerCounts` declares the full counts.
- Step change and suggested split day (BL-1075) are not run on a live source; they need a restored copy.
- Idle gaps run on a live source for a window up to 24 hours (by design). The CLI flag help, the MCP description and the guide say
  "not on a live source", which is inaccurate and not changed here.
- Daily figures over a wide window and `sources coverage` are refused on a live source.

One defect found and fixed: MCP marks audit answers as holding untrusted text, but the CLI printed the same data with no mark. The CLI
now sets `meta.untrustedText` (unit test only, not re-run on the live source). Code Mode is the only door missing for BL-1047, 1050 and
1052; BL-1058 also lacks the MCP user filter with identifiers on. BL-1053, 1054 and 1075 also have
their panel help text open, and BL-1075 its step change.

## Defects found and fixed

1. Redis slow commands on Garnet never appeared. Garnet stamps a SLOWLOG entry with seconds since the computer started, so every row fell
   outside every window. An entry that is new on a later read now gets the time it was read. Entries already in the log at the first read
   after a recorder start are not recorded, because their age is unknown.
2. A performance counter named "... MBytes" or "... KBytes" was served with the unit `bytes`. It is now `count`.

## Not verified, and why

| What | Reason |
| --- | --- |
| Code Mode, every item | No script runner (above). |
| `mongo`, `mongoOps`, `mongoOperations` | The recorder sends the Mongo login only to a listener run by a trusted service account (`bbredis.ConnTrusted`). A portable `mongod` run by a user is refused (`not-trusted`), as designed. No service was installed. |
| `latencySpikes` | This Garnet does not support LATENCY. |
| `sqlLog` | No data: the SQL error log reader is off on this PC's recorder. |
| A server recorder (BL-1055) | None was used. |
| A saved health run with findings, and a running or passed file check (BL-1063) | No database was reachable in the first pass; a file check needs an archived case. |

Left open and unchanged: the "Server facts" card, the chart picker names, the panel help lines, the row list on screen (BL-1120) and the
privacy review of BL-1051.
