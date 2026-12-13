# Live checks of 2026-12-13 (this PC, no human step)

Machine: DESKTOP-QQDVSD1. Installed app `0.1.0-rc.89` (commit af6c289); the recorder service reports `0.1.0-rc.90` in its status. Only the installed rc.89 CLI and a headless app (`unravis app start --headless`, stopped afterwards) were used. Nothing was written to a server, to the owner's saved links, or to the recorder settings.

| Check | Result | Evidence |
| --- | --- | --- |
| BL-1076 coverage `events` not stale while the host is fresh | PASS | `unravis blackbox coverage --host web` at 17:15:30Z: host_metrics last 17:15:20Z lag 10 s stale no; processes lag 0 s stale no; events last 09:27:30Z lag 28080 s stale no. `unravis ops coverage --from 16:44:28Z --to 17:13:58Z --json` (offline reader): host_metrics lag 37 s, processes 52 s, events 52 s, all stale false. |
| BL-1077 error text on a failed audit open | NOT EXERCISED | `unravis ops diag status --json` and `ops coverage` ran without error on this PC in a non-elevated shell (the audit folder is readable by the account), so no reason word appeared. Reason words are proven by unit tests only; the real failure is on BG-SRV-UK-01 (owed row 4b). |
| BL-804 `events:1000` / `read-cap:events` in the recorder log | PASS on this PC, UK-01 owed | `unravis ops logs search --kind blackbox --text events:1000`, `--text read-cap:events`, `--text events:1000:timeout`: 0 matches in `diagnostics.log` (186 KB, to 17:14Z) and `diagnostics.log.1` (197 KB, to 11 Dec 21:32Z). |
| BL-994 `config set keep.days/maxGB` round trip | SKIPPED (needs UAC) | `C:\Program Files\Unravis Blackbox\` refuses a non-elevated account (access denied listing the folder), and the service reads `--config "C:\Program Files\Unravis Blackbox\blackbox.json"`. Owed row 1a. The app-side settings (`C:\ProgramData\Unravis Blackbox\this-pc.json`) still say keepDays 7, maxGB 2; coverage retention shows `earliest 2026-12-10T09:00:13Z, limitedBy unknown`. |
| BL-961 status, series, events | PASS | `unravis blackbox status --json` (version 0.1.0-rc.90, 17674 samples, 77 files, 6 gaps), `series --group host` (cpu, diskFreePct, diskMs, diskQueue, memAvail, memCommit lines, 60 points, record ids), `events` over 3 h. |
| BL-963 coverage and host name | PASS | `unravis blackbox coverage --host web` works; an unknown host name lists the saved names to choose from; a sixth call within a minute is refused `OWNER_BUSY` (6 a minute). |
| BL-951 part 2 | PASS | `unravis cases list` (3 cases), `cases show <id>`. |
| BL-952 servers list / browse | PASS (list), FAIL (browse) | `servers list` shows the saved server 192.168.1.40 and its folders. `servers browse --id srv-c0046371481a2b971b259d2e --machine BG-SRV-UK-01 --dir D:\UnravisBlackbox` answers `UPSTREAM_UNAVAILABLE`: "The server did not accept the saved sign-in." Not an Unravis bug: the saved credential is refused by the server (owed row 2e). |
| BL-962 dry run | PASS | `unravis sources import-list --file ...` without `--yes`: a valid entry `valid / Would be saved`, an entry with an unknown connection `unknown-connection`, exit 7 for the refused one, nothing saved (`sources list` still 1 source). |
| BL-892, BL-979 | SKIPPED | A write to the owner's source links, and a Salt read the master refuses. |

## Finding (new, small PR)

`unravis blackbox events` returned 100 markers with only 30 distinct record ids: the recorder's own-CPU throttle markers (`throttled`, detail `own-cpu:clr`, `dumps`, `events`, `http`, `tcp`, all at one instant) lose their `detail` in the MCP answer and the record id is built from time and kind only, so five rows share one id. Fixed in the BL-1119 change.
