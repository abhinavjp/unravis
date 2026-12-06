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

## Exit codes

- `0` Success.
- `1` State rule refused the operation, or a concurrent writer holds the lock.
- `2` Invalid arguments, invalid state or ledger data, or an I/O error.

Run the self-test with `node tools/factory/test-factory.mjs`.
