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

## Exit codes

- `0` Success.
- `1` State rule refused the operation, or a concurrent writer holds the lock.
- `2` Invalid arguments, invalid state or ledger data, or an I/O error.

Run the self-test with `node tools/factory/test-factory.mjs`.
