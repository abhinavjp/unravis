# P-04 Three-place key test for the pool lines

Item folder: `.forge/bl-1003-iis-queue-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 3 (after P-02 and BL-1002 P-03, which owns the door text). Release rc.84. Risk low.

## Outcome
A test that runs the real server handler and the MCP tool proves the doors return every pool line of the fixture with the same key, label and unit as the series answer, in the same order, with the tool's 40-line cut and `truncated` behaving as REQ-002 says.

## Write scope
- `internal/mcp/blackbox_http_parity_test.go` (new)

## Must not change
- `internal/mcp/blackbox.go` and `internal/clicore/cmdtree/blackbox_reads.go` (BL-1002 P-03 owns them and writes the one `http` sentence); any non-test file.

## Changes
1. `TestBBHTTPPoolLinesThroughTheTool`: seed a recording from the fixture (three pools), call `blackbox_get_series` with `["http"]`; assert keys, labels, units equal the fixture; with 12 pools assert 40 lines, the three totals first, then 12 sizes, `truncated` true.
2. `TestBBHTTPDescriptionNamesPools`: the tool description and the CLI help contain "per app pool" (the sentence added by BL-1002 P-03).

## Proof
Go tests with the real handler, not `bbFake`.

## Depends on
P-02; BL-1002 P-03 (cross-item edge; P-03 also pins `TestBlackboxSeriesCLIRunsTheTool`). The `unit` assertions follow the fixture, which P-03 extends; when this packet starts before P-03 has merged it asserts only keys and labels and P-03 adds the units. No lane file (the new test file is in no lane).

## Eval
1. `go test ./internal/mcp -run 'TestBBHTTPPoolLinesThroughTheTool|TestBBHTTPDescriptionNamesPools' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (created here).
2. `go test ./internal/mcp -count=1` exits 0.
3. `grep -c "series-http-keys.json" internal/mcp/blackbox_http_parity_test.go` is at least 1 (it is 0 before: the file is new).
4. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox series --group http` (op `blackbox.series` runs the tool; pinned by BL-1002 P-03 `TestBlackboxSeriesCLIRunsTheTool`)
- MCP: `blackbox_get_series` (group `http`)
- Code mode: `unravis.blackbox_get_series`
Eval: item 1 is the proof.
