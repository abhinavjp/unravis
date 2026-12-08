# P-01 The ranking package and its golden files

Wave W0-a. Risk low (pure code, no I/O). Release: rc.84.

## Outcome

A new package `internal/bbrank` turns minute bins of many figures plus a window into the `ranked` object of the spec (REQ-003 to REQ-007, REQ-011 to REQ-013, REQ-015, REQ-018). It reads nothing, writes nothing and does not import the server, the reader or MCP code.

## Write scope

- `internal/bbrank/rank.go` (types, rules)
- `internal/bbrank/says.go` (plain sentences)
- `internal/bbrank/units.go` (the step table)
- `internal/bbrank/rank_test.go` (golden walker, rule tests, benchmark)
- `internal/bbrank/testdata/*.in.json` and `*.golden.json` (17 pairs, names in REQ-015)

## Must not change

Anything outside `internal/bbrank/`. `internal/investigate` (read it, do not edit or import it; the onset run rule is copied in words, not code, so the Blackbox ranker has no dependency on the audit engine; say so in a package comment).

## Changes

1. Input type: figures with `Key`, `Group`, `Unit`, `Label`, `Minutes []Minute{T, Count, Sum, Min, Max}`; the window; the order mode (time first, D-1 A). BL-1009 P-03 defines the bin type; to avoid a dependency this package defines its own `Minute` and the doors convert (REQ-001).
2. Rules as written in the spec: quiet start (first quarter, at least 10 minutes, window under 20 minutes empty), normal level (median of minute averages, at least 5 minutes with readings), moved minutes (2 times or step), run of 3 minutes broken by a missing minute, direction, `score`, `ratio`, exclusions, 10-item cap, `unranked` reasons, the `window-too-long` bound (1,440 minutes, 1,200 figures), order by time then score then key.
3. Sentence builder for `says` and `note`, with the forbidden-word list in one place; the closing sentence of REQ-013.
4. Golden test `TestBL1012Golden` walks `testdata/*.in.json`; a `-update` flag exists for authors and is rejected when `CI` is set.
5. `BenchmarkBL1012Rank` (400 figures x 1,440 minutes) and `TestBL1012RankAllocs` asserting under 8 MiB per call.
6. A test that two inputs differing only in `points`/`width` metadata cannot exist: the input type has no such field (`TestBL1012NoChartInputs`, reflection on the struct).

## Proof

The golden pairs and rule tests pass. Names of the 17 pairs are those of REQ-015.

## Depends on

Nothing (decisions D-1 to D-4 answered as recommended; if D-1 is B only `TestBL1012Order` and two golden files change).

## Eval

1. `go test ./internal/bbrank -run 'TestBL1012Golden' -count=1` exits 0.
2. `ls internal/bbrank/testdata/*.golden.json | wc -l` is at least 17.
3. `go test ./internal/bbrank -run 'TestBL1012Order|TestBL1012Rules|TestBL1012Words|TestBL1012NoChartInputs|TestBL1012RankAllocs' -count=1` exits 0.
4. `go list -deps ./internal/bbrank | grep -c 'api-audit-explorer/internal/\(server\|mcp\|investigate\|blackbox\|clioffline\)'` is 0.
5. `grep -rci 'caused\|because\|root cause\|onset\|baseline\|deviation' internal/bbrank/testdata/*.golden.json | awk -F: '{s+=$2} END {print s}'` is 0.
6. `go test ./internal/bbrank -bench BL1012 -benchmem -run '^$' -benchtime=3x` exits 0.
7. `git diff --name-only origin/develop...HEAD | grep -vc '^internal/bbrank/'` is 0.
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: pure package, the four doors are in P-02 to P-05.
- MCP: no: pure package, the four doors are in P-02 to P-05.
- Code mode: no: pure package, the four doors are in P-02 to P-05.
Parity eval: P-06 `TestBL1012DoorsEqual` proves the four doors return this package's output.
