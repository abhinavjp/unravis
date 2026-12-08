# P-07 live-proof (owner's PC)

Wave W2. Risk low. Credentials: none are read; the real Save writes the owner's own source links, so **it needs the owner's own typed message**. Targets: the rc that carries the build (rc.85).

## Outcome

A written record that the screen works on the real data path: real saved connections, the owner's real list, Check equal to the CLI, Save (by the owner), and a second Check showing `already-saved`. Only this record lets the item be ticked.

## Write scope

- `docs/sources/LIVE-CHECK-BL-1006.md` (new; PASS, FAIL or SKIPPED per step, with the evidence lines)

## Must not change

`docs/BACKLOG.md` (the integrator ticks it after reading the record, owner rule 2026-11-12), product code, the owner's saved files (except through the Save the owner presses).

## Changes

1. Install the merged build locally (no tag, no release; owner rule 2026-11-06). Start the app.
2. Open the screen from home by the click path of the PR. Press "Start from my saved connections".
3. The owner (or the builder with the owner's real list file) pastes the real list of about 30 entries. Press Check.
4. In a terminal on the same PC run `unravis sources import-list --file F -o json` (no `--yes`) and compare `data.counts`, `data.links`, `data.maxOpen` and each row's `status` with the screen. Record both.
5. Save: only after the owner types his own go in chat. Exact message wording is his; the builder never presses Save for him and never passes `--yes` on his behalf. After the owner presses Save, record the counts line.
6. Press Check again with the same text. Every saved row must read `already-saved`; counts unchanged.
7. Restart the app, start tracing, and record that the saved sources open (up to 8) and the rest stay saved; record whether `audit_list_sources` (MCP) lists only the open ones (settles `UNVERIFIED` in context finding 2 and decision D-1).
8. Write PASS, FAIL or SKIPPED for each step with the evidence in `docs/sources/LIVE-CHECK-BL-1006.md`.

No remote write, no Salt, no server is touched.

## Proof

The record file. Anything not run is SKIPPED with the reason; nothing is claimed that was not run (`CLAUDE.md`: say plainly what is verified on live data and what is not).

## Depends on

P-05, P-06 verdict GO, the merged build installed, the owner's real list, the owner's own typed message for the Save.

## Eval

1. `test -f docs/sources/LIVE-CHECK-BL-1006.md` exits 0.
2. `grep -c "^| [1-8] .*| \(PASS\|FAIL\|SKIPPED\) |" docs/sources/LIVE-CHECK-BL-1006.md` prints 8 (one result row per step; the file uses a table with the step number first).
3. `LIVE: on the owner's PC` `unravis sources import-list --file F -o json` prints `data.counts["already-saved"]` equal to the number of rows the owner saved, and exit code 0 (run after step 5; read-only: no `--yes`).
4. `LIVE: on the owner's PC` the same dry run before step 5 exits 6 or 7 and the counts equal the screen's (read-only).
5. `grep -c "owner typed" docs/sources/LIVE-CHECK-BL-1006.md` is at least 1 (the record quotes that the Save followed his own message).

A live check is never the only eval of a packet: Evals 1, 2 and 5 are file checks.

## Parity

- CLI: `unravis sources import-list --file FILE [--yes]` (used in steps 4 and 6).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: step 4 is the proof that the screen and the CLI return the same rows and counts on live data.
