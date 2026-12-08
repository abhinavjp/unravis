# P-06 Coverage data type `services`

**Wave** W0 step 3 (parallel with P-03, P-05). **Release** rc.84. **Risk** low, with a merge-order risk (BL-1005 edits the same coverage files). **Spec** REQ-013.

## Outcome

`unravis blackbox coverage`, MCP `blackbox_get_coverage`, Code mode and the file reader `unravis ops coverage` / `ops_coverage` list the data type `services` when it was recorded: first and last record, lag, gaps, stale. A recorder without the group shows no `services` entry and no error.

## Write scope

- `internal/mcp/blackbox_coverage.go` (type constant, `bbTypeOfGroup` case, the list of kinds)
- `internal/mcp/blackbox_recid.go` (the exported constant `BlackboxTypeServices`)
- `internal/mcp/blackbox_coverage_services_test.go` (new)
- `internal/clicore/cmdtree/ops_coverage.go` (the type list and the help sentence)
- `internal/clicore/cmdtree/ops_coverage_services_test.go` (new; test `TestOpsCoverageServices`)
- `internal/clicore/schemas/ops.coverage.json` and `internal/clicore/schemas/blackbox.coverage.json` (description words only)

## Must not change

- The stale rule (5 minutes), the existing four types, the SQL verdict and retention objects.
- `internal/mcp/blackbox.go` (P-05 owns it).
- Any BL-1005 change: if BL-1005 has merged, rebase and add only the `services` line to the lists it created.

## Changes

1. `bbTypeServices = "services"` and `BlackboxTypeServices`; `bbTypeOfGroup("services")` returns it; the kinds list adds it only when a line of that group has a point in either read (the same rule as `sql`).
2. `opsCoverageTypes` adds it; it is listed only when seen (as `sql`). The ops reader finds it through the group presence table added in P-07: P-06 adds no reader code beyond the list.
3. Tests: a fake recording with the group gives a `services` entry with the right first and last; one without it gives no entry; a gap in the group's own rounds counts as a gap of that type only.
4. Help words: "the data types are host_metrics, processes, events, sql and services (each only when it was recorded)".

## Proof

Evals below.

## Depends on

P-04 (series lines of the group, which coverage reads) and P-07 (the file reader finds the group through the presence table that P-07 extends; `ops coverage` cannot see `services` before it).

## Eval

1. `go test ./internal/mcp -run 'TestBBCovServices|TestBBCov' -count=1` exits 0 (`TestBBCovServices` is the new test; the existing coverage tests still pass).
2. `go test ./internal/clicore/cmdtree -run 'TestOpsCoverageServices|TestBlackboxCoverage|TestOpsBlackbox' -count=1` exits 0.
3. `grep -c "services" internal/mcp/blackbox_coverage.go` is at least 2 and `grep -c "BlackboxTypeServices" internal/mcp/blackbox_recid.go` prints 1.
4. `go test ./internal/clicore/... ./internal/mcp -count=1` exits 0.
5. `go vet ./internal/mcp ./internal/clicore/...` exits 0.

## Parity

- CLI: `unravis blackbox coverage` and `unravis ops coverage` (exist; the `services` type is added).
- MCP: `blackbox_get_coverage` and `ops_coverage`.
- Code mode: `unravis.blackbox_get_coverage` and `unravis.ops_coverage`.
