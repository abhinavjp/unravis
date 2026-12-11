# P-01 prototype-bulk-add

> **HELD (owner, 2026-12-08, wizard round 4 answer C): the Bulk add screen is dropped. Do not build.**

> **Update 2026-12-08 (owner decision BL-1006 D-1, custom).** The screen must NOT say "30 saved, 8 open at a time" as if the rest were out of reach. It says: saved sources open when they are needed (tracing starts, or the AI agent asks); at most 8 are open at a time; Unravis closes the one used longest ago; the AI agent can read all of them (spec REQ-010). Where this packet says "at most 8 at once" or "8 open", use that sentence.

Item folder: `.forge/bl-1006-bulk-add-sources/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W0 (docs and one standalone HTML file; no product code; the owner's go for the BL-1011 prototype round comes from the BL-1001 order, see plan.md "Assumption about owner go"). Risk low. Credentials: none (names only). Release: rc.84 (a prototype for the BL-1011 round; the build is rc.85). Feeds the BL-1011 decision round.

## Outcome

A standalone HTML prototype of the bulk add screen, with an embedded snapshot of REAL data (the owner's saved connection names and a real dry-run result), that passes the auto gate and one goldfish round, ready for the owner to open in Chrome and approve through BL-1011. The prototype holds every state of `spec.md` REQ-019 and REQ-023 to REQ-027 (how a saved source is taken away, "could not tell whether this saved", a double click, a list with too many entries or too big a file, a secret-like field with its line number, a label with markup shown as text, the starter writing an id where a label repeats) and the decisions listed under "Waits for prototype" in `decisions.md`. The fidelity gate (P-04) treats anything the prototype does not show as an unapproved deviation, so every state of the built screen is in this file.

## Write scope

- `docs/prototypes/bulk-add-sources-PROTOTYPE.html`
- `docs/prototypes/research/bulk-add-screen.md` (one page, reuses `docs/research/rc-agent-grooming/research/E-bulk-import-and-access-marks-primary.md`)
- `docs/prototypes/reviews/bl-1006-bulk-add-design-gate.md`
- `docs/prototypes/reviews/bl-1006-bulk-add-r1.md` (and `-r2.md` only if the pipeline's step 7 rule asks for it)
- `docs/prototypes/contracts/bl-1006-bulk-add.md` (written in a second run of this packet after the owner approves, pipeline step 9; it is the file later packets check to know the approval was given; no other packet writes it)

Not in scope of this packet: `docs/prototypes/registry.json` (the BL-1011 coordinator registers all prototypes at once), `web/`, `internal/`.

## Must not change

Anything under `web/src`, `internal/`, `cmd/`, `tools/`. The prototype is never wired into the app, a dev server or a token (owner rule 2026-11-18: one double-click HTML file).

## Changes

1. Read `docs/prototypes/KNOWN-CONFUSIONS.md` and `docs/prototypes/UX-CHECKLIST.md` (pipeline step 0). Use the Impeccable and AI-slop skills (pipeline step 3).
2. Research note (step 1): reuse the primary-source note; add only what the screen type needs: a result table of 30 rows at 390 px.
3. Real-data snapshot, read-only: on the owner's PC run `unravis sources import-list --file <a starter list of his saved connection names> -o json` WITHOUT `--yes` (a dry run saves nothing; it needs the app running) and `GET /api/connections/recent` for names only. Embed the result as a JS constant. Strip every address, user and id that is not already a plain name. Never put a password or a connection address in the file.
4. Build the standalone file: paste box and file picker, "Start from my saved connections", "Download an example", Check, result table (POS, NAME, STATUS, DETAIL; counts line; filter "problems only"), Save with numbers, saved sentence (opens when tracing starts, at most 8 at once, "Saved sources now N of 64", how a saved source is taken away), whole-file refusal for a password-like field with its line number (use a fake field name in the demo input, never a real secret), too many entries with the count, a file over 256 KiB with its size, "We could not tell whether this saved", a double click on Save, a label with markup shown as text, the starter with an id where a label repeats, capacity, 429, keeper stopped, no saved connections, loading, long list of 100. Screen words say "AI agent", "saved connection", "saved source"; never "RC Agent", "link", "mark" or "policy".
5. Show the footer line the owner reads: "CLI: unravis sources import-list. MCP and Code mode: denied by design (it saves source links; an owner operation)."
6. Run the auto gate, self-check, goldfish round 1 (a fresh Sonnet agent, no context), triage, final gate, deliver (pipeline steps 3 to 8). Open the file in Chrome on the owner's screen and keep a Desktop copy (memory rule: never hand him a command).

## Proof

Design-gate file with one section per gate run; review file with a "Cost:" header line and a triage table; "words on first screen: N" written in the triage.

## Depends on

None. (Reads D-1 to D-4 of `decisions.md` as recommended; shows A for each and says so in the file.) Lane place (SHARED-RULES R1): none; it writes no lane file (`docs/prototypes/registry.json` is the BL-1011 coordinator's).

## Eval

1. `test -f docs/prototypes/bulk-add-sources-PROTOTYPE.html` exits 0.
2. `node tools/prototypes/precheck.mjs docs/prototypes/bulk-add-sources-PROTOTYPE.html --out docs/prototypes/reviews/bl-1006-precheck` exits 0 (no FAIL; the printed first-screen word count is at most 120).
3. `grep -c "mongodb://\|mongodb+srv://" docs/prototypes/bulk-add-sources-PROTOTYPE.html` prints 0.
4. `grep -c "<script src=\|<link [^>]*href=\"http" docs/prototypes/bulk-add-sources-PROTOTYPE.html` prints 0 (nothing loaded from outside; one file).
5. `grep -c "const REAL_SNAPSHOT" docs/prototypes/bulk-add-sources-PROTOTYPE.html` prints 1.
6. `grep -c "denied by design" docs/prototypes/bulk-add-sources-PROTOTYPE.html` is at least 1 (the parity line is on screen).
7. `grep -c "^Cost:" docs/prototypes/reviews/bl-1006-bulk-add-r1.md` prints 1, and `grep -c "words on first screen" docs/prototypes/reviews/bl-1006-bulk-add-design-gate.md` is at least 1.
8. `grep -c "BL-1006" docs/prototypes/reviews/bl-1006-bulk-add-design-gate.md` is at least 1.
9. `git diff --name-only $BASE..HEAD | grep -vxF -e docs/prototypes/bulk-add-sources-PROTOTYPE.html -e docs/prototypes/research/bulk-add-screen.md -e docs/prototypes/reviews/bl-1006-bulk-add-design-gate.md -e docs/prototypes/reviews/bl-1006-bulk-add-r1.md -e docs/prototypes/reviews/bl-1006-bulk-add-r2.md -e docs/prototypes/contracts/bl-1006-bulk-add.md -e docs/prototypes/reviews/bl-1006-precheck | wc -l` prints 0 (`$BASE` = the `Base: <sha>` line of this packet's first commit, SHARED-RULES R3).
10. `grep -ci "RC Agent" docs/prototypes/bulk-add-sources-PROTOTYPE.html` prints 0 (the screen says "AI agent"; "denied by design" stays only in the footer line of Changes 5).

## Parity

- CLI: `unravis sources import-list` (the screen calls the same route).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: item 6 above (the line is in the prototype). No door code changes in this packet.
