# P-07 live-proof (owner's PC)

> **Changed 2026-12-08 (owner, wizard round 4 answer C: no Bulk add screen).** There is no screen to prove. The live proof now proves the command line path on the real data path: `unravis sources import-list` with the owner own real saved connections and list (a dry run first, then his typed go for the real save, then a second run showing `already-saved`), the route and text mode (P-02), the source manager opening a closed source and closing the least recently used (P-09), the agent listing saved sources (P-10) and the help for the open cap (P-11). It waits for P-02, P-09, P-11 and P-12 and the P-06 verdict. Read any step below that uses the screen (Check, Save, table) as the command line equivalent.

> **Update 2026-12-08.** Step 7 is now a real proof of the owner's answer (D-1 custom): after the restart, an agent-style read of a CLOSED saved source (the owner or builder uses `unravis audit ...` with that source id, read only) opens it; with 8 open, the least recently used closes and the saved list still shows every source; `unravis audit sources list` shows the state of each. Record ids, counts and states only. It also settles the old UNVERIFIED about `audit_list_sources` (verified from code today: it lists open sources only). It waits for P-12.

Item folder: `.forge/bl-1006-bulk-add-sources/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W2. Risk low. Credentials: none are read; the real Save writes the owner's own source links, so **it needs the owner's own typed message**. Release: rc.85 (the rc that carries the build).

## Outcome

A written record that the screen works on the real data path: real saved connections, the owner's real list, Check equal to the command line, Save (by the owner), and a second Check showing `already-saved`. Only this record lets the item be ticked, and the tick is made in a small separate PR (SHARED-RULES R8).

## Write scope

- `docs/sources/LIVE-CHECK-BL-1006.md` (new; PASS, FAIL or SKIPPED per step, with the evidence lines; ids and counts only)
- `docs/BACKLOG.md` (in a SEPARATE small PR after the record is merged: the BL-1006 line is ticked only for what steps 1 to 6 proved; on a merge conflict keep both sides, SHARED-RULES R8)

## Must not change

Product code, the owner's saved files (except through the Save the owner presses). In the record PR: `docs/BACKLOG.md`.

## Changes

1. Install the merged build locally (no tag, no release; owner rule 2026-11-06). Start the app.
2. Open the screen from home by the click path of the PR. Press "Start from my saved connections".
3. The owner (or the builder with the owner's real list file) pastes the real list of about 30 entries. Press Check.
4. In a terminal on the same PC run `unravis sources import-list --file F -o json` (no `--yes`) and compare `data.counts`, `data.links`, `data.maxOpen` and each row's `status` with the screen. Record both as numbers and statuses only.
5. Save: only after the owner types his own go in chat. Exact message wording is his; the builder never presses Save for him and never passes `--yes` on his behalf. After the owner presses Save, record the counts line.
6. Press Check again with the same text. Every saved row must read `already-saved`; counts unchanged.
7. Restart the app, start tracing, and record that the saved sources open (up to 8) and the rest stay saved. Then read one CLOSED saved source through the audit door (`unravis audit` read with that source id): record that it opened, which source was closed to make room, that `unravis audit sources list` shows every saved source with its state, and that the saved list kept the closed one (ids, counts and states only; settles decision D-1). This step may be SKIPPED with its reason.
8. Scrub and write: the record holds ids, counts and statuses only, never a connection label, database name, collection name, address or secret (SHARED-RULES R7). Write PASS, FAIL or SKIPPED for each step with the evidence in `docs/sources/LIVE-CHECK-BL-1006.md`. Quote the owner's message for step 5 as "owner typed (chat message of YYYY-MM-DD HH:MM UTC)".

No remote write, no Salt, no server is touched.

## Proof

The record file. Anything not run is SKIPPED with the reason; nothing is claimed that was not run (`CLAUDE.md`: say plainly what is verified on live data and what is not).

## Depends on

P-05, P-06 verdict GO, the merged build installed, the owner's real list, the owner's own typed message for the Save. Lane place (SHARED-RULES R1): the BACKLOG tick PR is the only one of this item that touches `docs/BACKLOG.md`.

## Eval

1. `test -f docs/sources/LIVE-CHECK-BL-1006.md` exits 0.
2. `grep -c "^| [1-8] .*| \(PASS\|FAIL\|SKIPPED\) |" docs/sources/LIVE-CHECK-BL-1006.md` prints 8 (one result row per step; the file uses a table with the step number first).
3. `grep -c "^| [1-8] .*| FAIL |" docs/sources/LIVE-CHECK-BL-1006.md` prints 0 (a FAIL stops the item: fix it and run again, or open a backlog item and do not tick), and `grep -c "^| [1-68] .*| PASS |" docs/sources/LIVE-CHECK-BL-1006.md` prints 7 (steps 1 to 6 and the scrub row 8 must PASS; step 7 may be SKIPPED with a reason).
4. `grep -cE "owner typed \(chat message of 20[0-9]{2}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2} UTC\)" docs/sources/LIVE-CHECK-BL-1006.md` is at least 1 (the Save followed his own message, with its time).
5. `grep -ciE "password|token|secret|mongodb://|mongodb\+srv://" docs/sources/LIVE-CHECK-BL-1006.md` prints 0, and `grep -cFf <labels file> docs/sources/LIVE-CHECK-BL-1006.md` prints 0, where `<labels file>` is a temporary file OUTSIDE the repository with one saved connection label, database name and collection name of the owner's list per line (written by the builder from the same list, deleted afterwards).
6. `LIVE: on the owner's PC` `unravis sources import-list --file F -o json` prints `data.counts["already-saved"]` equal to the number of rows the owner saved, and exit code 0 (run after step 5; read-only: no `--yes`).
7. `LIVE: on the owner's PC` the same dry run before step 5 exits 6 or 7 and the counts equal the screen's (read-only).
8. In the separate tick PR: `git diff --name-only $BASE..HEAD` prints only `docs/BACKLOG.md`, and `grep -c "^- \[x\] \*\*BL-1006\*\*" docs/BACKLOG.md` prints 1 only when Eval 3 holds (otherwise it prints 0 and the line stays open).

A live check is never the only eval of a packet: Evals 1 to 5 are file checks.

## Parity

- CLI: `unravis sources import-list --file FILE [--yes]` (used in steps 4 and 6).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: step 4 is the proof that the screen and the command line return the same rows and counts on live data.
