# P-06 Coverage data type `services`: tests of the data side (no product code)

**Item folder** `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).
**Wave** W0 step 6. **Release** rc.84. **Risk** low. **Spec** REQ-013 (SHARED-RULES R5). Round 2 (R2A-01): the type constant, the group-to-type mapping and the wrappers in `internal/mcp` are BL-1005's (P-01 `internal/blackbox/coverage/types.go`, P-02 the thin wrapper); the presence entry in the file reader is this item's P-07. Nothing is left to add as product code here, so this packet is two test files.

## Outcome

With the group written by P-02 and read by P-04, P-07, `unravis blackbox coverage`, MCP `blackbox_get_coverage`, Code mode and `unravis ops coverage` show real first, last, gaps and status for `services` on a host that records the group, and "Not recorded" on a host that does not. BL-1005 owns the list of the seven kinds, the "always listed" rule and the status words and has its own fixture tests (its P-06); these tests use rounds written by THIS item's recorder shape (`Sample.Services`) and prove the join, which no BL-1005 test can do before the group exists.

## Write scope

- `internal/mcp/blackbox_coverage_services_data_test.go` (new; named `_data_` so it cannot collide with a BL-1005 file)
- `internal/clicore/cmdtree/ops_coverage_services_data_test.go` (new; test `TestOpsCoverageServicesData`)

## Must not change

- Every product file. In particular not `internal/mcp/blackbox_coverage.go`, `internal/mcp/blackbox_recid.go` and `internal/blackbox/coverage/*` (BL-1005 P-01/P-02 own the constant `TypeServices`, `TypeOfGroup` and the thin wrapper; a second declaration here would not compile).
- The list of kinds, the "all seven kinds always" rule, the status words, the stale rule (5 minutes), the SQL verdict and retention objects: BL-1005 owns them.
- `internal/mcp/blackbox.go` (P-05), `internal/clioffline/*` (P-07 owns the presence entry in `internal/clioffline/blackbox_window.go`), the schema files and every generated file (BL-1005 P-02/P-03 and P-05 of this item already carry the words).
- `opsCoverageTypes` order and membership (BL-1005 P-03 owns it).

## Changes

1. Tests only, MCP side (`TestBBCovServicesData`, `TestBBCovServicesNotRecordedWhenAbsent`, `TestBBCovServicesGapIsOwnType`): a fake recording whose rounds carry `Sample.Services` (P-01 type, written through the P-04 series code) gives a `services` entry with the right first and last when read through the existing coverage code; a fake recording without the group gives, through BL-1005's rule, a `services` row with `recorded: false` and status `not-recorded`; a gap in the group's own rounds counts as a gap of that type only.
2. Test, ops side (`TestOpsCoverageServicesData`): the same three cases through the ops reader, which finds the group through the presence entry that P-07 adds.
3. If a test shows that BL-1005's code does not give the row (for example the type is missing from the seven), do NOT patch it here: reopen BL-1005 P-01/P-02 and say so in the PR.

## Proof

Evals below.

## Depends on

- P-04 (series lines of the group, which coverage reads) and P-07 (the file reader finds the group through the presence entry that P-07 adds).
- BL-1005 P-02 and P-06 merged (the thin `bbTypeOfGroup` wrapper over `coverage.TypeOfGroup` and the seven-kinds rule these tests rely on; lane C order: BL-1005 P-06, then this packet, then this item's P-09). The packet edits no lane C product file, so the order only keeps the tests from running before the rule exists. Rebase on develop first.

## Eval

1. `go test ./internal/mcp -run '^(TestBBCovServicesData|TestBBCovServicesNotRecordedWhenAbsent|TestBBCovServicesGapIsOwnType)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (created here).
2. `go test ./internal/clicore/cmdtree -run '^TestOpsCoverageServicesData$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (created here).
3. `go test ./internal/mcp ./internal/clicore/... ./internal/blackbox/coverage -count=1` exits 0 (all existing coverage tests, for example `TestBBCoverageDetailPerDataType` in `blackbox_host_test.go:684`, still pass).
4. `grep -c '"services"' internal/blackbox/coverage/types.go` is at least 2 (the constant and the group map entry that BL-1005 P-01 adds) and `go vet ./internal/mcp ./internal/clicore/...` exits 0.
5. No product file changed: `git diff --name-only $BASE..HEAD | grep -vc '_test\.go$'` prints 0.
6. Scope: `git diff --name-only $BASE..HEAD | grep -vxFf <(sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-06-coverage-type.md | grep -o '`[^`]*`' | tr -d '`')` prints nothing.

## Parity

- CLI: `unravis blackbox coverage` and `unravis ops coverage` (exist; BL-1005 lists the `services` row, P-07 adds the presence entry, these tests prove real data reaches the row).
- MCP: `blackbox_get_coverage` and `ops_coverage`.
- Code mode: `unravis.blackbox_get_coverage` and `unravis.ops_coverage`. Eval 1 and 2 prove the same row through the MCP code (and so Code mode) and through the ops reader.
