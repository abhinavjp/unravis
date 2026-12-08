# P-02 coverage-mcp-door: MCP, CLI and Code mode return the new types and the fixed staleness

Wave W0, step 3. MERGE GATE: the owner answers D-1 and D-2 (the published contract is the costly part to reverse); coding may start before. Release rc.84. Risk: high (output contract changes, golden files, a Contract bump that can collide with BL-1008). Builder: Sonnet, high effort; fresh Sonnet reviewer.

## Outcome
`blackbox_get_coverage` (and so `unravis blackbox coverage` and `unravis.blackbox_get_coverage`, which run the same bridge code) judges every type with the P-01 package: events quiet on a fresh host, a steady type "Behind", all rows "Stopped" when the heartbeat is old; carries seven rows always (D-2 A), with the new types `iis_log`, `queue` and, once the group exists, `services`; each row has `status`, `say` and `behindHostSeconds`. The existing `sql` and `retention` objects are kept as they are.

## Write scope
- `internal/mcp/blackbox_coverage.go`
- `internal/mcp/blackbox_recid.go` (export the new type constants beside `BlackboxTypeHost`)
- `internal/mcp/blackbox_coverage_policy_test.go` (new, tests named TestBL1005...)
- `internal/mcp/blackbox_host_test.go` and `internal/mcp/blackbox_review_test.go` (rewrite the tests listed under Changes 6; do not delete coverage)
- `internal/mcp/contract.go` (`ContractVersion`)
- `docs/mcp/CHANGELOG.md` (one new section at the top)
- `internal/mcp/testdata/outputschema/blackbox_get_coverage.json`
- `internal/clicore/schemas/blackbox.coverage.json`
- `internal/clicore/cmdtree/blackbox_reads.go` (help text and table: add STATUS column; keep the existing columns)
- `internal/clicore/cmdtree/blackbox_host_cli_test.go` (new CLI parity test)
- `internal/clicore/cmdtree/blackbox_review_cli_test.go` (the two coverage table tests: add the STATUS column to their expectations)
- `internal/codemode/coverage_tools_test.go` (new)
- `internal/codemode/bindings/testdata/unravis.d.ts` (rewrite with `-update`)

## Must not change
`bbCoverageSQL` verdict logic and `bbSQLSay` words; `bbCoverageRetention`; the recorder, the series route, `internal/server/*`; `internal/clicore/cmdtree/ops_coverage.go` (P-03); the tool name `blackbox_get_coverage`; its input fields (`id`, `host`); the 5 minute constant `bbStaleAfter` and its json name `staleAfterSeconds`.

## Changes
1. Replace `bbTypeOfGroup`'s body with a call to `coverage.TypeOfGroup`; keep `bbTypeOfGroup` and `BlackboxTypeOfGroup` as thin wrappers (ops and other callers use them).
2. `bbCoverageType`: take the heartbeat (host_metrics `Last`, from the recorder's own newest sample) and call `coverage.Judge`; fill `Status`, `Say`, `BehindHostSeconds` (`*int`, omitted for host). Keep `Stale` as the boolean from the verdict.
3. `bbCoverageDetail`: stop deriving rows inline; fill a `coverage.DetailInput` from the two series answers (adapter: `bbTypeTimes`, first/last, bucket seconds, retained-from, truncated) and call `coverage.Detail`. All seven kinds always (REQ-005); `iis_log` from `iisLog` lines, `queue` from `http` lines, `services` from lines of that group when present. Item-level `Stale` and `Newest` come from the heartbeat, not "freshest type". Keep `bbStretches` for the series route; add a test that the P-01 gap count equals `len(bbStretches(...))` on the same times.
4. `bbCoverageOverview` (the cheap overview from the list) keeps today's rows: host, plus sql when switched on; each judged by the same function with the `lastSample` fact as the heartbeat. No other rows, so a healthy recorder never shows stale rows there. `TestBL1005CoverageOverviewKeepsHostAndSQLRowsOnly` pins it; `TestBBCoverageOverviewComesFromTheListAlone` (`blackbox_host_test.go:552`) and `TestBBCoverageOverviewIsCachedLikeStatus` (`:602`) are re-run and rewritten only where the new fields require it.
5. Update the `note` strings and `bbCoverageExtraNote`: stale rule per class, the always-seven-rows rule, first/last are of the last 24 hours (D-3 A).
6. Rewrite, keep the intent of, these existing tests under the new rule: `TestBBCoverageDetailPerDataType` (`blackbox_host_test.go:684`), `TestBBCoverageDetailDropsSQLWhenItIsNotRecorded` (`:787`, becomes "keeps the SQL row as Not recorded", D-2 A), `TestBBCoverageDetailWithNothingRecordedIsStaleNotFresh` (`:818`), the overview tests `TestBBCoverageOverviewComesFromTheListAlone` (`:552`) and `TestBBCoverageOverviewIsCachedLikeStatus` (`:602`) where the new fields require it, `TestBBCoverageStaleUsesTheBucketEndForBucketAccurateTypes` (`blackbox_review_test.go:96`, needs a heartbeat in its fake).
7. Add `## Contract 10` (next free number at merge: BL-1008 also adds a section; whoever merges second renumbers and re-runs the test) with the list in REQ-013, the `Tools:` line copied from the previous section (no tool added) and `Code mode adds:`. Bump `ContractVersion`.
8. Regenerate goldens: `go test ./internal/mcp -run "TestBBCoverageAnswerHoldsNoSecretAndMatchesItsSchema" -count=1` must pass against the edited schema files; `go test ./internal/codemode/bindings -update` then read the diff (only coverage types change).
9. CLI table: add a STATUS column and print `say` under non-recording rows; `-o json` stays the MCP data.

## Proof
Run the evals. Then, on the owner PC, read-only: `unravis blackbox coverage --host web -o json` and check `events.stale` is false while `host_metrics.lagSeconds` is under 300 (live finding closed). Not a test: a note in the PR.

## Depends on
P-01, P-01b.

## Eval
1. `go test ./internal/mcp -run "TestBL1005|TestBBCoverage|TestBBCov|TestBL992CoverageSQLThroughTheBridge|TestBL893ChangelogMatchesContract" -count=1` exits 0.
2. `go test ./internal/mcp -run TestBL1005CoverageEventsQuietWhileHostFresh -count=1` passes: fixture with a fresh heartbeat and an events record 600 s old gives `events.status == "quiet"` and `stale == false`.
3. `go test ./internal/mcp -run TestBL1005CoverageStoppedHostEveryRowStopped -count=1` passes: heartbeat 301 s old gives seven rows with `status == "stopped"` (rule 1 of the precedence list, including an SQL row whose verdict is `too-many-rights`; its `sql.verdict` still reads `too-many-rights`); 300 s gives `recording` for the host row.
3b. `go test ./internal/mcp -run TestBL1005CoverageOverviewKeepsHostAndSQLRowsOnly -count=1` passes: the overview of a fresh recorder has no row with `stale == true`.
4. `go test ./internal/mcp -run TestBL1005CoverageSteadyTypeBehind -count=1` passes: `sql` or `iis_log` 400 s behind the heartbeat gives `behind`, `behindHostSeconds == 400`, `stale == true`.
4b. `go test ./internal/mcp -run TestBL1005GapCountMatchesStretches -count=1` passes.
5. `go test ./internal/mcp -run TestBL1005CoverageAlwaysSevenRowsInOrder -count=1` passes: types equal `host_metrics, processes, events, sql, iis_log, queue, services` and `dataTypes[0].type == "host_metrics"`.
6. `go test ./internal/mcp -run TestBL1005CoverageIISLogAndQueueRows -count=1` passes: lines of group `iisLog` fill `iis_log`, lines of group `http` fill `queue`, and `host_metrics` is unchanged by them.
7. `go test ./internal/clicore/cmdtree -run "TestBL1005BlackboxCoverageJSONEqualsMCP|TestBlackboxCoverage" -count=1` passes: the CLI JSON for one fixture equals the MCP answer `items[0].dataTypes` field for field.
8. `go test ./internal/codemode -run TestBL1005CoverageInACliRunMatchesTheDirectTool -count=1` passes (same pattern as `TestCasesToolsInACliRunMatchTheDirectTool`, `internal/codemode/cases_tools_test.go:40`): `unravis.blackbox_get_coverage` returns the direct tool's answer.
9. `go test ./internal/codemode/bindings -count=1` exits 0 (golden is current).
10. `grep -c "^## Contract" docs/mcp/CHANGELOG.md` equals the number in `grep "const ContractVersion" internal/mcp/contract.go`.
11. `grep -c "behindHostSeconds" internal/mcp/testdata/outputschema/blackbox_get_coverage.json internal/clicore/schemas/blackbox.coverage.json` prints at least 1 for each file.
12. `go test ./internal/mcpsrv ./internal/clisrv -count=1` exits 0 (tool tiers and CLI handler unchanged).

## Parity
- CLI: `unravis blackbox coverage [--id ID | --host NAME]` (exists; this packet changes its output and table).
- MCP: `blackbox_get_coverage` (exists; output changes, Contract entry).
- Code mode: `unravis.blackbox_get_coverage` (exists; d.ts golden updated).
The parity proof is Evals 7 and 8 together with Eval 2 to 5, which run the same fixture through each door.
