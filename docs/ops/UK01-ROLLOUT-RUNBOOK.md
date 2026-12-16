# BG-SRV-UK-01 rollout runbook

One ordered path for the update, the SQL recorder, the live checks, the 30-day retention and the AI reader check. State and blockers:
[SERVER-ROLLOUT-STATE](SERVER-ROLLOUT-STATE.md). Detail lives in the files linked per phase; this file does not repeat them.

Rules, always:
- **Reads** can be done by an agent through `tools/remote` (route A) once Salt allows it. **Every write needs nachi's own typed message for that step.** Write flags on his PC stay off until that message; set them back to off after.
- Nobody pastes a password, key or connection string into chat. SQL passwords stay in Sable.
- Do one phase at a time. Read the output before the next step. If a step fails, stop, report the exact output, and do not try another way.
- End state of the server must be what nachi chose, written in the state note.

## Two routes

- **Route A, Salt.** `tools/remote/Invoke-RemoteSalt.ps1` (see `REMOTE-SALT.md`), UK VPN up, master 192.168.1.40. Blocked today: `rcagent` cannot run `cmd.run` on UK-01. Needs the Salt admin (tier 2, `REMOTE-SALT-SUDOERS.md`).
- **Route B, by hand.** nachi in an elevated PowerShell on the server. No Salt needed. He pastes the output back. Used until A works.

Variables for route B:

```powershell
$bb = "$env:ProgramW6432\Unravis Blackbox\unravis-blackbox.exe"
# recorder data folder on UK-01 (from MANUAL-UK01-RUNBOOK): D:\UnravisBlackbox
```

## Phase 0. Readiness (no change)

| # | Check | Route A | Route B |
|---|---|---|---|
| 0.1 | VPN up, master reachable, host key pinned | `-Action Check` | n/a |
| 0.2 | `rcagent` may run `cmd.run` on UK-01 | `-Action BlackboxStatus -Target BG-SRV-UK-01` returns text, not AuthorizationError | n/a |
| 0.3 | Services | `-Action Service -Target BG-SRV-UK-01` | `Get-Service UnravisBlackbox, UnravisBlackboxSql, UnravisKeeper, MSSQLSERVER \| ft Name, Status` |
| 0.4 | Version now | `-Action BlackboxShow` | `& $bb --version` (or `update-status`) and Unravis version in Settings |

## Phase 1. Update the server to the latest rc (write; nachi)

Latest rc tag is rc.85 at the time of writing; use the newest rc tag then. Two ways, nachi's choice:
1. **App auto-update / installer** on the server for Unravis (machine-wide, signed build). This also writes the reader pin (OPS-R4B-I1).
2. **Recorder only:** `docs/remote/MANUAL-UK01-RUNBOOK.md` section 2 (stage the verified archive, run `update --json`; the recorder keeps `unravis-blackbox.exe.old` for rollback). Via Salt: `UPDATE.md` steps `update.fetch`, `update.blackbox`.

Pass: services running, recorder reports the new version, no gap in the recorder's own samples for more than one round.
Roll back: stop the service, move `.old` back, start it.

## Phase 2. Read-only baseline (no change)

Route B (send the output of every line):

```powershell
& $bb status
& $bb config show --json
& $bb sql-status --json
Get-Content D:\UnravisBlackbox\sql\status.json
Get-Content D:\UnravisBlackbox\diagnostics.log -Tail 60
Select-String -Path D:\UnravisBlackbox\diagnostics.log* -Pattern 'events:1000|read-cap:events' | Select -Last 20
(Get-ChildItem D:\UnravisBlackbox -Recurse -File | Measure-Object Length -Sum).Sum / 1MB
```

Route A: `BlackboxStatus`, `BlackboxShow`, `BlackboxSqlStatus`, `LogGrep`/`LogTail` on `diagnostics.log`.

From nachi's PC (reads the recorder over its own link, no server access needed): `unravis blackbox coverage --host BG-SRV-UK-01` and `unravis blackbox status`.

What each line proves:
- **BL-804:** no `events:1000:timeout` line in the last day = pass; a line = fail, send it. Today's state is unproven.
- **Rights verdict:** `sql-status --json` names the verdict. Expect `too-many-rights` while the profile is "everything".
- **Disk:** compare the folder size and the daily growth with the 45 MB/day assumption.

## Phase 3. SQL recorder: install, grant, enable (writes; nachi's typed go)

Decide first from phase 2: the recorder may already be installed and granted (audit log, 30 Nov and 2 Dec). Do only the missing steps.

Order is fixed: **install, grant, enable**. Grant before enable, or a denial latches and the service stays off until enabled again.

| Step | Route A (`SQL-SERVICE-RUNBOOK.md`) | Route B |
|---|---|---|
| Install (service stays stopped) | `WriteRequest -Fn blackbox.installsql`, then `WriteApprove -Hash H -ApprovalNote 'nachi go <date>'` | `& $bb install-sql --json` |
| Grant (fixed, read-only) | needs `SQL_GRANT_ALLOWED=true` and `REMOTE_MODE=write`; `-Fn blackbox.grantsql`; must print `GRANT-OK` | grant text in `docs/remote/SQL-GRANT-RECORD.md`, run in SSMS on port 1655 with the sandbox admin record from Sable: `CREATE LOGIN [NT SERVICE\UnravisBlackboxSql] FROM WINDOWS`, `GRANT VIEW SERVER PERFORMANCE STATE` (2022 and newer) or `VIEW SERVER STATE` (2019 and older), `GRANT VIEW ANY DATABASE` |
| Enable | `-Fn blackbox.enablesql` | `& $bb enable-sql --json` |
| Verify (wait 1 to 2 minutes) | `BlackboxSqlStatus` | `& $bb sql-status --json` (state `ok`), `Get-ChildItem D:\UnravisBlackbox\sql \| sort LastWriteTime -desc \| select -first 5 Name,Length,LastWriteTime`, `Get-Process unravis-blackbox* \| select Name,CPU,WS` |

Pass: state `ok`, new files under `sql\`, footprint small (record CPU and working set before and after; footprint rule: almost negligible).
Optional later, only after the footprint is under budget: `sqlprofileset -Name profile -FnArgs deep`, `sqlprofileset -Name queryText -FnArgs on`.

**Undo:** stop the service (`Stop-Service UnravisBlackboxSql`), then revoke: Route A `-Fn blackbox.revokesql` (service must be stopped, needs the flag); Route B in SSMS `REVOKE VIEW ANY DATABASE`, `REVOKE VIEW SERVER PERFORMANCE STATE`, `DROP LOGIN [NT SERVICE\UnravisBlackboxSql]`.
Afterwards set `SQL_GRANT_ALLOWED=false` and `REMOTE_MODE` back to read-only on nachi's PC.

## Phase 4. 30-day retention (write; nachi's typed go)

Live host means two settings (`docs/blackbox/RETENTION-LIVE.md`). Only UK-01 and other hosts nachi names; every other host stays at 7 days.

| Route A | Route B |
|---|---|
| `WriteRequest -Fn blackbox.keep -Name days -FnArgs 30`, approve; `-Name maxGB -FnArgs 3`, approve | `& $bb config set keep.days 30` then `& $bb config set keep.maxGB 3` then `& $bb config show` |

The recorder restarts, is watched for a minute, and puts the old settings back by itself if it is unhealthy.
Check: `unravis blackbox coverage --host BG-SRV-UK-01` shows `retention` (`earliest`, `limitedBy`). A new setting needs 30 days to fill; until then the history is just shorter.
Undo: `& $bb config rollback last`, once per change (Route A `blackbox.rollback -Name last`).
Record in the state note: the disk number after 1 and after 7 days against the 45 MB/day and 1.35 GB (30 days) estimate.

## Phase 5. AI reader live check through Salt (needs the Salt admin; nachi's typed go)

Follow `docs/ops/OPS-READER-LIVE-CHECK.md` (sections 3 to 8) and `docs/ops/SALT-UNRAVIS-LIVE-TEST.md`. Summary of who does what:

1. **Salt admin:** reviews and deploys `tools/salt/_modules/unravis.py` (SHA-256 pinned), `unravis.conf`, the pillar trust data (`SALT-AGENT-REQUIREMENT.md`, "Trust data"; not before its do-not-deploy banner is lifted), ACL limited to the seven functions plus `test.ping` (`SALT-AGENT-REQUIREMENT.md`). Checks `sys.list_functions unravis`.
2. **Pre-conditions on UK-01:** signed machine-wide install (phase 1), reader pin present (`Get-ItemProperty HKLM:\SOFTWARE\Unravis | select OpsReader*`, hash equals `Get-FileHash 'C:\Program Files\Unravis\bin\unravis.exe'`), `UnravisKeeper` running, the audit source saved.
3. **nachi, elevated terminal on the server:** `unravis sources ai-readable mark --source ID --database DB --collection COLL --ops analyze,stats,coverage,requests,slowest,activity,breakdown,rollup`. Salt cannot mark; the keeper refuses SYSTEM.
4. **Salt admin or nachi:** set `allow_live: true` in `unravis.conf`.
5. **Checks:** local L1 to L5, then Salt S1 to S10, then the footprint run with 5 concurrent calls at the largest window. A gap in the recorder's samples during the run is a failure: stop and report.
6. **End state:** `unravis sources ai-readable unmark --source ID`, `allow_live: false`, recorder healthy.

Expect `denied` if the reader pin or the mark is missing; that is a setup gap, not a Salt fault.
Results go in `docs/ops/OPS-READER-LIVE-CHECK-RESULT.md`. Tick OPS-R4B-V1, OPS-R4B-I1 and BL-991 only for what passed on the real server.

## Phase 6. Close out

1. Write the result of each phase in `SERVER-ROLLOUT-STATE.md` (date, version, what was read, what was changed, evidence).
2. Tick in `docs/BACKLOG.md` only items with a real pass: BL-992, BL-994, BL-804, BL-991, OPS-R4B-V1, OPS-R4B-I1.
3. Turn write flags off on nachi's PC; delete temp files and worktrees created for the run.
4. Anything not run stays open with its exact blocker.

## What to send back after each phase (route B)

Phase 1: version lines and service states. Phase 2: the output of every line above. Phase 3: `sql-status --json` before and after, the file listing, the process line. Phase 4: `config show` and `config history`. Phase 5: the L and S tables from `OPS-READER-LIVE-CHECK.md`.
