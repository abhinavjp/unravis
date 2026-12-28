# Durable development workers (BL-1228, 20 Dec 2026)

Development work must not depend on a Claude session surviving. This note records who does what today (read from code and the
running state on 20 Dec), what was moved into the Factory runner, and the proof.

## Audit: who does what (20 Dec, before this change)

| Duty | Project coordinator | Delivery thread (desktop session) | Factory (scheduled pulse, watchdog, conductor) |
| --- | --- | --- | --- |
| Intent, priorities, owner decisions | Yes | Receives them | `queue.mjs` orders backlog (read-only) |
| Choosing the next item, sequencing | Partly (which thread does what) | **Yes, in its own context** | Planner emits `claude` actions as requests only (`conduct/planner.mjs`); never starts work |
| Running development (AI) work | Spawns threads | **Yes**, itself or through subagents | Never: `needs: ai` steps only wrote `request-<step>.md`; headless AI off |
| Claims, checkpoints, retries of dev work | - | **Held in the session** (lost when it ends) | None for AI steps (an interrupted AI step escalated: `maxAttempts` 1) |
| Long commands, CI waits, merge, promote, release | - | Starts them, sometimes waits in-session | Durable jobs and packets (`job.mjs`, `packet.mjs`); live state on 20 Dec: 0 packets, 2 jobs (`promote-rc96`, `release-rc96`) |
| Liveness, escalation, reports | Reads them | Reads them | Watchdog (10 min), pulse (1 min), hourly report |

Overlaps found: (1) **sequencing** is done three times (coordinator, delivery thread's own list, Factory queue/planner), and only the
thread's copy is acted on; (2) **recovery of development work** exists only as the delivery session itself, so a session that ends
loses the claim and the progress; (3) **CI waiting** is sometimes done in-session although packet `poll` steps exist.

Division after this change: the coordinator owns intent; the delivery thread (or coordinator) **writes packets** for well-specified
work; Factory owns the claim, the run, interruption recovery, AI slot allocation (product first) and evidence; the worker (a headless
Claude session) keeps full autonomy inside its step. No new layer: the existing packet runner gained one step mode.

## What changed (smallest step)

- A packet step may be `needs: ai, resume: true`. Its **claim** is the job id plus a session id derived from packet and step
  (`stepSessionId`), recorded in `progress.json` before the launch. The first run passes `--session-id <id>`; when the session's
  transcript exists (`~/.claude/projects/<cwd with non-alphanumerics as ->/<id>.jsonl`, checked on 2.1.292) every later run passes
  `--resume <id>` with a "you were interrupted, keep what is done" prompt. The transcript is the checkpoint.
- An **interrupted** resumable step (supervisor gone, frozen heartbeat confirmed, or killed) is resumed in the same pass without
  using an attempt, at most `MAX_RESUMES` (2) times, then escalated. It is not resumed while the old worker process could not be
  stopped (one writer per session). Its evidence is bound to the revision it produced (it edits the tree), like `mutates`.
- **Allocation:** packets carry `lane: product | enablement` (default product); product packets are advanced first and claim AI slots
  first; `continuity.json` `ai.maxConcurrent` (default 1) caps headless AI workers across packets. The slot is claimed under one
  lock shared by every pass (pulse, watchdog, completion events) and recounted from the progress files, so two concurrent passes
  cannot both take the last slot (tested).
- Claude's `stream-json` output carries a `rate_limit_event` on every run; only plain lines and the final `result` line are read for
  usage-limit and sign-in failures, so an ordinary failed worker is not parked for an hour as "limited" (found in the proof logs).
- `packet.mjs retry` on an escalated resumable step also gives it its resumes back; it still continues the same session.
- **State for the dashboard:** every acting pass writes `<state>/workers.json` (also `packet.mjs workers --json`): per packet its lane,
  current step, actor (`ai-worker` = headless Claude, `runner` = unattended machine step, `owner`, `person-or-thread`), status, claim,
  session, attempts, resumes, and each interruption with the job that resumed it; plus AI slot use and counts.
- `packet.mjs pulse --every <s> --for-minutes <m> [--until-complete]`: a short-lived pass loop, run as a durable job, for proofs or
  while the scheduled pulse is not on the new code.

**Review hardening (20 Dec, still off by default):** `continuity.json` `ai` now needs `allowedRoots` (absolute; the worker folder
must be the top of a git worktree inside one) and a `claude` command from a fixed option list with an explicit `--permission-mode`
(acceptEdits, dontAsk, manual or plan) and `--allowedTools` from a fixed list; the runner appends a deny list (push, merge, tag, gh, release),
`--setting-sources user` and `--strict-mcp-config`, derives the session id and passes the prompt last, so packet text cannot add options. AI workers get a minimal
environment and no git credential helper. An interruption with no detectable cause (supervisor gone, PC not restarted: a crash or a kill by hand) is escalated
unless `ai.resumeOnInterruption: true`; a hung worker stopped by the watchdog or a restart is still resumed; a job running when the
owner stopped its packet (marked by `packet.mjs stop` at once) is never resumed or retried by itself. Machine steps keep their
bounded retry (residual). Example: `{ "ai": { "command": ["claude", "-p", "--permission-mode",
"acceptEdits", "--allowedTools", "Read Edit Bash(sleep:*)"], "allowedRoots": ["D:\\Projects\\api-audit-explorer\\.claude\\worktrees"] } }`.
Tests: `test-resume.mjs` "finding 1-4" (each failed against the previous code).

Unchanged: the headless AI command is off unless `continuity.json` in the state dir names one (never written by the runner); the live
state dir has none. No credentials are read or logged; the proof ran on the owner's subscription login (`ANTHROPIC_API_KEY` unset
for the user and machine, checked by presence only), model haiku, `--permission-mode acceptEdits`, tools `Read Edit Bash(sleep:*)`.

## Proof (20 Dec, this PC, scratch state dir and scratch branch; nothing registered)

Packet `durable-proof-2` (lane enablement): `edit` (ai, resume: fix two typos with a 30 s sleep between) -> `check` (node script)
-> `commit` (git, mutates), in a scratch worktree on branch `claude/durable-proof-scratch`. Runner: job `proof-runner-2`
(`packet.mjs pulse`, started 21:38:04.8Z through `job.mjs run`). Evidence: `docs/factory/evidence/durable-proof-2026-12-20/`.

| Time (UTC, 19 Dec = 20 Dec UAE) | Event |
| --- | --- |
| 21:38:04.983 | runner starts `durable-proof-2.edit.1`, opens session `90698673-abf7-4165-a37c-5dd1c0b118b4` |
| 21:38:12.637 | controlled interruption: supervisor 26544 and worker 20576 killed (`taskkill /T`) after the transcript existed and the first typo was fixed, before the second |
| 21:38:15.521 | runner finds supervisor gone, writes `done.json` `killed` for `.1`, records the interruption |
| 21:38:16.408 | runner starts `durable-proof-2.edit.2` with `--resume 90698673-...` (3.8 s after the kill, no person) |
| 21:39:05.606 | `.2` passes; its tool calls do not repeat the first fix (only the second Edit) |
| 21:39:07.3 / 21:39:08.7 | `check.1` and `commit.1` pass by completion event; packet complete |

Result: one commit (`86ef1c66f`) changing exactly the two typo lines; jobs `.1` (killed) and `.2` (passed) both kept, the same session
in both logs, `attempts` 1, `resumes` 1, `workers.json` shows the recovery `edit.1 -> edit.2`. Baseline without interruption
(`durable-proof`, same steps with a 60 s sleep): edit 75 s, then check and commit within 2.3 s, commit `5f48a88cb`.

Tests: `tools/factory/watchdog/test-resume.mjs` (stable session id and transcript path; validation; a real killed worker resumed with
`--resume`, attempt not used, both runs' evidence kept, no third run; resumes bounded then escalated; one AI slot taken by the product
packet before the enablement one; the slot under two concurrent passes; the stream-json limit filter; re-arm), 8/8 on Windows and in
a Linux `node:22.23.5` container. `test-continuity.mjs` still passes (27/27).

## Failure taxonomy and refusal recovery (rc.98, 21 Dec 2026)

rc.98 stopped because `promote` ended with exit 7. The step is `mutates: true`, and a mutating step that does not end cleanly is never run again by
the factory (what it changed is unknown), so the packet waited for a person, the slot reported it every 2 hours, and the frozen tree lacked the fix
anyway. Nothing had actually been changed: exit 7 is raised before the script touches GitHub. The classes, and what the software now does:

| Class | Examples | What the factory does | Who decides |
|---|---|---|---|
| Transient | a non-mutating step failed, a dependency is down, a usage limit | retry with backoff up to `maxAttempts`, wait for the dependency or the reset; then escalate | nobody until the bound |
| Recoverable by supersede | a declared pre-change refusal (`refusalExitCodes`, today only promote exit 7) | mark the packet **superseded** (audit line: by factory, reason, output tail, old sha); the scheduler freezes a fresh packet at the newest green commit; at most `supersede.maxConsecutive` (3) in a row for the same refusal, then escalate once | nobody for the first two; a person at the bound |
| Recoverable by looking it up (BL-1302) | the `promote` step of a release packet ended in any other way: a red check that is green now, a timeout, a kill, a crash, a restart of the PC | read GitHub, then continue the step, wait, supersede or ask a person (next section) | nobody, up to the limits below |
| Approval-dependent | an owner step, a hold, an owner stop, re-running a mutating step after an unknown end | wait; never bypassed. `retry` of a mutating step and `resume` of a stopped packet need the owner's confirmation on an interactive console | the owner |
| Permanent / unknown | timeout, kill, crash or any other exit of any other mutating step; a refusal past the bound | escalated, one report (repeats are counted, not repeated), never re-run by itself | a person |

### A stopped promote continues by itself (BL-1302, owner's order of 23 Dec 2026)

rc.100 stopped because one CI job timed out. The job passed on its second run, and the release still waited for a command on the owner's
console. The end state of a promote is not unknown: GitHub shows it. `tools/release/promote-state.mjs` reads it (it changes nothing) and
`tools/factory/watchdog/lib/promote-recovery.mjs` decides, only for the exact `promote` command of an rc packet made by `rc-cadence.mjs`:

| GitHub shows | What the factory does |
|---|---|
| the frozen commit is in master | runs the step again; it ends at once without merging, and the release goes on (at most 6 times) |
| not merged, nothing red, nothing running | runs the step again (at most 3 times); `Promote-Develop.ps1` makes all its own checks again and merges only the exact commit |
| checks, a merge or the release lock still running | waits and looks again every 5 minutes; after a day it supersedes, or asks a person when the pull request is already merged |
| the build is red, a merge conflict, or not merged a day after the freeze | supersedes the packet; the scheduler freezes the newest green commit (same bound of 3 in a row) |
| GitHub cannot be read | waits; a person after a day |

A person is still asked when: someone else changed the promotion (closed the pull request, or the release tag exists without the merge), a
limit is reached, or GitHub was unreadable for a day. A hold, a stop file, an owner stop and `rc-auto.json` off are checked before and after the look at
GitHub and always win. A supervisor or a child that may still be alive is waited for. No gate changed: the same script, the
same required checks, the same exact-commit merge. The by-hand `retry` still needs the owner's console, and no automation calls it.

The rules that keep the supersede safe: the code list is declared by the step and guaranteed by the command it runs (for promote, by the REFUSAL CONTRACT in
`Promote-Develop.ps1` and a test that reads the script); only `status: failed` with a declared code counts (not `timeout` or `killed`); a step the
owner stopped is never superseded; the output tail is fixed-length plain text kept as data; a superseded packet is final (no step runs again);
other packets are not blocked by it. A new refusal code needs a new line in the contract and the test, not just in the packet.
Tests: `node --test tools/factory/watchdog/test-refusal.mjs tools/release/test-rc-cadence.mjs`.

## Merging a reviewed pull request with no session open

`node tools/factory/watchdog/merge-when-green.mjs register --pr <n> --head <full sha> --reviewed-by "<who>" --review "<verdict and where it is>"`

Register right after the review, then end the turn. The packet has two steps, run by the one-minute pulse task:

1. `green` (reads only): waits up to 12 hours for the GitHub Actions check `fast-build` on that exact commit. `local/fast-build` does not count.
   GitHub being down is a wait. A red check, a new commit, a conflict, a draft, requested changes, a fork or a base other than `develop` stops
   and escalates (after one more look 5 minutes later).
2. `merge` (`mutates`): reads everything again, then `gh pr merge --merge --match-head-commit <sha>`. A lost answer is settled by reading the
   pull request, so a merge that landed is not sent twice. It never uses `--admin` or `--auto`.
   While the storage guard says a drive is nearly full, AI steps and commands wait. Steps that only poll, such as `green`, do not, and this
   one does not either: it asks GitHub to merge and writes only its log here. The exception is for this exact command, pull request and commit; `requires: ["storage-capacity"]` still holds it.

What it does not do: it does not decide what may merge, and it does not use or change the Level 3 merge engine (`tools/factory/merge/`,
`autonomy.json`). Whoever registers has reviewed that commit and has the authority to merge it. A new commit needs a new review and a new
registration. The packet runs its own copy of the script, so a queued merge does not change when `develop` does. If the merge process itself is
killed, the step waits for a person, like every `mutates` step. The PC must be on with the owner signed in to Windows (the pulse task uses an
interactive logon). Tests: `node --test tools/factory/watchdog/test-merge-when-green.mjs`.

## Not done / not proven

- Live use: the scheduled `Unravis-FactoryPulse` runs the runtime checkout, which gets this code only after merge and sync; the live
  state dir has no `continuity.json`, so headless development workers stay off until the owner (or coordinator under the blanket
  approval) writes one. Nothing writes development packets automatically yet; the coordinator or delivery thread runs `packet.mjs add`.
- Reassignment to a different worker kind (a desktop thread taking over a headless session) is not built; a resumed step always
  continues the same headless session. Desktop or Projects threads are still not revivable by script (see SUPERVISOR-CAPABILITIES).
- A worker killed before Claude wrote its transcript restarts with `--session-id` (no checkpoint to resume); only covered by logic.
- Throughput and AI usage per verified item before and after are not measured.
