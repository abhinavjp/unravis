# P-01 prototype-ai-readable

Wave W0 (start now; no product code). Risk low. Credentials: none (names only; no address, user or password in the file). Feeds the BL-1011 decision round.

## Outcome

A standalone HTML prototype of the AI-readable screen, with an embedded snapshot of REAL data (the owner's saved MongoDB connection names and the real `unravis sources ai-readable list -o json` answer), that passes the auto gate and one goldfish round, ready for the owner to open in Chrome and approve through BL-1011. It holds every state of `spec.md` REQ-003 and every item under "Waits for prototype" in `decisions.md`, and shows the recommended option of D-1 to D-5 (and says so in the file).

## Write scope

- `docs/prototypes/ai-readable-PROTOTYPE.html`
- `docs/prototypes/research/ai-readable-screen.md` (one page; reuses `docs/research/rc-agent-grooming/research/E-bulk-import-and-access-marks-primary.md` section 3)
- `docs/prototypes/reviews/bl-1007-ai-readable-design-gate.md`
- `docs/prototypes/reviews/bl-1007-ai-readable-r1.md` (and `-r2.md` only if pipeline step 7 asks)
- `docs/prototypes/contracts/bl-1007-ai-readable.md` (written after approval, pipeline step 9)

Not in scope: `docs/prototypes/registry.json` (the BL-1011 coordinator registers all prototypes at once), `web/`, `internal/`.

## Must not change

Anything under `web/src`, `internal/`, `cmd/`, `tools/`. The prototype is never wired into the app, a dev server or a token (owner rule 2026-11-18: one double-click HTML file). It never runs, offers to run or fakes running `mark`.

## Changes

1. Read `docs/prototypes/KNOWN-CONFUSIONS.md` and `docs/prototypes/UX-CHECKLIST.md` (pipeline step 0). Use the Impeccable and AI-slop skills (pipeline step 3).
2. Research note (step 1): reuse the primary-source note; add only what the screen needs (a chip on a card list at 390 px; a three-step handoff).
3. Real-data snapshot, read-only, on the owner's PC: run `unravis sources ai-readable list -o json` (it only reads) and `GET /api/connections/recent` for names. Embed as `const REAL_SNAPSHOT`. Strip every address, user and id that is not already a plain name. Never put a password or connection address in the file.
4. Build the standalone file with: chip "AI can read" on each saved MongoDB card, the panel "Let the AI agent read this" (database, collection, eight reads each with a plain sentence, nothing ticked, "All eight" shortcut), the "what the agent can read" block, who may turn it on, the three steps (open a terminal as administrator, paste, "I ran it"), "Copy the command" and "Copy N commands", the one-per-connection sentence, the state after the keeper answers (date and change number, "the key keeper also logged which administrator did it"), take-away command, and every state: no keeper, keeper stopped, policy unreadable, no MongoDB connections, none marked, some marked, stale, orphan, 64 marked, long label, a name the screen will not put in a command, loading, still-not-allowed after "I ran it".
5. Show on screen the line the owner reads: "CLI: unravis sources ai-readable. MCP and Code mode: denied by design (the mark grants an AI access, so the AI it grants must not be able to set it)." Show no button that changes a mark.
6. Run the auto gate, self-check, goldfish round 1 (a fresh Sonnet agent, no context), triage, final gate, deliver (pipeline steps 3 to 8). Open the file in Chrome on the owner's screen and keep a Desktop copy (memory rule: never hand him a command).

## Proof

Design-gate file with one section per gate run; review file with a "Cost:" header line and a triage table; "words on first screen: N" in the triage.

## Depends on

None. Reads D-1 to D-5 of `decisions.md` as recommended.

## Eval

1. `test -f docs/prototypes/ai-readable-PROTOTYPE.html` exits 0.
2. `node tools/prototypes/precheck.mjs docs/prototypes/ai-readable-PROTOTYPE.html --out docs/prototypes/reviews/bl-1007-precheck` exits 0 (no FAIL; first-screen words at most 120).
3. `grep -c "mongodb://\|mongodb+srv://" docs/prototypes/ai-readable-PROTOTYPE.html` prints 0.
4. `grep -c "<script src=\|<link [^>]*href=\"http" docs/prototypes/ai-readable-PROTOTYPE.html` prints 0.
5. `grep -c "const REAL_SNAPSHOT" docs/prototypes/ai-readable-PROTOTYPE.html` prints 1.
6. `grep -c "denied by design" docs/prototypes/ai-readable-PROTOTYPE.html` is at least 1.
7. `grep -ci "fetch(\|XMLHttpRequest\|WebSocket" docs/prototypes/ai-readable-PROTOTYPE.html` prints 0 (nothing talks to a server).
8. `grep -c "^Cost:" docs/prototypes/reviews/bl-1007-ai-readable-r1.md` prints 1, and `grep -c "words on first screen" docs/prototypes/reviews/bl-1007-ai-readable-design-gate.md` is at least 1.
9. `grep -c "BL-1007" docs/prototypes/reviews/bl-1007-ai-readable-design-gate.md` is at least 1.

## Parity

- CLI: `unravis sources ai-readable <verb>` (the screen reads what its `list` verb prints and prepares the other verbs' commands as text).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: items 6 and 7 above (the line is on screen and the file sends nothing). No door code changes in this packet.
