# P-12 `blackbox_get_series` and `unravis blackbox series` take `resolution`

Wave W0-f. Risk medium. Release: rc.84.

## Outcome

The MCP tool, Code mode and the CLI ask the series route for a resolution and show what came back. Their window may be up to 7 days when a minute-based resolution is used (REQ-030); 24 hours otherwise.

## Write scope

- `internal/mcp/blackbox.go` (`bbSeriesBody` `:384-389`, `blackboxSeries` `:595-671`, tool text `:782-783`)
- `internal/mcp/blackbox_resolution_test.go` (new)
- `internal/clicore/cmdtree/blackbox_reads.go` (`blackboxSeriesSpec`, `:53-65`)
- `internal/clicore/cmdtree/blackbox_resolution_test.go` (new)

## Must not change

Group list and the 40-line cap, `points` 1-120, record id building (`ID:line:key`), the answer keys that exist, `internal/mcp/ops.go` (P-10), the contract and goldens (P-17), `internal/server/*` (P-11).

## Changes

1. MCP input `resolution` (same values as P-10); window rule: at most 24 h with `raw`, at most 7 days with `auto` or a number (error text names both). Body sent to the route carries `resolution`.
2. The answer passes `resolution`, `resolutionMinutes` and `rollup` through after `cleanText`, and the `note` gains one plain sentence: "Each point is the average of whole minutes; the lowest and highest are kept. Ask for resolution raw for every reading."
3. CLI: `--resolution raw|auto|1..60` on `unravis blackbox series`, help text with the values, default and widening (REQ-021), the same `-o json` answer as the MCP tool.
4. Tests: `TestBL1009SeriesMCPResolution` (input checks, window rule, body), `TestBL1009SeriesMCPEqualsRoute` (fake dashboard route returning the P-11 builder's output), `TestBL1009SeriesCLIResolution`.

## Proof

`go test ./internal/mcp ./internal/clicore/cmdtree -run TestBL1009 -count=1`.

## Depends on

P-11.

## Eval

1. `go test ./internal/mcp -run 'TestBL1009SeriesMCPResolution|TestBL1009SeriesMCPEqualsRoute' -count=1` exits 0.
2. `go test ./internal/clicore/cmdtree -run 'TestBL1009SeriesCLIResolution|TestEveryCommandIsSelfDocumenting' -count=1` exits 0.
3. `go test ./internal/mcp -run 'TestEveryToolIsSelfDocumenting|TestReadFlagsMatchToolSchemas' -count=1` exits 0.
4. `grep -c 'resolution' internal/mcp/blackbox.go` is at least 4; `grep -c 'resolution' internal/clicore/cmdtree/blackbox_reads.go` is at least 3.
5. `go test ./internal/mcp ./internal/clicore/cmdtree -count=1` exits 0 apart from the generated-file drift tests of `internal/capabilities` (fixed by P-17).
6. `git diff --name-only origin/develop...HEAD` lists only the four files above.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --resolution minute` (this packet).
- MCP: `blackbox_get_series` with `resolution` (this packet).
- Code mode: `unravis.blackbox_get_series` with `resolution` (same tool; typings are generated from the tool text in P-17).
Parity eval: `TestBL1009SeriesMCPEqualsRoute` plus `TestBL1009SeriesCLIResolution` use one fixture answer and compare line keys and the `resolution` fields across the two doors.
