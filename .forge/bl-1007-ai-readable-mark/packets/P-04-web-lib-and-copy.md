# P-04 web-lib-and-copy

Wave W1, after P-03 (the route's shape) and prototype approval. Risk medium. Builds a command a person pastes into an administrator terminal, so the command builder is in the Opus review (P-07). No Svelte file.

## Outcome

Pure TypeScript for the screen: a client for `GET /api/keeper/ai-readable`, the command builder with the strict value patterns of `spec.md` REQ-009, the plain-English copy for the eight reads and the states, and node tests. No component yet.

## Write scope

- `web/src/lib/aiReadable.ts` (client, types, `buildMarkCommand`, `buildUnmarkCommand`, `buildMarkBlock`)
- `web/src/lib/copy/aiReadableCopy.ts` (every sentence of the screen, taken from the approved prototype and its contract `docs/prototypes/contracts/bl-1007-ai-readable.md`)
- `web/tests/ai-readable.test.cjs` (new)

## Must not change

Any `.svelte` file, `web/src/lib/lanes.ts`, any other lib file, `web/dist`, anything outside `web/`.

## Changes

1. The client does one GET, returns the typed body and never retries, never polls and never sends any method but GET.
2. `buildMarkCommand({id, database, collection, reads})` returns `unravis sources ai-readable mark --source <id> --database <db> --collection <coll> --reads <a,b,c>` in the exact shape the CLI accepts (read `internal/clicore/cmdtree/sources_aireadable.go:171-211` for the flag names and copy them; the test compares the produced flags to the CLI's flag set by reading that file). Values must match: id `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` without `..`; database `^[A-Za-z0-9_-]{1,120}$`; collection `^[A-Za-z0-9_.-]{1,120}$` not starting `system.`; reads only from the eight known names, at least one. A value that fails returns `null` and the sentence of REQ-009. The label, address and any text from the keeper are never inputs.
3. `buildMarkBlock(rows)` returns one line per connection, each from `buildMarkCommand`, separated by a newline, or `null` when any line is null (nothing partial is copied).
4. The copy file holds one plain sentence per read (analyze, requests, activity, breakdown, coverage, stats, slowest, rollup), the "what the agent can read" block with the limits of REQ-004, the one-per-connection sentence (REQ-012), the administrator sentence (REQ-007), the three steps (REQ-010), and each state sentence of REQ-003. Word budgets: labels at most 8 words, sentences at most 20.
5. Node tests: "the reads have a plain sentence each and the block names the limits"; "a value with a shell character gives no command" (cases `a&calc`, `x%PATH%`, `"x`, `x;y`, `` `x ``, `$(x)`, newline, `system.users`, `..`); "the command equals the CLI's accepted shape"; "the label is never in the command"; "N commands for N connections, none for a bad one"; "the one-mark sentence is shown"; "no sentence is over 20 words and no label over 8".

## Proof

`node --test web/tests/ai-readable.test.cjs` passes; `npm --prefix web run check` (`svelte-check`, `web/package.json:6`) passes.

## Depends on

P-03; prototype approval and its contract.

## Eval

1. `node --test web/tests/ai-readable.test.cjs` exits 0.
2. `node --test web/tests/*.test.cjs` exits 0 (nothing else broke).
3. `grep -c "fetch(.*method" web/src/lib/aiReadable.ts` prints 0 (no method other than the default GET is written), and `grep -c "POST\|PUT\|PATCH\|DELETE" web/src/lib/aiReadable.ts` prints 0.
4. `grep -c "label" web/src/lib/aiReadable.ts` shows no use inside `buildMarkCommand` (the test "the label is never in the command" is the proof; the grep is a pointer for the reviewer).
5. `grep -c "setInterval\|setTimeout" web/src/lib/aiReadable.ts` prints 0 (no polling).
6. `git diff --name-only origin/develop` for this packet lists only the three files of the write scope.

## Parity

- CLI: `unravis sources ai-readable mark|unmark|list` (the command builder's output is exactly what the CLI accepts).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: item 1, test "the command equals the CLI's accepted shape" (the screen and the CLI agree on the command).
