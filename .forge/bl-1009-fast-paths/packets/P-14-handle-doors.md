# P-14 The handle in the MCP tool, Code mode and the CLI

Wave W0-h. Risk medium. Release: with P-13.

## Outcome

`blackbox_get_series` and `unravis blackbox series` show the "still running" status, and take the handle back to fetch the finished answer. Plain words tell the reader what to do next.

## Write scope

- `internal/mcp/blackbox.go`
- `internal/mcp/blackbox_handle_test.go` (new)
- `internal/clicore/cmdtree/blackbox_reads.go`
- `internal/clicore/cmdtree/blackbox_handle_test.go` (new)

## Must not change

The route and the store (P-13), `resolution` handling (P-12), the 40-line cap, ranked field code (BL-1012 P-04 and P-05 edit the same two files in W0-g, before this packet).

## Changes

1. MCP input `resultId` (string, the handle). A call that gets 202 returns the status object as the tool result with `partial: false`, a `note`: "Still reading this recording: {hoursRead} of {hoursTotal} hours. Ask again with resultId in {retryAfterSeconds} seconds. The answer is kept for {keepsForSeconds} seconds." Never an error code for "running".
2. The result envelope (`internal/mcp/result.go`) lists the status fields as stable fields of the tool; UNVERIFIED how `toolShapes` handles a result with no rows, read `result.go:70-130` first.
3. CLI: `--result-id ID` on `unravis blackbox series`, exit 0 with the status printed; the follow-up convention and the `RESULT_EXPIRED` code of BL-386 are reused (`internal/clicore/cmdtree/audit.go:256,293`; the code name `RESULT_EXPIRED` is in BL-388's text, UNVERIFIED in code: `grep -rn "RESULT_EXPIRED" internal/clicore`).
4. Tests: `TestBL1009HandleDoorsEqual`, `TestBL1009HandleMCPNote`, `TestBL1009HandleCLI`, `TestBL1009HandleExpired` (plain message and the exit code the audit follow-ups use).

## Proof

`go test ./internal/mcp ./internal/clicore/cmdtree -run TestBL1009Handle -count=1`.

## Depends on

P-13, P-12, BL-1012 P-04 and P-05 (same files, edited first).

## Eval

1. `go test ./internal/mcp -run 'TestBL1009Handle' -count=1` exits 0.
2. `go test ./internal/clicore/cmdtree -run 'TestBL1009Handle|TestEveryCommandIsSelfDocumenting' -count=1` exits 0.
3. `go test ./internal/mcp -run 'TestEveryToolIsSelfDocumenting|TestReadFlagsMatchToolSchemas' -count=1` exits 0.
4. `grep -c 'resultId' internal/mcp/blackbox.go` is at least 3; `grep -c 'result-id' internal/clicore/cmdtree/blackbox_reads.go` is at least 2.
5. `git diff --name-only origin/develop...HEAD` lists only the four files above.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --result-id ID` (this packet).
- MCP: `blackbox_get_series` with `resultId` (this packet).
- Code mode: `unravis.blackbox_get_series` with `resultId` (same tool).
Parity eval: `TestBL1009HandleDoorsEqual` compares the status object from the MCP tool and the CLI on one fake route.
