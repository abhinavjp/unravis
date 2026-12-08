# P-09 `unravis ops blackbox --summary --resolution` (reader and CLI door)

Wave W0-e. Risk medium. Release: rc.84.

## Outcome

`unravis ops blackbox --summary` can read per-minute summaries instead of raw samples, gives the same count, lowest, highest and average on a whole-minute window, and says which resolution each hour used. A 7-day summary no longer opens every raw sample.

## Write scope

- `internal/clioffline/blackbox_window.go` (`SummarizeGroups`, `:288-307`)
- `internal/clioffline/blackbox_window_rollup_test.go` (new)
- `internal/clicore/cmdtree/ops_blackbox.go` (flag, args, answer fields)
- `internal/clicore/cmdtree/ops_blackbox_resolution_test.go` (new)

## Must not change

Row and event modes (always raw), the caps (`internal/ops/caps.go`), `internal/blackbox/*` (P-03 to P-08), `internal/mcp/ops.go` (P-10), the answer when `--resolution` is absent and the window has no roll-ups (identical to today).

## Changes

1. `SummarizeGroups` takes a resolution; for `auto` and `1..60` it calls `blackbox.ReadMinutes` (P-08) and builds count, min, max, avg per figure from bins (avg = sum / count; percentile figures answer max, REQ-003); `raw` keeps today's path.
2. `unravis ops blackbox --resolution raw|auto|1..60` (`minute` = 1). With rows or `--events`, anything other than `raw`/`auto` is refused with a plain message; `auto` means raw there. Default `auto`.
3. The answer gains `resolution`, `resolutionMinutes`, `rollup {hoursFromRollup, hoursFromRaw, hoursNone, unreadable}` and widened `window` (REQ-011, REQ-012). `meta.coverage` is `partial` and the cap names are listed exactly as today when a cap is hit.
4. Help text (REQ-021): accepted values, default, widening to whole minutes, what a summary hides.
5. Tests: `TestBL1009SummaryFromRollup` (equal to raw), `TestBL1009OpsResolution` (flag parse, refusals, answer fields), `TestBL1009OpsResolutionHelp` (help names the values).

## Proof

`go test ./internal/clioffline ./internal/clicore/cmdtree -run 'TestBL1009' -count=1`. Live equality on this PC in P-19.

## Depends on

P-08.

## Eval

1. `go test ./internal/clioffline -run 'TestBL1009SummaryFromRollup' -count=1` exits 0.
2. `go test ./internal/clicore/cmdtree -run 'TestBL1009OpsResolution' -count=1` exits 0.
3. `go test ./internal/clicore/cmdtree -run 'TestEveryCommandIsSelfDocumenting' -count=1` exits 0.
4. `go test ./internal/clicore/cmdtree ./internal/clioffline -count=1` exits 0 (existing tests unchanged).
5. `grep -c 'resolution' internal/clicore/cmdtree/ops_blackbox.go` is at least 4.
6. `git diff --name-only origin/develop...HEAD` lists only the four files above.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis ops blackbox --summary --resolution auto` (this packet adds the flag).
- MCP: `ops_blackbox` with `resolution` (added by P-10).
- Code mode: `unravis.ops_blackbox` with `resolution` (same tool, P-10).
Parity eval: `go test ./internal/clicore/cmdtree -run TestBL1009OpsResolution` calls the shared `SummarizeGroups`; P-10's `TestBL1009OpsMCPResolution` calls the same code through the MCP tool and compares the figures.
