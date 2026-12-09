# P-03 `unravis ops blackbox --rank` (the child that the MCP `ops_blackbox` and Salt run)

> **Update 2026-12-08 (owner decision BL-1012 D-1 C).** The answer carries TWO lists, `ranked.changedFirst` (earliest start first) and `ranked.changedMost` (largest change first), each with up to 10 items. There is no single `ranked.items` list and no single `rank` field any more; an item carries `firstRank` and `mostRank`. Where this packet still says `ranked.items`, `scoreRank`, "17" saved example answers or "at most 10 items" for the whole answer, read the two-list shape of `spec.md` REQ-004, REQ-011 and REQ-015.

Item folder: `.forge/bl-1012-ranked-answers/` (spec.md, decisions.md, context.md). Wave W0 step 8. Risk medium. Release: rc.84. Lane D: after BL-1009 P-12 is merged (and everything before it in lane D), before P-04 (SHARED-RULES R1); rebase on develop first.

## Outcome

`unravis ops blackbox --rank` returns the normal answer plus `ranked` for the groups the caller asked for (REQ-002), built by `internal/bbrank`, from the same read that the summary already makes. Without `--rank` the output is byte-equal to today's. The packet regenerates the generated files its new flag moves and leaves a contract fragment.

## Write scope

- `internal/clioffline/blackbox_rank.go` (new: converts the read's minute bins to `bbrank` input, builds record ids with `mcp.BlackboxRecordID` or the clioffline copy of its rule)
- `internal/clioffline/blackbox_window.go` (one hook, only if the bins are not already in reach there)
- `internal/clicore/cmdtree/ops_blackbox.go` (the `--rank` flag and passing it on)
- `internal/clioffline/blackbox_rank_test.go` (new)
- `internal/clicore/schemas/ops.blackbox.json` (the `rank` property of the CLI input, `additionalProperties` is false)
- `docs/mcp/contract-fragments/BL-1012-P-03.md` (new; SHARED-RULES R2)
- the generated files this change moves, named in `.forge/bl-1012-ranked-answers/generated-set.txt`, made by the three commands in `.forge/bl-1009-fast-paths/plan.md` "Generated files"

## Must not change

The `ops` caps and meta (`internal/ops/caps.go`), the 60 s wall limit that exists today (left in place; this item adds none), the `--resolution` flag of BL-1009 P-09, `internal/bbrank`, `ContractVersion` (BL-1009 P-17).

## Changes

1. Flag `--rank` (bool, default false), listed in the help text in plain words ("Also list which figures changed first and which changed most, and by how much"). The schema file gets the `rank` property.
2. The ranked groups are the groups the caller asked for (`--groups`, or the default groups). `ranked.lookedAt` lists them (REQ-002).
3. The read must cover the quiet start: when the window is shorter than 20 minutes, `ranked` returns `emptyReason` `window-too-short` with its fixed sentence and no figure is read twice.
4. Record id: the kind and format follow `internal/mcp/blackbox.go:642` rules; UNVERIFIED which kind `blackbox_get_record` accepts for an ops line (P-04 settles it); this packet uses a constant defined once and P-04 changes only that constant if needed.
5. Fragment and generated files: write the fragment (new optional flag `--rank` and optional output field `ranked`; additive); run the three update commands and keep only the diff that names the new flag.
6. Tests: `TestBL1012OpsRankGroupsAsked` (`host` only request ranks `host` and not `http`), `TestBL1012OpsNoRankWithoutFlag`, `TestBL1012OpsResolutionEqual` (byte-equal `ranked` for `--resolution raw` and `--resolution minute` on a whole-minute window, REQ-008, after BL-1009 P-09), `TestBL1012OpsMetaUnchanged`, `TestBL1012OpsWindowShort`.

## Proof

New tests pass; existing `clioffline` and `cmdtree` blackbox tests pass with no edit.

## Depends on

P-01 (this item). BL-1009 P-03, P-09, P-12. Lane D place: after BL-1009 P-12, before P-04. Owner decision D-3. Successor: BL-1009 P-17 folds this packet's fragment `docs/mcp/contract-fragments/BL-1012-P-03.md` into the one contract section and deletes it; P-17 is the last packet of lane D and does not merge before this packet (SHARED-RULES R1, R2).

## Eval

1. `go test ./internal/clioffline -run '^(TestBL1012OpsRankGroupsAsked|TestBL1012OpsNoRankWithoutFlag|TestBL1012OpsResolutionEqual|TestBL1012OpsMetaUnchanged|TestBL1012OpsWindowShort)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 5 (all created here).
2. `go test ./internal/capabilities ./internal/clicore/... ./internal/clioffline ./internal/codemode/bindings ./internal/mcp -count=1` exits 0 (whole packages, drift tests and the existing blackbox tests included: regenerated here, not later).
3. `grep -c '"rank"' internal/clicore/cmdtree/ops_blackbox.go` is at least 1, and `node -e "process.exit(require('./internal/clicore/schemas/ops.blackbox.json').input.properties.rank ? 0 : 1)"` exits 0.
4. `grep -rn 'func Rank\|func rank' internal/clioffline internal/clicore | wc -l` prints 0.
5. `test -f docs/mcp/contract-fragments/BL-1012-P-03.md` exits 0.
6. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/clioffline/blackbox_rank.go -e internal/clioffline/blackbox_window.go -e internal/clicore/cmdtree/ops_blackbox.go -e internal/clioffline/blackbox_rank_test.go -e internal/clicore/schemas/ops.blackbox.json -e docs/mcp/contract-fragments/BL-1012-P-03.md -f .forge/bl-1012-ranked-answers/generated-set.txt | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis ops blackbox --rank` (this packet adds the flag).
- MCP: `ops_blackbox` with `rank` (added by P-04).
- Code mode: `unravis.ops_blackbox` with `rank` (same tool, P-04).
Parity eval: P-06 `TestBL1012DoorsEqual`.
