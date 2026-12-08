# P-06 One test that the four doors return the same `ranked`

Wave W0-h. Risk low (test only). Release: rc.84.

## Outcome

A single Go test proves REQ-014: for one fixture window, the series route, `blackbox_get_series`, `ops blackbox`, `ops_blackbox` and the output of `bbrank` agree on `ranked.items[*].key`, `at` and `says`, and that the `rank` input exists in every door (CLI, MCP, Salt).

## Write scope

- `internal/capabilities/rank_parity_test.go` (new; the package already holds parity checks)
- `internal/capabilities/testdata/rank_parity_fixture.json` (new: window and minute bins, small)

## Must not change

Any non-test file. The generated files (P-17).

## Changes

1. Fixture: three figures (one rising, one falling, one flat) over a 60-minute window with a 10-minute quiet start, in `bbrank` input form.
2. `TestBL1012DoorsEqual`: runs the shared package on the fixture; runs each door's own builder on the same fixture (server builder, clioffline builder; the MCP and CLI doors are checked through their pass-through functions); compares the `key` list, `at` and `says` byte for byte.
3. `TestBL1012RankInputEverywhere`: reads the tool and flag tables and fails when `rank` is missing in `blackbox_get_series`, `ops_blackbox`, `unravis blackbox series`, `unravis ops blackbox`; reads `tools/salt/_modules/unravis.py` text for `rank` (the Python test is P-07).
4. `TestBL1012NoSecondRanker`: fails when `func Rank` or `func rank` is defined outside `internal/bbrank`.

## Proof

All three tests pass; breaking one door (for example removing `rank` from the ops schema) makes the second test fail (the builder shows this once and reverts).

## Depends on

P-04, P-05, P-07 (this item).

## Eval

1. `go test ./internal/capabilities -run 'TestBL1012DoorsEqual|TestBL1012RankInputEverywhere|TestBL1012NoSecondRanker' -count=1` exits 0.
2. `git diff --name-only origin/develop...HEAD` lists only the two files above.
3. `grep -c 'bbrank' internal/capabilities/rank_parity_test.go` is at least 1.
4. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: yes: the test covers `--rank` on both CLI commands.
- MCP: yes: the test covers both tools.
- Code mode: yes: Code mode has no schema of its own; it uses the MCP tools the test covers.
Parity eval: this packet is the parity eval of the item.
