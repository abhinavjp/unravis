# P-04 web-lib-and-copy

> **HELD 2026-12-08 (owner answered BL-1007 D-1 B).** This packet was written for the A design (a prepared command, no switch in the window). It is superseded by the B plan (P-10 to P-20) and is NOT built. It stays here for reference: P-10 decides what carries over, and P-13 and P-16 carry over the read helper, the read route and the web library. It has no place in the dependency graph.

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1, after P-03 (the route's shape) and prototype approval. Release: rc.85. Risk medium. Builds a command a person pastes into an administrator terminal, so the command builder is in the Opus review (P-07). No Svelte file.

## Outcome

Pure TypeScript for the screen: a client for `GET /api/keeper/ai-readable`, the command builders with the strict value patterns of `spec.md` REQ-009, the empty-box messages (REQ-023), the age words (REQ-024), the warning sentence for Use settings (REQ-022), the plain-English copy for the eight reads and the states, and node tests. No component yet.

## Write scope

- `web/src/lib/aiReadable.ts` (client, types, `buildMarkCommand`, `buildUnmarkCommand`, `buildMarkBlock`, `emptyFieldMessage`, `ageWords`, `useSettingsWarning`)
- `web/src/lib/copy/aiReadableCopy.ts` (every sentence of the screen, taken from the approved prototype and its contract `docs/prototypes/contracts/bl-1007-ai-readable.md`)
- `web/tests/ai-readable.test.cjs` (new)

## Must not change

Any `.svelte` file, `web/src/lib/lanes.ts`, any other lib file, `web/dist`, anything outside `web/`.

## Changes

1. The client does one GET, returns the typed body and never retries, never polls and never sends any method but GET. A `429` answer becomes the state `wait` (the sentence "Wait a few seconds and press Refresh").
2. `buildMarkCommand({id, database, collection, ops})` returns `unravis sources ai-readable mark --source <id> --database <db> --collection <coll> --ops <a,b,c>` in the exact shape the CLI accepts. The flag names are `--source`, `--database`, `--collection` and `--ops` (`internal/clicore/cmdtree/sources_aireadable.go:195`; `--reads` is NOT a flag and the CLI refuses it); the test reads that Go file and compares the produced flags to the flags it declares. Values must match: id `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` without `..`; database `^[A-Za-z0-9_-]{1,120}$`; collection `^[A-Za-z0-9_.-]{1,120}$` not starting `system.`; reads only from the eight known names, at least one. A value that fails returns `null` and the sentence of REQ-009. The label, address and any text from the keeper are never inputs.
3. `buildUnmarkCommand({id})` returns `unravis sources ai-readable unmark --source <id>` under the same id pattern. `buildMarkBlock(rows)` returns one line per connection, each from `buildMarkCommand`, separated by a newline, or `null` when any line is null (nothing partial is copied).
4. `emptyFieldMessage({database, collection, ops})` returns "Enter the database name", "Enter the collection name" or "Tick at least one read" for an empty field (first empty one), and `null` when all are given; a given but illegal value is not an empty message (REQ-023). `ageWords(markedAt, now)` returns "Allowed today", "Allowed 1 day ago" or "Allowed N days ago" (`now` is a parameter, so the test needs no clock). `useSettingsWarning(rows, id)` returns the REQ-022 sentence when the row of `id` is `allowed` or `stale`, and `null` when the route was not available or the id is unknown (it never warns on a guess).
5. The copy file holds one plain sentence per read (analyze, requests, activity, breakdown, coverage, stats, slowest, rollup), the first-screen sentence of REQ-004 and, behind "More", the limits, the one-per-connection sentence (REQ-012), the administrator sentence (REQ-007), the three steps (REQ-010), each state sentence of REQ-003 including the wait sentence, and the chip help "The saved connection changed after you allowed it. The agent is refused until an administrator allows it again." Word budgets: labels at most 8 words, sentences at most 20.
6. Node tests, titles exactly: "the reads have a plain sentence each and the block names the limits"; "the first screen holds one sentence and the numbers sit behind More"; "a value with a shell character gives no command" (cases `a&calc`, `x%PATH%`, `"x`, `x;y`, `` `x ``, `$(x)`, newline, `system.users`, `..`); "the command equals the CLI's accepted shape"; "the label is never in the command"; "N commands for N connections, none for a bad one"; "the one-mark sentence is shown"; "no sentence is over 20 words and no label over 8"; "no reads gives no command"; "empty database gives the empty message"; "the unmark command equals the CLI shape"; "the age words are computed from the allowed date"; "the use-settings warning says the agent is blocked until allowed again". That is 13 tests.

## Proof

`node --test web/tests/ai-readable.test.cjs` passes with 13 tests; `npm --prefix web run check` (`svelte-check`, `web/package.json:6`) passes.

## Depends on

P-03; prototype approval and its contract. Lane place (SHARED-RULES R1): none of its files is in a lane.

## Eval

1. `node --test --test-reporter=tap web/tests/ai-readable.test.cjs | grep -c '^ok '` prints 13, and the same command with `grep -c '^not ok '` prints 0 (a test that was never written is not counted).
2. `node --test web/tests/*.test.cjs` exits 0 (nothing else broke).
3. `grep -c "fetch(.*method" web/src/lib/aiReadable.ts` prints 0 (no method other than the default GET is written), and `grep -c "POST\|PUT\|PATCH\|DELETE" web/src/lib/aiReadable.ts` prints 0.
4. `grep -c -e "--reads" web/src/lib/aiReadable.ts` prints 0 and `grep -c -e "--ops" web/src/lib/aiReadable.ts` is at least 1 (the CLI flag is `--ops`).
5. `grep -c "setInterval\|setTimeout" web/src/lib/aiReadable.ts` prints 0 (no polling).
6. `npm --prefix web run check` exits 0.
7. `git diff --name-only $BASE..HEAD | grep -vxF -e web/src/lib/aiReadable.ts -e web/src/lib/copy/aiReadableCopy.ts -e web/tests/ai-readable.test.cjs | wc -l` prints 0 (`$BASE` = the `Base: <sha>` line of this packet's first commit, P-03's tip: SHARED-RULES R3).

The proof that the label is never in the command is the test of that name in Eval 1; no grep stands in for it.

## Parity

- CLI: `unravis sources ai-readable mark|unmark|list` (the command builders' output is exactly what the CLI accepts).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: Eval 1, test "the command equals the CLI's accepted shape" (the screen and the CLI agree on the command).
