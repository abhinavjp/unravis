# Live check 2026-12-23, ticks-2 (Windows PC, not elevated)

State: finished. Ticked: BL-802. Everything else stays unticked.

Setup: isolated check build (own single-instance name, run folder and config folder with a copy of the saved Blackbox list; none of those edits committed), reading the installed recorder 0.1.0-rc.99. The BL-1119 day table was taken on develop e74c724c2; everything else on 7bc8a2b2f (develop merged, b79dbdf84). This PC has no SQL Server, IIS or Redis.

## BL-802 (free space of every volume): ticked

`blackbox series --group volumes`, 2026-12-23 08:50Z to 09:15Z: volumes C and D each carry free bytes and percent, 100 samples read, none missing; MCP `blackbox_get_series` gave the same points. Windows `Get-Volume` a few minutes later agreed (both drives 16.1 percent free, different byte totals). A recovery partition with no drive letter is not in the recording. The id-named test checks the sample line size for 16 drives; the collection itself is covered by `TestDiskFilterAbsentKeepsEveryFixedDrive`, which the gate picks up by its BL-802 comment.

## BL-805 (no SQL Server means silent absence): proven live, not ticked

In the recorder's hourly files for 2026-12-23 (00 to 09), no sample lists `sqlHost` in `missing`; the samples checked list it under `absent`. The series read shows the group with read 0, missing 0. Not ticked: no test function name carries BL-805 (`internal/blackbox/sqlhost_absent_test.go` names it only in a comment). Seen on the way: the recorder's status screen says the SQL Server reader "turned itself off after repeated failures" on this PC, which has no SQL Server. Not investigated.

## BL-1119 (marker record ids): CLI and MCP pass, not ticked

CLI `blackbox events`, one call per UTC day (build e74c724c2):

| Day | Markers | Distinct record ids | Note |
|---|---|---|---|
| 12-20 | 25 | 25 | one group of 24 same-kind rows |
| 12-21 | 31 | 31 | 7 throttled markers at one instant, 7 ids |
| 12-22 | 90 | 90 | several instants with 2 to 9 markers |
| 12-23 | 54 | 54 | several instants with 2 to 7 markers |

On 7bc8a2b2f, window 2026-12-21 13:00Z to 14:00Z: CLI twice and MCP `blackbox_get_events` twice each gave 8 markers with 8 distinct ids, and the four id lists were identical. Markers now also carry the fixed words heldReason and group (BL-1060, PR #1313), for example own-cpu:clr.

Not ticked: the item names Code Mode, which cannot run in any build (no release pins a sandbox worker, BL-368; `--mcp` does not offer `unravis_execute`).

## BL-1240 (any From and To): screen, CLI and MCP pass, not ticked

Read API, window 2026-12-08 00:00Z to 2026-12-23 09:00Z, on a folder recorder and an address recorder: CLI and MCP equal; the answer says which part it covers, gives the continuation, the oldest saved reading and the "no recording" warning; following the continuation gave no overlap and no hole. The address recorder also reports 7 days kept; the folder one does not (expected).

Screen (in-app browser, live recordings):

- Last 7 days draws from the first saved day, with restart markers.
- Custom range reaching before the oldest reading: warning banner, coverage strip, "No recording" shading; loading shows a percentage and Stop; Stop leaves "Load the rest", which completes it.
- "Start at oldest reading" removes the warning and draws the saved range.
- From after To, a missing From, and a From in the future each show their own message and keep the previous chart; a To in the future is read up to now.
- "Keep recordings longer from now on" opens the Days to keep section, with a Back button. Nothing was saved.
- The folder recorder shows no days-to-keep sentence.

Not exercised: returning to the previous range (REQ-012), drag to zoom while loading, Code Mode (the spec says to report it as not verified live).

Not ticked: no Playwright test title carries BL-1240 (`tools/e2e/specs/bb-charts-range.spec.ts` names it only in its first comment).

## BL-1022 (logs and diagnostics): not ticked

MCP on this PC: `diag_status`, `logs_list`, `logs_tail` (app), `logs_search` (app) and `diag_bundle` answered, output marked untrusted. Not done: Code Mode (cannot run), Salt, the ops route and server keeper log. Defect found, filed as WIN-1223-1: setup log lines show the Windows user name in profile paths.

## BL-1077, BL-990, BL-991: released

One non-elevated `ops diag status --json` answered (exit 0, 9 findings), so the BL-1077 failure path cannot be seen here; it, BL-990 and BL-991 need the server, Salt or elevation.

## Also released

BL-1117 and BL-1107: BACKLOG.md says they stay unticked while group `blackbox-reliability` is partly merged.
