# Local factory watchdog

Use Node 22.1 or later. The watchdog takes one sample and exits.

```powershell
node tools/factory/watchdog/watchdog.mjs
node tools/factory/watchdog/watchdog.mjs --json --state-dir D:\watchdog-review
node tools/factory/watchdog/watchdog.mjs --act
```

Dry-run is the default. It reports eligible recovery commands and never runs
them. It keeps its own episode state in `watchdog.dryrun.json` and writes its
view to `escalation.dryrun.json`, so a manual run cannot disturb the scheduled
`--act` run. Only `--act` updates `watchdog.json` and `escalation.json`, and
only `--act` consumes recovery attempts. `--once` is accepted for scheduled
invocations. Usage errors exit with code 2, any other error with code 1.
An invalid state file is renamed to `<name>.bad` (replacing an older one), the
run starts fresh and the log line records the reset.

Subprocess limits: read-only lookups get 15 seconds, the two recovery commands
30 seconds. Process start times and scheduled tasks come from one PowerShell
process, and no two PowerShell processes run at once. When a probe fails
(process starts, scheduled tasks, hub jobs), episodes of that kind are left
as they were (no count change, no close, no attempt) and the failure is listed
under `unknown` in the escalation file. Sessions are not called dead while the
process-start lookup is down. A `delegated-job` verdict links a hub job to the
session by `owner` or `remote_id`; an unlinked job only shields a session for
1.5 times the stall window and says `unlinked in-flight hub job`.
Desktop `local_*.json` files older than 7 days or over 512 KB are skipped.

| Flag | Environment variable | Default |
| --- | --- | --- |
| `--claude-home` | `WATCHDOG_CLAUDE_HOME` | `~/.claude` |
| `--desktop-root` | `WATCHDOG_DESKTOP_ROOT` | `%LOCALAPPDATA%\Claude-Data` |
| `--temp-root` | `WATCHDOG_TEMP_ROOT` | Node's OS temp directory |
| `--state-dir` | `WATCHDOG_STATE_DIR` | `%LOCALAPPDATA%\Unravis\factory` |
| `--now` | `WATCHDOG_NOW` | Current time |

`WATCHDOG_HOST_DOMAIN` defaults to `win32:` plus the lowercase hostname.
`WATCHDOG_STALL_MINUTES` defaults to 45. The hub check reads in-flight jobs from the remote Runner Hub. Its URL and
token come only from the credentials file (`~/.fjsecrets/cloud_hub.env`, or the
file named by `HUB_ENV`) through the sweep's `loadRemoteHub`; there is no flag
for them. Without credentials the check is `unknown` (`no remote hub
credentials`). The GET is one request with a 3-second deadline, no redirects,
and a 1 MiB response limit. The
transcript reader uses the last 64 KiB plus one byte to find a line boundary.

An episode opens after two consecutive observations of a problem. The hub
opens an `hub-unreachable` episode (subject `remote-hub`) on the third
consecutive unknown check; it only asks a person to check the remote Runner
Hub. The only recovery command is
`Start-ScheduledTask -TaskName Unravis-Housekeeping` for overdue Ready
Housekeeping. Attempts are limited to three per episode, with 5, 15, and 45
minutes recorded after the respective attempts. Escalations repeat at 30
minutes, then double up to 6 hours while the episode stays open.

The installer refuses Node older than 22.1.

`watchdog.json` stores episode state and the last 50 closures.
`escalation.json` lists open problems, including local and cloud thread IDs
when available. `watchdog.log` keeps the last 300 lines within 32 KiB.
Each file is replaced atomically. A contending run skips while the state lock
is held. A lock older than 10 minutes can be reclaimed.

## Windows task

```powershell
.\tools\factory\watchdog\Install-Watchdog.ps1 -Install -WhatIf
.\tools\factory\watchdog\Install-Watchdog.ps1 -Install
.\tools\factory\watchdog\Install-Watchdog.ps1 -Status
.\tools\factory\watchdog\Install-Watchdog.ps1 -Uninstall
```

The installer mirrors the relative module layout under
`%LOCALAPPDATA%\Unravis\factory\watchdog`. The task launcher calls the
installed `watchdog\watchdog.mjs --act` every ten minutes while the user
is logged on. The task hides its window, ignores overlapping runs, and
has a fifteen-minute execution limit (it was five; a conductor step that ran 322 s on 11 Dec was past it, and Task Scheduler ends the whole process tree at the limit).

## Hourly report

The task's last step runs `conduct/hourly-report.mjs --write` from the runtime worktree. It writes one report per UAE hour (UTC+4)
to `%LOCALAPPDATA%\Unravis\factory\board\reports\` (`latest.md` is the newest). Read it with `node tools/factory/factory.mjs report`
or at `/report` on a running factory board. Nothing pushes it to the owner.

## Verification

```powershell
node tools/factory/watchdog/test-watchdog.mjs
```

The offline suite uses a temporary fixture directory and an injected remote hub reader (no network).
On Windows, run `node tools/factory/watchdog/test-watchdog-real.mjs` manually
to exercise Task Scheduler recovery and process creation times. The manual
test temporarily registers `Unravis-FactoryWatchdog-Test`.
