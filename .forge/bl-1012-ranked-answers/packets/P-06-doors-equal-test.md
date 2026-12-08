# P-06 One test that the four doors return the same `ranked`

> **Update 2026-12-08 (owner decision BL-1012 D-1 C).** The answer carries TWO lists, `ranked.changedFirst` (earliest start first) and `ranked.changedMost` (largest change first), each with up to 10 items. There is no single `ranked.items` list and no single `rank` field any more; an item carries `firstRank` and `mostRank`. Where this packet still says `ranked.items`, `scoreRank`, "17" saved example answers or "at most 10 items" for the whole answer, read the two-list shape of `spec.md` REQ-004, REQ-011 and REQ-015.

Item folder: `.forge/bl-1012-ranked-answers/` (spec.md, decisions.md, context.md). Wave W0 step 12. Risk low (test only). Release: rc.84. Not in a merge lane (new test files only).

## Outcome

A single Go test proves REQ-014: for one fixture window, the series route, `blackbox_get_series`, `ops blackbox`, `ops_blackbox` and the output of `bbrank` agree on `ranked.changedFirst.items[*].key`, `ranked.changedMost.items[*].key`, `at` and `says`, and that the `rank` input exists in every door (CLI, MCP, Salt).

## Write scope

- `internal/capabilities/rank_parity_test.go` (new; the package already holds parity checks)
- `internal/capabilities/testdata/rank_parity_fixture.json` (new; the directory does not exist yet and is created here)

## Must not change

Any non-test file. The generated files (each door packet regenerated its own; BL-1009 P-17 only reconciles).

## Changes

1. Fixture: three figures (one rising, one falling, one flat) over a 60-minute window with a 10-minute quiet start, in `bbrank` input form.
2. `TestBL1012DoorsEqual`: runs the shared package on the fixture; runs each door's own builder on the same fixture (server builder, clioffline builder; the MCP and CLI doors are checked through their pass-through functions); compares the `key` list, `at` and `says` byte for byte. `internal/capabilities` can import the server, clioffline and mcp packages (`go list -deps` shows no import cycle today).
3. `TestBL1012RankInputEverywhere`: reads the tool and flag tables and fails when `rank` is missing in `blackbox_get_series`, `ops_blackbox`, `unravis blackbox series`, `unravis ops blackbox`; reads `tools/salt/_modules/unravis.py` text for `rank` (the Python test is P-07).
4. `TestBL1012NoSecondRanker`: fails when `func Rank` or `func rank` is defined outside `internal/bbrank`.

## Proof

All three tests pass; breaking one door (for example removing `rank` from the ops schema) makes the second test fail (the builder shows this once and reverts).

## Depends on

P-04, P-05, P-07 (this item).

## Eval

1. `go test ./internal/capabilities -run '^(TestBL1012DoorsEqual|TestBL1012RankInputEverywhere|TestBL1012NoSecondRanker)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (all created here).
2. `go test ./internal/capabilities -count=1` exits 0 (whole package, drift tests included).
3. `grep -c 'bbrank' internal/capabilities/rank_parity_test.go` is at least 1.
4. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/capabilities/rank_parity_test.go -e internal/capabilities/testdata/rank_parity_fixture.json | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --rank` and `unravis ops blackbox --rank` (the test covers both).
- MCP: `blackbox_get_series` and `ops_blackbox` with `rank` (the test covers both).
- Code mode: `unravis.blackbox_get_series` and `unravis.ops_blackbox` with `rank` (no schema of its own; it uses the MCP tools the test covers).
Parity eval: this packet is the parity eval of the item.
