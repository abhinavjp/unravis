# Collection expectations

`docs/blackbox/collection-expectations.json` is hand-written. It says, per class of collection, what must exist. `docs/blackbox/collection-matrix.json` is generated from the code registries (`go test ./internal/blackbox/matrix -run TestMatrixFile -update`) and says what does exist. `tools/ci/check-blackbox-expectations.mjs` compares the two, so a missing integration is found even when no code or test names it.

Owner rules (nachi, 15 Dec 2026): reuse by design, complete capabilities, a collection is not done until an investigator can use it.

## The nine stages

Every class answers all nine, never blank: collection, configuration, recording, storage, retrieval, visualization, investigation, diagnosis, recovery. An answer is `yes`, `not_applicable` or `withheld` (each needs a reason of 12+ characters), or `gap` with `"backlog": "BL-nnn"`, the item that closes it (it must exist in `docs/BACKLOG.md`). There is no free-text waiver.

Retrieval and visualization are proved by the door cells (rule X4). Collection, configuration, recording and storage are cross-checked against the matrix (rule X3).

## Rules

| Rule | Fails when |
|---|---|
| X1 | a matrix row belongs to no class (a new collection must say what it needs) |
| X2 | a class leaves a stage blank, a gap names no existing backlog item, an exception has no reason, or a door is neither expected nor listed in `notExpected` with a reason |
| X3 | a class says collection, configuration, recording or storage is `yes` and a row of the class shows otherwise |
| X4 | a door a class expects does not read a row, the row gives no `withheld` or `not_applicable` reason, and the cell is not a known gap. Named `collection:door` |

Known gaps live in `docs/blackbox/expectations-baseline.json`. The baseline only shrinks: a new gap fails, a closed gap is reported, and `--write-baseline` refuses to add one. Lower it with `node tools/ci/check-blackbox-expectations.mjs --full --write-baseline` when a gap closes.

## Running it

| Command | Used by |
|---|---|
| `node tools/ci/check-blackbox-expectations.mjs --base origin/develop` | `tools/ci/prepush-post/21-blackbox-expectations.sh`, the fast gate Parity step. Skips when no Blackbox, ops, MCP, Code Mode, coverage or Salt file, the matrix, the expectations or the baseline changed (the trigger globs come from `docs/blackbox/matrix-rules.json`) |
| `node tools/ci/check-blackbox-expectations.mjs --full [--ref <sha>]` | the release check, by hand |

Exit 0 = ok or skipped, 1 = a rule failed, 2 = could not run. It reads three small files and takes milliseconds, so there is no evidence to reuse: the cost is the matrix generator test, which the normal Go test gate already runs when its inputs change.

## Adding a collection

1. Register it in code. The generated matrix gets its row (`-update`).
2. Put its id in a class (or add a class) in the expectations file. State which doors it needs and how the nine stages stand.
3. A door that cannot read it is fixed, or the matrix row says `withheld` or `not_applicable` with a reason in the generator. Never edit the matrix by hand.

Self-test: `node --test tools/ci/test-check-blackbox-expectations.mjs` (in `tools/ci/tool-tests.txt`).
