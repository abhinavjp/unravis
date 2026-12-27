# P-15 Audit batch planner (names into batches of 8)

**Replaced 2026-12-26 by the owner's answer to D-5 (plan, do not run).** What is built is REQ-024 in `spec.md`; the text below is kept for reference.

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 1 (pure code, no dependency; the owner decision D-5 is answered or the recommendation is built). Risk low. Release: rc.84.

## Outcome

A pure function turns a list of source names into ordered batches of at most 8 connected sources, reports unknown names, removes duplicates and refuses a list that is empty or longer than 40. It makes no query.

## Write scope

- `internal/audit/batch.go` (new)
- `internal/audit/batch_test.go` (new)

## Must not change

`internal/audit/models.go` (`MaxSources = 8`), `query.go` validation, any endpoint, `internal/mcp/*`.

## Changes

1. First read how a source is named today: `grep -n "Label\|Name" internal/audit/models.go` and the `audit_list_sources` output (`internal/mcp/tools.go:118-139`). UNVERIFIED whether names are unique; if not, the planner takes label plus environment and reports ambiguous names as `ambiguous-name` instead of choosing. Write the finding into the PR.
2. `PlanBatches(names []string, sources []Source) (BatchPlan, error)`: names are trimmed and compared ignoring upper and lower case (REQ-034); a list of 0 names or more than 40 is refused whole with "Give between 1 and 40 sources at a time; split the list." before anything else happens; order kept; duplicates removed; batches of 8; unknown and ambiguous names listed with their position; each batch lists source ids.
3. Tests: `TestBL1009BatchPlan` (40 names to 5 batches of 8; 17 names to 8, 8, 1; duplicates; unknown name; empty list refused), `TestBL1009BatchOrder`, `TestBL1009BatchAmbiguous`, `TestBL1009BatchPlanOver40Refused` (41 and 5,000 names refused, the planner reports 0 batches and no source touched), `TestBL1009BatchNamesTrimmed` (stray spaces and other case match the same source).

## Proof

Table tests.

## Depends on

Owner answer to D-5 (`Status:` in `decisions.md`; if open, build the recommendation and say so in the pull request). No packet. No merge lane (new files only). Before building, the builder reads how audit sources are named (Change 1; the owner's D-5 note says it is not checked yet whether each source has a name the agent can use as written) and, if option A cannot work as worded, stops and reports which words of D-5 change so the owner is told.

## Eval

1. `go test ./internal/audit -run '^(TestBL1009BatchPlan|TestBL1009BatchOrder|TestBL1009BatchAmbiguous|TestBL1009BatchPlanOver40Refused|TestBL1009BatchNamesTrimmed)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 5 (all created here).
2. `grep -c 'MaxSources' internal/audit/batch.go` is at least 1 (the batch size is the existing constant, not a new number).
3. `go list -deps ./internal/audit | grep -c 'api-audit-explorer/internal/mcp'` is 0.
4. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/audit/batch.go -e internal/audit/batch_test.go | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: pure planning code, the doors are in P-16.
- MCP: no: pure planning code, the doors are in P-16.
- Code mode: no: pure planning code, the doors are in P-16.
