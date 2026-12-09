# P-03 web-lib-and-copy

> **HELD (owner, 2026-12-08, wizard round 4 answer C): the Bulk add screen is dropped. Do not build.**

> **Update 2026-12-08 (owner decision BL-1006 D-1, custom).** The screen must NOT say "30 saved, 8 open at a time" as if the rest were out of reach. It says: saved sources open when they are needed (tracing starts, or the AI agent asks); at most 8 are open at a time; Unravis closes the one used longest ago; the AI agent can read all of them (spec REQ-010). Where this packet says "at most 8 at once" or "8 open", use that sentence.

Item folder: `.forge/bl-1006-bulk-add-sources/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1 (after P-02 is on the feature branch). Risk medium. Touches credentials: YES (it holds pasted text that could contain a secret for as long as the screen is open). Release: rc.85. Covers `spec.md` REQ-006 to REQ-013, REQ-016, REQ-019, REQ-020, REQ-023 to REQ-027.

## Outcome

The browser-side logic of the screen, with no markup: a client for the route, the starter-file builder, the file reader (UTF-8, UTF-8 with BOM, UTF-16), the 256 KiB check, the rule that drops the text, the one-Save-at-a-time guard, and every word the screen uses, in one copy file.

## Write scope

- `web/src/lib/bulkAdd.ts`
- `web/src/lib/copy/bulkAddCopy.ts`
- `web/tests/bulk-add.test.cjs`

## Must not change

`web/src/lib/api.ts` (use its exported request helper, do not edit it), `web/src/lib/clientLog.ts`, `web/src/lib/copy/sourcesCopy.ts`, `web/src/lib/appState.svelte.ts`, any `.svelte` file, any file under `internal/`.

## Changes

1. `bulkAdd.ts`: `checkList(text, signal)` and `saveList(text, signal)` call `POST /api/sources/import-list` with `{apply:false,text}` and `{apply:true,text}` through the shared request helper; map 422 to a `refused-whole` result carrying the server's fixed sentence, its `code` and the numbers `line` and `count` and the fixed `word` (never the text); map 429, 503 and network errors to fixed local sentences (the server's own sentence for 503 and 429 when it sends one). A call that was sent and got no answer (abort, closed window, network lost after send) gives the result `unknown-outcome`. The text is never passed to `reportAction`, `reportError` or any log helper: build the call so only the status and code are reported.
2. `saveList` is guarded: a module-level busy flag is set before the first `await`, so a second call while one runs returns without sending anything.
3. `readListFile(file)`: refuse over 256 KiB before reading (the result carries the size in bytes for the sentence); decode UTF-8 (strip BOM) or UTF-16 (BOM) like the command line's `decodeText`; refuse other encodings with a fixed sentence.
4. `startingList(saved)`: from the saved MongoDB connections (`id`, `label` only) build a valid example text with the `connection` set to the label, placeholder `name`, `database`, `collection`. Where two saved connections have the same label (compared after trimming and ignoring case) or a label has a character outside plain ASCII, it writes that connection's `id` instead. `exampleList()` with placeholders. Neither output may contain an address, user or password.
5. `dropText(state)`: a function the screen calls on close, on navigation and on a whole-file refusal; it replaces the text, the file object and the last result with empty values.
6. `capSentence({links, maxLinks, maxOpen})` and `countsLine(counts)` build the plain-words sentences from the numbers of the answer ("Saved sources now N of 64").
7. `bulkAddCopy.ts`: every label, status word, status sentence, help line and error sentence: the nine statuses; the whole-file codes (`secret-field` with the line number and word: "Line 12 has a field Unravis will not take (password). Nothing was saved."; `too-many` with the count: "We found 150 entries. Split the list into lists of 100 or fewer."; too big: the file size and "The limit is 256 KiB. Split the list into lists of 100 or fewer."; `bad-file`; `empty`); the 8-open sentence; "The AI agent can read a saved source only after an administrator allows it."; the dry-run limits sentence; the name rules sentence; "We could not tell whether this saved. Press Check to see what is already saved."; the sentence on taking a saved source away (REQ-023: start tracing so it opens and remove it with the cross; forgetting its saved connection removes all its sources; saving the same list again changes nothing). No line says "RC Agent", "link", "mark" or "policy". Word budgets of `spec.md` REQ-020 are asserted in the tests below.
8. `bulk-add.test.cjs`: node tests (the project runs `node --test tests/*.test.cjs` from `web/`).

## Proof

`node --test web/tests/bulk-add.test.cjs` output pasted in the PR.

## Depends on

- P-02 (the request and answer shapes, the 422 body with `line`, `word`, `count`).
- Prototype approval (words): `docs/prototypes/contracts/bl-1006-bulk-add.md` exists and the factory gate `owner-approved` of the prototype stage of `bl-1006-bulk-add-sources` is `pass`; if either is missing, stop.
- Lane place (SHARED-RULES R1): none of its files is in a lane; it runs after P-02 only.

## Eval

Tests created here (title text of `bulk-add.test.cjs`): "the starter holds names only", "the starter uses the id when the label repeats or is not plain ASCII", "reads utf-8, utf-8 with BOM and utf-16", "the text is dropped on close and on refusal", "the cap sentence uses the numbers of the answer", "the help names the four fields", "every status has a word and a sentence", "no copy line is over 20 words", "a 422 gives the fixed sentence and never the text", "the refusal sentence carries the line number and the fixed word", "the too-many and too-big sentences say what to do", "a second Save while one runs sends nothing", "an aborted Save says it could not tell whether it saved", "the saved sentence says how a saved source is taken away", "no copy line holds an address, RC Agent, link, mark or policy".

1. `node --test --test-reporter=tap web/tests/bulk-add.test.cjs | grep -c '^ok '` prints 15 and `node --test --test-reporter=tap web/tests/bulk-add.test.cjs | grep -c '^not ok'` prints 0.
2. `grep -c "sources/import-list" web/src/lib/bulkAdd.ts` prints 1 (the one route), and `grep -c "ai-readable\|aireadable" web/src/lib/bulkAdd.ts` prints 0.
3. `grep -n "reportAction\|reportError\|console\.\|localStorage\|sessionStorage" web/src/lib/bulkAdd.ts` prints nothing (the text has no way into a log or storage from this file).
4. `grep -ci "RC Agent\|policy" web/src/lib/copy/bulkAddCopy.ts` prints 0, and `grep -c "password\|mongodb://" web/src/lib/copy/bulkAddCopy.ts` is at most 3 and every hit is inside the fixed refusal sentence or the example (the test "no copy line holds an address, RC Agent, link, mark or policy" asserts the first part).
5. `npm --prefix web run check` exits 0 (the `svelte-check` script of `web/package.json`; no `any`, no unused in the new files).
6. `node tools/ci/check-parity-answer.mjs --base $BASE --pr-body-file <the PR body file>` exits 0 once the PR body has the Parity section below (only needed on the PR that carries `web/src` changes).
7. `git diff --name-only $BASE..HEAD | grep -vxF -e web/src/lib/bulkAdd.ts -e web/src/lib/copy/bulkAddCopy.ts -e web/tests/bulk-add.test.cjs | wc -l` prints 0 (`$BASE` = the `Base: <sha>` line of this packet's first commit, which is P-02's tip: SHARED-RULES R3).

## Parity

- CLI: `unravis sources import-list --file FILE [--yes]` (the same route, shapes proven equal by P-02 Eval 1).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: Eval 2 (only the one route is named) and P-05's `TestBL1006NoImportInMCPOrCodeMode`.
