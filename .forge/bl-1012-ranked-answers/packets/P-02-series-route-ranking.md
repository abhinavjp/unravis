# P-02 The dashboard series route can return `ranked`

> **Update 2026-12-08 (owner decision BL-1012 D-1 C).** The answer carries TWO lists, `ranked.changedFirst` (earliest start first) and `ranked.changedMost` (largest change first), each with up to 10 items. There is no single `ranked.items` list and no single `rank` field any more; an item carries `firstRank` and `mostRank`. Where this packet still says `ranked.items`, `scoreRank`, "17" saved example answers or "at most 10 items" for the whole answer, read the two-list shape of `spec.md` REQ-004, REQ-011 and REQ-015.

Item folder: `.forge/bl-1012-ranked-answers/` (spec.md, decisions.md, context.md). Wave W0 step 6. Risk medium (edits the series hot path, one hook only). Release: rc.84. Lane S: after BL-1009 P-11 is merged (and everything before it in lane S), before BL-1009 P-13 (SHARED-RULES R1); rebase on develop first.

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
4. Bound (REQ-018): a window over 1,440 minutes or more than 1,200 figures returns `ranked` with both lists empty, `emptyReason` `window-too-long` and its fixed sentence (REQ-012, REQ-021). Nothing is ranked from a part of the window.
5. Tests: `TestBL1012SeriesNoRankWithoutFlag` (no `ranked` key without `rank`), `TestBL1012SeriesPointsIndependent` (`points=12` against `points=120` and `width=300` shape `m4` give byte-equal `ranked`), `TestBL1012SeriesAllGroups` (`host` and `http` both ranked, REQ-002), `TestBL1012SeriesGapNoChange` (a recorder gap does not change any item, REQ-007), `TestBL1012SeriesErrorNoRanked` (an error read returns no `ranked`, REQ-019).

## Proof

New tests pass; the existing series tests pass with no edit.

## Depends on

P-01 (this item). BL-1009 P-03 (minute bins), P-11 (series server). Lane S place: after BL-1009 P-11, before BL-1009 P-13. Owner decision D-3 (`Status:` in `decisions.md`; if open, build the recommendation and say so in the pull request).

## Eval

1. `go test ./internal/server -run '^(TestBL1012SeriesNoRankWithoutFlag|TestBL1012SeriesPointsIndependent|TestBL1012SeriesAllGroups|TestBL1012SeriesGapNoChange|TestBL1012SeriesErrorNoRanked)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 5 (all created here).
2. `go test ./internal/server -count=1` exits 0 (whole package: the existing series tests, `TestSeries*`, `TestBBSeries*`, `TestIISLogSeries*`, `TestBlackbox*`, pass with no existing test file edited).
3. `grep -c 'bbrank' internal/server/blackbox_series_rank.go` is at least 1 and `grep -rn 'func Rank\|func rank' internal/server | wc -l` prints 0.
4. `git diff $BASE..HEAD -- internal/server/blackbox_series.go | grep -c '^[-+][^-+]'` is at most 20 (a hook, not a rewrite).
5. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/server/blackbox_series_rank.go -e internal/server/blackbox_series.go -e internal/server/blackbox_series_rank_test.go | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --rank` (added by P-05; it calls this route in the same build).
- MCP: `blackbox_get_series` with `rank` (added by P-04).
- Code mode: `unravis.blackbox_get_series` with `rank` (same tool as P-04; nothing extra here).
Parity eval: P-06 `TestBL1012DoorsEqual`.
