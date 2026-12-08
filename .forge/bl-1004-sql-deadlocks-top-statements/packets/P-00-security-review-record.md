# P-00 Security review record for BL-810 and BL-822

> **Update 2026-12-08 (owner decision BL-1004 D-7 A).** The owner accepted finding F-02 of the security review record: the plan-cache read `bb:qhash` is acceptable in **Deep mode only**, with five guard rails (Deep only; measured on the target server first; switched back off if the measured cost is not small; no change of cadence or cap without a new footprint record; the owner's written acceptance beside BL-102). The 2026-11-13 BL-102 rejection is reversed for this one read (reversal recorded in `docs/research/blackbox-sql-security-review.md`, `docs/BACKLOG.md` BL-102 and the record's section "Owner decision on F-02"). This packet is already satisfied for condition 3 of "Conditions before Deep is turned on anywhere": the acceptance is recorded. The record now lists 11 open findings; F-02 reads `accepted by owner`. Nothing else in this packet changes.

Item folder: `.forge/bl-1004-sql-deadlocks-top-statements/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `pwsh` excepted). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0 step 1. Release: rc.84 (gate: nothing in Deep is turned on anywhere before the verdict). Risk: high. Model: Opus, high effort, a fresh reviewer with no other context (owner rule: Opus only for security and design review). A security reviewer, not a builder: findings become backlog items or follow-up packets, the reviewer does not fix code.

## Outcome

`docs/blackbox/BL-810-822-security-review-record.md` exists. It answers the seven questions of the brief, one more about the 2026-11-13 rejection of query-stats deltas, and one about the read-side fields that BL-1004 plans. It lists every finding with severity and status, ends with one verdict line, and carries a ready-to-paste block for the PR body. The record is the thing BL-810's and BL-822's backlog lines say they are waiting for.

## Write scope

- `docs/blackbox/BL-810-822-security-review-record.md` (new). Nothing else. The reviewer may run read-only Go tests; it changes no code, no test and no backlog line.

## Must not change

Any file under `internal/`, `cmd/`, `web/`, `tools/`, `docs/BACKLOG.md`. No SQL is sent to any server. No credential, key or customer name is written into the record.

## Changes

Inputs the reviewer reads, in this order (all paths relative to the repo root; the diff of commit `aeb2cb4d` is the brief's "diff scope"):

1. Brief and context: `docs/blackbox/BL-810-822-security-review-brief.md`, `docs/blackbox/BL-810-822-footprint.md`, `docs/research/blackbox-sql-security-review.md` (2026-11-13, Opus, covers BL-101, 102, 118, 119), `docs/research/rc-agent-grooming/research/B-sql-deadlocks-and-plans-primary.md` (Microsoft facts: system_health file sizes by edition, permissions), `docs/blackbox/LOAD-NOT-DURATION.md`, `docs/blackbox/PANEL-SQL-STATE.md`, `docs/blackbox/RECORDER-CREDENTIALS.md` (credential rule), `docs/remote/SQL-GRANT-RECORD.md`, `docs/remote/SQL-SERVICE-RUNBOOK.md`.
2. The SQL service: `internal/bbsql/allowlist.go`, `extras_qhash.go`, `extras_deadlocks.go`, `extras_qtext.go`, `extras_health.go`, `extras.go`, `errors.go`, `conn.go`, `runner.go`, `backoff.go`, `ceiling.go`, `readback.go`, `output.go`, and the tests `allowlist_test.go`, `extras_deadlocks_test.go`, `extras_qhash_test.go`, `cost_budget_test.go`.
3. Read side: `internal/blackbox/sqlsamples.go`, `internal/blackbox/items/catalog.json`, `internal/blackbox/items/selection.go`, `internal/server/blackbox_sqlseries.go`, `internal/server/blackbox_series.go`, `internal/mcp/blackbox.go`, `internal/clicore/cmdtree/blackbox_reads.go`.
4. Query text and credentials: `internal/server/blackbox_record.go` (`ConfirmQueryText`), `internal/mcp/blackbox_record.go` (`bbrQueryTextRefused`), `internal/querytext/`, `cmd/unravis-blackbox/grant.go`, `tools/remote/RemoteSalt.Lib.ps1` (grant text).
5. Planned read-side design to review as a design only: `.forge/bl-1004-sql-deadlocks-top-statements/spec.md` REQ-010 to REQ-024 (new answer fields, hashes and numbers only).

Questions to answer, as headings `### Q1.` to `### Q9.` in this order:

- Q1 to Q7: the seven questions of `docs/blackbox/BL-810-822-security-review-brief.md`, by number.
- Q8: the 2026-11-13 review rejected query-stats deltas ("Scans the whole plan cache, state grows without bound; Query Store already has this history", BL-102). `bb:qhash` reads `sys.dm_exec_query_stats` today. Reconcile: is the capped, grouped, TOP 51 read with a rebuilt-per-cycle baseline an acceptable answer to that rejection? State the conditions.
- Q9: do the planned fields (`deadlock` and `deadlock-seen` markers, `topStatements`, `plans`, `planSeen`) leak anything the recorder does not already store? Are fingerprints unsalted (correlation across servers, confirmed guess of a query shape) acceptable, or is a per-install salt required before a shared answer goes through MCP and Code mode?

Also required in the record: (a) the edition fact (system_health files up to 10 x 100 MB on Standard and Enterprise, Microsoft Learn 2026-10-19) and a ruling on whether the hourly file read may run under today's 5 s limit before BL-812; (b) a ruling on `OBJECT_NAME` and metadata visibility if option B or C of decision D-1 is ever chosen (needs a new source in `lintApprovedFrom`; does `VIEW ANY DEFINITION` stay out of C8); (c) the query text switch: is `sql.queryText` safe to leave selectable in the window (FID-10, DEV-8 in `docs/prototypes/fidelity/`), and what must hold before any screen reads `qtext` back (decision D-4 B).

Record format:

- `## Scope and inputs`, `## Method` (what was read, which tests were run), `## Findings` (a table with columns `id | severity | finding | path:line | status`, ids `F-01` upwards, severity one of `critical`, `high`, `medium`, `low`, `info`, status one of `fixed`, `accepted by owner`, `open`), `## Answers` (`### Q1.` to `### Q9.`), `## Conditions before Deep is turned on anywhere`, `## For the PR body`, then the last line `VERDICT: pass`, `VERDICT: pass with conditions` or `VERDICT: fail`.
- `## For the PR body` holds exactly these four lines, filled: `- Security review record: docs/blackbox/BL-810-822-security-review-record.md, <verdict>`, `- Parity: no: review record only, no feature behaviour changes`, `- UI change: no UI change`, `- Open findings: <count> (ids)`.

## Proof

The reviewer ran, and pasted the pass lines into `## Method`: `go test ./internal/bbsql -run 'TestLintC2|TestPlanHashLintException|TestLintFragmentsBelongToTwoReviewedStatements|TestDeadlockFileSourceIsPinned|TestDeadlockFileSourceBelongsToOneStatement|TestLintNeverAllowsEventBodies|TestDeadlocksUnsupportedStaysOnHourlyCadence' -count=1`. The reviewer states plainly that no real SQL Server was available and which findings depend on one.

## Depends on

Nothing. Starts now (the owner's go for the BL-1004 security review record is already given, `BRIEF.md` wave labels). No merge lane: the packet writes one new document.

## Eval

1. `test -f docs/blackbox/BL-810-822-security-review-record.md` exits 0.
2. `grep -cE '^VERDICT: (pass|pass with conditions|fail)$' docs/blackbox/BL-810-822-security-review-record.md` prints 1.
3. `grep -cE '^### Q[1-9]\.' docs/blackbox/BL-810-822-security-review-record.md` prints 9.
4. Every finding row is well formed: `a=$(grep -cE '^\| F-[0-9]+ \|' f); b=$(grep -cE '^\| F-[0-9]+ \| (critical|high|medium|low|info) \| .+ \| .+ \| (fixed|accepted by owner|open) \|$' f); [ "$a" = "$b" ]` exits 0 (f is the record path).
5. A passing verdict leaves nothing open: `! (grep -q '^VERDICT: pass$' f && grep -qE '\| open \|$' f)` exits 0.
6. `grep -c '^## For the PR body' f` prints 1, and `grep -cE '^- (Security review record|Parity|UI change|Open findings): ' f` prints 4.
7. The seven named tests exist today and pass: `go test ./internal/bbsql -run 'TestLintC2|TestPlanHashLintException|TestLintFragmentsBelongToTwoReviewedStatements|TestDeadlockFileSourceIsPinned|TestDeadlockFileSourceBelongsToOneStatement|TestLintNeverAllowsEventBodies|TestDeadlocksUnsupportedStaysOnHourlyCadence' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints at least 7 (the patterns are prefixes, so more may match), and the same command with `grep -c '^--- FAIL'` prints 0.
8. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e docs/blackbox/BL-810-822-security-review-record.md | wc -l` prints 0.
9. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: no: a review record is a document, no screen or capability changes
- MCP: no: a review record is a document, no screen or capability changes
- Code mode: no: a review record is a document, no screen or capability changes
