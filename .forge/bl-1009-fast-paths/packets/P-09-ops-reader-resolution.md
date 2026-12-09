# P-09 `unravis ops blackbox --summary --resolution` (reader and CLI door)

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 5. Risk medium. Release: rc.84. Lane D: after BL-1008 P-07 is merged (and everything before it in lane D, SHARED-RULES R1), before P-10; rebase on develop first.

## Outcome

`unravis ops blackbox --summary` can read per-minute summaries instead of raw samples, gives the same count, lowest, highest and average on a whole-minute window, and says which resolution each hour used. A 7-day summary no longer opens every raw sample. The packet regenerates the generated files its new flag moves and leaves a contract fragment.

## Write scope

- `internal/clioffline/blackbox_window.go` (`SummarizeGroups`, `:288-307`)
- `internal/clioffline/blackbox_window_rollup_test.go` (new)
- `internal/clicore/cmdtree/ops_blackbox.go` (flag, args, answer fields)
- `internal/clicore/cmdtree/ops_blackbox_resolution_test.go` (new)
- `internal/clicore/schemas/ops.blackbox.json` (the `resolution` property of the CLI input, `additionalProperties` is false)
- `docs/mcp/contract-fragments/BL-1009-P-09.md` (new; SHARED-RULES R2)
- the generated files this change moves, named in `.forge/bl-1009-fast-paths/generated-set.txt`, made by the three commands in `plan.md` "Generated files"

## Must not change

Row and event modes (always raw), the caps (`internal/ops/caps.go`), `internal/blackbox/*` (P-03 to P-08), `internal/mcp/ops.go` (P-10), `ContractVersion` (P-17), the answer when `--resolution` is absent and the window has no roll-ups (identical to today).

## Changes

1. `SummarizeGroups` takes a resolution; for `auto` and `1..60` it calls `blackbox.ReadMinutes` (P-08) and builds count, min, max, avg per figure from bins (avg = sum / count; percentile figures answer max, REQ-003); `raw` keeps today's path.
2. `unravis ops blackbox --resolution raw|auto|1..60` (`minute` = 1), parsed by `blackbox.ParseResolution` (P-08), so the refusal sentence is the shared one (REQ-035). With rows or `--events`, anything other than `raw`/`auto` is refused with a plain message; `auto` means raw there. Default `auto`.
3. The answer gains `resolution`, `resolutionMinutes`, `rollup {hoursFromRollup, hoursFromRaw, hoursNone, unreadable}` and widened `window` (REQ-011, REQ-012). `meta.coverage` is `partial` and the cap names are listed exactly as today when a cap is hit.
4. Help text (REQ-021): accepted values, default, widening to whole minutes, what a summary hides.
5. Generated files and fragment: add `resolution` to `internal/clicore/schemas/ops.blackbox.json`; write the fragment (what the flag is, why it is additive); run the three update commands of `plan.md` and keep only the diff that names the new flag.
6. Tests: `TestBL1009SummaryFromRollup` (equal to raw), `TestBL1009OpsResolution` (flag parse, refusals, answer fields, schema property), `TestBL1009OpsResolutionHelp` (help names the values).

## Proof

`go test ./internal/clioffline ./internal/clicore/cmdtree -run 'TestBL1009' -count=1`. Live equality on this PC in P-19.

## Depends on

P-08. Lane D place: after BL-1008 P-07, before P-10 (SHARED-RULES R1). The owner decision D-2 (`Status:` in `decisions.md`; if open, build the recommendation and say so in the pull request). Successor: BL-1009 P-17 folds this packet's fragment `docs/mcp/contract-fragments/BL-1009-P-09.md` into the one contract section and deletes it; P-17 is the last packet of lane D and does not merge before this packet (SHARED-RULES R1, R2).

## Eval

1. `go test ./internal/clioffline -run '^TestBL1009SummaryFromRollup$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (created here).
2. `go test ./internal/clicore/cmdtree -run '^(TestBL1009OpsResolution|TestBL1009OpsResolutionHelp)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (created here).
3. `go test ./internal/clicore/cmdtree -run '^TestEveryCommandIsSelfDocumenting$' -count=1` exits 0 (`help_complete_test.go:50`).
4. `go test ./internal/capabilities ./internal/clicore/... ./internal/clioffline ./internal/codemode/bindings ./internal/mcp -count=1` exits 0 (whole packages, drift tests included: the generated files are regenerated here, not later).
5. `grep -c 'resolution' internal/clicore/cmdtree/ops_blackbox.go` is at least 4.
6. `node -e "process.exit(require('./internal/clicore/schemas/ops.blackbox.json').input.properties.resolution ? 0 : 1)"` exits 0.
7. `test -f docs/mcp/contract-fragments/BL-1009-P-09.md` exits 0.
8. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/clioffline/blackbox_window.go -e internal/clioffline/blackbox_window_rollup_test.go -e internal/clicore/cmdtree/ops_blackbox.go -e internal/clicore/cmdtree/ops_blackbox_resolution_test.go -e internal/clicore/schemas/ops.blackbox.json -e docs/mcp/contract-fragments/BL-1009-P-09.md -f .forge/bl-1009-fast-paths/generated-set.txt | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
9. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis ops blackbox --summary --resolution auto` (this packet adds the flag).
- MCP: `ops_blackbox` with `resolution` (added by P-10).
- Code mode: `unravis.ops_blackbox` with `resolution` (same tool, P-10).
Parity eval: `go test ./internal/clicore/cmdtree -run '^TestBL1009OpsResolution$'` calls the shared `SummarizeGroups`; P-10's `TestBL1009OpsMCPResolution` calls the same code through the MCP tool and compares the figures.
