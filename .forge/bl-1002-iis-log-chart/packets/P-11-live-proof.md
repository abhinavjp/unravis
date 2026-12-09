# P-11 Live proof on BG-SRV-UK-01 and tick

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W2 (after the build merged to develop and installed). Release rc.85. Risk medium: the proof can fail on real IIS (formats, permissions). Read-only on the server.

## Outcome
The owner sees the cards on live UK-01 numbers and agrees with them. `docs/BACKLOG.md` BL-1002 is ticked with Path, Test and "live-verified" only after that. The record states what was and was not proven.

## Write scope
- `docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` (second section)
- `docs/BACKLOG.md` (the BL-1002 line only)

## Must not change
- Any product file; any server setting. No remote write: if UK-01's recorder must be updated, the owner types that himself, and this packet waits.

## Changes
0. Needs a saved Blackbox named exactly `BG-SRV-UK-01` (`unravis blackbox status -o json` lists it); if none, use `--id <id>` of the pulled copy or stop and ask the owner to save it.
1. With the built app open on the owner's PC, Open charts for UK-01, last hour, group "IIS request logs". Record screenshots (ids only, no customer text).
2. REQ-024: the site's recorded requests for one chosen quarter hour equal the line count of that site's log for the same quarter hour (owner's own count or the read-only remote read of P-05); exact 5xx equal the status counts; a time-taken above 5 s count equals the file's count.
3. Doors: `unravis blackbox series --host BG-SRV-UK-01 --group iisLog.W3SVC<id> -o json` and the MCP tool return the keys the card draws (diff against the fixture).
4. Lane: import the UK-01 recording into a case, open the lane (P-08). Check picker: on this PC, untick and read back (P-10).
5. Write one result table in the record, one row per step 1 to 4, each row ending `| PASS |`, `| FAIL |` or `| SKIPPED |` with a reason. Tick BL-1002 only when all four rows say PASS. The tick goes in its own small PR (SHARED-RULES R8; on a conflict in `docs/BACKLOG.md` keep both sides). Otherwise write what failed and open a backlog item.

## Proof
This is the proof.

## Depends on
P-01 to P-10, P-12, P-14 (when D-1 is A); owner's time. No lane file.

## Eval
1. `grep -c "REQ-024" docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` is at least 2, `grep -c '^| [1-4] .*| PASS |' docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` prints 4 and `grep -c '| FAIL |' docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` prints 0 (a failed run cannot pass this eval).
2. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0 (a ticked item needs Path, Test and a live tag).
3. `grep -n "BL-1002" docs/BACKLOG.md | grep -c "live-verified"` is at least 1 once ticked.
4. `grep -c -i -E 'password|token|secret' docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` prints 0.
5. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).
6. LIVE: host BG-SRV-UK-01, `unravis blackbox series --host BG-SRV-UK-01 --start <T> --end <T+15m> --group iisLog.W3SVC<id> -o json` has a `requests` line whose points sum within 1 of the log-file line count for the same minutes.

## Parity
- CLI: `unravis blackbox series --group iisLog.W3SVC<id>`
- MCP: `blackbox_get_series`
- Code mode: `unravis.blackbox_get_series`
Eval: item 6 and step 3 compare the three doors with the card.
