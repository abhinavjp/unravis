# P-10 Live proof on BG-SRV-UK-01 and tick

Item folder: `.forge/bl-1003-iis-queue-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W2 (after P-08, P-09 merged and built). Release rc.85. Risk medium. Needs the owner's time. Read-only on the server.

## Outcome
The card shows live UK-01 pool names and numbers; one chosen minute matches Perfmon within one reading; the three doors return the same labelled lines; the empty-queue behaviour and the units are written down; BL-1003 is ticked in `docs/BACKLOG.md` only after this.

## Write scope
- `docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` (second section; P-01 wrote the first)
- `docs/BACKLOG.md` (the BL-1003 tick line only; the wording of the Integrated-mode note was corrected by P-02)

## Must not change
- Product code. No remote write: if the recorder on UK-01 lacks the `http` group or the build, an update is a remote write (a change made on a Live server) and needs the owner's own typed message; the agent stops that step and says so.

## Changes
0. Needs a saved Blackbox named exactly `BG-SRV-UK-01` (`unravis blackbox status -o json` lists it); if none, use `--id <id>` of the pulled copy or stop and ask the owner to save it.
1. Read-only series read for the same hour: `unravis blackbox series --host BG-SRV-UK-01 --start <T> --end <T+1h> --group http -o json` (T as defined in P-01: the start of the last full UTC hour with traffic); list pool names, labels, units.
2. The owner opens Perfmon, `HTTP Service Request Queues`, and reads the same minute for one pool (or runs the one-line `typeperf` himself); the agent records the numbers side by side.
3. The owner looks at the card and answers: names plain, caption true, no zeros where nothing was read. Record his answer in the file.
4. Check the same lines through MCP and Code mode (the tools exist in this session): `blackbox_get_series` with `["http"]`.
5. Write one result table in the record, one row per step 1 to 4, each row ending `| PASS |`, `| FAIL |` or `| SKIPPED |` with a reason. Tick BL-1003 only when all four rows say PASS and the unit statement of P-03 is confirmed (no `UNVERIFIED` left for the three counters); the tick goes in its own small PR (SHARED-RULES R8; on a conflict in `docs/BACKLOG.md` keep both sides). Otherwise write what failed and open a backlog item; this packet then ends without a tick and its Eval 1 is not met.

## Proof
The side-by-side table in the live-check file.

## Depends on
P-08, P-09, P-03 (units), P-01. Owner's time. No lane file.

## Eval
1. `grep -c '^| [1-4] .*| PASS |' docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` prints 4 and `grep -c '| FAIL |' docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` prints 0 (a failed run cannot pass this eval; the packet is blocked until it does).
2. `grep -c "Perfmon" docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` is at least 2.
3. `grep -c '^- \[x\] \*\*BL-1003\*\*' docs/BACKLOG.md` prints 1 (the tick; before the live check it prints 0, so the packet is not done until it prints 1).
4. `grep -n "BL-1003" docs/BACKLOG.md | grep -c -i "pool.*Integrated"` prints 0 (P-02 corrected the wording; this packet only confirms it).
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0 (a ticked item needs Path, Test and a live tag).
6. `grep -c -i -E 'password|token|secret' docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` prints 0.
7. LIVE: host BG-SRV-UK-01, `unravis blackbox series --host BG-SRV-UK-01 --start <T> --end <T+1h> --group http -o json` returns at least one pool line with its plain label (no label equal to its key), and `blackbox_get_series` with `["http"]` returns the same keys.
8. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox series --group http`
- MCP: `blackbox_get_series` (group `http`)
- Code mode: `unravis.blackbox_get_series`
Eval: item 7 reads the CLI and the MCP tool on the live host; the Code mode name is checked by P-04's declaration test.
