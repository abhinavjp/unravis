# P-03 Per-minute fold, merge and types (in memory only)

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 1. Risk medium. Release: rc.84. One builder.

## Outcome

`internal/blackbox` has the in-memory per-minute summary: the type, a fold from samples into per-minute figures (the same figure names as the series lines; a counter becomes a rate only between two readings of one run; percentile figures are kept without a sum), and a merge from 1-minute bins into N-minute bins. No file, no recorder change, no size numbers.

## Write scope

- `internal/blackbox/rollup.go` (types, merge)
- `internal/blackbox/rollup_fold.go` (tree walk and fold)
- `internal/blackbox/rollup_test.go` (tests build their fixtures in code, no data files)

## Must not change

`internal/server/blackbox_series.go` (P-11 switches it over), `internal/blackbox/store.go`, any recorder behaviour, the sample JSON.

## Changes

1. Types: minute bin (`T` minute start UTC, `Count`, `Sum`, `Min`, `Max`, `First`, `Last`), a set per figure key, a marker for "percentile figure" (no `Sum`).
2. Fold: copy the tree walk of `internal/server/blackbox_series.go:285-338` (`walk`, `bbSeriesSkip`, `bbNameFields`, `bbTCPStateNames`, `bbJoin`, the `netIn`/`netOut` rate rule `:552-565`, the IIS-log exclusion `:569`) into this package. The server keeps its own copy until P-11 removes it; this packet says so in a comment with the BL id. The skipped names, read from `grep -n "bbSeriesSkip" internal/server/blackbox_series.go` (`:276-280`): `v run seq t procs logs missing events dumps pid startTicks start channel eventId level outboundQueueInterfaces discardedInterfaces outErrorsInterfaces`; named lists use the first of `pool instance target name` as the figure's name part.
3. REQ-003: do not add or average the percentile figures (p50, p95, p99, and the IIS log time percentiles); keep only `Min`, `Max`, `Last` and `Count`.
4. Merge: N-minute step from 1-minute bins (add counts and sums, lowest of lows, highest of highs, first of the earliest, last of the latest); bins keep minute alignment to the UTC clock.
5. A minute with no readings has no bin; nothing is zero (REQ-005).
6. Tests named `TestBL1009Fold`, `TestBL1009FoldPercentiles`, `TestBL1009FoldRates` (counter reset and run change), `TestBL1009FoldGaps`, `TestBL1009Merge`.

## Proof

`go test ./internal/blackbox -run 'TestBL1009' -count=1` passes on a fixture of 3 hours at 15 s with a gap, a restart and a counter reset.

## Depends on

Nothing. No merge lane (new files only in `internal/blackbox`).

## Eval

1. `go test ./internal/blackbox -run '^(TestBL1009Fold|TestBL1009FoldPercentiles|TestBL1009FoldRates|TestBL1009FoldGaps|TestBL1009Merge)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 5 (all five created here).
2. `go list -deps ./internal/blackbox | grep -c 'api-audit-explorer/internal/server'` is 0 (no import cycle).
3. `grep -c '^func Test' internal/blackbox/rollup_test.go` is at least 5.
4. `grep -c 'BL-1009' internal/blackbox/rollup.go internal/blackbox/rollup_fold.go` is at least 2 (each file names the item).
5. `go vet ./internal/blackbox` exits 0.
6. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/blackbox/rollup.go -e internal/blackbox/rollup_fold.go -e internal/blackbox/rollup_test.go | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: in-memory code only, the doors follow in P-09 to P-12.
- MCP: no: in-memory code only, the doors follow in P-09 to P-12.
- Code mode: no: in-memory code only, the doors follow in P-09 to P-12.
Parity eval: the Go tests that call this code through each door are named in P-09 (`TestBL1009OpsResolution`), P-10, P-11 and P-12.
