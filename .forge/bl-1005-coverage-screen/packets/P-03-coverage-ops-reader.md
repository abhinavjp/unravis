# P-03 coverage-ops-reader: `unravis ops coverage` and `ops_coverage` follow the same judge

> **Update 2026-12-08.** The owner answered BL-1005 D-1 A and D-2 A. The merge gate on D-1 and D-2 below is cleared and removed from the graph (`graph-edges.json`: node "OWNER BL-1005 D-1 and D-2" and its three edges are gone). This packet may merge as soon as its other conditions hold.

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0, step 4 (after P-02 merges; both rewrite the Code mode d.ts golden, so they are sequential). Parallel with P-04 and P-07. MERGE GATE: D-1 and D-2 answered. Release rc.84. Risk: medium. Builder: Sonnet, medium effort.

## Outcome
The file reader (`unravis ops coverage`, MCP `ops_coverage`, Code mode `unravis.ops_coverage`) lists the same seven types in the same order with the same `status`, `say`, `stale` and `behindHostSeconds` as the MCP coverage, judged by the P-01 package. It no longer has its own copy of the stale rule. For a recording folder that holds `pull-record.json` (a saved copy, REQ-016) it sets `copy` and judges against `pulledThrough`; when the newest host reading is over 5 minutes ahead of this PC's clock it sets `clockAhead` (REQ-017). Same words as the other doors.

## Write scope
- `internal/clicore/cmdtree/ops_coverage.go`
- `internal/clicore/cmdtree/ops_blackbox_test.go` (extend; keep every existing test)
- `internal/clicore/schemas/ops.coverage.json`
- `internal/mcp/testdata/outputschema/ops_coverage.json`
- `internal/mcp/ops.go` (only the one `ops_coverage` description line at `:685`, to match the new rule)
- `internal/clioffline/blackbox_window.go` (only the `groupPresent` map, if P-06 has not added the service group yet it stays untouched)
- `internal/codemode/ops_coverage_tools_test.go` (new)
- `internal/codemode/bindings/testdata/unravis.d.ts` (rewrite with `-update`)
- `internal/capdata/capabilities.json`, `internal/capdata/llms.txt`, `docs/llms.txt`, `internal/clicore/cmdtree/testdata/adapter-contracts.golden` (only the `ops_coverage` lines, only if the drift tests fail, regenerated with the generator the failing test names)
- `docs/mcp/contract-fragments/BL-1005-P-03.md` (new, plain text; SHARED-RULES R2)

## Must not change
The read caps (256 MiB read, 2 MiB printed, 60 s), exit codes (4, 5, 7), the audit line, `recordId` shape, the "files only, never a path" rule, the MCP `blackbox_get_coverage` code (P-02), `ContractVersion` and `docs/mcp/CHANGELOG.md` (only BL-1009 P-17 edits them).

## Changes
1. Step 1 check (write the result in the PR): does the recording manifest (`internal/blackbox/manifest.go`) hold keep days, max GB and bytes? If yes add a `retention` object with the same fields as `mcp.BlackboxRetention`. If not, add no `retention` and put a one-line reason in the command help (`no: the recording files do not hold the keep settings`). The `sql` verdict stays out of this reader: it needs the recorder's own `sql-status` (`internal/mcp/blackbox_coverage.go:379`), which is not in the recording files; the help says so.
2. Replace `opsCoverageTypes` (`ops_coverage.go:55`) with `coverage.Order`; map presence per sample with `coverage.TypeOfGroup` instead of `mcp.BlackboxTypeOfGroup` plus the four-type filter. Rows for types never seen are emitted with `recorded: false` (D-2 A).
3. Replace the two inline stale lines (`ops_coverage.go:182` and `:186`) with `coverage.Judge`. The heartbeat is the host_metrics `last`.
4. Add `status`, `say`, `behindHostSeconds` to `opsCoverageType`; keep `truncated`.
5. Update the long help sentence about "stale is true when ..." to the per-class rule.
6. `TestOpsCoverageKeysAreTheKeysOfTheMCPCoverage` (`ops_blackbox_test.go:869`) stays and now also checks the three new keys.
7. Saved copy and clock: the reader takes the folder it was given, calls `coverage.PulledThrough(dir)` (P-01; one file, at most 1 MiB, no link followed) and `coverage.ClockAhead`, and fills `copy` and `clockAhead`. No new read of the recording.
8. Fragment `docs/mcp/contract-fragments/BL-1005-P-03.md`: `ops_coverage` lists seven types in a fixed order and gains `status`, `say`, `behindHostSeconds`, `copy`, `clockAhead`; the meaning of `stale` for events and processes changes as in P-02.

## Proof
Run the evals. Live: on the owner PC, `unravis ops coverage --from <24 h ago UTC> --to <now UTC> --json` shows `events` as `quiet`, not stale, while host_metrics is fresh.

## Depends on
- P-01 and P-02 merged (P-01b too, only if step 1 finds keep settings in the manifest).
- Lane D (SHARED-RULES R1): after BL-1005 P-02 in the lane; it edits `internal/mcp/ops.go` (one line) and `internal/clioffline/blackbox_window.go`. Lane C: after P-02; it edits `internal/clicore/cmdtree/ops_coverage.go` and `internal/clicore/schemas/ops.coverage.json` (both lane C files) and does not edit `internal/mcp/blackbox_coverage.go`.
- P-05 depends on this packet.
- Successor (cross-item): BL-1009 P-17 (the one rc.84 contract bump) starts after this packet is merged, because it folds `docs/mcp/contract-fragments/BL-1005-P-03.md` and deletes it (SHARED-RULES R2).

## Eval
1. `go test ./internal/clicore/cmdtree -run 'TestOpsCoverage|TestOpsBlackboxAndCoverageAnswersHoldThePublishedSchemas' -count=1` exits 0, and the four new tests exist and pass: `go test ./internal/clicore/cmdtree -run '^(TestBL1005OpsCoverageSameStatusAsMCP|TestBL1005OpsCoverageEventsQuietWhileHostFresh|TestBL1005OpsCoverageSavedCopy|TestBL1005OpsCoverageClockAhead)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4, and `grep -c '^func TestBL1005' internal/clicore/cmdtree/ops_blackbox_test.go` prints at least 4.
2. `TestBL1005OpsCoverageSameStatusAsMCP`: one fixture (a 3 hour recording from `opsRecord3h`, `ops_blackbox_test.go`) gives, for each of the seven types, the same `status` and `stale` as `coverage.Judge` with the same inputs, and the MCP detail rows built from the same samples agree on `type` order. `TestBL1005OpsCoverageSavedCopy`: a folder with a `pull-record.json` whose `finished` is 2 minutes after the newest host reading, read 6 hours later, gives `recording` and `copy` set; with 20 minutes it gives `stopped`. `TestBL1005OpsCoverageClockAhead`: a host reading 301 s ahead of the PC clock gives `clockAhead: true`, 300 s does not.
3. `TestBL1005OpsCoverageEventsQuietWhileHostFresh`: events last 600 s old, host last 5 s old: `events.status == "quiet"`, `stale == false`.
4. `go test ./internal/clicore/cmdtree -run '^TestOpsCoverageStaleIsTrueAtTenMinutesAndFalseAtOne$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (host rule not moved, test unedited).
5. `grep -c "BlackboxStaleAfter" internal/clicore/cmdtree/ops_coverage.go` prints `0` (the inline rule is gone).
6. `go test ./internal/mcp -run 'TestOps' -count=1` exits 0 (the `ops_coverage` tool and its schema test).
7. `go test ./internal/codemode/bindings ./internal/capabilities ./internal/capdata -count=1` exits 0 (goldens and drift are current).
8. `go test ./internal/codemode -run '^TestBL1005OpsCoverageInACliRunMatchesTheDirectTool$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (Code mode `unravis.ops_coverage` equals the direct tool; the test is in `internal/codemode/ops_coverage_tools_test.go`).
9. Contract and scope: `test -f docs/mcp/contract-fragments/BL-1005-P-03.md` exits 0; `git diff --name-only $BASE..HEAD | grep -cE '^(internal/mcp/contract.go|docs/mcp/CHANGELOG.md)$'` prints 0; `git diff --name-only $BASE..HEAD | grep -vxF -e internal/clicore/cmdtree/ops_coverage.go -e internal/clicore/cmdtree/ops_blackbox_test.go -e internal/clicore/schemas/ops.coverage.json -e internal/mcp/testdata/outputschema/ops_coverage.json -e internal/mcp/ops.go -e internal/clioffline/blackbox_window.go -e internal/codemode/ops_coverage_tools_test.go -e internal/codemode/bindings/testdata/unravis.d.ts -e internal/capdata/capabilities.json -e internal/capdata/llms.txt -e docs/llms.txt -e internal/clicore/cmdtree/testdata/adapter-contracts.golden -e docs/mcp/contract-fragments/BL-1005-P-03.md | wc -l` prints 0.

## Parity
- CLI: `unravis ops coverage --from 2026-01-01T00:00:00Z --to 2026-01-02T00:00:00Z` (exists; output changes).
- MCP: `ops_coverage` (exists; output changes, contract fragment BL-1005-P-03).
- Code mode: `unravis.ops_coverage` (exists).
Absent `sql` here: `no: the reader sees recording files only; the SQL verdict needs the recorder's own sql-status` (and `retention` too unless step 1 finds the keep settings in the manifest). Eval 2 and 8 prove the door returns the same type rows and statuses as the screen's data.
