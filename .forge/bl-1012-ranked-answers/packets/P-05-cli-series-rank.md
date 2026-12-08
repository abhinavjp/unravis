# P-05 CLI `unravis blackbox series --rank`

Wave W0-g. Risk low. Release: rc.84.

## Outcome

The CLI series command accepts `--rank`, sends it to the series route (P-02) and prints `ranked` in `-o json` and as a short plain table in the default output.

## Write scope

- `internal/clicore/cmdtree/blackbox_reads.go` (flag, body field, print)
- `internal/clicore/cmdtree/blackbox_rank_print.go` (new: plain table for the default output)
- `internal/clicore/cmdtree/blackbox_rank_test.go` (new)

## Must not change

`ops_blackbox.go` (P-03), the `--resolution` flag and handle output of BL-1009 P-12 and P-14 (P-14 edits this file later, in W0-h, after this packet), JSON output of calls without `--rank`.

## Changes

1. `--rank` (bool, default false), help text: "Also list which figures changed first, and by how much. This is order and size, not cause."
2. `-o json`: the `ranked` object is printed exactly as the route returned it.
3. Default output: a header line ("Figures that changed first, in time order"), then one row per item: time (UTC), figure label, direction, normal, peak, then the `says` sentence under it for item 1 only; the last line is the closing sentence of REQ-013. Empty list prints the `note` in words.
4. Tests (`TestBL1012CLI...`): flag registered; body holds `rank:true`; no `rank` field when false; default output holds no forbidden word of REQ-013; empty list prints the note.

## Proof

New tests pass; existing `cmdtree` tests pass with no edit.

## Depends on

BL-1009 P-12 (the file `blackbox_reads.go` after its edit), P-02 (this item, the route).

## Eval

1. `go test ./internal/clicore/cmdtree -run 'TestBL1012CLI' -count=1` exits 0.
2. `go test ./internal/clicore/... -count=1` exits 0 apart from the generated-file drift tests (fixed by P-17, which owns those files).
3. `grep -c 'rank' internal/clicore/cmdtree/blackbox_reads.go` is at least 2.
4. `go run ./cmd/unravis blackbox series --help | grep -c -- '--rank'` is 1 (UNVERIFIED binary path: run `ls cmd` first).
5. `git diff --name-only origin/develop...HEAD` lists only the three files above.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: yes: this packet.
- MCP: yes: P-04.
- Code mode: yes: Code mode reaches the MCP tool of P-04.
Parity eval: P-06 `TestBL1012DoorsEqual`.
