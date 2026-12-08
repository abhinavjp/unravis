# P-08 live-proof (owner's PC)

Wave W2. Risk low. Credentials: none are read. **The mark and the unmark are changes to the owner's own security policy: only the owner runs them, in his own elevated terminal, after his own typed message in chat. No AI and no builder runs `mark` or `unmark`, ever.** Target: the rc that carries the build (rc.85).

## Outcome

A written record that the screen works on the real data path: the real key keeper, the owner's real saved MongoDB connections, the state equal to the CLI, a mark made by the owner, the effect read through `ops_live`, and the unmark. Only this record lets the item be ticked.

## Write scope

- `docs/ops/LIVE-CHECK-BL-1007.md` (new; PASS, FAIL or SKIPPED per step, with the evidence lines)

## Must not change

`docs/BACKLOG.md` (the integrator ticks it after reading the record, owner rule 2026-11-12), product code, the keeper's policy file (except through the owner's own commands).

## Changes

1. Install the merged build locally (no tag, no release; owner rule 2026-11-06). Confirm the key keeper service is running (the shared install).
2. Open the Connections page from home. Record the state of each MongoDB card. In a terminal on the same PC run `unravis sources ai-readable list -o json` (read only; it needs no administrator) and compare id, state, database, collection, reads and generation with the screen.
3. On the screen choose one source, a database, a collection and one or two reads. Press "Copy the command".
4. **Owner only.** The owner types his go in chat. He opens a terminal as administrator, pastes the command and runs it. The builder does not touch that terminal.
5. The owner presses "I ran it". The card shows allowed with date and change number.
6. Read through the agent door (read only): `unravis ops live --source ID --op coverage -o json` answers; MCP `ops_live` answers for the same source.
7. **Owner only.** After a second typed go, he runs the `unmark` command the screen prepared, in his elevated terminal. The screen shows not allowed.
8. `unravis ops live --source ID --op coverage` is refused with the one fixed sentence (`internal/clicore/cmdtree/sources_aireadable.go:30-52`).
9. Record where the key keeper's audit line is and that it names the administrator's id for steps 4 and 7 (settles `UNVERIFIED` of `context.md` finding 7 and of the audit log's place).
10. Write PASS, FAIL or SKIPPED for each step in `docs/ops/LIVE-CHECK-BL-1007.md`. Also record which of the eight reads the RC Agent needs (settles that `UNVERIFIED`), and whether his 30 sources sit on separate saved connections (D-2).

No remote write, no Salt, no server is touched. Anything on a real server stays with BL-990 and BL-991.

## Proof

The record file. Anything not run is SKIPPED with the reason; nothing is claimed that was not run (`CLAUDE.md`: say plainly what is verified on live data and what is not).

## Depends on

P-06, P-07 verdict GO, the merged build installed, the owner's real saved MongoDB connections, the owner's own typed messages for steps 4 and 7.

## Eval

1. `test -f docs/ops/LIVE-CHECK-BL-1007.md` exits 0.
2. `grep -c "^| [1-9] .*| \(PASS\|FAIL\|SKIPPED\) |\|^| 10 .*| \(PASS\|FAIL\|SKIPPED\) |" docs/ops/LIVE-CHECK-BL-1007.md` prints 10 (one result row per step; the step number comes first).
3. `grep -c "owner typed" docs/ops/LIVE-CHECK-BL-1007.md` is at least 2 (the record quotes that the mark and the unmark each followed his own message).
4. `LIVE: on the owner's PC` `unravis sources ai-readable list -o json` run after step 5 prints the source as marked and current, and after step 7 prints it as not marked (read only).
5. `LIVE: on the owner's PC` `unravis ops live --source ID --op coverage -o json` exits 0 between steps 5 and 7 and is refused after step 7 (read only).
6. `grep -c "builder ran\|AI ran" docs/ops/LIVE-CHECK-BL-1007.md` prints 0 (no AI ran a mark; the record states who did).

A live check is never the only eval of a packet: evals 1, 2, 3 and 6 are file checks.

## Parity

- CLI: `unravis sources ai-readable list` and `unravis ops live` (used in steps 2, 6 and 8; the owner runs `mark` and `unmark`).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.` `ops_live` reads only (step 6).
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: steps 6 and 8 are the proof that the effect is readable through the agent doors and that the denial after unmark is enforced on live data.
