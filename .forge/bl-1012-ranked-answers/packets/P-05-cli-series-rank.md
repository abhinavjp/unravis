# P-05 CLI `unravis blackbox series --rank`

> **Update 2026-12-08 (owner decision BL-1012 D-1 C).** The answer carries TWO lists, `ranked.changedFirst` (earliest start first) and `ranked.changedMost` (largest change first), each with up to 10 items. There is no single `ranked.items` list and no single `rank` field any more; an item carries `firstRank` and `mostRank`. Where this packet still says `ranked.items`, `scoreRank`, "17" saved example answers or "at most 10 items" for the whole answer, read the two-list shape of `spec.md` REQ-004, REQ-011 and REQ-015.

Item folder: `.forge/bl-1012-ranked-answers/` (spec.md, decisions.md, context.md). Wave W0 step 10. Risk low. Release: rc.84. Lane D: after P-04, before P-07 (SHARED-RULES R1); rebase on develop first.

## Outcome

The CLI series command accepts `--rank`, sends it to the series route (P-02) and prints `ranked` in `-o json` and as a short plain table in the default output. The packet regenerates the generated files its new flag moves and leaves a contract fragment.

## Write scope

- `internal/clicore/cmdtree/blackbox_reads.go` (flag, body field, print)
- `internal/clicore/cmdtree/blackbox_rank_print.go` (new: plain table for the default output)
- `internal/clicore/cmdtree/blackbox_rank_test.go` (new)
- `internal/clicore/schemas/blackbox.series.json` (the `rank` property of the CLI input; `additionalProperties` is false, so the flag and the schema change together)
- `docs/mcp/contract-fragments/BL-1012-P-05.md` (new; SHARED-RULES R2)
- the generated files this change moves, named in `.forge/bl-1012-ranked-answers/generated-set.txt`, made by the three commands in `.forge/bl-1009-fast-paths/plan.md` "Generated files"

## Must not change

`ops_blackbox.go` (P-03), the `--resolution` flag of BL-1009 P-12 and the handle output of BL-1009 P-14 (P-14 edits this file later, after this packet), JSON output of calls without `--rank`, `ContractVersion` (BL-1009 P-17).

## Changes

1. `--rank` (bool, default false), help text: "Also list which figures changed first and which changed most, and by how much. This is order and size, not cause."
2. `-o json`: the `ranked` object is printed exactly as the route returned it.
3. Default output: a header line ("Figures that changed first, in time order"), then one row per item of `changedFirst`: time (UTC), figure label, direction, normal, peak, then the `says` sentence under it for item 1 only; then a second header line ("Figures that changed most"), the same columns for `changedMost`; the last line is the closing sentence of REQ-013. An empty answer prints the `note` in words (REQ-021).
4. Fragment and generated files: write the fragment (new optional flag `--rank`; additive); run the three update commands and keep only the diff that names the new flag.
5. Tests: `TestBL1012CLIFlag` (flag registered, schema property present), `TestBL1012CLIBody` (body holds `rank:true`; no `rank` field when false), `TestBL1012CLIWords` (default output holds no forbidden word of REQ-013), `TestBL1012CLIEmptyNote` (an empty list prints the note).

## Proof

New tests pass; existing `cmdtree` tests pass with no edit; the drift tests are green in this packet.

## Depends on

P-02, P-04 (this item), BL-1009 P-12 (the file `blackbox_reads.go` after its edit). Lane D place: after P-04, before P-07. Successor: BL-1009 P-17 folds this packet's fragment `docs/mcp/contract-fragments/BL-1012-P-05.md` into the one contract section and deletes it; P-17 is the last packet of lane D and does not merge before this packet (SHARED-RULES R1, R2).

## Eval

1. `go test ./internal/clicore/cmdtree -run '^(TestBL1012CLIFlag|TestBL1012CLIBody|TestBL1012CLIWords|TestBL1012CLIEmptyNote)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4 (all created here).
2. `go test ./internal/capabilities ./internal/clicore/... ./internal/codemode/bindings ./internal/mcp -count=1` exits 0 (whole packages, drift tests included: regenerated here, not later).
3. `grep -c 'rank' internal/clicore/cmdtree/blackbox_reads.go` is at least 2.
4. `go run ./cmd/unravis blackbox series --help | grep -c -- '--rank'` is 1 (`cmd/unravis` exists).
5. `node -e "process.exit(require('./internal/clicore/schemas/blackbox.series.json').input.properties.rank ? 0 : 1)"` exits 0, and `test -f docs/mcp/contract-fragments/BL-1012-P-05.md` exits 0.
6. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/clicore/cmdtree/blackbox_reads.go -e internal/clicore/cmdtree/blackbox_rank_print.go -e internal/clicore/cmdtree/blackbox_rank_test.go -e internal/clicore/schemas/blackbox.series.json -e docs/mcp/contract-fragments/BL-1012-P-05.md -f .forge/bl-1012-ranked-answers/generated-set.txt | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --rank` (this packet).
- MCP: `blackbox_get_series` with `rank` (P-04).
- Code mode: `unravis.blackbox_get_series` with `rank` (same tool as P-04).
Parity eval: P-06 `TestBL1012DoorsEqual`.
