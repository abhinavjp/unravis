# P-11 coverage-live-proof: read it on real data and tick the backlog

Wave W2 (after the build merges). Release rc.84 or rc.85. Risk: low. Who: the builder for the read-only steps; the OWNER for any step that writes or needs Salt rights.

## Outcome
The item is ticked only with live evidence: the screen, the CLI, the MCP tool and the reader show the same rows on the owner's real data, and the live finding (events stale on a fresh host) is gone.

## Write scope
- `docs/BACKLOG.md` (tick BL-1005 and add the live evidence line; add new items found)
- `docs/blackbox/LIVE-CHECK-2026-12-06.md` (append a "2026-12-xx re-check" block, do not edit older text)

## Must not change
Code. Any remote host. No write without the owner's own typed message (a stop-the-recorder test is a write).

## Changes (steps)
1. Builder, read only, on the owner PC with the installed rc: `unravis blackbox coverage --host web -o json` and `unravis blackbox coverage --host "This PC" -o json`; MCP `blackbox_get_coverage` through the app; `unravis ops coverage --from ... --to ... --json`; open the screen from the status pop-up and from the charts page. Compare: same rows, same statuses.
2. Check the finding: `events` is `quiet` and not stale while `host_metrics` is under 5 minutes.
3. Check the SQL line on This PC against `unravis-blackbox sql-status` (read-only, on this PC).
4. OWNER step A: allow the Salt reader on BG-SRV-UK-01 again (user `rcagent` was refused `cmd.run`, live check 6 Dec), then the builder reads `blackbox coverage --host BG-SRV-UK-01`. Until then write "UK-01 not read" in the item.
5. OWNER step B (a write, owner's own typed go): stop a non-Live test recorder for 6 minutes, see every row `Stopped` within 5 minutes, start it again (R7 done-when). Not done by the builder.
6. After BL-1008 is live: check the `services` row on a host with the service group.

## Proof
The evidence block in `docs/blackbox/LIVE-CHECK-2026-12-06.md` and the tick text with "verified on live data: X; not verified: Y".

## Depends on
P-02, P-03, P-04, P-09, P-10; P-06 for step 6; owner steps A and B.

## Eval
1. `grep -c "BL-1005" docs/BACKLOG.md` is at least 1 and the BL-1005 line contains `verified on live data` (`grep "BL-1005" docs/BACKLOG.md | grep -c "verified on live data"` prints 1).
2. `grep -c "re-check" docs/blackbox/LIVE-CHECK-2026-12-06.md` is at least 1.
3. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
4. `LIVE:` on the owner PC, `unravis blackbox coverage --host web -o json` prints `dataTypes` with `events` where `.stale` is `false` while `host_metrics.lagSeconds` is below 300.
5. `LIVE:` the same `dataTypes` statuses appear in `unravis ops coverage ... --json` for the same window (file reader).

## Parity
- CLI: `unravis blackbox coverage` and `unravis ops coverage` (exist).
- MCP: `blackbox_get_coverage` and `ops_coverage` (exist).
- Code mode: `unravis.blackbox_get_coverage` and `unravis.ops_coverage` (exist).
Eval 4 and 5 are live reads of two doors; the Go parity tests of P-02 to P-04 are the non-live proof.
