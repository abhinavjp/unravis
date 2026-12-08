# P-02 coverage-mcp-door: MCP, CLI and Code mode return the new types and the fixed staleness

> **Update 2026-12-08.** The owner answered BL-1005 D-1 A and D-2 A. The merge gate on D-1 and D-2 below is cleared and removed from the graph (`graph-edges.json`: node "OWNER BL-1005 D-1 and D-2" and its three edges are gone). This packet may merge as soon as its other conditions hold.

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `pwsh` excepted). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0, step 3. MERGE GATE: the owner answers D-1 and D-2 in decisions.md (the published contract is the costly part to reverse); coding may start before, built for the recommended options and said so in the PR. Release rc.84. Risk: high (output contract changes, golden files). Builder: Sonnet, high effort; fresh Sonnet reviewer.

## Outcome
`blackbox_get_coverage` (and so `unravis blackbox coverage` and `unravis.blackbox_get_coverage`, which run the same bridge code) judges every type with the P-01 package: events quiet on a fresh host, a steady type "Behind", all rows "Stopped" when the heartbeat is old; carries seven rows always (D-2 A), with the new types `iis_log`, `queue` and `services` (the services row reads "Not recorded" until BL-1008 P-06 adds the data side, SHARED-RULES R5); each row has `status`, `say` and `behindHostSeconds`; the item carries `copy` for a saved copy and `clockAhead` for a wrong PC clock (REQ-016, REQ-017). The existing `sql` and `retention` objects are kept as they are.

## Write scope
- `internal/mcp/blackbox_coverage.go`
- `internal/mcp/blackbox.go` (only the `BlackboxFacts` struct at line 204: one field `PulledThrough *time.Time` with json `pulledThrough,omitempty`, filled by the app server in P-04)
- `internal/mcp/blackbox_recid.go` (export the new type constants beside `BlackboxTypeHost`)
- `internal/mcp/blackbox_coverage_policy_test.go` (new, tests named TestBL1005...)
- `internal/mcp/blackbox_host_test.go` and `internal/mcp/blackbox_review_test.go` (rewrite the tests listed under Changes 6; do not delete coverage)
- `internal/mcp/testdata/outputschema/blackbox_get_coverage.json`
- `internal/clicore/schemas/blackbox.coverage.json`
- `internal/clicore/cmdtree/blackbox_reads.go` (help text and table: add STATUS column; keep the existing columns)
- `internal/clicore/cmdtree/blackbox_host_cli_test.go` (new CLI parity test)
- `internal/clicore/cmdtree/blackbox_review_cli_test.go` (the two coverage table tests: add the STATUS column to their expectations)
- `internal/codemode/coverage_tools_test.go` (new)
- `internal/codemode/bindings/testdata/unravis.d.ts` (rewrite with `-update`)
- `internal/capdata/capabilities.json`, `internal/capdata/llms.txt`, `docs/llms.txt`, `internal/clicore/cmdtree/testdata/adapter-contracts.golden` (only the coverage lines, only if the drift tests named under Changes 8 fail, regenerated never merged by hand)
- `docs/mcp/contract-fragments/BL-1005-P-02.md` (new, plain text; SHARED-RULES R2)

## Must not change
`bbCoverageSQL` verdict logic and `bbSQLSay` words (P-01b moved them, unchanged); `bbCoverageRetention`; the recorder, the series route, `internal/server/*`; `internal/clicore/cmdtree/ops_coverage.go` (P-03); the tool name `blackbox_get_coverage`; its input fields (`id`, `host`); the 5 minute constant `bbStaleAfter` and its json name `staleAfterSeconds`; `ContractVersion` in `internal/mcp/contract.go` and `docs/mcp/CHANGELOG.md` (only BL-1009 P-17 edits them, SHARED-RULES R2).

## Changes
1. Replace `bbTypeOfGroup`'s body with a call to `coverage.TypeOfGroup`; keep `bbTypeOfGroup` and `BlackboxTypeOfGroup` as thin wrappers (ops and other callers use them).
2. `bbCoverageType`: take the heartbeat (host_metrics `Last`, from the recorder's own newest sample) and call `coverage.Judge`; fill `Status`, `Say`, `BehindHostSeconds` (`*int`, omitted for host). Keep `Stale` as the boolean from the verdict.
3. `bbCoverageDetail`: stop deriving rows inline; fill a `coverage.DetailInput` from the two series answers (adapter: `bbTypeTimes`, first/last, bucket seconds, retained-from, truncated) and call `coverage.Detail`. All seven kinds always (REQ-005); `iis_log` from `iisLog` lines, `queue` from `http` lines, `services` from lines of that group when present (none today: the row reads "Not recorded"). Item-level `Stale` and `Newest` come from the heartbeat, not "freshest type". Keep `bbStretches` for the series route; add a test that the P-01 gap count equals `len(bbStretches(...))` on the same times.
3b. Saved copy and clock (REQ-016, REQ-017): when `Facts.PulledThrough` is set the item carries `copy: {pulledThrough}` and the judge uses it as "now"; when `coverage.ClockAhead(heartbeat, now)` is true the item carries `clockAhead: true` and rows are judged against the heartbeat. The bridge never reads a file; the server fills the facts field (P-04). No field is added when neither applies.
4. `bbCoverageOverview` (the cheap overview from the list) keeps today's rows: host, plus sql when switched on; each judged by the same function with the `lastSample` fact as the heartbeat. No other rows, so a healthy recorder never shows stale rows there. `TestBL1005CoverageOverviewKeepsHostAndSQLRowsOnly` pins it; `TestBBCoverageOverviewComesFromTheListAlone` (`blackbox_host_test.go:552`) and `TestBBCoverageOverviewIsCachedLikeStatus` (`:602`) are re-run and rewritten only where the new fields require it.
5. Update the `note` strings and `bbCoverageExtraNote`: stale rule per class, the always-seven-rows rule, first/last are of the last 24 hours (D-3 A).
6. Rewrite, keep the intent of, these existing tests under the new rule: `TestBBCoverageDetailPerDataType` (`blackbox_host_test.go:684`), `TestBBCoverageDetailDropsSQLWhenItIsNotRecorded` (`:787`, becomes "keeps the SQL row as Not recorded", D-2 A), `TestBBCoverageDetailWithNothingRecordedIsStaleNotFresh` (`:818`), the overview tests `TestBBCoverageOverviewComesFromTheListAlone` (`:552`) and `TestBBCoverageOverviewIsCachedLikeStatus` (`:602`) where the new fields require it, `TestBBCoverageStaleUsesTheBucketEndForBucketAccurateTypes` (`blackbox_review_test.go:96`, needs a heartbeat in its fake).
7. Fragment `docs/mcp/contract-fragments/BL-1005-P-02.md` (SHARED-RULES R2, REQ-013): plain text list of what changes for an existing caller: the meaning of `stale` for events and processes, rows always present (seven, in a fixed order), new fields `status`, `say`, `behindHostSeconds`, `copy`, `clockAhead`, new types `iis_log`, `queue`, `services`; "no tool added". BL-1009 P-17 folds it into the rc.84 bump. Do not edit `ContractVersion` or the changelog.
8. Regenerate what the drift tests name, with the repo's own commands, and read each diff (only coverage lines change): `go test ./internal/codemode/bindings -update`; `UPDATE_GOLDEN=1 go test ./internal/clicore/cmdtree -run <the failing test>`; the generator the failing `go test ./internal/capabilities ./internal/capdata` names. `go test ./internal/mcp -run '^TestBBCoverageAnswerHoldsNoSecretAndMatchesItsSchema$' -count=1` must pass against the edited schema files.
9. CLI table: add a STATUS column and print `say` under non-recording rows, a line for `copy` and one for `clockAhead`; `-o json` stays the MCP data.

## Proof
Run the evals. Then, on the owner PC, read-only: `unravis blackbox coverage --host web -o json` and check `events.stale` is false while `host_metrics.lagSeconds` is under 300 (live finding closed). Not a test: a note in the PR. The live proof is P-11.

## Depends on
- P-01 and P-01b merged.
- Lane D (SHARED-RULES R1): after BL-1004 P-02 is merged to develop (it edits `internal/mcp/blackbox.go` and `internal/clicore/cmdtree/blackbox_reads.go` first). Rebase on develop before starting. BL-1008 and BL-1009 packets that edit those two files start after this packet is merged.
- Lane C: third BL-1005 packet in the lane (after P-01b); it edits `internal/mcp/blackbox_coverage.go`.
- P-03, P-04, P-07 depend on this packet.
- Successor (cross-item): BL-1009 P-17 (the one rc.84 contract bump) starts after this packet is merged, because it folds `docs/mcp/contract-fragments/BL-1005-P-02.md` and deletes it (SHARED-RULES R2). This packet never edits `ContractVersion` or the changelog.

## Eval
1. The ten policy tests exist and pass: `go test ./internal/mcp -run '^(TestBL1005CoverageEventsQuietWhileHostFresh|TestBL1005CoverageStoppedHostEveryRowStopped|TestBL1005CoverageOverviewKeepsHostAndSQLRowsOnly|TestBL1005CoverageSteadyTypeBehind|TestBL1005GapCountMatchesStretches|TestBL1005CoverageAlwaysSevenRowsInOrder|TestBL1005CoverageIISLogAndQueueRows|TestBL1005CoverageSavedCopyUsesPulledThrough|TestBL1005CoverageClockAhead|TestBL1005CoverageServicesRowNotRecordedWithoutGroup)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 10, and `grep -c '^func TestBL1005' internal/mcp/blackbox_coverage_policy_test.go` prints 10.
2. What they check. Events: a fresh heartbeat and an events record 600 s old give `events.status == "quiet"` and `stale == false`. Stopped: heartbeat 301 s old gives seven rows with `status == "stopped"` (including an SQL row whose verdict is `too-many-rights`, whose `sql.verdict` still reads `too-many-rights`); 300 s gives `recording` for the host row. Overview: a fresh recorder has no row with `stale == true`. Steady: `sql` or `iis_log` 400 s behind the heartbeat gives `behind`, `behindHostSeconds == 400`, `stale == true`. Order: types equal `host_metrics, processes, events, sql, iis_log, queue, services` and `dataTypes[0].type == "host_metrics"`. IIS: lines of group `iisLog` fill `iis_log`, lines of group `http` fill `queue`, `host_metrics` is unchanged by them. Saved copy: heartbeat 6 hours before now and 2 minutes before `pulledThrough` gives `recording` with `copy` set; 20 minutes before gives `stopped`. Clock: a heartbeat 301 s ahead of now gives `clockAhead: true` and no row `stopped`; 300 s ahead gives no `clockAhead`. Services: no `services` lines gives the row `recorded: false`, `status: "not-recorded"`.
3. The existing tests still pass, rewritten where Changes 6 says: `go test ./internal/mcp -run 'TestBBCoverage|TestBBCov|TestBL992CoverageSQLThroughTheBridge|TestBL893ChangelogMatchesContract' -count=1` exits 0.
4. CLI equals MCP: `go test ./internal/clicore/cmdtree -run '^TestBL1005BlackboxCoverageJSONEqualsMCP$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (the CLI JSON for one fixture equals the MCP answer `items[0].dataTypes` field for field), and `go test ./internal/clicore/cmdtree -run 'TestBlackboxCoverage' -count=1` exits 0.
5. Code mode equals the direct tool: `go test ./internal/codemode -run '^TestBL1005CoverageInACliRunMatchesTheDirectTool$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (same pattern as `TestCasesToolsInACliRunMatchTheDirectTool`, `internal/codemode/cases_tools_test.go:40`).
6. `go test ./internal/codemode/bindings ./internal/capabilities ./internal/capdata -count=1` exits 0 (goldens and drift are current).
7. `grep -c "behindHostSeconds" internal/mcp/testdata/outputschema/blackbox_get_coverage.json` prints at least 1, and the same for `internal/clicore/schemas/blackbox.coverage.json` (both 0 before this packet; the builder records the before-counts in the PR).
8. Contract: `test -f docs/mcp/contract-fragments/BL-1005-P-02.md` exits 0; `git diff --name-only $BASE..HEAD | grep -cE '^(internal/mcp/contract.go|docs/mcp/CHANGELOG.md)$'` prints 0; `go test ./internal/mcp -run '^TestBL893ChangelogMatchesContract$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1.
9. `go test ./internal/mcpsrv ./internal/clisrv -count=1` exits 0 (tool tiers and CLI handler unchanged).
10. Only the write scope changed or was regenerated by the named commands: `git diff --name-only $BASE..HEAD | grep -vxF -e internal/mcp/blackbox_coverage.go -e internal/mcp/blackbox.go -e internal/mcp/blackbox_recid.go -e internal/mcp/blackbox_coverage_policy_test.go -e internal/mcp/blackbox_host_test.go -e internal/mcp/blackbox_review_test.go -e internal/mcp/testdata/outputschema/blackbox_get_coverage.json -e internal/clicore/schemas/blackbox.coverage.json -e internal/clicore/cmdtree/blackbox_reads.go -e internal/clicore/cmdtree/blackbox_host_cli_test.go -e internal/clicore/cmdtree/blackbox_review_cli_test.go -e internal/codemode/coverage_tools_test.go -e internal/codemode/bindings/testdata/unravis.d.ts -e internal/capdata/capabilities.json -e internal/capdata/llms.txt -e docs/llms.txt -e internal/clicore/cmdtree/testdata/adapter-contracts.golden -e docs/mcp/contract-fragments/BL-1005-P-02.md | wc -l` prints 0.
11. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity
- CLI: `unravis blackbox coverage --host web` (exists; this packet changes its output and table)
- MCP: `blackbox_get_coverage` (exists; output changes, fragment for the contract entry)
- Code mode: `unravis.blackbox_get_coverage` (exists; d.ts golden updated)
The parity proof is Evals 4 and 5 together with Eval 1 and 2, which run the same fixture through each door.
