# P-14 The handle in the MCP tool, Code mode and the CLI

> **Update 2026-12-08.** BL-1010 P-02 is deferred last and has left lane D: after this packet the next lane D packet is BL-1009 P-17. Read "before BL-1010 P-02" below as "before BL-1009 P-17".

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 12. Risk medium. Release: rc.84. Lane D: after BL-1012 P-07 (the last BL-1012 packet of lane D), before BL-1010 P-02 (SHARED-RULES R1); rebase on develop first.

## Outcome

`blackbox_get_series` and `unravis blackbox series` show the "still running" status, take the handle back to fetch the finished answer, and can cancel a running read. They ask the route for a handle (`acceptHandle: true`). Plain words tell the reader what to do next. The packet regenerates the generated files its new inputs move and leaves a contract fragment.

## Write scope

- `internal/mcp/blackbox.go`
- `internal/mcp/blackbox_handle_test.go` (new)
- `internal/clicore/cmdtree/blackbox_reads.go`
- `internal/clicore/cmdtree/blackbox_handle_test.go` (new)
- `internal/clicore/schemas/blackbox.series.json` (the `resultId` and `cancel` properties; `additionalProperties` is false, so the flags and the schema change together)
- `docs/mcp/contract-fragments/BL-1009-P-14.md` (new; SHARED-RULES R2)
- the generated files this change moves, named in `.forge/bl-1009-fast-paths/generated-set.txt`, made by the three commands in `plan.md` "Generated files"

## Must not change

The route and the store (P-13), `resolution` handling (P-12), the 40-line cap, ranked field code (BL-1012 P-04 and P-05 edited the same two files before this packet), `ContractVersion` (P-17).

## Changes

1. MCP input `resultId` (string, the handle) and `cancel` (boolean, only with `resultId`). The tool sets `acceptHandle: true` in the body it sends to the route. A call that gets 202 returns the status object as the tool result with `partial: false`, a `note`: "Still reading this recording: {hoursRead} of {hoursTotal} hours. Ask again with resultId in {retryAfterSeconds} seconds. The answer is kept for {keepsForSeconds} seconds." Never an error code for "running". The tool text names `retryAfterSeconds`, `keepsForSeconds` and the five statuses.
2. The result envelope (`internal/mcp/result.go`) lists the status fields as stable fields of the tool; UNVERIFIED how `toolShapes` handles a result with no rows, read `result.go:70-130` first (grep: `grep -n "toolShapes" internal/mcp/*.go`).
3. CLI: `--result-id ID` and `--cancel` on `unravis blackbox series`, exit 0 with the status printed; the follow-up convention and the `RESULT_EXPIRED` code of BL-386 are reused (`internal/clicore/cmdtree/audit.go:256,293`; the code name `RESULT_EXPIRED` is in BL-388's text, UNVERIFIED in code: `grep -rn "RESULT_EXPIRED" internal/clicore`). The schema file gets the `resultId` and `cancel` properties.
4. Fragment and generated files: write the fragment (a call can now answer with a status object instead of data: this is why BL-1009 bumps the contract; new optional inputs `resultId`, `cancel`); run the three update commands of `plan.md` and keep only the diff that names the new inputs and fields.
5. Tests: `TestBL1009HandleDoorsEqual`, `TestBL1009HandleMCPNote`, `TestBL1009HandleCLI`, `TestBL1009HandleExpired` (plain message and the exit code the audit follow-ups use), `TestBL1009HandleCancelDoors` (`cancel` and `--cancel` send `cancel: true` with the handle and print `cancelled`).

## Proof

`go test ./internal/mcp ./internal/clicore/cmdtree -run TestBL1009Handle -count=1`.

## Depends on

P-13, P-12, BL-1012 P-07. Lane D place: after BL-1012 P-07, before BL-1010 P-02, then BL-1009 P-17 (R2A-33). Owner decision D-3. Successor: BL-1009 P-17 folds this packet's fragment `docs/mcp/contract-fragments/BL-1009-P-14.md` into the one contract section and deletes it; P-17 is the last packet of lane D and does not merge before this packet (SHARED-RULES R1, R2).

## Eval

1. `go test ./internal/mcp -run '^(TestBL1009HandleDoorsEqual|TestBL1009HandleMCPNote|TestBL1009HandleExpired)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (all created here).
2. `go test ./internal/clicore/cmdtree -run '^(TestBL1009HandleCLI|TestBL1009HandleCancelDoors)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (created here), and `go test ./internal/clicore/cmdtree -run '^(TestEveryCommandIsSelfDocumenting|TestReadFlagsMatchToolSchemas)$' -count=1` exits 0.
3. `go test ./internal/mcp -run '^TestEveryToolIsSelfDocumenting$' -count=1` exits 0.
4. `go test ./internal/capabilities ./internal/clicore/... ./internal/codemode/bindings ./internal/mcp -count=1` exits 0 (whole packages, drift tests included: regenerated here, not later).
5. `grep -c 'resultId' internal/mcp/blackbox.go` is at least 3; `grep -c 'result-id' internal/clicore/cmdtree/blackbox_reads.go` is at least 2; `grep -c 'acceptHandle' internal/mcp/blackbox.go` is at least 1.
6. `node -e "const p=require('./internal/clicore/schemas/blackbox.series.json').input.properties; process.exit(p.resultId && p.cancel ? 0 : 1)"` exits 0.
7. `test -f docs/mcp/contract-fragments/BL-1009-P-14.md` exits 0.
8. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/mcp/blackbox.go -e internal/mcp/blackbox_handle_test.go -e internal/clicore/cmdtree/blackbox_reads.go -e internal/clicore/cmdtree/blackbox_handle_test.go -e internal/clicore/schemas/blackbox.series.json -e docs/mcp/contract-fragments/BL-1009-P-14.md -f .forge/bl-1009-fast-paths/generated-set.txt | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
9. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --result-id ID` (this packet; `--cancel` with it).
- MCP: `blackbox_get_series` with `resultId` (this packet; `cancel` with it).
- Code mode: `unravis.blackbox_get_series` with `resultId` (same tool).
Parity eval: `TestBL1009HandleDoorsEqual` compares the status object from the MCP tool and the CLI on one fake route.
