# P-10 Live proof on BG-SRV-UK-01 and tick

Wave W2 (after P-08, P-09 merged and built). Release rc.85. Risk medium. Needs the owner's time.

## Outcome
The card shows live UK-01 pool names and numbers; one chosen minute matches Perfmon within one reading; the three doors return the same labelled lines; the empty-queue behaviour and the units are written down; BL-1003 is ticked in `docs/BACKLOG.md` only after this.

## Write scope
- `docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` (second section; P-01 wrote the first)
- `docs/BACKLOG.md` (the BL-1003 line only, and the corrected item text for the Integrated-mode note)

## Must not change
- Product code. No remote write: if the recorder on UK-01 lacks the `http` group or the build, an update is a remote write and needs the owner's own typed message; the agent stops that step and says so.

## Changes
1. Read-only series read for the same hour: `unravis blackbox series --host BG-SRV-UK-01 --start <T> --end <T+1h> --group http -o json`; list pool names, labels, units.
2. The owner opens Perfmon, `HTTP Service Request Queues`, and reads the same minute for one pool (or runs the one-line `typeperf` himself); the agent records the numbers side by side.
3. The owner looks at the card and answers: names plain, caption true, no zeros where nothing was read. Record his answer in the file.
4. Check the same lines through MCP and Code mode (the tools exist in this session): `blackbox_get_series` with `["http"]`.
5. Tick BL-1003 only if the numbers match and the unit statement of P-03 is confirmed; otherwise list what is not verified.

## Proof
The side-by-side table in the live-check file.

## Depends on
P-08, P-09, P-03 (units), P-01.

## Eval
1. `grep -c "Perfmon" docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` is at least 2.
2. `grep -c -E "^\| .*(match|differs)" docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` is at least 1 (a result row).
3. `grep -n "BL-1003" docs/BACKLOG.md | grep -c "\[x\]"` prints 1 only after the table shows a match; otherwise 0.
4. `grep -c -i "Integrated" docs/BACKLOG.md` for the BL-1003 line no longer ties the note to the pool queue (`grep -n "BL-1003" docs/BACKLOG.md | grep -c -i "pool.*Integrated"` prints 0).
5. LIVE: host BG-SRV-UK-01, `--group http` returns at least one pool line with its plain label through the CLI and through `blackbox_get_series`.
6. `grep -c -i -E "password|token|secret" docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` prints 0.

## Parity
- CLI: `unravis blackbox series --group http`
- MCP: `blackbox_get_series` (group `http`)
- Code mode: `unravis.blackbox_get_series`
Eval: item 5 reads the CLI and the MCP tool on the live host; the Code mode name is checked by P-04's declaration test.
