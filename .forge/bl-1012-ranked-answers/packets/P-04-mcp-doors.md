# P-04 MCP `rank` on `blackbox_get_series` and `ops_blackbox`

> **Update 2026-12-08 (owner decision BL-1012 D-1 C).** The answer carries TWO lists, `ranked.changedFirst` (earliest start first) and `ranked.changedMost` (largest change first), each with up to 10 items. There is no single `ranked.items` list and no single `rank` field any more; an item carries `firstRank` and `mostRank`. Where this packet still says `ranked.items`, `scoreRank`, "17" saved example answers or "at most 10 items" for the whole answer, read the two-list shape of `spec.md` REQ-004, REQ-011 and REQ-015.

Item folder: `.forge/bl-1012-ranked-answers/` (spec.md, decisions.md, context.md). Wave W0 step 9. Risk medium. Release: rc.84. Lane D: after P-03, before P-05 (SHARED-RULES R1); rebase on develop first.

## Outcome

Both MCP tools accept an optional `rank` boolean, pass it to their route or child, and return `ranked` untouched inside the normal result (REQ-010, REQ-011, REQ-014). The tool text says what it is and what it is not (REQ-013). The packet regenerates the generated files its new input moves and leaves a contract fragment, so the drift tests stay green on develop.

## Write scope

- `internal/mcp/blackbox.go` (input schema, pass-through)
- `internal/mcp/ops.go` (input schema, `--rank` argument)
- `internal/mcp/blackbox_record.go` (only a kind check or an added accepted kind; see change 3)
- `internal/mcp/blackbox_rank_test.go` (new)
- `docs/mcp/contract-fragments/BL-1012-P-04.md` (new; SHARED-RULES R2)
- the generated files this change moves, named in `.forge/bl-1012-ranked-answers/generated-set.txt`, made by the three commands in `.forge/bl-1009-fast-paths/plan.md` "Generated files"

## Must not change

`internal/mcp/contract.go` (BL-1009 P-17), `tools.go`, `schema.go` (BL-1009 P-16), the 90 s MCP child limit that exists today, result size caps.

## Changes

1. `blackbox_get_series`: optional `rank` (boolean) in the input schema; description text: "Set rank to also get two short lists: which figures changed first, and which changed most. They show order and size, not cause. If both are empty, ranked.emptyReason and ranked.note say why." Pass `rank` in the body to the dashboard route (P-02).
2. `ops_blackbox`: optional `rank`; the argument list built for the child adds `--rank` only when true; nothing else changes (typed values only, no free text).
3. `blackbox_get_record` kind check (REQ-009): run `grep -n 'kind\|"line"' internal/mcp/blackbox_record.go` and use the accepted kind. If a ranked item's `recordId` is not accepted, add the line kind to the accepted list here and nothing else.
4. Fragment and generated files: write the fragment (new optional input `rank` on both tools and new optional output field `ranked`; additive); run the three update commands and keep only the diff that names the new input.
5. Tests: `TestBL1012MCPSchemaHasRank` (`grep -c '"rank"'` at least 1 in each of `blackbox.go` and `ops.go`), `TestBL1012MCPNoArgWhenFalse` (`rank` false adds no argument), `TestBL1012MCPHostileRefused` (a hostile value is refused by the schema), `TestBL1012MCPPassThrough` (a fixture `ranked` passes through byte-equal), `TestBL1012MCPRecordIDResolves` (the record id of an item resolves through `blackbox_get_record`).

## Proof

New tests pass; the existing MCP blackbox tests pass with no edit; the drift tests are green in this packet.

## Depends on

P-02, P-03 (this item). BL-1009 P-10, P-12. Lane D place: after P-03, before P-05. Successor: BL-1009 P-17 folds this packet's fragment `docs/mcp/contract-fragments/BL-1012-P-04.md` into the one contract section and deletes it; P-17 is the last packet of lane D and does not merge before this packet (SHARED-RULES R1, R2).

## Eval

1. `go test ./internal/mcp -run '^(TestBL1012MCPSchemaHasRank|TestBL1012MCPNoArgWhenFalse|TestBL1012MCPHostileRefused|TestBL1012MCPPassThrough|TestBL1012MCPRecordIDResolves)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 5 (all created here).
2. `go test ./internal/capabilities ./internal/clicore/... ./internal/codemode/bindings ./internal/mcp -count=1` exits 0 (whole packages: the existing MCP tests and every drift test; regenerated here, not later).
3. `grep -c '"rank"' internal/mcp/blackbox.go` is at least 1 and `grep -c '"rank"' internal/mcp/ops.go` is at least 1.
4. `git diff $BASE..HEAD -- internal/mcp | grep -ci '^+.*\(caused by\|root cause\)'` prints 0 (no new cause wording).
5. `test -f docs/mcp/contract-fragments/BL-1012-P-04.md` exits 0, and `grep -c 'emptyReason' docs/llms.txt` is at least 1.
6. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/mcp/blackbox.go -e internal/mcp/ops.go -e internal/mcp/blackbox_record.go -e internal/mcp/blackbox_rank_test.go -e docs/mcp/contract-fragments/BL-1012-P-04.md -f .forge/bl-1012-ranked-answers/generated-set.txt | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --rank` (P-05) and `unravis ops blackbox --rank` (P-03).
- MCP: `blackbox_get_series` with `rank` and `ops_blackbox` with `rank` (this packet).
- Code mode: `unravis.blackbox_get_series` with `rank` and `unravis.ops_blackbox` with `rank` (same tools; the typings are regenerated here).
Parity eval: P-06 `TestBL1012DoorsEqual`, and the `## Parity` section of the PR.
