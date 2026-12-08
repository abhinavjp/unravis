# P-03 Per-minute fold, merge and types (in memory only)

Wave W0-a. Risk medium. Release: rc.84. One builder.

## Outcome

`internal/blackbox` has the in-memory per-minute summary: the type, a fold from samples into per-minute figures (the same figure names as the series lines, rates made inside one run, percentiles without a sum), and a merge from 1-minute bins into N-minute bins. No file, no recorder change, no size numbers.

## Write scope

- `internal/blackbox/rollup.go` (types, merge)
- `internal/blackbox/rollup_fold.go` (tree walk and fold)
- `internal/blackbox/rollup_test.go` (tests build their fixtures in code, no data files)

## Must not change

`internal/server/blackbox_series.go` (P-11 switches it over), `internal/blackbox/store.go`, any recorder behaviour, the sample JSON.

## Changes

1. Types: minute bin (`T` minute start UTC, `Count`, `Sum`, `Min`, `Max`, `First`, `Last`), a set per figure key, a marker for "percentile figure" (no `Sum`).
2. Fold: copy the tree walk of `internal/server/blackbox_series.go:285-338` (`walk`, `bbSeriesSkip`, `bbNameFields`, `bbTCPStateNames`, `bbJoin`, the `netIn`/`netOut` rate rule `:552-565`, the IIS-log exclusion `:569`) into this package. The server keeps its own copy until P-11 removes it; this packet states that in a comment with the BL id. Read those helpers first; UNVERIFIED: the full list of skipped names.
3. REQ-003: figures whose last name part is `p50`, `p95`, `p99`, or that belong to the IIS log time percentiles, keep `Min`, `Max`, `Last`, `Count` only.
4. Merge: N-minute step from 1-minute bins (add counts and sums, lowest of lows, highest of highs, first of the earliest, last of the latest); bins keep minute alignment to the UTC clock.
5. A minute with no readings has no bin; nothing is zero.
6. Tests named `TestBL1009Fold`, `TestBL1009FoldPercentiles`, `TestBL1009FoldRates` (counter reset and run change), `TestBL1009FoldGaps`, `TestBL1009Merge`.

## Proof

`go test ./internal/blackbox -run 'TestBL1009' -count=1` passes on a fixture of 3 hours at 15 s with a gap, a restart and a counter reset.

## Depends on

Nothing.

## Eval

1. `go test ./internal/blackbox -run 'TestBL1009Fold|TestBL1009Merge' -count=1` exits 0.
2. `go list -deps ./internal/blackbox | grep -c 'api-audit-explorer/internal/server'` is 0 (no import cycle).
3. `grep -c 'func Test' internal/blackbox/rollup_test.go` is at least 6.
4. `grep -c 'BL-1009' internal/blackbox/rollup.go internal/blackbox/rollup_fold.go` is at least 2 (each file names the item).
5. `go vet ./internal/blackbox` exits 0.
6. `git diff --name-only origin/develop...HEAD` lists only the three files above.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: in-memory code only, the doors follow in P-09 to P-12.
- MCP: no: in-memory code only, the doors follow in P-09 to P-12.
- Code mode: no: in-memory code only, the doors follow in P-09 to P-12.
Parity eval: the Go tests that call this code through each door are named in P-09 (`TestBL1009OpsResolution`), P-10, P-11 and P-12.
