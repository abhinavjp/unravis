# BL-1012 notes

## P-01 ranker core (2026-12-22, workstream 3, branch `external3/bl-1012-p01`)

Factory: `factory start` refused ("State already exists for bl-1012-ranked-answers"), so the branch was attached with
`factory link bl-1012-ranked-answers --branch external3/bl-1012-p01 --bl BL-1012 --executor external-3` and the item
moved from plan to implement with `factory advance bl-1012-ranked-answers`.

Found on develop:
- No `internal/bbrank` and no ranker of Blackbox figures. `blackbox.MinuteBin` (internal/blackbox/rollup.go:9, BL-1009)
  exists; `bbrank.Minute` mirrors its T, Count, Sum, Min, Max without importing it (Eval 3 forbids the import).
- The investigation engine's "earliest first" is `internal/investigate/evaluate.go:324-337` (suspects by tier onset)
  and the run rule is `internal/investigate/hostlane.go:308-350` (median of minute means, run of 3, a missing minute
  breaks the run). Both are unexported, CPU- and tier-specific, and the packet forbids importing `investigate`; the
  rule is restated in words in `bbrank` (package comment).

Built: `internal/bbrank/{rank.go,says.go,units.go,rank_test.go}` and 21 golden pairs (the 19 of REQ-015 plus
`empty-no-readings` and `empty-no-quiet-start`, so every empty reason has a golden). Decisions built: D-1 C (answered),
D-2 A, D-3 A (the door chooses the candidates; `lookedAt` lists their groups), D-4 A (the package has no switch; the
doors add `rank`).

Where the spec and the packet's Eval disagree (owner to confirm):
1. REQ-013's closing sentence "... not proof of what caused it." holds "caused", which Eval 4 and the REQ-013 word
   check forbid in every golden. Built: "This is the order in which figures changed, not proof of what started the
   problem." (one constant, `closingSentence`).
2. The unranked code `no-baseline` (REQ-006) holds "baseline", also forbidden by Eval 4. Built: `no-normal-level`.
3. Eval 7 (only `internal/bbrank/` changed) cannot hold together with the common rules (backlog line, this file) and
   the factory state; those three paths are the only others in the diff.
4. REQ-019 says over 1,200 figures "the rest in unranked"; REQ-012, REQ-018 and the packet say nothing is ranked.
   Built as the packet: `window-too-long`, empty lists.

Builder choices the spec leaves open:
- `not-testable-low-normal`: a figure, not a percentage (D-5), whose normal level is under 2 steps (so a fall is not tested), that did not rise,
  and that stayed at or under half its normal level for 3 minutes in a row. Other figures with no change are not listed.
- `basis.quietMinutesWithoutReadings` counts every window minute in which no figure had a reading (REQ-007 wording).
- The window is cut to whole minutes (start rounded up, end down); quiet start = max(10, minutes/4).
- Order ties on score use the score rounded to 4 digits, the number the reader sees.
- A percentile figure has no Sum in `blackbox.MinuteBin`; the doors (P-02, P-03) must decide what minute average to
  hand over for it.
- REQ-001's check `grep "func rank\|func Rank"` also finds `internal/dbhealth/types.go:26 func rank` and
  `internal/audit/patterns_recurrence.go:89 func rankOnsetWindows`, which are not rankers of figures; `bbrank` has one
  `func Rank`.

## Review findings (2026-12-22, workstream 3)

Code:
- Two bins of one minute can add up to infinity; such a merged minute is now dropped like a minute without readings,
  and the median halves before adding (rank.go `minutes`, `median`). Test `TestBL1012MergedMinuteNotFinite`.
- New empty reason `nothing-judged` when no figure reached the change test (every figure had too few minutes, or only
  figures about the reading were given); before, the first said `nothing-changed` and the second `no-quiet-start`.
  Test `TestBL1012NothingJudged`, goldens `empty-nothing-judged-few-minutes`, `empty-nothing-judged-reading-figures`.
- A figure with no unit is named "(a number with no unit)" after its label (REQ-013). Test `TestBL1012UnitWithoutName`.
- `unrankedOmitted` counts the unranked entries cut at 20 (in the style of a list's `omitted`); every golden gains it.

Spec amended (minimal, decisions.md untouched), closing items 1, 2 and 4 above: REQ-013's closing sentence is the
built wording; REQ-003 and REQ-006 name `no-normal-level` (REQ-003 also named `no-baseline`, so it was changed too);
REQ-006, REQ-011 and REQ-019 name `unrankedOmitted`; REQ-019 now says nothing is ranked over the cap, as REQ-012 and
REQ-018 do; REQ-012 and REQ-021 add `nothing-judged` and its sentence (six reasons).
