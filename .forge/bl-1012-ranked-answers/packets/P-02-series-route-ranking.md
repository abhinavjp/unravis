# P-02 The dashboard series route can return `ranked`

Wave W0-f. Risk medium (edits the series hot path, one hook only). Release: rc.84.

## Outcome

`POST` to the series route with `rank: true` returns the normal answer plus `ranked` built by `internal/bbrank` from the minute bins of the same read (REQ-002, REQ-008, REQ-009, REQ-010, REQ-011, REQ-019). Without `rank` the answer is byte-equal to today's.

## Write scope

- `internal/server/blackbox_series_rank.go` (new: converts the bins of the read into `bbrank` input, calls it, fills record ids)
- `internal/server/blackbox_series.go` (one hook after the read; the body field `rank`; no change to bucketing)
- `internal/server/blackbox_series_rank_test.go` (new)

## Must not change

Bucketing (`points`, `width`, M4), the existing response keys and their order of meaning, caps, the roll-up read path of BL-1009 P-11 (call it, do not edit it), `internal/bbrank` (P-01).

## Changes

1. Request: optional `rank` boolean in the series body; unknown to old callers, so absent means false.
2. After the read, build `bbrank` figures from the minute bins that BL-1009 P-03 and P-11 already produce for the window (the same bins whatever `points` is). If the read was at `resolution raw` the bins are folded from the raw samples by the BL-1009 P-03 function; no second fold is written here.
3. Record ids: `<id>:line:<key>` as in `internal/mcp/blackbox.go:642` (REQ-009); the same prefix as the line ids of the answer.
4. Bound (REQ-018): a window over 1,440 minutes or more than 1,200 figures returns `ranked` with empty `items` and note `window-too-long` (REQ-012). Nothing is ranked from a part of the window.
5. Tests (`TestBL1012Series...`): no `ranked` without `rank`; `points=12` against `points=120` and `width=300` shape `m4` give byte-equal `ranked`; `host` and `http` both ranked (REQ-002); a recorder gap does not change any item (REQ-007); error read returns no `ranked` (REQ-019).

## Proof

New tests pass; the existing series tests pass with no edit.

## Depends on

P-01 (this item). BL-1009 P-03 (minute bins), P-11 (series server). The group of D-3 answered.

## Eval

1. `go test ./internal/server -run 'TestBL1012Series' -count=1` exits 0.
2. `go test ./internal/server -run 'TestBlackboxSeries' -count=1` exits 0 with no existing test file edited (UNVERIFIED prefix: run `grep -h '^func Test' internal/server/blackbox_series_test.go | head -3` and use the real prefix).
3. `grep -c 'bbrank' internal/server/blackbox_series_rank.go` is at least 1 and `grep -rn 'func Rank\|func rank' internal/server | wc -l` is 0.
4. `git diff origin/develop...HEAD -- internal/server/blackbox_series.go | grep -c '^[-+][^-+]'` is at most 20 (a hook, not a rewrite).
5. `git diff --name-only origin/develop...HEAD` lists only the three files above.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: yes: P-05 adds `unravis blackbox series --rank` (it calls this route in the same build).
- MCP: yes: P-04 adds `rank` to `blackbox_get_series`.
- Code mode: yes: Code mode calls the MCP tool of P-04; nothing extra here.
Parity eval: P-06 `TestBL1012DoorsEqual`.
