# Factory

Run with Node 22 as `node tools/factory/factory.mjs <command>`. The root comes
from `--root <dir>`, then `FACTORY_ROOT`, then the nearest ancestor with a
`.forge` directory. Item names use lowercase ASCII letters, digits, and
hyphens, starting with a letter or digit.

## Work items

```text
init <item> --title "<text>"
status [<item>]
gate <item> <name> <pass|fail|uncertain|skipped|error> [--evidence <ref>]... [--rev <sha>] [--note "<text>"]
advance <item>
skip <item> <stage> --reason "<text>"
invalidate <item> --from <stage> --reason "<text>"
handoff <item> --summary "<text>" --next "<text>"
block <item> "<text>"
unblock <item> <B-id>
validate [<item>]
```

Work-item commands accept `--json`. Status without an item lists stage and
counts for each item. Status with an item and `--json` prints its full state.

`.forge/<item>/state.json` stores the item, title, current stage, per-stage
status and gates, handoff, blockers, decisions, and history. The stage order
and required gates are in `stages.json`. Advance requires the latest record
for each required gate to pass with at least one nonblank evidence reference,
and all blockers to be resolved. A current optional stage can be skipped to
activate the next stage. Invalidation reopens a stage whose predecessors are
complete and archives removed gate records in the history detail string as
JSON with `reason` and `stages` keys.

## Starting work

```text
start <item> --title "<text>" [--pr N] [--branch name] [--thread id] [--bl BL-1,BL-2] [--stage implement]
link <item> [--pr N] [--branch name] [--thread id] [--bl BL-1,BL-2]
next <item> [--json]
```

`start` is `init` plus optional `links` (`pr`, `branch`, `thread`, sorted unique
`backlog` ids such as `BL-123`); state without `links` stays valid. With
`--stage implement` (light work) discover, spec and plan get status `skipped`,
prototype and clarify `not-needed`, and implement is active. A skipped stage is
not a pass: `status` lists it and history records it. `link` overwrites
pr/branch/thread and adds backlog ids. `next` prints the active stage's unmet
gates, the command to record each, and the `advance` command.

## Reservations for another executor

```text
factory reserve list
factory reserve add --executor E --package P --bl BL-1,BL-2 [--days 14]
factory reserve release --package P [--bl BL-1] --reason "why"
```

`docs/factory/reservations.json` holds backlog ids kept for an executor outside this factory. Reserved is not claimed: a claim is
a work item with a branch and a pull request. `queue` never offers a reserved id, and `start` and `link` refuse it unless
`--executor` matches. A lease that passes `expiresAt` is flagged, not freed. If the executor is gone: close or take over its open
pull requests, then `release` with a reason. Workers read `develop`, so a change applies once it is merged.

## Claims: who is building what on this PC

```text
factory claim list [--json]
factory claim add --bl BL-1,BL-2 [--branch B] [--thread T] [--pr N]
factory claim release --bl BL-1 --reason "why"
```

`start`, `link` and the gate's `auto-start` claim the linked backlog ids in the git folder that every worktree shares
(`<git-common-dir>/factory/claims/`), so other threads see them at once, before any merge. Another branch is refused, and
`queue` stops offering the id. `auto-start` runs on every push and claims the ids in the branch name and those
a commit subject opens with or closes with in brackets (`BL-1: ...`, `... (BL-1)`, `... (BL-1, review R-2)`); an id a commit only mentions is not claimed, and the push says so. It
does so also when the work item already exists, so a claim that was missed once is made by the next push. An id released from this
branch is not claimed again by a push: use `claim add` for that. A branch that changes
only `docs/`, `.forge/` or `.md` files claims nothing.

**When a claim ends:** when the item is ticked in `docs/BACKLOG.md` on `origin/develop`, or with `claim release`. Nothing else ends
it. A merge does not, because an item often takes several pull requests. A claim made on an item that was already ticked ends only
with `release`. Whether an item is ticked is read from `origin/develop` as last fetched here: unticking it there makes an old claim
hold again, and a claim made before the fetch that brings the tick ends with that fetch. `claim list` marks a claim `stale` after 3 days without a commit, and says when its branch is not found on this PC;
both still hold, because git cannot tell whether a missing branch had unmerged work. Release it if the work was given up.

**Who owns a claim:** the branch, not the folder and not the thread. `link --branch` moves the item's claims to the new branch and
says so; it refuses while the old branch is checked out in another worktree, and names a linked id that stays unclaimed. `link --bl` refuses when the folder is on another branch
than the item's, unless `--branch` names the owner. `link --pr` adds the number for information. With no branch checked out, the folder owns the claim.

Every write takes a short lock file (`.lock`) in that folder and waits up to 10 seconds for it. A lock whose process on this PC has
ended is removed by the next writer. Any other lock stays, and the error names the file to delete. When claims cannot be checked,
`start` and `link` refuse; `auto-start` warns and the gate goes on.

A replenish worker (`conduct/replenish.mjs`) reads claims but does not yet make one: close this before replenishment is turned on.

The store is local. Work in the cloud claims with an early pushed branch or draft pull request that names the BL id; whoever
coordinates it records it here with `claim add --branch`.

## Delegation ledger

```text
ledger add --json '<object>'
ledger add --file <path>
ledger validate
ledger report [--json]
```

`docs/factory/ledger.jsonl` stores one entry per LF-terminated line. Each
entry has a unique ID, UTC timestamp, task and harness details, outcome, and
measurements. Every key is required. Use `null` for unobserved values and
provide `costBasis` whenever `costUsd` is observed. Reports group entries by
harness, model, effort, and task type, and include the observed row counts.
Token fields are `tokensIn`, `tokensOut`, `tokensCached`, and `tokensTotal`;
use `tokensTotal` when a harness reports only a total. Per-accepted-task tokens
use `tokensTotal`, else `tokensIn + tokensOut`, plus `claudeVerifyTokens`.
For an empty ledger, report prints `no entries` or `[]` in JSON mode.

The two schema files document the state and ledger entry shapes.

## Automatic (no human step)

The conductor records verified merges into `develop` in the local `%LOCALAPPDATA%\Unravis\factory\closed.json` overlay. The planner, observer, queue, sweep status and board treat those items as done without changing their `.forge` state files.

```text
node tools/factory/auto-start.mjs [--base REF] [--branch NAME] [--pr N] [--commit] [--dry-run]
node tools/factory/sync.mjs [<item>] [--prepush pass|fail] [--completeness] [--fidelity] [--ci] [--commit]
node tools/factory/queue.mjs [--json] [--limit N]
node tools/factory/sweep/sweep.mjs [--root REPO] [--git-ref origin/develop] [--force] [--dry-run] [--json]
```

All four also run as `factory auto-start|sync|queue|sweep ...`.

- `auto-start`: a branch that changes product code and has no linked work item gets one at stage implement (title from the first commit, BL ids from the branch and commit messages when they exist in `docs/BACKLOG.md`). `--commit` commits only `.forge/<item>/state.json`. `tools/ci/prepush.sh` runs it before the routing check, so the check passes with no human step.
- `sync`: records deterministic results as gates with evidence, never an AI: `--prepush` and `--completeness` (stage implement: `prepush`, `packets-verified`), `--fidelity` (stage prototype: `fidelity-gate`), `--ci` (stage merge: `ci-green`, from `gh api .../check-runs`). A gate is recorded only when the item is at the stage that requires it; otherwise it prints why and skips. `prepush.sh` calls it at the end. `ci-green` is recorded by running `factory sync <item> --ci` once the item is at the merge stage (GitHub Actions cannot commit gate records to a PR branch).
- `queue`: open work items (blocked first, then the stalest) and the ready backlog (not ticked, not deferred, dependencies ticked, "Planned now" first), plus items built and waiting for a live check.
- `sweep`: finds finished Runner Hub jobs (owner `claude-code`, remote and local hub) that are not in the ledger and appends them as outcome `unreviewed` to `%LOCALAPPDATA%\Unravis\factory\ledger-auto.jsonl` (never the repo ledger); `ledger-hub.mjs <job> --outcome ...` later adds the reviewed entry with the same job and wins. It also writes `%LOCALAPPDATA%\Unravis\factory\status.json` (items by stage, blocked, stale, ledger totals, usage and a limit flag that is true only when no claude lane has headroom). It reads work items and the ledger from `origin/develop` (fetched at most hourly), runs at below-normal priority, and skips itself while the scheduled task `Unravis rc slot` runs or a release script runs. `watchdog/Install-Watchdog.ps1 -Install` runs it in the existing watchdog task after the watchdog, every 10 minutes.

## Task logs

Unattended tasks (scheduled tasks, hooks) must never show a console window, so their output goes to log files instead. They run as `wscript.exe //B //Nologo hidden-launch.vbs node run-task.mjs --task <name> [--max-bytes N] [--timeout-sec N] -- <exe> <args...> [--then <exe> <args...>]...`. The wrapper spawns every step with `windowsHide: true` and piped stdio, runs `--then` steps one after another (all run even if one fails), and exits with the first step's exit code. A step that cannot start is logged with exit code 127; `--timeout-sec` kills a step's whole process tree (exit 124).

The sources live in `tools/factory/tasklog/` and are installed to `%LOCALAPPDATA%\Unravis\factory\tasklog\`. Logs go to `%LOCALAPPDATA%\Unravis\factory\logs\`:

- `<task>.log`: per run a `=== <start> task=<task> ===` header, each step's combined stdout and stderr after `--- step N: <command> ---`, and an `=== <end> exit=<code> durationMs=<ms> ===` footer. Rotated to `<task>.log.1` past 262144 bytes (one rotated file kept); output per run is capped at 1 MiB.
- `index.json`: machine-readable index (newest 50 runs per task: times, exit codes, steps, a ~400 character tail), written atomically.

Read them with `factory logs`:

```text
node tools/factory/factory.mjs logs [<task>] [--tail N] [--json] [--list] [--log-dir DIR]
```

With no task (or `--list`) it prints one line per task (name, last start, exit code, duration, run count); with a task it prints the last N log lines (default 40). `--json` prints the index or `{task, lines}`. It is read-only and exits 0 with `No factory task logs yet.` when nothing is logged. Run `factory logs --help` for usage and examples. Self-test: `node tools/factory/tasklog/test-tasklog.mjs`.

## Exit codes

- `0` Success.
- `1` State rule refused the operation, or a concurrent writer holds the lock.
- `2` Invalid arguments, invalid state or ledger data, or an I/O error.

Run the self-test with `node tools/factory/test-factory.mjs`.
