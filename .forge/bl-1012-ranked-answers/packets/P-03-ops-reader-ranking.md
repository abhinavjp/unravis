# P-03 `unravis ops blackbox --rank` (the child that the MCP `ops_blackbox` and Salt run)

Wave W0-f. Risk medium. Release: rc.84.

## Outcome

`unravis ops blackbox --rank` returns the normal answer plus `ranked` for the groups the caller asked for (REQ-002), built by `internal/bbrank`, from the same read that the summary already makes. Without `--rank` the output is byte-equal to today's.

## Write scope

- `internal/clioffline/blackbox_rank.go` (new: converts the read's minute bins to `bbrank` input, builds record ids with `mcp.BlackboxRecordID` or the clioffline copy of its rule)
- `internal/clioffline/blackbox_window.go` (one hook, only if the bins are not already in reach there)
- `internal/clicore/cmdtree/ops_blackbox.go` (the `--rank` flag and passing it on)
- `internal/clioffline/blackbox_rank_test.go` (new)

## Must not change

The `ops` caps and meta (`internal/ops/caps.go`), the 60 s wall limit that exists today (left in place; this item adds none), the `--resolution` flag of BL-1009 P-09, `internal/bbrank`.

## Changes

1. Flag `--rank` (bool, default false), listed in the help text in plain words ("Also list which figures changed first, and by how much").
2. The ranked groups are the groups the caller asked for (`--groups`, or the default groups). `ranked.lookedAt` lists them (REQ-002).
3. The read must cover the quiet start: when the window is shorter than 20 minutes, `ranked` returns `window-too-short` and no figure is read twice.
4. Record id: the kind and format follow `internal/mcp/blackbox.go:642` rules; UNVERIFIED which kind `blackbox_get_record` accepts for an ops line (P-04 settles it); this packet uses a constant defined once and P-04 changes only that constant if needed.
5. Tests (`TestBL1012Ops...`): `host` only request ranks `host` and not `http`; no `ranked` without `--rank`; byte-equal `ranked` for `--resolution raw` and `--resolution minute` on a whole-minute window (REQ-008, after BL-1009 P-09); `meta` unchanged.

## Proof

New tests pass; existing `clioffline` and `cmdtree` blackbox tests pass with no edit.

## Depends on

P-01 (this item). BL-1009 P-03, P-09.

## Eval

1. `go test ./internal/clioffline -run 'TestBL1012Ops' -count=1` exits 0.
2. `go test ./internal/clicore/... -run 'Blackbox' -count=1` exits 0.
3. `grep -c '"rank"' internal/clicore/cmdtree/ops_blackbox.go` is at least 1.
4. `grep -rn 'func Rank\|func rank' internal/clioffline internal/clicore | wc -l` is 0.
5. `git diff --name-only origin/develop...HEAD` lists only the files above.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: yes: this is the CLI flag.
- MCP: yes: P-04 passes `--rank` from `ops_blackbox`.
- Code mode: yes: Code mode calls `ops_blackbox` through P-04.
Parity eval: P-06 `TestBL1012DoorsEqual`.
