# Supervisor capabilities (BL-1212, 19 Dec 2026)

What the installed Claude Code offers for keeping work alive on this PC, checked with read-only commands, and what the factory
runner does instead where a mechanism does not fit. Nothing here started a model call, a `--cloud` session, a respawn or a stop.

## Claude Code on this PC

| Command (run 19 Dec, 11:2x UAE) | Exact result |
| --- | --- |
| `claude --version` | `2.1.292 (Claude Code)` |
| `claude agents --json --all` | exit 0; a JSON array of 4 entries, all `"kind": "interactive"` (pid, cwd, startedAt, sessionId, name, status). One is the desktop thread "Execute Unravis factory backlog" (`13b56707-...`, `busy`). No background sessions. |
| `claude daemon status` | exit 1: `not running`; `bg workers: 0 in roster.json (control unreachable)`; `roster.json: absent` |
| `claude respawn --help` | `Usage: claude respawn <id>\|--all` - "Restart a background session (or all of them) so it picks up the current Claude binary." |
| `claude --help` | has `-p/--print`, `-r/--resume [id]`, `-c/--continue`, `--fork-session`, `--session-id`, `--bg/--background` ("With --resume <session-id>, continues that session in the background under the same ID, or starts a copy and says so when the session is already running"), `--cloud`, `--remote-control [name]`, `--from-pr`, `--max-budget-usd` (print only), and commands `agents`, `attach`, `logs`, `stop`, `rm`, `respawn` |

How the desktop app's threads relate: each desktop Code session is a `claude` process with `"entrypoint": "claude-desktop"` in
`~/.claude/sessions/<pid>.json`. The app's own record (`%LOCALAPPDATA%\Claude-Data\...\local_<id>.json`) maps it to the CLI session
(`cliSessionId`) and, for a Projects thread, carries `remoteControlSpawn` (`ccrSessionId`, `projectThreadChild`). `claude agents --json`
lists these as `interactive`.

## Which mechanism works for what

| Mechanism | Desktop Code sessions / Projects threads | Independently started CLI workers | Used by the runner |
| --- | --- | --- | --- |
| `claude agents --json` (list, status) | Yes: lists them read-only (proven above) | Yes | Not needed: the watchdog already reads the same registry files and checks pid + start time |
| `claude respawn` | No: only background (`--bg`) sessions; there are none and the daemon is not running (proven above) | Yes, for `--bg` workers | No |
| `claude --resume <id>` / `--continue` | Not proven. It would run the conversation in a new CLI process outside the app, so the app's thread would not show it, and two processes could write one transcript. Not tried on a real thread (rule: never restart a real session) | Yes, it is the CLI's own resume | No |
| `claude --bg --resume <id>` | Not proven, same reason; help says it starts a copy when the session is still running | Yes | No |
| `claude -p --session-id <id>` then `-p --resume <id>` | n/a | Yes, proven 20 Dec on 2.1.292: resume continues the conversation headless; a second `--session-id` with the same id is refused ("already in use") | Yes, for `resume: true` AI steps (see `DURABLE-DEVELOPMENT.md`) |
| `claude -p` (programmatic) | n/a: it is a new session | Yes. Spends plan usage (or money with an API key) | Only as the optional headless AI command, **off by default** (`continuity.json` `{ "ai": { "command": [...] } }`, never written by the runner) |
| `--cloud`, `ultrareview` | n/a | Starts a cloud session (cost) | Never |
| `--remote-control` | Starts a new interactive session reachable from claude.ai; existing threads already use it (the app's record shows `remoteControlSpawn`) | n/a | No: it starts a new session, it does not revive a stopped one |
| Usage-limit reset continuation | The app's own behaviour; not scriptable from outside | `-p` exits with the limit message | The runner classifies the limit text and waits for the reset (tested) |

Conclusion: no supported, scriptable way exists on this version to revive a desktop/Projects thread without risking a duplicate
writer or a surprise cost. So the factory does not try. Work is kept outside the AI session instead:

1. **Long commands run as durable jobs** (`tools/factory/watchdog/job.mjs run`): a supervisor created through WMI (`Win32_Process.Create`,
   parent `WmiPrvSE`) outside the starter's process tree and Job Object. Proven: when the starter's Job Object is closed, a plain child
   and even a Node `detached` child die (mutation runs), the WMI supervisor survives and writes `done.json`.
2. **Remaining steps live in a work packet** (`packet.mjs add`), advanced by the runner, not by an AI. A finished job advances its own
   packet at once (completion event); the one-minute pulse and the ten-minute watchdog reconcile anything missed.
3. **When judgment is needed**, the step writes `request-<step>.md` with the exact resume prompt and shows as `packet-waiting-ai` in
   `escalation.json` (so in the conductor's actions). Any eligible worker (a desktop thread, a person) picks it up and finishes it with
   `packet.mjs complete <id> <step> --note "..."`. A configured headless command is started once only if the owner configured one.
4. **The owner's stop is respected**: a `stop` file in the packet folder (`packet.mjs stop <id>`) means nothing is started, retried or
   restarted; a step with `needs: owner` stays held until `complete`. The runner never starts, stops or resumes an AI session.

## Hand-over, events and refused transitions

- CI and Home Stretch waits are `poll` steps: no worker waits on them. Each pass (event or pulse) checks the real state once
  (`gh pr checks <n>`: exit 0 green, 8 pending, else failed) and moves on; a missed event is reconciled by that check.
- Native auto-merge is off for `abhinavjp/unravis` (`allow_auto_merge: false`, read 19 Dec; not changed). A merge step therefore runs
  `gh pr merge <n> --merge` after the green poll; branch protection still requires `fast-build`.
- Refused at the moment they are attempted (tested): completing a step before an earlier one, a second completion, a completion
  without a note, a completion for another revision, a result from another revision or other inputs (counted as an attempt, run
  again), and reuse of a job id. Inputs that keep changing are bounded (a step's own: its attempts; an earlier step's: 3 reopens), then
  escalated. A completed packet is final: a later commit never runs its merge or release step again.
- Owner holds and stops need the owner: completing a `needs: owner` step, resuming a stopped packet and re-arming a `mutates` step
  require typing the packet id on an interactive console; a non-interactive process (scheduled task, AI tool shell, pipe) is refused.
  Residual: this is a speed bump, not a security boundary (a pseudo-console can answer, a direct library call can pass
  `ownerConfirmed`, the same Windows user can edit the state files).
- Repository-changing steps (`mutates: true`) are bound to the revision they produce and never run twice by themselves.
- Commands are allow-listed (node with a script inside the packet folder, git and gh subcommands from a short list with no option that
  runs another program; `claude` only for the configured AI command); no
  shell, no inline code. A dry run executes nothing. A late heartbeat on a live supervisor (sleep, clock jump) is confirmed across two
  heartbeat intervals before anything is killed.

## Measured (19 Dec, this PC)

| What | Number | How |
| --- | --- | --- |
| Next step after a job's `done.json` | 0.4 s (test), 0.08 s (real demo: gate done 07:37:03.316, report started 07:37:03.397) | completion event in the supervisor |
| Dead worker detected and its step restarted | 0.5 to 0.7 s after the kill when a pass runs (test and real demo) | pid check in the pass |
| Worst case without a pass running, dead worker | up to 60 s to detection, restart in the same pass | `Unravis-FactoryPulse` every minute (registered by `-Install`, not installed yet) |
| Worst case, frozen but live worker (or a PC that slept) | about 3 minutes: stale after 60 s, confirmed by a later pulse once the heartbeat has stayed unchanged for 20 s, so this case misses the 2-minute resume target | heartbeat confirmation (review fix 3) |
| Pulse cost, no packets | about 30 to 46 ms CPU, 64 MiB peak, under 0.2 s | `packet.mjs advance` (node start included) |
| Pulse cost, 3 packets | about 60 to 93 ms CPU, 65 MiB peak, 0.14 to 0.6 s | same |
| Pulse with the task launcher | 0.19 to 0.22 s wall; launcher 47 to 94 ms CPU plus the pass above; `wscript.exe` not measured | `run-task.mjs --log-dir <scratch> -- node packet.mjs advance`, 3 runs |
| Pulse cost per day | roughly 3 to 4 min of one core per day (1440 runs x about 150 ms) | arithmetic |
| Full watchdog pass with 4 dependency probes | 2.45 s, 87 MB peak | real run, `--deps` all four |

Not measured: before/after throughput, CI duration and AI usage over real work (needs the tasks installed and a few days of packets).

Installing: `Unravis-FactoryPulse` is a new scheduled task. It and the watchdog's `--deps` take effect only when the owner re-runs
`tools/factory/watchdog/Install-Watchdog.ps1 -Install` (not run here). The watchdog's coverage check will list the pulse task as
`unwatched` (like `Unravis-DiskSweep`). Tests: `test-continuity.mjs` passes on Windows (19/19) and in a Linux `node:22.23.5` container
(19/19; the Job Object case is Windows only, Linux kills the starter's process group).
