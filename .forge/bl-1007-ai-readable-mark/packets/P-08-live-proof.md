# P-08 live-proof (owner's PC)

> **HELD 2026-12-08 (owner answered BL-1007 D-1 B).** This packet was written for the A design (a prepared command, no switch in the window). It is superseded by the B plan (P-10 to P-20) and is NOT built. It stays here for reference: P-10 decides what carries over, and P-13 and P-16 carry over the read helper, the read route and the web library. It has no place in the dependency graph.

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W2. Release: rc.85 (the rc that carries the build). Risk low. Credentials: none are read. **The mark and the unmark are changes to the owner's own security policy: only the owner runs them, in his own terminal opened as administrator, after his own typed message in chat. No AI and no builder runs `mark` or `unmark`, ever.**

## Outcome

A written record that the screen works on the real data path: the real key keeper, the owner's real saved MongoDB connections, the state equal to the CLI, an allowed setting made by the owner, the effect read through `ops_live`, and the take-away. Only this record lets the item be ticked, and the tick is made in a small separate PR (SHARED-RULES R8). The record says plainly what was verified on live data and what was not.

## Write scope

- `docs/ops/LIVE-CHECK-BL-1007.md` (new; PASS, FAIL or SKIPPED per step, with the evidence lines; ids and counts only)
- `docs/BACKLOG.md` (in a SEPARATE small PR after the record is merged: the BL-1007 line is ticked only for what the PASS steps proved; on a merge conflict keep both sides, SHARED-RULES R8)

## Must not change

Product code, the keeper's policy file (except through the owner's own commands). In the record PR: `docs/BACKLOG.md`.

## Changes

1. Install the merged build locally (no tag, no release; owner rule 2026-11-06). Confirm the key keeper service is running (the shared install).
2. Open the Connections page from home. Record the state of each MongoDB row as counts (how many not allowed, allowed, out of date). In a terminal on the same PC run `unravis sources ai-readable list -o json` (read only; it needs no administrator) and compare the counts and each row's state with the screen; record equal or not equal.
3. On the screen choose one source, a database, a collection and one or two reads. Press "Copy the command". Also open Use settings on the same saved connection and record whether the warning of REQ-022 showed once the setting was allowed (step 5 first, if it was not allowed before).
4. **Owner only.** The owner types his go in chat. He opens a terminal as administrator, pastes the command and runs it. The builder does not touch that terminal.
5. The owner presses "I ran it". The card shows allowed with date and change number.
6. Read through the agent door (read only): `unravis ops live --source ID --op coverage -o json` answers; MCP `ops_live` answers for the same source.
7. **Owner only.** After a second typed go, he runs the take-away command the screen prepared, in his terminal opened as administrator. The screen shows not allowed.
8. `unravis ops live --source ID --op coverage` is refused with the one fixed sentence (`internal/clicore/cmdtree/sources_aireadable.go:30-52`).
9. Record where the key keeper's audit line is and that it names the administrator's id for steps 4 and 7 (settles `UNVERIFIED` of `context.md` finding 7 and of the audit log's place). This step may be SKIPPED with its reason.
10. Scrub and write: the record holds ids, counts and statuses only, never a connection label, database name, collection name, address or secret (SHARED-RULES R7). Write PASS, FAIL or SKIPPED for each step in `docs/ops/LIVE-CHECK-BL-1007.md`, and quote each owner message of steps 4 and 7 on its row as "owner typed (chat message of YYYY-MM-DD HH:MM UTC)". Also record which of the eight reads the RC Agent needs (settles that `UNVERIFIED`) and whether his 30 sources sit on separate saved connections (D-2), as counts and yes or no.

No remote write, no Salt, no server is touched. Anything on a real server stays with BL-990 and BL-991.

## Proof

The record file. Anything not run is SKIPPED with the reason; nothing is claimed that was not run (`CLAUDE.md`: say plainly what is verified on live data and what is not).

## Depends on

P-06, P-07 verdict GO, the merged build installed, the owner's real saved MongoDB connections, the owner's own typed messages for steps 4 and 7. Lane place (SHARED-RULES R1): the BACKLOG tick PR is the only one of this item that touches `docs/BACKLOG.md`.

## Eval

1. `test -f docs/ops/LIVE-CHECK-BL-1007.md` exits 0.
2. `grep -c "^| \([1-9]\|10\) .*| \(PASS\|FAIL\|SKIPPED\) |" docs/ops/LIVE-CHECK-BL-1007.md` prints 10 (one result row per step; the step number comes first).
3. `grep -c "^| \([1-9]\|10\) .*| FAIL |" docs/ops/LIVE-CHECK-BL-1007.md` prints 0 (a FAIL stops the item: fix it and run again, or open a backlog item and do not tick), and `grep -c "^| \([1-8]\|10\) .*| PASS |" docs/ops/LIVE-CHECK-BL-1007.md` prints 9 (steps 1 to 8 and the scrub row 10 must PASS; step 9 may be SKIPPED with a reason).
4. `grep -cE "^\| (4|7) .*owner typed \(chat message of 20[0-9]{2}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2} UTC\)" docs/ops/LIVE-CHECK-BL-1007.md` prints 2 (the mark and the take-away each followed his own message, with its time).
5. `grep -ciE "password|token|secret|mongodb://|mongodb\+srv://" docs/ops/LIVE-CHECK-BL-1007.md` prints 0, and `grep -cFf <labels file> docs/ops/LIVE-CHECK-BL-1007.md` prints 0, where `<labels file>` is a temporary file OUTSIDE the repository with one saved connection label, database name and collection name of the owner's list per line (written by the builder from `unravis sources ai-readable list -o json`, deleted afterwards).
6. `LIVE: on the owner's PC` `unravis sources ai-readable list -o json` run after step 5 prints the source as allowed and current, and after step 7 prints it as not allowed (read only).
7. `LIVE: on the owner's PC` `unravis ops live --source ID --op coverage -o json` exits 0 between steps 5 and 7 and is refused after step 7 (read only).
8. In the separate tick PR: `git diff --name-only $BASE..HEAD` prints only `docs/BACKLOG.md`, and `grep -c "^- \[x\] \*\*BL-1007\*\*" docs/BACKLOG.md` prints 1 only when Eval 3 holds (otherwise it prints 0 and the line stays open). `$BASE` = the `Base: <sha>` line of the packet's first commit (SHARED-RULES R3).

A live check is never the only eval of a packet: Evals 1 to 5 are file checks.

## Parity

- CLI: `unravis sources ai-readable list` and `unravis ops live` (used in steps 2, 6 and 8; the owner runs `mark` and `unmark`).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.` `ops_live` reads only (step 6).
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: steps 6 and 8 are the proof that the effect is readable through the agent doors and that the denial after take-away is enforced on live data.
