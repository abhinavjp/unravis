# P-01 Shared series code: deadlock markers, top statements, plan-seen marks

> **Update 2026-12-08 (owner decision BL-1004 D-7 A).** The owner accepted finding F-02 of the security review record: the plan-cache read `bb:qhash` is acceptable in **Deep mode only**, with five guard rails (Deep only; measured on the target server first; switched back off if the measured cost is not small; no change of cadence or cap without a new footprint record; the owner's written acceptance beside BL-102). The 2026-11-13 BL-102 rejection is reversed for this one read (reversal recorded in `docs/research/blackbox-sql-security-review.md`, `docs/BACKLOG.md` BL-102 and the record's section "Owner decision on F-02"). Effect here: none on the build. The read side keeps working on the `qhash` rows that Deep produces.

Item folder: `.forge/bl-1004-sql-deadlocks-top-statements/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `pwsh` excepted). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0 step 1 (runs in parallel with P-00 and P-03). Release: rc.84. Risk: medium (the series answer is read by the web, the CLI, MCP and Code mode, and by old recordings).

## Outcome

The series answer (`bbSeriesAnswer`, one function, one place) carries, computed once on the server from samples already recorded:

1. `markers[]` entries `deadlock` (exact file time) and `deadlock-seen` (the counter was above 0 in a reading), per REQ-010 and REQ-011.
2. In its SQL part (`bbSeriesSQL`): `topStatements[]` (rank, hash, CPU, time, reads, runs, plans, `planSeen`, `planSeenAt`), `topStatementsState`, `deadlocksState`, `deadlocksCut`, `deadlocksTotal`, per REQ-010 and REQ-020 to REQ-024.
3. A golden file of that answer for a fixed fixture, which P-02 and P-05 read, so every door is proved against the same numbers.

No new SQL statement, no recorder change, no line added to `lines[]`.

## Write scope

- `internal/server/blackbox_sqldeadlocks.go` (new): deadlock marker builder (file times plus counter), reuses the dedupe rule of `addHealthSeries`.
- `internal/server/blackbox_sqltop.go` (new): `topStatements` builder and state words.
- `internal/server/blackbox_sqlseries.go`: add the five fields to `bbSeriesSQL` (struct at line 44) and call the two builders from `bbSQLSummary` or beside `addSQLSeries`. No change to existing line keys.
- `internal/server/blackbox_series.go`: append the marker list inside the `marks` build (around line 718) and sort `marks` by time; nothing else.
- `internal/server/blackbox_bl1004_test.go` (new): the tests in Eval.
- `internal/server/testdata/bl1004-series.golden.json` (new).
- `docs/blackbox/BL-1004-footprint.md` (new): budget and what is not measured, in the pattern of `docs/blackbox/BL-810-822-footprint.md`.

## Must not change

`internal/bbsql/**` (no statement, lint or decoder change), `internal/blackbox/**` (recording format), the existing line keys and units (`sqlDmv.qhash.<hash>[.<plan>].*`, `sqlDmv.health.*`), `bbSQLMaxQueryPairs`, any file under `web/`, `internal/mcp/`, `internal/clicore/`. The existing tests `TestSQLSeries*`, `TestBlackboxSeriesRoute*` stay green without edits.

## Changes

1. Read, before editing: `internal/blackbox/sqlhost.go` and the series key builder to name the exact key of the counter `deadlocksPerSec` for a default instance (UNVERIFIED in the groom: the key example is `sqlHost.SQLEXPRESS.batchRequestsPerSec`, `internal/server/blackbox_series.go:67`; the grep to run: `grep -n "deadlocksPerSec" internal/blackbox/sqlhost.go internal/server/blackbox_series.go`). Record the key in the footprint note.
2. `deadlockMarkers`: collect distinct UTC times from samples of kind `deadlocks` (field `SQLSample.Health`, kind `deadlock`) inside the window. Keep the newest 50. `deadlocksTotal` = the number of distinct times in the window before the cut; `deadlocksCut` = `deadlocksTotal` minus 50 when positive, else 0. For readings of the host group where `deadlocksPerSec` > 0 and no file time lies between the previous reading and this one, add `deadlock-seen` at the reading time. Merge into `marks`, sorted by time.
3. `deadlocksState`: `rows` (at least one marker), `none` (deadlock file samples read, no deadlock in range), `counter-only` (no file samples, counter readings exist), `not-recorded` (neither).
4. `topStatements`: walk `SQLSample.QHashes` of kind `qhash` samples inside the window. Per `qHash`, sum `Execs`, `CPUUs`, `ElapsedUs`, `Reads` (deltas only). Rank by CPU, ties by `qHash`. Keep 20. Per statement keep the distinct non-empty `PlanHash` values with first-seen sample time (8 at most; the rest counted in `plansMore`). `planSeen` is true when a fingerprint's first sample is after an earlier sample of the same statement that had a different non-empty fingerprint; `planSeenAt` is that later first-seen time. Decision D-6 A: field and copy say "new plan seen", never "plan changed". The walk uses every qhash sample in the window (the same samples the existing `sqlDmv.qhash` lines sum); it never cuts to a shorter span (REQ-050).
5. `topStatementsState`: `rows`, `none` (qhash samples read, all empty), `not-recorded` (no qhash sample in range), `cut` (rows exist and at least one qhash sample has `Truncated`).
6. Golden: a function `bl1004Fixture()` builds the samples (two statements, the second gets a second plan after the first sample; two deadlock times, one repeated across two reads; one counter reading above 0; one cut sample). The golden holds `markers` and the `sql` object only. Regenerate with `UPDATE_GOLDEN=1 go test ./internal/server -run '^TestBL1004GoldenAnswer$' -count=1`.
7. Footprint note: budget (REQ-050, both the 24 hour and the 7 day bound), the counter key found in step 1, "no throttled marker because nothing runs on the recording path", and "not measured live".

## Proof

`go test` with the named tests below. Evidence is fake-row, as for the rest of this area (`docs/blackbox/BL-810-822-footprint.md` "Not measured"); the live proof is P-08.

## Depends on

- Decisions D-2 A and D-6 A (recommended options assumed; if the owner picks others, the marker rule or the field name changes). If a decision is still open, build for the recommendation and say so in the PR.
- Lane S (SHARED-RULES R1): this packet starts after BL-1003 P-03 is merged to develop and rebases on develop first. BL-1008 P-01 starts after this packet is merged. It edits `internal/server/blackbox_series.go` only, in the `marks` build.
- P-02 and P-05 depend on this packet.

## Eval

1. The ten tests exist and pass: `go test ./internal/server -run '^(TestBL1004DeadlockMarkersFromFileTimes|TestBL1004DeadlockSeenFromCounter|TestBL1004DeadlocksState|TestBL1004TopStatementsRanksByRangeDelta|TestBL1004PlanSeen|TestBL1004TopStatementsStates|TestBL1004NoTextFields|TestBL1004TopStatementsBudget|TestBL1004TopStatementsSevenDayBudget|TestBL1004GoldenAnswer)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 10, and `grep -c '^func TestBL1004' internal/server/blackbox_bl1004_test.go` prints 10 (all created here). What they check: file times (a time read in two samples gives one marker; 51 distinct times give 50 markers, `deadlocksCut` 1 and `deadlocksTotal` 51), counter marker (counter above 0 with no file time gives `deadlock-seen`; with a file time in the interval gives none), `deadlocksState`, range-delta ranking (a statement with a small cumulative total and a big delta ranks above one with the opposite), `planSeen` and `planSeenAt` (rows with no fingerprint give false), the four `topStatementsState` values, no text (every string in the new fields is `0x` plus 16 hex digits, an RFC 3339 time, or one of the fixed state words), allocations (`testing.AllocsPerRun` on 288 samples x 50 rows, and on 2,016 samples x 50 rows, each under the constant written in the test, at most 20 rows and 8 plans per row come back), and the golden answer.
2. No regression, and the existing tests are really run: `go test ./internal/server -run '^(TestBlackboxSeriesRouteAddsTheSQLLines|TestSQLSeriesDeadlockFileAndQueryPlanKeys)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (both exist today, `internal/server/blackbox_sqlseries_test.go`), and `go test ./internal/server -run 'TestSQLSeries|TestBlackboxSeries' -count=1` exits 0.
3. `go vet ./internal/server` exits 0.
4. `test -f internal/server/testdata/bl1004-series.golden.json` exits 0; `grep -c '"kind": *"deadlock"' internal/server/testdata/bl1004-series.golden.json` prints at least 1; `grep -c '"kind": *"deadlock-seen"' internal/server/testdata/bl1004-series.golden.json` at least 1; `grep -c '"planSeen": *true' internal/server/testdata/bl1004-series.golden.json` at least 1; `grep -c '"topStatementsState"' internal/server/testdata/bl1004-series.golden.json` prints 1; `grep -c '"deadlocksTotal"' internal/server/testdata/bl1004-series.golden.json` prints 1.
5. No text in the golden: `grep -ciE 'select |query_plan|sql_text|"text"' internal/server/testdata/bl1004-series.golden.json` prints 0.
6. `grep -c '^## Budget\|^## Not measured' docs/blackbox/BL-1004-footprint.md` prints 2.
7. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e internal/server/blackbox_sqldeadlocks.go -e internal/server/blackbox_sqltop.go -e internal/server/blackbox_sqlseries.go -e internal/server/blackbox_series.go -e internal/server/blackbox_bl1004_test.go -e internal/server/testdata/bl1004-series.golden.json -e docs/blackbox/BL-1004-footprint.md | wc -l` prints 0.
8. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --group sqlDmv.qhash` and `unravis blackbox events` (both exist; P-02 prints the new fields in the same wave, the golden test `TestBL1004GoldenAnswer` in Eval 1 is what both read)
- MCP: `blackbox_get_series` and `blackbox_get_events` (exist; P-02 decodes and returns the new fields)
- Code mode: `blackbox_get_series` and `blackbox_get_events` (the same tools; the type file is regenerated by P-02)
