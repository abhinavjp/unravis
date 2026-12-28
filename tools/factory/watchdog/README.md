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
is held. A lock older than 9 minutes can be reclaimed, and one whose process
is gone (a pass that ran out of time and ended itself) at once, by one process
at a time (`<lock>.takeover`).

## Windows task

```powershell
.\tools\factory\watchdog\Install-Watchdog.ps1 -Install -WhatIf
.\tools\factory\watchdog\Install-Watchdog.ps1 -Install
.\tools\factory\watchdog\Install-Watchdog.ps1 -Status
.\tools\factory\watchdog\Install-Watchdog.ps1 -Uninstall
```

Re-run `-Install` after pulling this change: it adds the on-demand task `Unravis-ReleaseResume` and a log-on trigger (2 minutes after log-on, then every 5 minutes for 30 minutes, besides the ten-minute repeat; the longer 5-minute repeat is left out because every run also chains the sweep, a fetch, the conductor and the report; missed runs start when the PC is back).

Installed-file drift is a repair job. When the installed watchdog files differ from the runtime (develop, which the watchdog task itself
refreshes), the run opens a `hash-drift` episode. It starts the on-demand task `Unravis-WatchdogRefresh`, which runs `Install-Watchdog.ps1 -Install`
from the runtime, and the next run hashes the files again. The usual backoff applies (5, 15 and 45 minutes, three starts), then the episode names
the manual step. Run `-Install` once after pulling this change to register that task. The old watchdog only reports drift, so it cannot repair itself.

The installer mirrors the relative module layout under
`%LOCALAPPDATA%\Unravis\factory\watchdog`. The task launcher calls the
installed `watchdog\watchdog.mjs --act` every ten minutes while the user
is logged on. The task hides its window, ignores overlapping runs, and
has a fifteen-minute execution limit (it was five; a conductor step that ran 322 s on 11 Dec was past it, and Task Scheduler ends the whole process tree at the limit).

## A release cut off by a restart (BL-1207)

No AI is involved. With `--release-repo <a folder of the repository>` (the installer passes the main checkout) every run also reads the
release files in `%LOCALAPPDATA%\Unravis\release` (`--release-data` or `UNRAVIS_RELEASE_DATA` to move it): `state.json`, the two lock
files, `lock-info.json` and the newest `logs\run-*.log`. Code: `lib/release-resume.mjs`; the launcher is `resume-release.mjs`.

A release is **interrupted** (episode `interrupted-release`, subject `release:<version>`) when all of these hold:
`state.json` says `running`, the version is an **rc**, the last sign of life (state, lock-info, run log) is older than 10 minutes, and
nothing holds `run.lock` or `release.lock` (a sharing violation on open means a live holder; a lock-info pid counts only if it started
no later than lock-info.json). The recovery is `Start-ScheduledTask -TaskName Unravis-ReleaseResume`: an on-demand task of its own (no
trigger, 6 hour limit, so a long release is not cut off by the watchdog task's 15 minutes). It runs `resume-release.mjs`, which looks at the
files again and then runs `pwsh -NoProfile -NonInteractive -File tools/release/Release.ps1 -Channel rc -Version <v> -Yes` from a checkout
of this repository whose `tools/release` is exactly origin/master's (the tree at its HEAD is equal and nothing there is modified or
untracked; found with `git worktree list`, no path is written anywhere; this PC's local `master` branch can lag, so the branch name is
not what counts) and waits. Release.ps1 does the resuming: it continues after
the last finished stage, takes over its own stale locks and fetches the passphrase from Proton Pass by the reference it kept in state.json.
The watchdog and the launcher pass no secret and log none: the task output is a one-line JSON result, and `<data>\logs\auto-resume.log`
gets a one-line note per start and end (the release's own redacted run log is still `<data>\logs\run-*.log`).

It is a no-op while something runs: a held lock, or a fresh sign of life (the resumed run itself), keeps the episode and its attempt count
as they were and starts nothing. Attempts follow the usual 5, 15 and 45 minute backoff, at most 3 per episode; after the third the
episode stays open in `escalation.json` with the plain text "tried 3 times ... run <command>", which the conductor already turns into an
action for the owner.

Status `withdraw-pending` (the verify did not pass and the withdraw is unfinished, or was cut off) is resumed the same way: Release.ps1 then
only withdraws, never verifies that release again, which is what its first run does by itself with `-Yes`.

**Never resumed, only reported** (class `release-needs-person`, with the reason and the command to run): a stable release; status
`stopped` (Release.ps1 stopped itself with a reason: a person decides); a cut-off older than 24 hours; an unknown
stage, or every stage finished without `done`; no checkout with master's `tools/release` found (the launcher fetches origin/master first, the watchdog reads the refs as they are); a state file that is corrupt or has no usable version; or the
file `<data>\no-auto-resume` exists (the owner's switch). A `stopped` release is reported for 72 hours, then left to the releases
dashboard; a withdraw-pending one stays listed until its state changes.

Limits, plainly:
- It continues from the last **finished** stage. The stage that was running when the process died runs again from its start; Release.ps1
  is built to repeat a stage, but what a half-done stage left behind is Release.ps1's to handle, not this code's.
- It cannot resume while the PC is off or nobody is logged on (the tasks run as the logged-on user, who also needs Proton Pass signed in).
  After a restart the first run comes at log-on (2 minutes later) or the next ten-minute mark, then up to 10 minutes of quiet must have passed.
- An expired Proton Pass login, a missing key drive or a gh sign-in that has lapsed makes the resume fail. Release.ps1 then stops with its
  reason (state `stopped`: reported for a person) or before it can write one (state unchanged: three tries, then the escalation above).
- The AI plan's usage limits do not matter here, because no AI is involved. The factory's own AI steps are not covered by this: they
  checkpoint on their own, and a pipeline step interrupted mid-AI-call is not resumed by this code.
- Only the release is covered. Other interrupted jobs are not detected by this code.
- A stable release is never resumed by itself.

Tests: `node tools/factory/watchdog/test-release-resume.mjs` (offline cases plus, on Windows with pwsh, a real kill and resume against
`fixtures/stub-release.ps1`, a stand-in that holds the same locks and writes the same state files; the stub is chosen only with
`WATCHDOG_TEST_MODE=1` and `WATCHDOG_TEST_RELEASE_SCRIPT`).

## When the watchdog itself goes quiet (BL-1342)

The one-minute task `Unravis-FactoryPulse` looks at the last finished pass in `watchdog.log` before it advances packets
(`lib/quiet-watch.mjs`). It costs a small file read; the task scheduler is asked only when something is wrong.

- After 30 minutes without a finished pass it starts `Unravis-FactoryWatchdog`, once per quiet spell and once more after each sleep. If that task is missing it starts
  `Unravis-WatchdogRefresh`, which registers it again. A pass that still runs is not started a second time.
- After 15 more minutes without a pass it shows one Windows notification, and withdraws it after the next finished pass.
- A task someone switched off stays off; that is said once.
- Time this PC slept or was off does not count: after a hole of more than ten minutes the watchdog gets its 30 minutes again.
  Sleep does not end a quiet spell, so the notification is not repeated after it.
- The other direction: a watchdog pass reports a pulse that has not looked for 30 minutes (class `pulse-quiet`).

State and the last 20 quiet spells: `quiet-watch.json` in the state folder. Off switch, both directions: a file `quiet-watch.off` there.

Limits, plainly: nothing on this PC can tell anyone that the PC is off, asleep or logged out, or that both tasks are dead. Both use the
same node and the same installed folder, so damage there stops both. Only something outside this PC can close that gap.

## Durable jobs, work packets and dependencies (BL-1212)

No AI keeps work moving. A long command runs as a durable job; the steps after it live in a work packet; the factory advances the
packet. Capability findings and measured numbers: `docs/factory/SUPERVISOR-CAPABILITIES.md`.

```powershell
# a long gate, started so that it outlives this shell or AI session
node tools/factory/watchdog/job.mjs run --id gate-blackbox-7 --cwd D:\work\tree --input web/src -- node tools/prototypes/fidelity-gate.mjs --gate blackbox-status
node tools/factory/watchdog/job.mjs status gate-blackbox-7
# hand the remaining steps over
node tools/factory/watchdog/packet.mjs add packet.json
node tools/factory/watchdog/packet.mjs status
node tools/factory/watchdog/packet.mjs complete <id> <step> --note "what was done"   # a step that waited for AI; an owner step asks the owner to type the packet id
node tools/factory/watchdog/packet.mjs stop <id> --note "why"                         # the owner's stop; resume <id> undoes it (owner, interactive console only)
```

- **Job** (`lib/jobs.mjs`, `job.mjs`): the supervisor is created through WMI (`Win32_Process.Create`), so its parent is `WmiPrvSE`:
  closing the starter's Job Object or killing its tree does not reach it (a Node `detached` child is not enough: it stays in the Job
  Object). Records in `<state>/jobs/<id>/`: `job.json`, `heartbeat.json` (every 10 s), `log.txt`, `done.json` (written once, by a hard link).
  On Windows the command dies with its supervisor (Node's kill-on-close job object); on Linux the pass kills it (pid and start time
  checked), so a dead worker leaves no half-running command.
- **Packet** (`lib/packets.mjs`, `packet.mjs`): `<state>/packets/<id>/packet.json` (`schema`, `id`, `title`, `cwd`, `inputs`, `steps` with
  `name`, `needs: machine|ai|owner`, `command` or `poll: { command, pendingExitCodes, everyMinutes, maxWaitMinutes }`, `check`,
  `maxAttempts`, `timeoutMinutes`, `requires`, `prompt`, `mutates`) and `progress.json` (written by the pass only). One step at a time, under a lock.
- **Commands:** no shell and no inline code. A `command` or `poll.command` is `node <script>` (a .mjs/.cjs/.js file relative to the
  packet's `cwd`), `git <add|commit|merge|pull|fetch|push|status|diff|log|rev-parse|show|switch|checkout|tag>` without `-c`, `--config*`,
  `--exec*`, `--upload-pack`, `--receive-pack`, `--git-dir`, `--work-tree`, `--template` or `ext::`, or `gh pr checks|merge|view|status` /
  `gh run view|watch|list`; anything else is refused when the packet is added and again on every pass. `cwd` itself is whatever folder
  the packet names (whoever writes packets chooses it), and the repository's own git hooks run on commit and merge. `inputs` are
  relative paths inside `cwd`. The headless AI command (`continuity.json`) must be a node script in the packet folder (tests) or
  `claude` with only `-p`, `--permission-mode acceptEdits|dontAsk|manual|plan` (required; never auto or bypassPermissions), `--allowedTools` (required; Read, Edit, Write, Glob,
  Grep and Bash rules for git status/diff/log/show/add/commit, npm test, go test, sleep), `--model`, `--output-format`, `--verbose` and
  `--max-turns`; anything else (`--dangerously-skip-permissions`, `--add-dir`, `--settings`, `--mcp-config`, ...) is refused and the step
  waits for a person. The runner appends its own `--disallowedTools` (git push/merge/tag/rebase/reset/config, `git -C`, gh, npm publish,
  edits under `.claude/`, web tools; deny wins over any allow rule), `--setting-sources user` (the repository's project settings allow
  every Bash command, so project and local settings are not loaded) and `--strict-mcp-config`, then the session
  and the prompt as one argument; the session id is derived, never read from `progress.json`. The worker gets only a short list of
  environment variables (no GH_TOKEN or GITHUB_TOKEN), git with its credential helper cleared (`credential.helper` set empty through
  `GIT_CONFIG_*`: an HTTPS push has no credentials; `git credential fill` returns nothing, checked 20 Dec), and runs only in the top
  folder of a git worktree inside `ai.allowedRoots`. Residual: a worker that can edit files and run the tests can still run code it
  wrote; an SSH remote with an agent key would not be covered by the cleared helper (this repository's remote is HTTPS).
- **Repository-changing steps** (`mutates: true`: commit, merge, pull, release) are bound to the revision they produce. They run once:
  the steps before them are not reopened by their commit, they are never reopened themselves, and a failure or interruption escalates
  instead of running them again (a retry needs the owner's confirmation). One exception: the `promote` step of a release packet is looked
  up on GitHub and continued when that is safe (`lib/promote-recovery.mjs`, `docs/factory/DURABLE-DEVELOPMENT.md`).
- **Owner holds and stops:** completing a `needs: owner` step, resuming a stopped packet and re-arming a `mutates` step need the owner to
  type the packet id on an interactive console (stdin and stdout a TTY); a scheduled task, a pipe and the AI tools' default shells are
  refused. Residual: a speed bump, not a security boundary: a process that opens a pseudo-console can still answer, a direct library
  call can pass `ownerConfirmed`, and the same Windows user can edit or delete the files in the state folder.
- **Sleep and clock jumps:** a live supervisor whose heartbeat looks old is not killed on sight; the heartbeat has to stay unchanged for
  two of its intervals across passes first (a dead supervisor pid is acted on at once). Escalation reasons name the step, not a command line.
- **Who advances it:** the supervisor of a finished job (at once), `packet.mjs advance` from the task `Unravis-FactoryPulse` (every
  minute: a dead worker is seen through its pid and its step starts again in the same pass), and `watchdog.mjs --act` (every ten minutes,
  with escalation rows `packet-*`, `job-interrupted` and `dependency-down` in `escalation.json`; a `job-interrupted` row names the job
  folder, not its command line). A dry run writes nothing and runs no step or CI check; it reads git (`rev-parse`, `diff`) to bind evidence.
- **Refused:** a result from another revision or other inputs (an attempt; rerun), a done step whose inputs changed while the packet
  is in progress (reopened, at most 3 times, then escalated), completing a step before an earlier one, a second completion, a completion
  without a note or for another revision, a job id used twice. A completed packet is final: nothing in it runs again.
- **Usage limits and sign-in** are read only from an AI step's output; a test that prints 401 or 429 is an ordinary failure.
- **AI:** an `ai` step writes `request-<step>.md` with the resume prompt and waits (`packet-waiting-ai`). Only if the owner writes
  `<state>/continuity.json` `{ "ai": { "command": [...] } }` is that command started, once per step. A usage-limit or sign-in failure is an
  external blocker: it waits for the reset (no attempt used, at most 6 waits). A resumable worker that vanished is continued only when the cause is known
  not to be a person (the watchdog stopped it as hung, it never started, or the PC restarted after it started); a kill by hand looks
  like a crash, so that is resumed (or, for a retried AI step, run again) only with `ai.resumeOnInterruption: true`. A step whose
  packet the owner stopped while it ran (`packet.mjs stop` marks it at once) is never continued or retried by itself, however its
  job ended (`packet.mjs retry`). Residual: machine steps keep their bounded retry after an unexplained stop, and a worker killed by
  hand without a packet stop, while its supervisor lives on, is recorded as an ordinary failure (retried only up to `maxAttempts`, 1 for AI).
- **Dependencies** (`--deps docker,homestretch-agent,homestretch-app,factory-dashboard`, `lib/deps.mjs`): Docker and the Home Stretch agent
  are restarted through `Homestretch-AutoRedeploy` (one start per run, 3 tries per episode, then the reason). When that task is disabled or
  missing, the watchdog runs the installed `auto-redeploy.ps1` itself and leaves the task's setting alone. The Factory dashboard is
  restarted through `Unravis-FactoryDashboard` (`Start-Dashboard.ps1 -Install`) and must answer `/api/version`, so an older process left on
  the port counts as down; the Home Stretch app is reported only. Every packet step that starts a command or AI worker also
  waits for `storage-capacity`, without using attempts, while a fresh storage state says heavy work is not admitted. A step's `requires` holds it, without using attempts, while a dependency is down.

Tests: `node tools/factory/watchdog/test-continuity.mjs` (real processes in temp folders; on Windows a real Job Object is closed).

## When GitHub loses a job in its checkout (BL-1652)

A GitHub runner sometimes hangs in "Check out the code" until the time limit, so nothing of ours ran and the pull request looks red.
`lost-jobs.mjs` looks at stopped merge-when-green entries on each acting pass. When every failure is such a job (only `fast-build` and
`go-cover` may have failed with it, because they wait for the others), it restarts the failed jobs once and puts the entry back to waiting.
A real failure, a run a person cancelled, a second loss, a moved or closed pull request, or an owner stop is left alone.

## Hourly report

The task's last step runs `conduct/hourly-report.mjs --write` from the runtime worktree. It writes one report per UAE hour (UTC+4)
to `%LOCALAPPDATA%\Unravis\factory\board\reports\` (`latest.md` is the newest). Read it with `node tools/factory/factory.mjs report`
or at `/report` on a running factory board. It opens with "Right now" (`conduct/headline.mjs`): a broken develop first, then the one thing
that holds delivery back most, picked in a fixed order: develop, a stopped release, this PC's load, failing local checks, local checks
waiting for each other, checks waiting for a hosted machine, red pull requests. The owner gets one Windows notification when that
bottleneck changes; a stopped release and a red pull request are left to the watchdog's own alerts. A source that cannot be read is
listed as unknown, never as fine.

## Verification

```powershell
node tools/factory/watchdog/test-watchdog.mjs
```

The offline suite uses a temporary fixture directory and an injected remote hub reader (no network).
On Windows, run `node tools/factory/watchdog/test-watchdog-real.mjs` manually
to exercise Task Scheduler recovery and process creation times. The manual
test temporarily registers `Unravis-FactoryWatchdog-Test`.

## When the disk cleanup stops (BL-1380)

The storage guard (`tools/maint/StorageGuard.ps1`, task `Unravis-StorageGuard`, every 5 minutes) writes `maint/storage-state.json` at each run. Every
watchdog pass reads that file (`lib/storage-watch.mjs`). The watchdog never deletes anything itself.

- Class `cleanup-stopped`: the file is older than 20 minutes, gone, unreadable, or the last cleanup failed. The watchdog starts the task, at most three
  times (5, 15 and 45 minutes apart). It tells the owner only when the third start did not help either.
- Also when readings go on but no cleanup finished for 150 minutes (each one was cut off).
- Only a newer file from a real run closes the problem, and a failing cleanup only by a good one or two in a row that did not fail. A start that
  "worked" proves nothing.
- Class `cleanup-ineffective`: a drive is critical and six cleanups in a row freed too little. Nothing is started; the owner is told at once, because
  what is left is protected or unknown. It stays one problem until a cleanup succeeds or no drive is under pressure.
- Time the PC slept or was off does not count, and it closes nothing. No file yet means not installed, which is not a problem.

- Class `cleanup-outdated` (BL-1650): an installed cleanup file is missing, or is an earlier version of the runtime's (develop), in two passes in a row. The watchdog runs
  `Housekeeping.ps1 -Install` from the runtime, with the same three starts. It does not when one of the two tasks is switched off, because the
  installer would switch it on. An install that fails before the last step leaves the old copy as it was; one that stops halfway through the last step is finished by the next check. Output: `logs/cleanup-install.log`.
- Class `cleanup-changed`: an installed file is not in the runtime's history (changed by hand, or newer). It is never replaced; the log says so.

Memory: `storage-watch.json` in the state folder. A dry run does not write it.
