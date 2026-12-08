# P-20 switch-live-proof

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W2-B (new, 2026-12-08), after P-18 and a GO verdict in P-19, on the installed build on the owner's PC. Risk medium. Touches credentials: the real key keeper and a real saved MongoDB connection. Release: rc.85 or later. Model: Sonnet, medium effort. Replaces the held P-08. The owner presses the switch and accepts the Windows prompt himself, after his own typed message; no AI and no builder presses it.

## Outcome

`docs/ops/LIVE-CHECK-BL-1007.md` records, step by step, PASS, FAIL or SKIPPED (with the reason) for the real path, ids and counts only, then a small separate PR ticks the BL-1007 line in `docs/BACKLOG.md` (SHARED-RULES R8: only after the live proof). Owner rule 2026-11-12: nothing is ticked on a mock.

## Write scope

- `docs/ops/LIVE-CHECK-BL-1007.md` (new)
- `docs/BACKLOG.md` (separate PR, only after the record is merged)

## Must not change

Any code. A failing step is recorded as FAIL and goes back to a builder; this packet does not fix.

## Changes

Steps (the owner's saved MongoDB connection; the source named by the owner on the day):

1. Install the merged build locally with the shared install and the key keeper running (builder; no tag, no release).
2. Open the state from home: the screen equals `unravis sources ai-readable list -o json` (builder, read only).
3. The owner chooses a source, database, collection and reads.
4. **The owner only, after his own typed message**: press "Allow", accept the Windows administrator prompt himself.
5. The card shows allowed with the date and the change number (builder reads it).
6. Read through the agent door: `unravis ops live --source ID --op coverage -o json` answers (read only), and MCP `ops_live` answers (builder).
7. Press "Take this away" (**the owner only, after his own typed message**; accept the prompt).
8. `unravis ops live ...` is refused with the one fixed sentence (builder).
9. Cancel the prompt once on purpose (the owner): the setting is unchanged and the screen says so.
10. Where the keeper's audit line is, and that it names the administrator's id for steps 4 and 7 (settles the old UNVERIFIED, context finding 7; may be SKIPPED).
11. With the many-sources question: how many of the owner's sources need an allow step for the RC Agent (settles the D-2 re-ask of P-10; the owner says which of the eight reads it needs, decision D-5).
12. Scrub and write the record (ids and counts only; no address, no password).

## Proof

The record file with a result per step; the BACKLOG tick PR.

## Depends on

P-18 (tests) and P-19 (verdict GO), and the graph gate "OWNER typed remote message (BL-1007 P-20)": the owner's own typed message for steps 4, 7 and 9. If he has not typed it, those steps are SKIPPED with the reason and nothing is ticked.

## Eval

1. `grep -c 'PASS\|FAIL\|SKIPPED' docs/ops/LIVE-CHECK-BL-1007.md` is at least 12 (one result per step).
2. `grep -ci 'password\|mongodb://\|mongodb+srv' docs/ops/LIVE-CHECK-BL-1007.md` prints 0 (nothing secret in the record).
3. `git diff --name-only $BASE..HEAD | grep -vxF docs/ops/LIVE-CHECK-BL-1007.md | wc -l` prints 0 for the record PR; the tick PR changes only `docs/BACKLOG.md`.
4. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
5. LIVE: steps 2, 5, 6 and 8 print the values named above on the owner's PC (read only).

## Parity

- CLI: `unravis sources ai-readable list`, `unravis ops live` (exist; used read only).
- MCP: `ops_live` (exists; used read only, never sets the mark).
- Code mode: `unravis.ops_live` (exists; used read only).
