# P-12 `blackbox_get_series` and `unravis blackbox series` take `resolution`

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 7. Risk medium. Release: rc.84. Lane D: after P-10, before BL-1012 P-03 (SHARED-RULES R1); rebase on develop first.

## Outcome

The MCP tool, Code mode and the CLI ask the series route for a resolution and show what came back. Their window may be up to 7 days when a minute-based resolution is used (REQ-030); 24 hours otherwise. A refused value says what is accepted (REQ-035). The packet regenerates the generated files its new input moves and leaves a contract fragment.

## Write scope

- `internal/mcp/blackbox.go` (`bbSeriesBody` `:384-389`, `blackboxSeries` `:595-671`, tool text `:782-783`)
- `internal/mcp/blackbox_resolution_test.go` (new)
- `internal/clicore/cmdtree/blackbox_reads.go` (`blackboxSeriesSpec`, `:53-65`)
- `internal/clicore/cmdtree/blackbox_resolution_test.go` (new)
- `internal/clicore/schemas/blackbox.series.json` (the `resolution` property and the window sentence of the description; `additionalProperties` is false, so the flag and the schema change together)
- `docs/mcp/contract-fragments/BL-1009-P-12.md` (new; SHARED-RULES R2)
- the generated files this change moves, named in `.forge/bl-1009-fast-paths/generated-set.txt`, made by the three commands in `plan.md` "Generated files"

## Must not change

Group list and the 40-line cap, `points` 1-120, record id building (`ID:line:key`), the answer keys that exist, `internal/mcp/ops.go` (P-10), `ContractVersion` (P-17), `internal/server/*` (P-11).

## Changes

1. MCP input `resolution` (same values and the same parser as P-10, `blackbox.ParseResolution`); window rule: at most 24 h with `raw`, at most 7 days with `auto` or a number; a refused window says "window: up to 7 days (24 hours with resolution raw)" (REQ-035). The body sent to the route carries `resolution`.
2. The answer passes `resolution`, `resolutionMinutes` and `rollup` through after `cleanText`, and the `note` gains one plain sentence: "Each point is the average of whole minutes; the lowest and highest are kept. Ask for resolution raw for every reading." The tool text names the three answer fields.
3. CLI: `--resolution raw|auto|1..60` on `unravis blackbox series`, help text with the values, default and widening (REQ-021), the same `-o json` answer as the MCP tool; the schema file gets the `resolution` property.
4. Fragment and generated files: write the fragment (new optional input `resolution` and new optional output fields; why additive); run the three update commands of `plan.md` and keep only the diff that names the new input and fields.
5. Tests: `TestBL1009SeriesMCPResolution` (input checks, window rule, body), `TestBL1009WindowRefusalSentence` (a 30-day window gets the REQ-035 sentence), `TestBL1009SeriesMCPEqualsRoute` (fake dashboard route returning the P-11 builder's output), `TestBL1009SeriesCLIResolution` (flag, schema property, same sentence).

## Proof

`go test ./internal/mcp ./internal/clicore/cmdtree -run TestBL1009 -count=1`.

## Depends on

P-10, P-11. Lane D place: after P-10, before BL-1012 P-03. The schema file `internal/clicore/schemas/blackbox.series.json` is also in lane S; P-11 (the earlier lane S packet of this item) does not edit it, so this edit needs no further wait. Owner decision D-2. Successor: BL-1009 P-17 folds this packet's fragment `docs/mcp/contract-fragments/BL-1009-P-12.md` into the one contract section and deletes it; P-17 is the last packet of lane D and does not merge before this packet (SHARED-RULES R1, R2).

## Eval

1. `go test ./internal/mcp -run '^(TestBL1009SeriesMCPResolution|TestBL1009WindowRefusalSentence|TestBL1009SeriesMCPEqualsRoute)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (all created here).
2. `go test ./internal/clicore/cmdtree -run '^TestBL1009SeriesCLIResolution$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (created here), and `go test ./internal/clicore/cmdtree -run '^(TestEveryCommandIsSelfDocumenting|TestReadFlagsMatchToolSchemas)$' -count=1` exits 0.
3. `go test ./internal/mcp -run '^TestEveryToolIsSelfDocumenting$' -count=1` exits 0.
4. `go test ./internal/capabilities ./internal/clicore/... ./internal/codemode/bindings ./internal/mcp -count=1` exits 0 (whole packages, drift tests included: regenerated here, not later).
5. `grep -c 'resolution' internal/mcp/blackbox.go` is at least 4; `grep -c 'resolution' internal/clicore/cmdtree/blackbox_reads.go` is at least 3.
6. `node -e "process.exit(require('./internal/clicore/schemas/blackbox.series.json').input.properties.resolution ? 0 : 1)"` exits 0.
7. `test -f docs/mcp/contract-fragments/BL-1009-P-12.md` exits 0.
8. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/mcp/blackbox.go -e internal/mcp/blackbox_resolution_test.go -e internal/clicore/cmdtree/blackbox_reads.go -e internal/clicore/cmdtree/blackbox_resolution_test.go -e internal/clicore/schemas/blackbox.series.json -e docs/mcp/contract-fragments/BL-1009-P-12.md -f .forge/bl-1009-fast-paths/generated-set.txt | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
9. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --resolution minute` (this packet).
- MCP: `blackbox_get_series` with `resolution` (this packet).
- Code mode: `unravis.blackbox_get_series` with `resolution` (same tool; the typings in `unravis.d.ts` are regenerated here).
Parity eval: `TestBL1009SeriesMCPEqualsRoute` plus `TestBL1009SeriesCLIResolution` use one fixture answer and compare line keys and the `resolution` fields across the two doors.
