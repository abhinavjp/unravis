# P-16 switch-web-library-and-copy

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1-B (new, 2026-12-08), after P-13, P-15 and the owner's approval of the B prototype (P-12). Risk medium. Touches credentials: no (shows and presses a policy switch; no password). Release: rc.85 or later. Model: Sonnet, medium effort. Replaces the held P-04 (web library for the A design: the command builder is gone, the switch client replaces it).

## Outcome

The browser-side functions and words for the switch screen, tested in Node without a browser: a client for the read route (P-13) and the switch route (P-15), the same strict value patterns as the server (so a bad value never leaves the window), the state words, the empty-box messages, the age words, the use-settings sentence, and the plain copy for every state of the approved prototype (waiting for the Windows prompt, cancelled, not an administrator, done, failed, 429 wait).

## Write scope

- `web/src/lib/aiReadable.ts` (new: client, patterns, state mapping)
- `web/src/lib/copy/aiReadableCopy.ts` (new: all words)
- `web/tests/ai-readable.test.cjs` (new)

## Must not change

Every `.svelte` file (P-17), `web/src/lib/appState.svelte.ts`, the generated `web/dist` (not committed here: the generated-file rule of SHARED-RULES R5 applies; a packet that changes `web/src` rebuilds `web/dist` only in P-17).

## Changes

1. Client: `readAiReadable()` GET; `pressSwitch({id, action, database, collection, reads})` POST; a 429 maps to the wait sentence; an outcome word maps to one sentence in the copy file (a test checks every outcome of P-14 has a sentence and none is shown as raw text).
2. Patterns identical to `aireadable.Validate` (P-14): the same regular expressions; a test reads the Go file's patterns and compares them as text so they cannot drift (a Node test that greps `internal/aireadable/validate.go`; UNVERIFIED that the patterns are exported as constants: P-14 keeps them as named constants for this).
3. Messages: empty database "Enter the database name"; empty collection "Enter the collection name"; no read ticked "Tick at least one read"; a legal name the switch will not accept "This name cannot be allowed from the screen"; none ticked by default with a shortcut "All eight" (decision D-5 A, still open; built for A).
4. The allowed row: age in words ("Allowed 41 days ago", "Allowed today") from the allowed date; the out-of-date chip "AI blocked: allow again" with the help sentence; the orphan row "The saved connection is gone; you can take this away".
5. The use-settings sentence for the drawer: "The AI agent can read this connection. Saving changes blocks it until you allow it again." (the held P-09 is carried by P-17: it needs the read route only).
6. The words rule: "saved connection", "AI agent", "allowed"; never "link", "mark" or "policy" in primary text; at most 20 words a sentence; a test enforces the last two.
7. Tests created here (names are Node test titles): "a bad value never reaches the switch call", "the patterns equal the Go patterns", "every outcome has one sentence", "the 429 maps to the wait sentence", "empty boxes give their own messages", "no read ticked gives no press", "the age words are computed from the allowed date", "the use-settings warning says the agent is blocked until allowed again", "no primary text holds link, mark or policy", "no sentence is longer than 20 words".

## Proof

Node tests pass; the words match the approved prototype (P-17 compares them in its fidelity gate).

## Depends on

P-13 (the read route's exact answer), P-15 (the switch route's exact answer), the owner's approval of the B prototype (graph node "OWNER BL-1007 B prototype approval"). It does not wait for the screen.

## Eval

1. `node --test --test-reporter=tap web/tests/ai-readable.test.cjs | grep -c '^ok '` prints 10 and `... | grep -c '^not ok '` prints 0 (all ten created here).
2. `grep -c 'http' web/src/lib/aiReadable.ts` is at most the count of route paths (no outside address; the builder lists them).
3. `git diff --name-only $BASE..HEAD | grep -vxF -e web/src/lib/aiReadable.ts -e web/src/lib/copy/aiReadableCopy.ts -e web/tests/ai-readable.test.cjs | wc -l` prints 0.
4. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis sources ai-readable list` (exists; the library reads the route that mirrors it).
- MCP: `no: the switch grants an AI access, so the AI it grants must not be able to press it.`
- Code mode: `no: the switch grants an AI access, so the AI it grants must not be able to press it.`
