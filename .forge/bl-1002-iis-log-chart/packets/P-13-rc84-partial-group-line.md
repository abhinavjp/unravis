# P-13 rc.84 partial-group allowance for the IIS request log item

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 4 (after P-04, the last rc.84 code packet of this item; if D-1 is answered B, after P-03). Release rc.84. Risk low. Added for SHARED-RULES R6 (a feature group that spans rc.84 and rc.85 needs a partial-group allowance, `docs/ci/COMPLETENESS-GATES.md` rule R6).

## Outcome
rc.84 carries the series numbers, flags, site selector and door text of the IIS request log group. The screens, lanes and check row ship in rc.85. The release gate for split features (`tools/release/check-feature-groups.mjs`) is told so and does not stop the promote.

## Write scope
- `tools/release/partial-groups.txt`

## Must not change
- Every other line of that file; `tools/release/check-feature-groups.mjs`; `docs/BACKLOG.md` (ticks are the live-proof packet's job, SHARED-RULES R8).

## Changes
1. Add exactly this one line (format `group | reason | YYYY-MM-DD`, see the header of `tools/release/check-feature-groups.mjs`; the reason holds no `|`):
   `iis-request-log | rc.84 carries the series numbers, flags, site selector and door text (BL-1002 P-01 to P-04 and P-14); the screens, lanes and check row wait for the owner's prototype approval (BL-1011) and ship in rc.85 | 2026-12-31`
2. The BL-1002 item in `docs/BACKLOG.md` has no `Group:` field today (`sed -n 1253p docs/BACKLOG.md | grep -c "Group:"` prints 0), so the checker does not see the group yet. The line is the allowance R6 asks for, ready if a part of the group is given that field. Do not edit the backlog item here.
3. The date is UNVERIFIED as the rc.85 date. The allowance stops covering the group the day after it, and the file says to finish the group instead of renewing.

## Proof
The checker and its own test.

## Depends on
P-04 (or P-03 if P-04 is dropped). `tools/release/partial-groups.txt` is append-only (SHARED-RULES R1b): BL-1003 P-11 and BL-1009 P-17 (conditionally) add their own lines to the same file, and nobody waits for anybody. Rebase on develop and keep every line on a conflict; Eval 1 and 2 count only this packet's line.

## Eval
1. `grep -c '^iis-request-log |' tools/release/partial-groups.txt` prints 1.
2. `awk -F' [|] ' '/^iis-request-log /{print NF}' tools/release/partial-groups.txt` prints 3 (group, reason, date).
3. `node tools/release/check-feature-groups.mjs --today 2026-12-09` exits 0.
4. `node tools/ci/test-check-feature-groups.mjs` exits 0.
5. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: no: release gate data only, no feature
- MCP: no: release gate data only, no feature
- Code mode: no: release gate data only, no feature
