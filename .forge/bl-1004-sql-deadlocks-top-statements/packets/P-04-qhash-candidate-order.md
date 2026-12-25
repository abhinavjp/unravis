# P-04 BL-816: a split candidate list for qhash (25 by total CPU, the rest by CPU per minute since cached)

> **Update 2026-12-23 (owner decision BL-1004 D-5, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4).** The owner did not pick option B ("busiest for its age" for all 51 places), which this packet was written for. The owner picked a new option, a **split list**: the read keeps its cap of 50 statements; the first 25 places go to the statements with the most total CPU, the rest to the statements with the most CPU per minute since their plan was cached, where a plan younger than 5 minutes counts as 5 minutes old so a brand-new plan is not overrated (the 5-minute floor is not in the line the owner approved: the owner approved the round 4 decision page line "split list (25 by total CPU, the rest by CPU per minute since cached)", and the page's details named the 5-minute floor). Same view, same columns, same cap, same 5-minute cadence. It is measured in the UK-01 read-only checks before use (decision D-3 A). If the UK-01 measurement shows a real cost, the statement is switched back to today's list (a one-line change and a new release candidate), without asking the owner again; Deep is not turned on with the split list until the measurement passes. Today's list is the 50 with the most total CPU, and the panel sentence is reworded to today's words. This packet was rewritten to that answer on 2026-12-25; the gate "only if D-5 is B" no longer applies.

> **Update 2026-12-08 (owner decision BL-1004 D-7 A).** The owner accepted finding F-02 of the security review record: the plan-cache read `bb:qhash` is acceptable in **Deep mode only**, with five guard rails (Deep only; measured on the target server first; switched back off if the measured cost is not small; no change of cadence or cap without a new footprint record; the owner's written acceptance beside BL-102). The 2026-11-13 BL-102 rejection is reversed for this one read (reversal recorded in `docs/research/blackbox-sql-security-review.md`, `docs/BACKLOG.md` BL-102 and the record's section "Owner decision on F-02"). This answer does not decide D-5 and does not make this packet buildable; it only means the `bb:qhash` read itself is accepted. A changed candidate order (this packet) is a new statement text and needs its own Opus addendum, as written below.

Item folder: `.forge/bl-1004-sql-deadlocks-top-statements/` (spec.md REQ-025, decisions.md D-5, context.md). Run every Eval in Git Bash from the repository root (lines starting `pwsh` excepted). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Release: rc.85. Risk: high (changes an allowlisted SQL statement). Builder: workstream 3. The security addendum gets an independent review before merge (see Changes 5).

BL-816 verdict (`context.md`): ranking by change is built on the read side and inside `Decode`; only the SQL candidate order (`ORDER BY SUM(total_worker_time) DESC`, `TOP 51`, `extras_qhash.go`) is cumulative. This packet changes that order, kept behind the budget "zero extra statements, same row cap".

## Outcome

`bb:qhash` still sends one statement and at most 51 rows (keeps 50), every 5 minutes, from `sys.dm_exec_query_stats`, with the same nine columns. Only the order that picks the rows changes:

1. The first 25 places: the query and plan pairs with the most total CPU (`SUM(total_worker_time)`), as today. Pairs that tie exactly on total CPU at place 25 all stay in this part (`RANK`), so it can hold a few more than 25 only in an exact tie.
2. The other places: the pairs with the most CPU per minute since their plan was cached: for each cached plan row, `total_worker_time` divided by the minutes since `creation_time`, with at least 5 minutes (300 seconds), summed over the pair's rows.
3. Ties end on the query hash and then the plan hash, as today.

A statement whose plan is recent and that is heavy therefore gets one of the 25 "per minute" places without first having to beat the lifetime totals of old statements; it shows in the answer from its second reading in the list (no baseline on the first), about 10 minutes. A plan cached long ago that only now becomes busy is diluted by its age and can still take longer to show.

Fallback: today's statement text (the 50 with the most total CPU) stays in the code as a ready, linted constant. The sent statement is chosen by one constant in `extras_qhash.go`. If the UK-01 measurement shows a real cost, the statement is switched back to today's list (a one-line change and a new release candidate), without asking the owner again; Deep is not turned on with the split list until the measurement passes. The rule is in `docs/blackbox/BL-810-822-footprint.md`, written before the numbers; the agent switches that one constant back and rewords the panel sentence (REQ-025). There is no settings switch and no runtime measurement: the recorder cannot see the server CPU of its own read, and a new setting would need its own three doors.

## Write scope

- `internal/bbsql/extras_qhash.go` (the statement's `ORDER BY`, the fallback constant, the header comment).
- `internal/bbsql/extras_qhash_test.go` (new tests only, no edits to existing ones).
- `internal/bbsql/cost_budget_test.go` (the `bb:qhash` load note only: it now names the order's extra sort).
- `docs/blackbox/BL-816-footprint.md` (replace the last paragraph "Limit kept on purpose").
- `docs/blackbox/BL-810-822-footprint.md` (the "Measure on a live instance" list runs the split and the fallback statement and states the fallback rule).
- `docs/blackbox/BL-810-822-security-review-record.md` (a section `## Addendum: BL-816 order`).
- This item folder and `docs/BACKLOG.md` (the BL-1004 line).

## Must not change

Number of statements sent, `CapQHash` (50, `TOP 51`), cadence (5 minutes), projection (nine columns), source (`sys.dm_exec_query_stats` only), `lintApprovedFrom`, the lint carve-outs of `bb:qhash` (its two fragments), any other statement, the read side (`internal/blackbox`, `internal/server`), the series keys, the doors. No statement text is read or recorded.

## Changes

1. Replace the `ORDER BY` only, in one SELECT (no UNION, no derived table: the lint allows neither). The split needs the rank by total CPU, so it uses one window function, `RANK() OVER (ORDER BY SUM(total_worker_time) DESC)`, in the `ORDER BY` (allowed by T-SQL and by the lint; no new projected column). `query_plan_hash` cannot be named outside its two reviewed fragments, so the tie-break on the plan hash uses the existing alias `qplanhash`.
2. Keep today's text as the fallback constant, built from the same SELECT part, so the two can differ only in their `ORDER BY`.
3. Update the header comment: the "Known limits" item on cumulative CPU becomes the split rule and its weaknesses (a statement with little total CPU that was cached long ago still has a low per-minute figure; a plan older than its burst dilutes the burst; a plan evicted and recompiled starts again from zero).
4. Tests: `TestXQCandidateOrderIsPinnedBL1004` pins the split order, the one SELECT, TOP 51, the source and the nine columns; `TestXQSplitFallbackIsTodaysListBL1004` checks the fallback is today's order on the same SELECT part and passes the same lint; `TestXQStatementContract` and `TestXQCapKeepsCapAndTruncates` still hold.
5. The security addendum states what changed, the lint result and the cost as "not measured; measured in the UK-01 read-only checks before use (decision D-3 A)". An independent reviewer (not the builder) reads it before the merge and writes their verdict line in it; the record keeps its one `VERDICT:` line.

## Proof

Fake-row tests plus the lint. The statement is not run on a real SQL Server here. Its cost and its parse are proven only by the UK-01 read-only checks (P-08 step 4): `SET STATISTICS TIME, IO` of the split statement and of the fallback, under comparable load. Whether it helps is shown only on UK-01 after Deep is on: a statement that became heavy during the window appears in `topStatements`.

## Depends on

D-5 answered (done, 2026-12-23); P-00 verdict not `fail` (pass with conditions); P-01 and P-02 merged or in review. Before use on any server: the UK-01 measurement of P-08 step 4 and the fallback rule. No merge lane (`internal/bbsql/**` is in no lane).

## Eval

1. `go test ./internal/bbsql -count=1` exits 0.
2. `go test ./internal/bbsql -run 'TestXQCandidateOrderIsPinned|TestXQSplitFallbackIsTodaysList|TestLintC2|TestXQStatementContract|TestXQCapKeepsCapAndTruncates' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints at least 5, and `grep -c '^func TestXQCandidateOrderIsPinned' internal/bbsql/extras_qhash_test.go` prints 1.
3. `grep -c 'SELECT TOP 51' internal/bbsql/extras_qhash.go` prints 1 (one SELECT part shared by the split and the fallback), and `grep -c 'RANK() OVER (ORDER BY SUM(total_worker_time) DESC) <= 25' internal/bbsql/extras_qhash.go` prints 2.
4. `grep -c '^## Addendum: BL-816 order' docs/blackbox/BL-810-822-security-review-record.md` prints 1 and `grep -cE '^VERDICT: (pass|pass with conditions|fail)$' docs/blackbox/BL-810-822-security-review-record.md` prints 1.
5. Footprint: `grep -c 'zero extra statements' docs/blackbox/BL-816-footprint.md` prints at least 1, `grep -c 'CapQHash = 50' docs/blackbox/BL-816-footprint.md` at least 1, and `grep -c 'not measured; measured in the UK-01 read-only checks before use (decision D-3 A)' docs/blackbox/BL-816-footprint.md docs/blackbox/BL-810-822-security-review-record.md` prints 1 for each file.
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0, and only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e internal/bbsql/extras_qhash.go -e internal/bbsql/extras_qhash_test.go -e internal/bbsql/cost_budget_test.go -e docs/blackbox/BL-816-footprint.md -e docs/blackbox/BL-810-822-footprint.md -e docs/blackbox/BL-810-822-security-review-record.md -e docs/BACKLOG.md | grep -v '^\.forge/bl-1004-sql-deadlocks-top-statements/' | wc -l` prints 0.
7. LIVE (after P-08, not the only eval; needs a saved Blackbox named exactly `BG-SRV-UK-01`, check with `unravis blackbox status -o json`, else use `--id <id>` of the pulled copy or ask the owner to save it): `unravis blackbox series --host BG-SRV-UK-01 --group sqlDmv.qhash --start <T0> --end <T1> -o json` exits 0 and the JSON has a non-empty `sql.topStatements`.

## Parity

- CLI: no: the change is inside the recorder's SQL ordering; the existing `unravis blackbox series --group sqlDmv.qhash` shows the result
- MCP: no: the change is inside the recorder's SQL ordering; `blackbox_get_series` shows the result unchanged
- Code mode: no: the change is inside the recorder's SQL ordering; `blackbox_get_series` shows the result unchanged
