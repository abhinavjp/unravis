# P-01 The ranking package and its golden files

> **Update 2026-12-08 (owner decision BL-1012 D-1 C).** The answer carries TWO lists, `ranked.changedFirst` (earliest start first) and `ranked.changedMost` (largest change first), each with up to 10 items. There is no single `ranked.items` list and no single `rank` field any more; an item carries `firstRank` and `mostRank`. Where this packet still says `ranked.items`, `scoreRank`, "17" saved example answers or "at most 10 items" for the whole answer, read the two-list shape of `spec.md` REQ-004, REQ-011 and REQ-015.

Item folder: `.forge/bl-1012-ranked-answers/` (spec.md, decisions.md, context.md). Wave W0 step 1. Risk low (pure code, no I/O). Release: rc.84.

## Outcome

A new package `internal/bbrank` turns minute bins of many figures plus a window into the `ranked` object of the spec (REQ-003 to REQ-007, REQ-011 to REQ-013, REQ-015, REQ-018, REQ-020, REQ-021). It reads nothing, writes nothing and does not import the server, the reader or MCP code.

## Write scope

- `internal/bbrank/rank.go` (types, rules)
- `internal/bbrank/says.go` (plain sentences, including the fixed sentence of each empty reason)
- `internal/bbrank/units.go` (the step table)
- `internal/bbrank/rank_test.go` (golden walker, rule tests, benchmark)
- `internal/bbrank/testdata/*.in.json` and `*.golden.json` (19 pairs, names in REQ-015)

## Must not change

Anything outside `internal/bbrank/`. `internal/investigate` (read it, do not edit or import it; the onset run rule is copied in words, not code, so the Blackbox ranker has no dependency on the audit engine; say so in a package comment).

## Changes

1. Input type: figures with `Key`, `Group`, `Unit`, `Label`, `Minutes []Minute{T, Count, Sum, Min, Max}`; the window (two lists, D-1 C). BL-1009 P-03 defines the bin type; to avoid a dependency this package defines its own `Minute` and the doors convert (REQ-001).
2. Rules, copied here from `spec.md` so this packet stands alone (the spec wins on any doubt):
   - Quiet start: the first quarter of the window, at least 10 whole minutes. A window under 20 minutes returns an empty list, `emptyReason` `window-too-short` (REQ-003).
   - Normal level: the median of the minute averages (sum / count) in the quiet start; a figure needs readings in at least 5 of those minutes, else it goes to `unranked` as `no-baseline`. A minute without readings is skipped, never zero.
   - Moved minute, up: average at least the larger of 2 times normal and normal plus the unit's step. Down: average at most the smaller of half of normal and normal minus the step, tested only when normal is at least 2 times the step (REQ-005).
   - Started changing: the first minute of the first run of at least 3 moved minutes in the same direction; a minute without readings ends the run.
   - `score` = |peak - normal| / max(|normal|, step); `ratio` = peak / normal only when normal is at least the step.
   - Not ranked: `iisLog.coverSec`, `events.lost`, `events.unreadable`; a figure with fewer than 3 minutes with readings after the quiet start (`too-few-minutes`); a figure with no change is not listed. At most 10 items in each of the two lists; `unranked` at most 20 entries with reasons `no-baseline`, `too-few-minutes`, `not-testable-low-normal`.
   - Bound: more than 1,440 minutes or 1,200 figures returns empty, `emptyReason` `window-too-long`.
   - Order (D-1 C): `changedFirst` = started-changing time earliest first, then `score` largest first, then key ascending by byte; `changedMost` = `score` largest first, then started-changing time earliest first, then key ascending by byte; each item carries `firstRank` and `mostRank` over all moved figures (REQ-004).
3. Sentence builder for `says`, `note` and the five fixed empty-reason sentences (REQ-021), with the forbidden-word list in one place; every non-empty `note` carries the "Normal here means the first {N} minutes ... starts earlier." sentence of REQ-020 with N from `basis`, then the closing sentence of REQ-013 last.
4. Golden test `TestBL1012Golden` walks `testdata/*.in.json`; a `-update` flag exists for authors and is rejected when `CI` is set.
5. `BenchmarkBL1012Rank` (400 figures x 1,440 minutes) and `TestBL1012RankAllocs` asserting under 8 MiB per call.
6. A test that two inputs differing only in `points`/`width` metadata cannot exist: the input type has no such field (`TestBL1012NoChartInputs`, reflection on the struct).
7. Tests created here: `TestBL1012Golden`, `TestBL1012Order`, `TestBL1012Rules`, `TestBL1012Words`, `TestBL1012NoChartInputs`, `TestBL1012RankAllocs`, `TestBL1012EmptyReasonSentences` (all 5 reasons: each sentence has an action phrase and no code word).

## Proof

The golden pairs and rule tests pass. Names of the 19 pairs are those of REQ-015 (including `two-lists-differ` and `two-lists-cap-each`).

## Depends on

Nothing (D-1 is answered C; D-2 to D-4 build as recommended while `Status:` is open). No merge lane: new files only.

## Eval

1. `go test ./internal/bbrank -run '^(TestBL1012Golden|TestBL1012Order|TestBL1012Rules|TestBL1012Words|TestBL1012NoChartInputs|TestBL1012RankAllocs|TestBL1012EmptyReasonSentences)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 7 (all created here).
2. `ls internal/bbrank/testdata/*.golden.json | wc -l` is at least 19, and `ls internal/bbrank/testdata/two-lists-*.golden.json | wc -l` prints 2.
3. `go list -deps ./internal/bbrank | grep -c 'api-audit-explorer/internal/\(server\|mcp\|investigate\|blackbox\|clioffline\)'` is 0.
4. `grep -rci 'caused\|because\|root cause\|onset\|baseline\|deviation' internal/bbrank/testdata/*.golden.json | awk -F: '{s+=$2} END {print s}'` is 0.
5. `grep -L "starts earlier" internal/bbrank/testdata/rise-*.golden.json internal/bbrank/testdata/fall-*.golden.json` prints nothing (REQ-020), and `grep -c 'emptyReason' internal/bbrank/testdata/empty-*.golden.json` prints a positive count for each of the empty files.
6. `go test ./internal/bbrank -bench BL1012 -benchmem -run '^$' -benchtime=3x` exits 0.
7. `git diff --name-only $BASE..HEAD | grep -vc '^internal/bbrank/'` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: pure package, the four doors are in P-02 to P-05.
- MCP: no: pure package, the four doors are in P-02 to P-05.
- Code mode: no: pure package, the four doors are in P-02 to P-05.
Parity eval: P-06 `TestBL1012DoorsEqual` proves the four doors return this package's output.
