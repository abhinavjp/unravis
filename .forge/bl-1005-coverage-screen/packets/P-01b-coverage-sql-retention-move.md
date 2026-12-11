# P-01b coverage-sql-retention-move: the SQL verdict and the retention rule move to the shared package, unchanged

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0, step 2 (after P-01, before P-02; free to start, a pure move). Release rc.84. Risk: medium (a move; the existing tests are the proof). Builder: Sonnet, medium effort.

## Outcome
`bbCoverageSQL` (verdict from the recorder's sql-status or the status page), its fixed sentences and closed word lists, and `bbCoverageRetention` (earliest, targetFrom, `limitedBy`) live in `internal/blackbox/coverage`, with neutral inputs, so the app server can return the same `sql` and `retention` objects as the MCP bridge (the server cannot import `internal/mcp`: import cycle with the mcp tests). Behaviour is byte-for-byte the same; no door changes its output.

## Write scope
- `internal/blackbox/coverage/sql.go` (new)
- `internal/blackbox/coverage/retention.go` (new)
- `internal/blackbox/coverage/sql_test.go` (new: the verdict table of `TestBBCovSQLVerdictTable` as rows)
- `internal/blackbox/coverage/retention_test.go` (new)
- `internal/mcp/blackbox_coverage.go` (the SQL and retention parts only: the bodies become adapters that fill the neutral input and call the package)

## Must not change
The words in `bbSQLSay`, the verdict names, the closed code list `bbSQLCodes`, the `limitedBy` words, the 0.9 size rule and `bbGB`, the JSON field names, the existing test files `internal/mcp/blackbox_coverage_sql_test.go` and `internal/mcp/blackbox_coverage_retention_test.go` (they must pass without edits).

## Changes
1. Copy the verdict switch (`internal/mcp/blackbox_coverage.go:379`) and the retention builder (`:445`) into the package with neutral input structs (this-PC SQL block: installed, state, code, code-dropped, failed-at; status-page SQL: present, enabled, state, last-ok; retention: first sample, keep days, max GB, bytes, now).
2. Keep the test in `internal/mcp` that checks the code list against `bbsql.ValidCode` (`TestBBCovSQLCodesAreRecorderCodes`, `blackbox_coverage_sql_test.go:93`): the neutral package must not import the SQL driver package.
3. mcp wrappers call the package; delete the old bodies.

## Proof
The existing tests, unedited.

## Depends on
- P-01 merged.
- Lane C (SHARED-RULES R1): second BL-1005 packet in the lane, after P-01 and before P-02. It edits `internal/mcp/blackbox_coverage.go`, which lane C lists; no other item edits it before BL-1005 P-02.

## Eval
1. `go test ./internal/mcp -run '^(TestBBCovSQLVerdictTable|TestBBCovSQLCodesAreRecorderCodes|TestBL992CoverageSQLThroughTheBridge|TestBBCovRetentionLimitedBy|TestBBCovRetentionFieldsAndUTC|TestBBCovRetentionOlderRecorderPrintsNoZeros)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 6 (all six exist today in `blackbox_coverage_sql_test.go` and `blackbox_coverage_retention_test.go`, untouched).
2. `git diff --name-only $BASE..HEAD -- internal/mcp/blackbox_coverage_sql_test.go internal/mcp/blackbox_coverage_retention_test.go | wc -l` prints 0 (tests untouched).
3. `go test ./internal/blackbox/coverage -run '^(TestBL1005SQLVerdictTable|TestBL1005RetentionLimitedBy)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2; `go test ./internal/blackbox/coverage -run '^TestBL1005SQLVerdictTable$' -count=1 -v 2>&1 | grep -c '^    --- PASS: '` prints at least 7 (one row per verdict); `go test ./internal/blackbox/coverage -run '^TestBL1005RetentionLimitedBy$' -count=1 -v 2>&1 | grep -c '^    --- PASS: '` prints at least 4 (one per `limitedBy` value).
4. `go test ./internal/mcp -run '^TestBBCoverageAnswerHoldsNoSecretAndMatchesItsSchema$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (output unchanged).
5. `go list -deps ./internal/blackbox/coverage | grep -cE 'bbsql|internal/mcp|internal/server'` prints `0`.
6. `grep -c "too-many-rights" internal/blackbox/coverage/sql.go` is at least 2 (verdict and sentence moved).
7. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e internal/blackbox/coverage/sql.go -e internal/blackbox/coverage/retention.go -e internal/blackbox/coverage/sql_test.go -e internal/blackbox/coverage/retention_test.go -e internal/mcp/blackbox_coverage.go | wc -l` prints 0.

## Parity
- CLI: `unravis blackbox coverage` (exists, output unchanged).
- MCP: `blackbox_get_coverage` (exists, output unchanged).
- Code mode: `unravis.blackbox_get_coverage` (exists, output unchanged).
Parity eval: Eval 1 and 4 prove the MCP, CLI and Code mode answer is unchanged by the move; the new package tests (Eval 3) are what the route in P-04 shares.
