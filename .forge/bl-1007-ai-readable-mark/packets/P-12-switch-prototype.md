# P-12 switch-prototype

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0-B (new, 2026-12-08), after P-10. Risk low (a standalone HTML file; no product code). Touches credentials: no. Release: rc.85 or later. Replaces the held prototype P-01 (made for the A design). Model: Sonnet, medium effort, with the prototype pipeline skill.

## Outcome

A standalone HTML prototype, `docs/prototypes/ai-readable-switch-PROTOTYPE.html`, that the owner double-clicks (one file, a snapshot of real saved-connection names scrubbed of addresses, no server, no token; owner rule 2026-11-18). It shows the B design: on each saved MongoDB connection a state ("AI can read" / "AI cannot read" / "AI blocked: allow again") and a real switch whose press shows the Windows administrator prompt step ("Windows will ask you to confirm. Only you can do this."), the waiting state, the result, the cancelled prompt, the non-administrator case, the "take this away" press, and the per-state plain words from the spec (P-10). The screen is a prototype of the REAL flow: the file says in plain words which part is shown by a mock (the Windows prompt itself).

## Write scope

- `docs/prototypes/ai-readable-switch-PROTOTYPE.html` (new)
- `docs/prototypes/research/ai-readable-switch.md` (new, the research the pipeline asks for)
- `docs/prototypes/reviews/bl-1007-switch-*` (new: the pipeline's review files)
- `docs/prototypes/contracts/bl-1007-ai-readable-switch.md` (new, written AFTER the owner approves; this packet does not write it before)

## Must not change

`docs/prototypes/registry.json` (append-only; the registration is a line added after approval), `docs/prototypes/ai-readable-PROTOTYPE.html` (the held A prototype stays untouched), every product file.

## Changes

1. Read the held A prototype and its research for what carries over (`docs/prototypes/ai-readable-PROTOTYPE.html`, `docs/prototypes/research/ai-readable-screen.md`; UNVERIFIED that P-01 of the A plan was ever built: if the files do not exist, start from the spec).
2. Build the file with the pipeline in `docs/prototypes/PIPELINE.md`: research, build, `node tools/prototypes/precheck.mjs` (exit 0), self check, a fresh first-time-user (goldfish) review, fix, then show nachi. Use the Impeccable skill and an AI-slop pass (owner rules, 2026-11-25).
3. Desktop layout first (owner rule 2026-11-22); also usable at 390 px.
4. Words: "saved connection", "AI agent", "allowed"; never "link", "mark" or "policy" in primary text; "key keeper" and "administrator prompt" explained behind a "?"; at most 120 visible words on the first screen at 1440x900.
5. Every state of the spec (P-10): no key keeper, keeper stopped, policy unreadable, none, some, stale, orphan, 64 allowed, demo, waiting for the prompt, prompt cancelled, not an administrator, helper failed, done.
6. Open it in Chrome for the owner and put a copy on the Desktop (owner rule 2026-11-25); never give him a run command.

## Proof

The file opens by double-click with no server; `precheck.mjs` exits 0; the goldfish review is in `docs/prototypes/reviews/`; the owner's approval is recorded in the owner gate (graph node "OWNER BL-1007 B prototype approval"), not by this packet.

## Depends on

P-10 (the states come from the spec). Not P-11: a prototype is not product code, so it may be built while the design is reviewed; but the owner is shown it only after the P-11 verdict if the verdict changes the flow (then the file is changed first).

## Eval

1. `ls docs/prototypes/ai-readable-switch-PROTOTYPE.html | wc -l` prints 1 and `grep -c 'http://\|https://' docs/prototypes/ai-readable-switch-PROTOTYPE.html` prints 0 (no network, no outside file).
2. `node tools/prototypes/precheck.mjs docs/prototypes/ai-readable-switch-PROTOTYPE.html` exits 0.
3. `ls docs/prototypes/reviews/bl-1007-switch-* | wc -l` is at least 1 (the goldfish review).
4. `git diff --name-only $BASE..HEAD | grep -v '^docs/prototypes/' | wc -l` prints 0 and `git diff --name-only $BASE..HEAD | grep -c 'docs/prototypes/registry.json'` prints 0.
5. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis sources ai-readable mark`, `unmark`, `list` (exist; the screen is their window twin; the prototype changes nothing).
- MCP: `no: a prototype file, and the mark grants an AI access.`
- Code mode: `no: a prototype file, and the mark grants an AI access.`
