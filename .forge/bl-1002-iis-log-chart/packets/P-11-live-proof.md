# P-11 Live proof on BG-SRV-UK-01 and tick

Wave W2 (after the build merged to develop and installed). Release rc.85. Risk medium: the proof can fail on real IIS (formats, permissions). Read-only on the server.

## Outcome
The owner sees the cards on live UK-01 numbers and agrees with them. `docs/BACKLOG.md` BL-1002 is ticked with Path, Test and "live-verified" only after that. The record states what was and was not proven.

## Write scope
- `docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` (second section)
- `docs/BACKLOG.md` (the BL-1002 line only)

## Must not change
- Any product file; any server setting. No remote write: if UK-01's recorder must be updated, the owner types that himself, and this packet waits.

## Changes
1. With the built app open on the owner's PC, Open charts for UK-01, last hour, group "IIS request logs". Record screenshots (ids only, no customer text).
2. REQ-024: the site's recorded requests for one chosen quarter hour equal the line count of that site's log for the same quarter hour (owner's own count or the read-only remote read of P-05); exact 5xx equal the status counts; a time-taken above 5 s count equals the file's count.
3. Doors: `unravis blackbox series --host BG-SRV-UK-01 --group iisLog.W3SVC<id> -o json` and the MCP tool return the keys the card draws (diff against the fixture).
4. Lane: import the UK-01 recording into a case, open the lane (P-08). Check picker: on this PC, untick and read back (P-10).
5. Tick BL-1002 only when 1 to 4 pass; otherwise write what failed.

## Proof
This is the proof.

## Depends on
P-01 to P-10, P-12; owner's time.

## Eval
1. `grep -c "REQ-024" docs/blackbox/LIVE-CHECK-IISLOG-2026-12.md` is at least 2.
2. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0 (a ticked item needs Path, Test and a live tag).
3. `grep -n "BL-1002" docs/BACKLOG.md | grep -c "live-verified"` is at least 1 once ticked.
4. LIVE: host BG-SRV-UK-01, `unravis blackbox series --host BG-SRV-UK-01 --start <T> --end <T+15m> --group iisLog.W3SVC<id> -o json` has a `requests` line whose points sum within 1 of the log-file line count for the same minutes.

## Parity
- CLI: `unravis blackbox series --group iisLog.W3SVC<id>`
- MCP: `blackbox_get_series`
- Code mode: `unravis.blackbox_get_series`
Eval: item 4 and step 3 compare the three doors with the card.
