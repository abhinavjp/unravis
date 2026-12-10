# Live check, 6 December 2026 (BL-892, 951, 952, 961, 962, 963, 979, 804)

Read-only. Build: develop plus the coverage `sql` and `retention` change, run headless (`unravis app start --headless`) against the owner's real saved data on this PC (the installed rc.79 app was stopped for the run and restarted after). Real data: the recorder on this PC (service `UnravisBlackbox`, 15 s, 169 hourly files), two saved Blackboxes (`web`, `This PC`), the saved Salt-master server, 9+ real cases, one saved source, two saved connections. The Salt master (192.168.1.40) was reachable, but user `rcagent` was refused `cmd.run` and `file.stats` on BG-SRV-UK-01 (`AuthorizationError`; `test.ping` and `service.status` still work), so nothing on UK-01 could be read.

| Item | Result | Evidence |
| --- | --- | --- |
| BL-961 status, series, events (CLI) | PASS on this PC's recorder | `unravis blackbox status` listed both Blackboxes and the eight cards; `series --host web --group host --points 6` returned 8 lines with record ids; `events` returned event counts, a crash dump and host breaks with record ids. |
| BL-963 read by host name | PASS | `--host web` worked; `--host nosuch` answered "no saved Blackbox has that host name. Choices: web, This PC." (exit 2). |
| BL-963 window with a real gap | PASS | `events --host web` for 2026-12-02 returned 17 gaps (45 to 48 s, cause `late`), each with a record id; 2026-11-30 returned 7. A gap is never a zero. |
| BL-963 zone-less time refused | PASS | `--start 2026-12-06T10:00:00` was refused with INVALID_ARGUMENT. |
| BL-963 call limit | PASS | the 7th call in a minute: "too many Blackbox calls this minute (at most 6)". |
| BL-963 coverage tool | PASS | `blackbox coverage` and `--host web` returned types, lag, gaps, stale, the new `sql` and `Keeps:` lines. |
| BL-963 stale flag after a 5 minute stop | SKIPPED | stopping a recorder is a write. A natural case: `events` showed lag 600 s and `stale yes` while host metrics were fresh (see Finding 1). |
| BL-951 part 2 cases list and show | PASS | `unravis cases list` listed the real cases; `cases show` returned one. |
| BL-952 servers list | PASS | `unravis servers list` returned the saved Salt-master entry (host key pinned, route "Through the Salt master"). |
| BL-952 browse and plan | SKIPPED | no folder is saved for the server (saving one writes the registry), and the master refuses `cmd.run` now. |
| BL-962 import-list dry run | PASS | `sources import-list --file` against the real saved connection "Sandbox": valid entry "Would be saved.", an unknown connection `unknown-connection`; exit 7; nothing saved. The real save (`--yes`) is SKIPPED: it writes the owner's source links. |
| BL-892 stable-name round trip | SKIPPED | needs a source created with a connection password, or a real save through `import-list --yes`; neither is read-only. |
| BL-979 | SKIPPED | needs pulled logs through a Salt master that allows the reads. |
| BL-804 events timeout on UK-01 | NOT PROVEN | the fix (no elapsed-time cut, ack after append) is in every tag since rc.76 and UK-01 ran rc.77 on 2 Dec; the recorder logs could not be read through Salt (see above). On this PC's recorder (rc.79) `diagnostics.log` and `.1` hold no `events:1000` and no `read-cap:events`; the events group is `events:0:empty` per round. |

## Findings

1. **Events stale flag is too eager.** `blackbox coverage --host web` showed `events ... lag 600 s, stale yes` while the host was recording. Events are sparse and bucket-accurate (10 minutes), so a quiet 10 minutes reads as stale. Follow-up: judge events and SQL staleness by the host heartbeat, not by the newest event bucket. Not changed here.
   Fixed by BL-1076 (built, not yet re-run live).
2. **Remote recorders cannot report why SQL stopped** (rule C11 keeps `/status` at four SQL fields), so the coverage `sql` verdict is `not-reported` or `not-recording` for them. The `too-many-rights` verdict comes from `sql-status` on This PC; it is covered by tests and was not seen live, because This PC's SQL service is stopped and the helper runs through the pinned app.
3. **Code mode** (`unravis code run`) writes a run record into an open case, so it was not run on the owner's cases; the MCP and Code mode tools call the same bridge code as the CLI verbs that passed.
