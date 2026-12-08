# P-15 Audit batch planner (names into batches of 8)

Wave W0-a once decision D-5 is answered (pure code, no dependency). Risk low. Release: rc.85.

## Outcome

A pure function turns a list of source names into ordered batches of at most 8 connected sources, reports unknown names, and removes duplicates. It makes no query.

## Write scope

- `internal/audit/batch.go` (new)
- `internal/audit/batch_test.go` (new)

## Must not change

`internal/audit/models.go` (`MaxSources = 8`), `query.go` validation, any endpoint, `internal/mcp/*`.

## Changes

1. First read how a source is named today: `grep -n "Label\|Name" internal/audit/models.go` and the `audit_list_sources` output (`internal/mcp/tools.go:118-139`). UNVERIFIED whether names are unique; if not, the planner takes label plus environment and reports ambiguous names as `ambiguous-name` instead of choosing. Write the finding into the PR.
2. `PlanBatches(names []string, sources []Source) (BatchPlan, error)`: up to 40 names; order kept; duplicates removed; batches of 8; unknown and ambiguous names listed with their position; each batch lists source ids.
3. Tests: `TestBL1009BatchPlan` (40 names to 5 batches of 8; 17 names to 8, 8, 1; duplicates; unknown name; empty list refused), `TestBL1009BatchOrder`, `TestBL1009BatchAmbiguous`.

## Proof

Table tests.

## Depends on

Owner answer to D-5. No packet.

## Eval

1. `go test ./internal/audit -run 'TestBL1009Batch' -count=1` exits 0.
2. `grep -c 'MaxSources' internal/audit/batch.go` is at least 1 (the batch size is the existing constant, not a new number).
3. `go list -deps ./internal/audit | grep -c 'api-audit-explorer/internal/mcp'` is 0.
4. `git diff --name-only origin/develop...HEAD` lists only the two files above.
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: pure planning code, the doors are in P-16.
- MCP: no: pure planning code, the doors are in P-16.
- Code mode: no: pure planning code, the doors are in P-16.
