# P-01 prototype-bulk-add

Wave W0 (start now; no product code). Risk low. Credentials: none (names only). Feeds the BL-1011 decision round.

## Outcome

A standalone HTML prototype of the bulk add screen, with an embedded snapshot of REAL data (the owner's saved connection names and a real dry-run result), that passes the auto gate and one goldfish round, ready for the owner to open in Chrome and approve through BL-1011. The prototype holds every state of `spec.md` REQ-019 and the decisions listed under "Waits for prototype" in `decisions.md`.

## Write scope

- `docs/prototypes/bulk-add-sources-PROTOTYPE.html`
- `docs/prototypes/research/bulk-add-screen.md` (one page, reuses `docs/research/rc-agent-grooming/research/E-bulk-import-and-access-marks-primary.md`)
- `docs/prototypes/reviews/bl-1006-bulk-add-design-gate.md`
- `docs/prototypes/reviews/bl-1006-bulk-add-r1.md` (and `-r2.md` only if the pipeline's step 7 rule asks for it)
- `docs/prototypes/contracts/bl-1006-bulk-add.md` (written after approval, step 9)

Not in scope of this packet: `docs/prototypes/registry.json` (the BL-1011 coordinator registers all prototypes at once), `web/`, `internal/`.

## Must not change

Anything under `web/src`, `internal/`, `cmd/`, `tools/`. The prototype is never wired into the app, a dev server or a token (owner rule 2026-11-18: one double-click HTML file).

## Changes

1. Read `docs/prototypes/KNOWN-CONFUSIONS.md` and `docs/prototypes/UX-CHECKLIST.md` (pipeline step 0). Use the Impeccable and AI-slop skills (pipeline step 3).
2. Research note (step 1): reuse the primary-source note; add only what the screen type needs: a result table of 30 rows at 390 px.
3. Real-data snapshot, read-only: on the owner's PC run `unravis sources import-list --file <a starter list of his saved connection names> -o json` WITHOUT `--yes` (a dry run saves nothing; it needs the app running) and `GET /api/connections/recent` for names only. Embed the result as a JS constant. Strip every address, user and id that is not already a plain name. Never put a password or a connection address in the file.
4. Build the standalone file: paste box and file picker, "Start from my saved connections", "Download an example", Check, result table (POS, NAME, STATUS, DETAIL; counts line; filter "problems only"), Save with numbers, saved sentence (opens when tracing starts, at most 8 at once, "Saved links now N of 64"), whole-file refusal for a password-like field (use a fake field name in the demo input, never a real secret), capacity, 429, keeper stopped, no saved connections, loading, long list of 100.
5. Show the footer line the owner reads: "CLI: unravis sources import-list. MCP and Code mode: denied by design (it saves source links; an owner operation)."
6. Run the auto gate, self-check, goldfish round 1 (a fresh Sonnet agent, no context), triage, final gate, deliver (pipeline steps 3 to 8). Open the file in Chrome on the owner's screen and keep a Desktop copy (memory rule: never hand him a command).

## Proof

Design-gate file with one section per gate run; review file with a "Cost:" header line and a triage table; "words on first screen: N" written in the triage.

## Depends on

None. (Reads D-1 to D-3 of `decisions.md` as recommended; shows A for each and says so in the file.)

## Eval

1. `test -f docs/prototypes/bulk-add-sources-PROTOTYPE.html` exits 0.
2. `node tools/prototypes/precheck.mjs docs/prototypes/bulk-add-sources-PROTOTYPE.html --out docs/prototypes/reviews/bl-1006-precheck` exits 0 (no FAIL; the printed first-screen word count is at most 120).
3. `grep -c "mongodb://\|mongodb+srv://" docs/prototypes/bulk-add-sources-PROTOTYPE.html` prints 0.
4. `grep -c "<script src=\|<link [^>]*href=\"http" docs/prototypes/bulk-add-sources-PROTOTYPE.html` prints 0 (nothing loaded from outside; one file).
5. `grep -c "const REAL_SNAPSHOT" docs/prototypes/bulk-add-sources-PROTOTYPE.html` prints 1.
6. `grep -c "denied by design" docs/prototypes/bulk-add-sources-PROTOTYPE.html` is at least 1 (the parity line is on screen).
7. `grep -c "^Cost:" docs/prototypes/reviews/bl-1006-bulk-add-r1.md` prints 1, and `grep -c "words on first screen" docs/prototypes/reviews/bl-1006-bulk-add-design-gate.md` is at least 1.
8. `grep -c "BL-1006" docs/prototypes/reviews/bl-1006-bulk-add-design-gate.md` is at least 1.

## Parity

- CLI: `unravis sources import-list` (the screen calls the same route).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: item 6 above (the line is in the prototype). No door code changes in this packet.
