# P-03 web-lib-and-copy

Wave W1 (after P-02 is on the feature branch). Risk medium. Touches credentials: YES (it holds pasted text that could contain a secret for as long as the screen is open). Targets rc.85.

## Outcome

The browser-side logic of the screen, with no markup: a client for the route, the starter-file builder, the file reader (UTF-8, UTF-8 with BOM, UTF-16), the 256 KiB check, the rule that drops the text, and every word the screen uses, in one copy file.

## Write scope

- `web/src/lib/bulkAdd.ts`
- `web/src/lib/copy/bulkAddCopy.ts`
- `web/tests/bulk-add.test.cjs`

## Must not change

`web/src/lib/api.ts` (use its exported request helper, do not edit it), `web/src/lib/clientLog.ts`, `web/src/lib/copy/sourcesCopy.ts`, `web/src/lib/appState.svelte.ts`, any `.svelte` file, any file under `internal/`.

## Changes

1. `bulkAdd.ts`: `checkList(text, signal)` and `saveList(text, signal)` call `POST /api/sources/import-list` with `{apply:false,text}` and `{apply:true,text}` through the shared request helper; map 422 to a `refused-whole` result carrying the server's fixed sentence and code (never the text); map 429, 503 and network errors to fixed local sentences (the server's own sentence for 503 and 429 when it sends one). The text is never passed to `reportAction`, `reportError` or any log helper: build the call so only the status and code are reported.
2. `readListFile(file)`: refuse over 256 KiB before reading; decode UTF-8 (strip BOM) or UTF-16 (BOM) like the CLI's `decodeText`; refuse other encodings with a fixed sentence.
3. `startingList(saved)`: from the saved MongoDB connections (`id`, `label` only) build a valid example text with the `connection` set to the label, placeholder `name`, `database`, `collection`; `exampleList()` with placeholders. Neither output may contain an address, user or password.
4. `dropText(state)`: a function the screen calls on close, on navigation and on a whole-file refusal; it replaces the text, the file object and the last result with empty values.
5. `capSentence({links, maxLinks, maxOpen})` and `countsLine(counts)` build the plain-words sentences from the numbers of the answer.
6. `bulkAddCopy.ts`: every label, status word, status sentence, help line and error sentence (nine statuses, the four whole-file codes, the 8-open sentence, the dry-run limits sentence, the name rules sentence). Word budgets of `spec.md` REQ-020 are asserted in the test below.
7. `bulk-add.test.cjs`: node tests (the project runs `node --test web/tests/*.test.cjs`).

## Proof

`node --test web/tests/bulk-add.test.cjs` output pasted in the PR.

## Depends on

P-02 (the request and answer shapes, 422 body); prototype approval (words).

## Eval

1. `node --test web/tests/bulk-add.test.cjs` exits 0, and it holds at least these tests (title text): "the starter holds names only", "reads utf-8, utf-8 with BOM and utf-16", "the text is dropped on close and on refusal", "the cap sentence uses the numbers of the answer", "the help names the four fields", "every status has a word and a sentence", "no copy line is over 20 words", "a 422 gives the fixed sentence and never the text". Check: `grep -c "^test(\|^  test(\|it(" web/tests/bulk-add.test.cjs` is at least 8.
2. `grep -c "sources/import-list" web/src/lib/bulkAdd.ts` prints 1 (the one route), and `grep -c "ai-readable\|aireadable" web/src/lib/bulkAdd.ts` prints 0.
3. `grep -n "reportAction\|reportError\|console\.\|localStorage\|sessionStorage" web/src/lib/bulkAdd.ts` prints nothing (the text has no way into a log or storage from this file).
4. `grep -c "password\|mongodb://" web/src/lib/copy/bulkAddCopy.ts` is at most 3 and every hit is inside the fixed refusal sentence or the example; the test "no copy line holds an address" asserts it.
5. `cd web && npx svelte-check --tsconfig ./tsconfig.json` exits 0 on the new files (no `any`, no unused).
6. `node tools/ci/check-parity-answer.mjs --base origin/develop --pr-body-file <the PR body file>` exits 0 once the PR body has the Parity section below (only needed on the PR that carries `web/src` changes).

## Parity

- CLI: `unravis sources import-list --file FILE [--yes]` (the same route, shapes proven equal by P-02 Eval 1).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: Eval 2 (only the one route is named) and P-05's `TestBL1006NoImportInMCPOrCodeMode`.
