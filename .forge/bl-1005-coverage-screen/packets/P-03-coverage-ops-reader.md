# P-03 coverage-ops-reader: `unravis ops coverage` and `ops_coverage` follow the same judge

Wave W0, step 4 (after P-02 merges; both rewrite the Code mode d.ts golden, so they are sequential). Parallel with P-04 and P-07. MERGE GATE: D-1 and D-2 answered. Release rc.84. Risk: medium. Builder: Sonnet, medium effort.

## Outcome
The file reader (`unravis ops coverage`, MCP `ops_coverage`, Code mode `unravis.ops_coverage`) lists the same seven types in the same order with the same `status`, `say`, `stale` and `behindHostSeconds` as the MCP coverage, judged by the P-01 package. It no longer has its own copy of the stale rule.

## Write scope
- `internal/clicore/cmdtree/ops_coverage.go`
- `internal/clicore/cmdtree/ops_blackbox_test.go` (extend; keep every existing test)
- `internal/clicore/schemas/ops.coverage.json`
- `internal/mcp/testdata/outputschema/ops_coverage.json`
- `internal/mcp/ops.go` (only the one `ops_coverage` description line at `:685`, to match the new rule)
- `internal/clioffline/blackbox_window.go` (only the `groupPresent` map, if P-06 has not added the service group yet it stays untouched)
- `internal/codemode/bindings/testdata/unravis.d.ts` (rewrite with `-update`)

## Must not change
The read caps (256 MiB read, 2 MiB printed, 60 s), exit codes (4, 5, 7), the audit line, `recordId` shape, the "files only, never a path" rule, the MCP `blackbox_get_coverage` code (P-02).

## Changes
1. Step 1 check (write the result in the PR): does the recording manifest (`internal/blackbox/manifest.go`) hold keep days, max GB and bytes? If yes add a `retention` object with the same fields as `mcp.BlackboxRetention`. If not, add no `retention` and put a one-line reason in the command help (`no: the recording files do not hold the keep settings`). The `sql` verdict stays out of this reader: it needs the recorder's own `sql-status` (`internal/mcp/blackbox_coverage.go:379`), which is not in the recording files; the help says so.
2. Replace `opsCoverageTypes` (`ops_coverage.go:55`) with `coverage.Order`; map presence per sample with `coverage.TypeOfGroup` instead of `mcp.BlackboxTypeOfGroup` plus the four-type filter. Rows for types never seen are emitted with `recorded: false` (D-2 A).
3. Replace the two inline stale lines (`ops_coverage.go:182` and `:186`) with `coverage.Judge`. The heartbeat is the host_metrics `last`.
4. Add `status`, `say`, `behindHostSeconds` to `opsCoverageType`; keep `truncated`.
5. Update the long help sentence about "stale is true when ..." to the per-class rule.
6. `TestOpsCoverageKeysAreTheKeysOfTheMCPCoverage` (`ops_blackbox_test.go:869`) stays and now also checks the three new keys.

## Proof
Run the evals. Live: on the owner PC, `unravis ops coverage --from <24 h ago UTC> --to <now UTC> --json` shows `events` as `quiet`, not stale, while host_metrics is fresh.

## Depends on
P-01, P-02 (P-01b only if step 1 finds keep settings in the manifest).

## Eval
1. `go test ./internal/clicore/cmdtree -run "TestOpsCoverage|TestOpsBlackboxAndCoverageAnswersHoldThePublishedSchemas|TestBL1005Ops" -count=1` exits 0.
2. `go test ./internal/clicore/cmdtree -run TestBL1005OpsCoverageSameStatusAsMCP -count=1` passes: one fixture (a 3 hour recording from `opsRecord3h`, `ops_blackbox_test.go`) gives, for each of the seven types, the same `status` and `stale` as `coverage.Judge` with the same inputs, and the MCP detail rows built from the same samples agree on `type` order.
3. `go test ./internal/clicore/cmdtree -run TestBL1005OpsCoverageEventsQuietWhileHostFresh -count=1` passes: events last 600 s old, host last 5 s old: `events.status == "quiet"`, `stale == false`.
4. `go test ./internal/clicore/cmdtree -run TestOpsCoverageStaleIsTrueAtTenMinutesAndFalseAtOne -count=1` passes unchanged (host rule not moved).
5. `grep -c "BlackboxStaleAfter" internal/clicore/cmdtree/ops_coverage.go` prints `0` (the inline rule is gone).
6. `go test ./internal/mcp -run "TestOps" -count=1` exits 0 (the `ops_coverage` tool and its schema test).
7. `go test ./internal/codemode/bindings -count=1` exits 0.
8. `go test ./internal/codemode -run TestBL1005OpsCoverageInACliRunMatchesTheDirectTool -count=1` passes (Code mode `unravis.ops_coverage` equals the direct tool).

## Parity
- CLI: `unravis ops coverage` (exists; output changes).
- MCP: `ops_coverage` (exists; output changes under the Contract entry written in P-02).
- Code mode: `unravis.ops_coverage` (exists).
Written reason for `sql` and (possibly) `retention` being absent here: `no: the reader sees recording files only; the SQL verdict needs the recorder's own sql-status`. Eval 2 and 8 prove the door returns the same type rows and statuses as the screen's data.
