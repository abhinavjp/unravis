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

## Not done / not proven

- Live use: the scheduled `Unravis-FactoryPulse` runs the runtime checkout, which gets this code only after merge and sync; the live
  state dir has no `continuity.json`, so headless development workers stay off until the owner (or coordinator under the blanket
  approval) writes one. Nothing writes development packets automatically yet; the coordinator or delivery thread runs `packet.mjs add`.
- Reassignment to a different worker kind (a desktop thread taking over a headless session) is not built; a resumed step always
  continues the same headless session. Desktop or Projects threads are still not revivable by script (see SUPERVISOR-CAPABILITIES).
- A worker killed before Claude wrote its transcript restarts with `--session-id` (no checkpoint to resume); only covered by logic.
- Throughput and AI usage per verified item before and after are not measured.
