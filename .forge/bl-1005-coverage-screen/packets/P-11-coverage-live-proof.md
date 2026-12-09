# P-11 coverage-live-proof: read it on real data and tick the backlog

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `LIVE:` are run by hand on the owner PC). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W2 (after P-02, P-03, P-04, P-09, P-10 are merged; P-06 for step 6). Release rc.85 (docs only, no code). Risk: low. Who: the builder for the read-only steps (SHARED-RULES R7: LIVE reads); the OWNER for any step that writes or needs Salt rights (an owner-typed message). Two small pull requests (SHARED-RULES R8): PR 1 holds the evidence file, PR 2 holds only the tick in `docs/BACKLOG.md`; on a conflict in `docs/BACKLOG.md` keep both sides (union).

## Outcome
The item is ticked only with live evidence: the screen, the CLI, the MCP tool and the file reader show the same rows on the owner's real data, and the live finding (events stale on a fresh host) is gone. What could not be read live stays unticked with a plain reason.

## Write scope
- PR 1: `docs/blackbox/LIVE-CHECK-BL-1005.md` (new: one `RESULT:` line per step, `PASS`, `FAIL` or `NOT RUN` with the reason, the command and the UTC time) and `docs/blackbox/LIVE-CHECK-2026-12-06.md` (append a "2026-12-xx re-check" block pointing to the new file; do not edit older text)
- PR 2: `docs/BACKLOG.md` (tick BL-1005 only as the evidence file allows; add the new items found)

## Must not change
Code. Any remote host. No write without the owner's own typed message (a stop-the-recorder test is a write). Evidence files hold no password, no path to a user folder, no connection string, no event text and no customer data: host names and counts only, scrubbed before commit (Eval 6).

## Changes
1. Builder, read only, on the owner PC with the installed rc: `unravis blackbox coverage --host web -o json` and `unravis blackbox coverage -o json` (This PC); MCP `blackbox_get_coverage` through the app; `unravis ops coverage --from <24 h ago UTC> --to <now UTC> --json`; open the screen from the status pop-up and from the charts page. Compare: same rows, same statuses, same `say`. Write `RESULT: step 1 PASS` or `FAIL` with the differing row.
2. Check the finding: `events` is `quiet` and not stale while `host_metrics` is under 5 minutes.
3. Check the SQL line on This PC against `unravis-blackbox sql-status` (read-only, on this PC).
4. Needs a saved Blackbox named exactly `BG-SRV-UK-01` (the host name is matched exactly, ignoring case; check with `unravis blackbox status -o json`). If none is saved, use `--id <id>` of the pulled copy, or stop and ask the owner to save it. OWNER step A: allow the Salt reader on BG-SRV-UK-01 again (user `rcagent` was refused `cmd.run`, live check 6 Dec), then the builder reads `blackbox coverage --host BG-SRV-UK-01`. Until then write `RESULT: step 4 NOT RUN` with "UK-01 not read" in the item. Before the read, the builder writes the host name it read and the install state (`Live`) in the file.
5. OWNER step B (a write, the owner's own typed go, on a non-Live test recorder only): stop it for 6 minutes, see every row `Stopped` within 5 minutes on the screen and the CLI, start it again (R7 done-when). The evidence line carries the owner's message id and time. Not done by the builder.
6. Saved copy and clock (REQ-016, REQ-017, read only): on a pulled folder Blackbox on this PC (it holds `pull-record.json`), `unravis blackbox coverage --id <that Blackbox> -o json` shows `copy.pulledThrough`; the screen headline reads "Saved copy. Last pulled ... UTC." If no pulled folder exists, `RESULT: step 6 NOT RUN`. The clock case is not tested live (it needs a wrong PC clock): it stays proven by the P-02 and P-04 tests, and the file says so.
7. After BL-1008 is live: check the `services` row on a host with the service group, and that its group name is the one `coverage.TypeOfGroup` maps. If BL-1008 is not live, `RESULT: step 7 NOT RUN`.

## Proof
The evidence block in `docs/blackbox/LIVE-CHECK-BL-1005.md` and the tick text "verified on live data: X; not verified: Y".

## Depends on
- P-02, P-03, P-04, P-09, P-10 merged; P-06 for step 7; owner steps A and B.
- No merge lane (documents only). `docs/BACKLOG.md` is edited by every item's tick PR: rebase on develop first.

## Eval
1. PR 1 file exists and is complete: `test -f docs/blackbox/LIVE-CHECK-BL-1005.md` exits 0 and `grep -c '^RESULT: step [1-7] ' docs/blackbox/LIVE-CHECK-BL-1005.md` prints 7.
2. PR 1 touches only its two files: `git diff --name-only $BASE..HEAD | grep -vxF -e docs/blackbox/LIVE-CHECK-BL-1005.md -e docs/blackbox/LIVE-CHECK-2026-12-06.md | wc -l` prints 0, and `grep -c 're-check' docs/blackbox/LIVE-CHECK-2026-12-06.md` is at least 1.
3. PR 2 touches only the backlog: `git diff --name-only $BASE..HEAD | sort` prints exactly `docs/BACKLOG.md`.
4. A tick needs evidence: if `git diff $BASE..HEAD -- docs/BACKLOG.md | grep -cE '^\+.*\[x\].*BL-1005'` prints 1, then `grep -cE '^RESULT: step (1|2|3) PASS' docs/blackbox/LIVE-CHECK-BL-1005.md` prints 3 and the tick line contains `verified on live data` and `not verified:` (`git diff $BASE..HEAD -- docs/BACKLOG.md | grep -E '^\+.*BL-1005' | grep -c 'verified on live data'` prints 1). If any of steps 1 to 3 is not `PASS`, the diff has no `[x]` for BL-1005 and holds a line `Not yet live: <step and reason>` (`git diff $BASE..HEAD -- docs/BACKLOG.md | grep -c '^+.*Not yet live:'` prints at least 1).
5. Steps NOT RUN or FAILED are named in the tick text after `not verified:`: `comm -3 <(git diff $BASE..HEAD -- docs/BACKLOG.md | grep '^+.*BL-1005' | sed 's/.*not verified://' | grep -oE 'step [1-7]' | sort -u) <(grep -E '^RESULT: step [1-7] (NOT RUN|FAIL)' docs/blackbox/LIVE-CHECK-BL-1005.md | grep -oE 'step [1-7]' | sort -u) | wc -l` prints 0 (both lists are the same set), and `git diff $BASE..HEAD -- docs/BACKLOG.md | grep -c '^+.*not verified:'` prints 1.
6. No secret or personal path in the evidence: `grep -ciE 'password|connectionstring|c:/users|c:.users|secret' docs/blackbox/LIVE-CHECK-BL-1005.md` prints 0.
7. `LIVE:` on the owner PC, `unravis blackbox coverage --host web -o json` prints `dataTypes` with `events` where `.stale` is `false` while `host_metrics.lagSeconds` is below 300 (the same check as step 2; paste the two numbers).
8. `LIVE:` the same `dataTypes` statuses appear in `unravis ops coverage ... --json` for the same window (file reader; step 1).
9. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0 on each PR.

## Parity
- CLI: `unravis blackbox coverage --host web` and `unravis ops coverage --from 2026-01-01T00:00:00Z --to 2026-01-02T00:00:00Z` (exist)
- MCP: `blackbox_get_coverage` and `ops_coverage` (exist)
- Code mode: `unravis.blackbox_get_coverage` and `unravis.ops_coverage` (exist)
Eval 7 and 8 are live reads of two doors; the Go parity tests of P-02 to P-04 are the non-live proof.
