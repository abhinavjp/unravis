# Collection-matrix check

`tools/ci/check-blackbox-matrix.mjs` keeps code from drifting away from `docs/blackbox/collection-matrix.json`.
It only **wraps** the matrix. The matrix and its generator belong to the audit thread (the PC session): this check never creates or edits
that file and has no generator. Until the matrix exists every rule is *inert but visible* (`pending`), so the check changes no current CI result.

Owner rules (nachi, 15 Dec 2026): reuse by design, complete capabilities, no SQL statement text to any external interface, export or log.

## Running it

| Command | Reads | Used by |
|---|---|---|
| `node tools/ci/check-blackbox-matrix.mjs --base <ref> --head <ref> --pr-body-file <f>` | the changed files only | `fast-gate.yml` Parity step |
| `node tools/ci/check-blackbox-matrix.mjs --base origin/develop --head HEAD` | the changed files; no PR body, so R3 and R5 stay `pending` | `tools/ci/prepush-post/20-blackbox-matrix.sh` |
| `node tools/ci/check-blackbox-matrix.mjs --full --ref <sha>` | the whole tree at the commit, through git | `tools/release/Promote-Develop.ps1` (fail closed) |
| `node tools/ci/check-blackbox-matrix.mjs --full` | the whole working tree | by hand |
| `node tools/ci/check-blackbox-matrix.mjs --seed-crosswalk` | the matrix and the inventory; writes the crosswalk (see R6) | by hand |

`--today YYYY-MM-DD` is for tests. `--config <path>` overrides `docs/blackbox/matrix-rules.json`. Exit 0 = ok, pending or skipped; 1 = a rule failed
(printed); 2 = could not run. Output is one line per rule (`R1..R6: ok | FAIL | pending (<why>) | skipped (no relevant change)`) and a final `coverage:` line.
Files are read once, through git when `--ref` is given (in diff mode, at `--head`). Nothing uses the network.

## The rules

| Rule | Fails when | Pending while |
|---|---|---|
| R1 no literal name lists | a file under `lintRoots` holds more literal lists than the baseline allows. A literal list = 3 or more DISTINCT matrix names, each a whole quoted string literal, inside 8 consecutive lines (windows do not overlap, so a long list counts a few times, not once per name) | the matrix does not exist, or `matrix-baseline.json` does not |
| R2 state words only in the state package | a file outside `state.allowPaths` (tests never count) holds a quoted literal that is exactly a `state.words` entry, more often than the baseline allows | `state.words` is empty (Phase 1 item 1 not landed), or no baseline |
| R3 matrix moves with the code | a changed file matches `triggers` and the matrix is not in the diff, unless the PR body has `Matrix: unchanged, <reason of 12+ chars>` | the matrix does not exist at the ref; before `2026-12-18` (`ENFORCE_FROM`) it only warns; with no PR body (pre-push) CI judges |
| R4 sentinel | `sentinel.file` is missing, lacks `func <sentinel.test>(`, or does not mention (case-insensitive) every `sentinel.writers` entry; or the matrix lists a `writers` name that `sentinel.writers` lacks | `sentinel.test` is null. Running the Go test itself is the normal Go test gate's job |
| R5 reuse map | a changed file matches `triggers` and the PR body has neither a `## Reuse map` section of 3 to 6 non-empty lines (HTML comments removed) nor one line `Reuse map: none, <reason of 12+ chars>` | before `reuseMapRequiredFrom` it only warns; with no PR body CI judges |
| R6 inventory crosswalk | the crosswalk and the two lists it joins disagree (details under "R6" below) | the crosswalk file (`crosswalk` in the config) or the matrix does not exist |

R3 and R5 only look at a diff (`--base`); with `--full` they are `skipped`. In diff mode a rule with nothing to judge is `skipped (no relevant change)`.

## What it reads from the matrix

Only two things; the rest of the schema is not assumed:
- `nameKeys` (config, default `collection`, `group`): every string value at one of those keys, anywhere in the JSON, is a collection name (R1).
- `writers` (optional): a key anywhere in the JSON whose value is a list of strings, a list of objects with a `name`, or an object keyed by name (R4).

## Config: `docs/blackbox/matrix-rules.json` (owned by this check)

`matrix` (path), `nameKeys`, `lintRoots` (folders), `lintExtensions`, `skipTests` (R1 skips test files: `_test.go`, `*.test.*`, `*.spec.*`, `test-*.mjs`, `testdata/`, `__tests__/`, `fixtures/`),
`allowFiles` (exact paths, globs or folders R1 ignores), `state.words`, `state.allowPaths` (R2 allowed paths), `triggers`, `sentinel.{test,file,writers}`,
`reuseMapRequiredFrom` (date R5 starts to fail), `baseline` (path). Globs use the dialect of `tools/ci/impact.mjs` (`**` crosses folders, `*` and `?` do not).
A trigger starting with `!` excludes: the list ends with `!**/*_test.go`, because a test change cannot move a collection.

## Arming the ratchets

R1 and R2 are ratchets: `docs/blackbox/matrix-baseline.json` is `{ "version": 1, "R1": { "<file>": <allowed count> }, "R2": { ... } }`.
A file over its allowance, or a new file with more than 0, fails. A missing baseline is `pending`, never FAIL. After the matrix and the state package land:

    node tools/ci/check-blackbox-matrix.mjs --full --write-baseline

and commit the file. It refuses (exit 2) while the matrix is absent. Lower a count by hand, or rewrite the baseline, when a file is cleaned up; the ratchet never raises itself.

## Escape lines (pull request body)

- `Matrix: unchanged, <reason of 12+ chars>`: a trigger file changed on purpose without a matrix row change.
- `Reuse map: none, <reason of 12+ chars>`: nothing to reuse in this change.
- Otherwise a `## Reuse map` section with 3 to 6 lines: what you reuse and from where.

Self-test: `node tools/ci/test-check-blackbox-matrix.mjs` (in `tools/ci/tool-tests.txt`).

## R6: inventory crosswalk

Nothing in the matrix may be invisible. `docs/blackbox/COLLECTIONS-STATUS.md` is the original inventory (rows `| <#> | <Collection> | ... | <Status> | ...`;
the Collection cell is column 2). `docs/blackbox/inventory-crosswalk.json` (path: config key `crosswalk`) places every inventory row and every matrix row:

    { "version": 1, "inventory": "docs/blackbox/COLLECTIONS-STATUS.md", "unresolvedAllowed": 59,
      "entries": { "29": { "name": "<Collection cell text>", "matrix": ["sqlkind:ag"] },
                   "7":  { "name": "...", "excluded": "<reason, 12+ chars>" },
                   "48": { "name": "...", "unresolved": true } },
      "matrixOnly": { "<matrix id>": "<reason, 12+ chars>" } }

R6 FAILS when: an inventory row has no entry; an entry has none of `matrix`, `excluded`, `unresolved`; a `matrix` id is not in the matrix; an `excluded` reason is under 12 characters;
an entry key is not an inventory row (stale); a matrix row is neither referenced by an entry nor in `matrixOnly` (a new matrix row must be placed); a `matrixOnly` id does not exist or
its reason is under 12 characters; or there are more `unresolved` entries than `unresolvedAllowed` (a ratchet: it only goes down). A missing crosswalk or matrix is `pending`.
It runs with `--full`, and in diff mode when the diff touches the inventory, the crosswalk or the matrix (else `skipped (no relevant change)`).
Every run prints the summary `inventory 109 = mapped M + grouped G + excluded E + unresolved U; matrix 63 = referenced R + matrix-only O` (grouped = an entry with 2+ matrix ids)
and, while any exist, the unresolved list (number, name, status).

`--seed-crosswalk` writes the file. It only adds what is missing and never changes an existing entry, reason or `unresolvedAllowed`. For each missing inventory row it takes every
backticked token and every `(bb:xxx)` token of the Collection cell (also with `bb:` stripped) and looks them up in the matrix `id`, `collection`, `group`, `enabledBy` and `legacyIds`;
matching rows become `matrix`, no match becomes `unresolved: true`. Unreferenced `sqlselector` rows become `matrixOnly` ("selector view: ..."). No reason is invented for other kinds:
R6 reports them until someone places them. A fresh file gets `unresolvedAllowed` = the number seeded.

### Resolving an unresolved row

Open the row in the unresolved list and do one of:
1. **Map it**: set `"matrix": ["<matrix id>", ...]` (one id = mapped; several = grouped) and remove `unresolved`.
2. **Group it**: list every matrix row the inventory row stands for in `matrix`.
3. **Exclude it**: replace `unresolved` with `"excluded": "<why it has no matrix row, 12+ chars>"`.

Then lower `unresolvedAllowed` to the new unresolved count in the same change. A new matrix row needs the same treatment: map an inventory row to it, or add it to `matrixOnly` with a reason.
