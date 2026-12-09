# P-04 BL-816: choose the qhash candidates by recent change, not lifetime total (GATED)

> **Update 2026-12-08 (owner decision BL-1004 D-7 A).** The owner accepted finding F-02 of the security review record: the plan-cache read `bb:qhash` is acceptable in **Deep mode only**, with five guard rails (Deep only; measured on the target server first; switched back off if the measured cost is not small; no change of cadence or cap without a new footprint record; the owner's written acceptance beside BL-102). The 2026-11-13 BL-102 rejection is reversed for this one read (reversal recorded in `docs/research/blackbox-sql-security-review.md`, `docs/BACKLOG.md` BL-102 and the record's section "Owner decision on F-02"). This answer does not decide D-5 and does not make this packet buildable; it only means the `bb:qhash` read itself is accepted. A changed candidate order (this packet) is a new statement text and needs its own Opus addendum, as written below.

Item folder: `.forge/bl-1004-sql-deadlocks-top-statements/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `pwsh` excepted). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W2 (gated). NOT built unless decision D-5 is option B AND P-00's verdict allows an allowlist change AND live numbers from P-08 show a missed hot statement. Release: rc.85 (if it is built at all). Risk: high (changes an allowlisted SQL statement).

BL-816 verdict (`context.md`): ranking by change is built on the read side and inside `Decode`; only the SQL candidate order (`ORDER BY SUM(total_worker_time) DESC`, `TOP 51`, `extras_qhash.go:48`) is cumulative. This packet is the missing part, kept behind the budget "zero extra statements, same row cap".

## Outcome

`bb:qhash` still sends one statement and at most 51 rows, but the rows are chosen so that a statement that only just became hot is not hidden behind old lifetime totals. Candidate rule (to confirm with the reviewer and with UK-01 numbers): order by CPU per second of plan age, `SUM(total_worker_time) * 1.0 / NULLIF(DATEDIFF(second, MIN(creation_time), SYSDATETIME()), 0) DESC`, ties by the hashes. Nothing else changes: same columns, same cap, same cadence.

## Write scope

- `internal/bbsql/extras_qhash.go` (the `ORDER BY` text and the "Known limits" comment).
- `internal/bbsql/extras_qhash_test.go` (new tests only, no edits to existing ones).
- `internal/bbsql/allowlist_test.go` (one lint test for the new text, if `creation_time` or `DATEDIFF` needs a rule change).
- `docs/blackbox/BL-816-footprint.md` (replace the last paragraph "Limit kept on purpose").
- `docs/blackbox/BL-810-822-security-review-record.md` (an addendum section `## Addendum: BL-816 order`, written by the Opus reviewer, not the builder).

## Must not change

Number of statements, `CapQHash`, cadence, projection, `lintApprovedFrom`, any other statement, the read side (`internal/blackbox`, `internal/server`), the series keys.

## Changes

1. Replace the `ORDER BY` only; keep `TOP 51`. Keep `creation_time` out of the projection (it is not sent).
2. Update the header comment: the limit "keeps the TOP 50 pairs by CUMULATIVE CPU" becomes the new rule and its known weakness (a plan compiled recently has a short age, so a brief burst can outrank a steady heavy statement).
3. Tests: the lint accepts the exact text; `TestXQStatementContract` and `TestXQCapKeepsCapAndTruncates` still hold; a new `TestXQCandidateOrderIsPinned` compares the text with a constant and checks that `creation_time` is not selected.
4. The reviewer writes the addendum before the merge.

## Proof

Fake-row tests plus the lint. Whether it helps is shown only on UK-01: after P-08 the owner or the agent reads `unravis blackbox series --group sqlDmv.qhash` for a window in which a known newly hot statement ran and sees it in `topStatements`.

## Depends on

Needs D-5 answered B by the owner (`decisions.md` Status `answered`; no building for the recommendation here, because the recommendation is not to build); P-00 verdict not `fail`; P-08 live data showing the miss (or the owner's go anyway). P-01 and P-02 merged. No merge lane (`internal/bbsql/**` is in no lane).

## Eval

1. `go test ./internal/bbsql -count=1` exits 0.
2. `go test ./internal/bbsql -run 'TestXQCandidateOrderIsPinned|TestLintC2|TestXQStatementContract|TestXQCapKeepsCapAndTruncates' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints at least 4 (`TestLintC2`, `TestXQStatementContract` and `TestXQCapKeepsCapAndTruncates` exist today; `TestXQCandidateOrderIsPinned` is created here: `grep -c '^func TestXQCandidateOrderIsPinned' internal/bbsql/extras_qhash_test.go` prints 1).
3. `grep -c 'SELECT TOP 51' internal/bbsql/extras_qhash.go` prints 1 and `grep -c 'ORDER BY SUM(total_worker_time) DESC' internal/bbsql/extras_qhash.go` prints 0.
4. `grep -c '^## Addendum: BL-816 order' docs/blackbox/BL-810-822-security-review-record.md` prints 1 and `grep -cE '^VERDICT: (pass|pass with conditions|fail)$' docs/blackbox/BL-810-822-security-review-record.md` prints 1.
5. Footprint: `grep -c 'zero extra statements' docs/blackbox/BL-816-footprint.md` prints at least 1 and `grep -c 'CapQHash = 50' docs/blackbox/BL-816-footprint.md` at least 1.
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0, and only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e internal/bbsql/extras_qhash.go -e internal/bbsql/extras_qhash_test.go -e internal/bbsql/allowlist_test.go -e docs/blackbox/BL-816-footprint.md -e docs/blackbox/BL-810-822-security-review-record.md | wc -l` prints 0.
7. LIVE (after P-08, not the only eval; needs a saved Blackbox named exactly `BG-SRV-UK-01`, check with `unravis blackbox status -o json`, else use `--id <id>` of the pulled copy or ask the owner to save it): `unravis blackbox series --host BG-SRV-UK-01 --group sqlDmv.qhash --start <T0> --end <T1> -o json` exits 0 and the JSON has a non-empty `sql.topStatements`.

## Parity

- CLI: no: the change is inside the recorder's SQL ordering; the existing `unravis blackbox series --group sqlDmv.qhash` shows the result
- MCP: no: the change is inside the recorder's SQL ordering; `blackbox_get_series` shows the result unchanged
- Code mode: no: the change is inside the recorder's SQL ordering; `blackbox_get_series` shows the result unchanged
