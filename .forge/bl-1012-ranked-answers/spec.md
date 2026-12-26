# BL-1012 Ranked answers: spec

Traced to `context.md` (Goal, PDF lines 169, 192, 289) and `decisions.md` (D-1 to D-4). D-1 is answered C (two lists, owner, 2026-12-08); D-2, D-3 and D-4 are answered by the owner (2026-12-23, see `decisions.md`): REQ-002, REQ-003, REQ-010, REQ-012, REQ-020 and REQ-021 below hold those answers. Every REQ is observable and has a check; the checks are in the packets. Words in `code font` are names that exist today unless marked NEW.

## Terms (plain)

- **Minute bin:** one UTC minute of one figure: the number of readings, their sum, lowest and highest. Built from the samples of that minute (BL-1009 packet P-03 defines it; this item reads it).
- **Normal level:** the median of the minute averages in the time that counts as normal (REQ-003).
- **Moved:** a minute whose average is far from the normal level (REQ-005).
- **Started changing:** the first minute of the first run of three moved minutes in a row.
- **Golden file:** a saved example answer (`*.golden.json`) next to its input (`*.in.json`); a test compares what the code makes with it, byte for byte.
- **`rank: true`:** a switch the agent sets in its tool call (CLI `--rank`) to ask for the list; without it nothing changes.

## Requirements

### Shared code

**REQ-001 One implementation.** One package (NEW, name decided by the builder, suggested `internal/bbrank`) computes the ranked list. Its input is a list of figures, each with key, group, unit and minute bins, plus the window. Its output is the `ranked` object of REQ-011. `internal/server`, `internal/clioffline` and `internal/mcp` call it; none holds a second copy. Check: `go list -deps ./internal/server ./internal/clioffline ./internal/mcp | grep bbrank` finds the package in all three; `grep -rn "func rank\|func Rank" internal --include=*.go` shows one definition.
Trace: Goal, "one implementation shared by every door" (BL-1012 text).

**REQ-002 Input set (D-3, owner answer 2026-12-23).** On the series route, every host figure the answer can hold is a candidate (all groups, cut by the answer's own line limit). On `ops blackbox`, every group of machine figures is a candidate whatever `--group` says; figures of one named item (an app pool, a program, a service, a SQL Server instance) are not, because that door does not rank such names. `ranked.lookedAt` lists the groups used and `ranked.notLookedAt` says in words what was left out. Check: `TestBL1012SeriesAllGroups`, `TestBL1012OpsRank`, `TestBL1012RankWindowMachineOnly`.
OPEN against the answer: "SQL groups only when asked". The figures of the SQL Server service (`sqlDmv` and its parts) are ranked on no door yet, asked for or not, and `notLookedAt` says so. They are not in the minute fold, and the chart picks the busiest waits, databases and queries over the window while the ops rows pick them per sample, so one shared choice is needed before two doors can give one answer.

### Rules

**REQ-003 Normal level (D-2, owner answer 2026-12-23).** Normal is read from the same length of time just before the window (`basis.normalIs` `before-window`), or from a comparison time the caller gives with `compareFrom` and `compareTo` (`chosen-window`: 10 minutes to 24 hours, not overlapping the window). When fewer than 5 minutes just before the window hold readings, the window is split by time instead (`start-of-window`) and the note says so: the quiet start is then the first quarter of the window, at least 10 whole minutes; only then do REQ-005 and REQ-006 look at the part after it. A window shorter than 20 minutes returns an empty list with reason `window-too-short`. A figure needs readings in at least 5 minutes of the time that counts as normal; otherwise it is not ranked and appears in `unranked` with reason `no-normal-level`. Normal level = median of those minute averages (minute average = sum / count). A minute with no readings is skipped, never counted as zero. Check: golden files `quiet-start-*` (REQ-015).

**REQ-004 Order (D-1 C, two lists).** Both lists are drawn from the same set of moved figures (REQ-005). `changedFirst` is ordered by started-changing time earliest first, then size (REQ-005 `score`) largest first, then key in ascending byte order. `changedMost` is ordered by `score` largest first, then started-changing time earliest first, then key in ascending byte order. Each list shows at most 10 items; one figure may be in both. Every item carries `firstRank` and `mostRank`: its place in each list counted over ALL moved figures, so a figure shown in one list tells where it stands in the other even when the other list cuts it. Check: golden `ties-*` (two figures with the same start minute and the same score order by key in both lists; same start, different score: `changedFirst` orders by score, `changedMost` by score as well), and golden `two-lists-differ` (a late big change and an early small change: the two lists put them in opposite order).

**REQ-005 What counts as a change.** For the part of the window after the quiet start:
- Up: a minute is moved when its average is at least the larger of 2 times the normal level and the normal level plus the step for its unit.
- Down: a minute is moved when its average is at most the smaller of half the normal level and the normal level minus the step for its unit. Down is tested only when the normal level is at least 2 times the step.
- Started changing = the first minute of the first run of at least 3 moved minutes in the same direction. A minute with no readings ends the run (as `internal/investigate/hostlane.go:254-290`).
- `score` = |peak - normal| / max(|normal|, step). `peak` is the largest (up) or smallest (down) minute average in the part after the quiet start. `ratio` = peak / normal, present only when the normal level is at least the step.
- Steps (starting values, tuned on real data in packet P-08): pct 10; bytes 16777216; bytesPerSec 1048576; us 5000; ms 5; sec 1; perSec 1; count 1; any other unit 1.
Check: golden files `rise-*`, `fall-*`, `short-blip-*` (two moved minutes: not listed), `gap-breaks-run-*` (run broken by a missing minute: not listed), `zero-normal-*` (normal 0: score uses the step, ratio absent).

**REQ-006 What is left out.** Not ranked: `iisLog.coverSec`, `events.lost`, `events.unreadable` (they describe the reading, not the server); a figure with fewer than 3 minutes with readings after the quiet start (reason `too-few-minutes`); a figure with no change by REQ-005 (not listed, not in `unranked`). Per-process lists (`processes[]`) are not figures and are not ranked in this item. `unranked` holds at most 20 entries, each with key and a reason from the closed set `no-normal-level`, `too-few-minutes`, `not-testable-low-normal`; `unrankedOmitted` counts the entries cut. Check: golden `excluded-*`.

**REQ-007 Gaps are never zero.** A recorder gap in the window is not read as a quiet minute and not as a moved minute. `ranked.basis` repeats how many window minutes had no readings at all. Check: golden `gap-*`; the test fails if a gap minute changes any item.

**REQ-008 Independent of chart size.** The list is computed from minute bins of the same read, not from the bucketed `points`. Check: Go test calls the series builder for one window with `points=12` and `points=120` (and with `width=300`, shape `m4`): the `ranked` JSON is byte-equal. Same for `--resolution raw` and `--resolution minute` after BL-1009 on a window that starts and ends on a whole minute.

**REQ-009 Citable.** Each item has `key`, `recordId` and `at` (the started-changing minute, RFC 3339 UTC). On the series route `recordId` is the line's own id (`<id>:line:<key>`, `internal/mcp/blackbox.go:642`) and the item is cited as `recordId@at`. On `ops blackbox` it is built with `mcp.BlackboxRecordID(host, "line", at, key)`. Checked 2026-12-26: `blackbox_get_record` reports what the recorder is set to record and looks up no citation, so there is nothing for it to accept. The id is the one the figure's own line has in the same answer (`TestBL1012MCPPassThrough`). Check: every item's recordId is non-empty and starts with the same prefix as the line ids of the same answer.

### Output

**REQ-010 Input.** `rank`, an optional boolean (MCP and Code mode `rank`, CLI `--rank`, Salt `rank=true`, dashboard route body `rank`). Default false (D-4 A). With it `compareFrom` and `compareTo` (CLI `--compare-from`, `--compare-to`, Salt `compare_from_utc`, `compare_to_utc`) are optional; they are refused without `rank`. With false the answer is byte-equal to today's. Check: existing series and ops tests pass unchanged; a new test asserts no `ranked` key without `rank`.

**REQ-011 Output.** With `rank` true the answer has one new field `ranked`:
`{ "basis": {normalIs, normalFrom, normalTo, afterFrom, afterTo, quietMinutesWithoutReadings, rule}, "lookedAt": [group...], "notLookedAt": [text...], "total": n, "changedFirst": {"shown": n, "omitted": n, "items": [...]}, "changedMost": {"shown": n, "omitted": n, "items": [...]}, "unranked": [...], "unrankedOmitted": n, "emptyReason": code (only when both lists are empty), "note": text }`.
Item: `firstRank`, `mostRank`, `key`, `group`, `label`, `unit`, `direction` ("up" or "down"), `at`, `peakAt`, `normal`, `peak`, `change`, `ratio` (optional), `score`, `movedMinutes`, `recordId`, `says`. At most 10 items in each list; `omitted` counts the rest of that list; `total` is the number of moved figures. Numbers are plain JSON numbers rounded to 4 significant digits. Check: a JSON-schema test of the item and basis; `shown + omitted == total` for each list.

**REQ-012 Reason when empty.** When both lists are empty, `ranked` carries `emptyReason` (a code for programs) with one of: `window-too-short`, `window-too-long` (more than 1,440 minutes or 1,200 figures, REQ-018; nothing is ranked), `no-readings`, `nothing-changed`, `no-quiet-start`, `nothing-judged` (no figure reached the change test), `read-not-finished` (a budget, the clock or a limit stopped the read; a part of a window is never ranked); and `note` (the plain sentence of REQ-021, never the code word). Never an empty note. Check: golden `empty-*` (including `empty-window-long`, so the golden set is 19 files) carry both fields.

**REQ-013 Words.** `says` is one plain sentence per item, for example: "Disk queue length changed first: 14 times its normal level, from 02:10 UTC." Rules: "changed first" is used for item 1 of `changedFirst` only, "changed most" for item 1 of `changedMost` only, and every other entry says "also changed" (`says` is written per list entry, so one figure may carry a different sentence in each list); "caused", "because", "root cause" never appear; the unit is named; the time is UTC; the sentence ends with no hedge words. `note` and `basis.rule` use the same plain words ("normal level", "quiet start of this window"), not "baseline", "onset" or "deviation" (`docs/prototypes/KNOWN-CONFUSIONS.md`: jargon on a first screen). `ranked.note` always ends with: "This is the order in which figures changed, not proof of what started the problem." Check: Go test greps every generated `says` and `note` in all golden outputs for the forbidden words, count 0.

### Doors and parity

**REQ-014 Four doors, one answer.** For one window, `blackbox_get_series` (MCP), `unravis blackbox series --rank -o json`, `unravis ops blackbox --rank` and `ops_blackbox` return `ranked` objects built by the same function; Code mode calls the MCP tools. Check: a Go test in each package names `TestBL1012...` and compares the door's `ranked.items[*].key` list with the shared package's output on one fixture; a second test lists the four tool/command inputs and finds `rank` in each (`grep -c '"rank"' internal/mcp/blackbox.go internal/mcp/ops.go` is at least 2, `grep -c '"rank"' internal/clicore/cmdtree/ops_blackbox.go internal/clicore/cmdtree/blackbox_reads.go` at least 2). `tools/salt/tests/test_unravis.py` has a case that `rank=True` becomes `--rank` and `rank=False` becomes nothing.

**REQ-015 Golden files.** Fixtures under `internal/bbrank/testdata/`: `<name>.in.json` (window and figures) and `<name>.golden.json` (expected `ranked`). A test, `TestBL1012Golden`, walks all pairs. A flag `-update` is not used in CI. Names (minimum set): `quiet-start-ok`, `quiet-start-thin`, `rise-simple`, `fall-simple`, `short-blip`, `gap-breaks-run`, `zero-normal`, `ties-same-start`, `ties-same-score`, `excluded-coverSec`, `excluded-lost`, `empty-window-short`, `empty-window-long`, `empty-nothing-changed`, `cap-10`, `unit-floor-pct`, `unit-floor-bytes`, and two added for the two lists (D-1 C): `two-lists-differ` (the lists put the same figures in a different order) and `two-lists-cap-each` (12 moved figures: each list shows 10 and omits 2, and a figure cut from one list keeps its rank in the other). `cap-10` now means the cap per list. Check: `ls internal/bbrank/testdata/*.golden.json | wc -l` is at least 19 and `go test ./internal/bbrank -run TestBL1012Golden -count=1` passes.

**REQ-016 Contract (SHARED-RULES R2).** The new optional input and output fields (`rank`, `ranked`, `emptyReason`) add no bump of their own (`docs/mcp/CHANGELOG.md:49`, additive output). Each door packet (P-03, P-04, P-05) regenerates its own generated files and writes a fragment `docs/mcp/contract-fragments/BL-1012-P-<nn>.md`; `bl-1009-fast-paths` packet P-17 folds them into the one section of rc.84 (BL-1009 REQ-023). Check: those packets' evals and P-17's.

**REQ-017 Salt module.** `tools/salt/_modules/unravis.py` accepts `rank` for `blackbox` and passes `--rank`. The module still builds the argument list itself from typed values; `rank` is a flag kind. Check: `python -m pytest tools/salt/tests/test_unravis.py -k rank -q` passes (the test is added by packet P-07); hostile values (`rank="; rm"`) are refused with `bad_value`.

### Words that stop wrong readings (from the clumsy-user review)

**REQ-020 What "normal" means.** Every non-empty `ranked.note` says, before the closing sentence of REQ-013: "Normal here means the first {N} minutes of the window you chose. If the problem was already under way, choose a window that starts earlier." `{N}` is `basis.normalTo - basis.normalFrom` in whole minutes. (That wording is for `start-of-window`, after "Too little was recorded just before this window to compare with."; the other two say "the {N} minutes just before the window you chose" and "the comparison time you chose, {N} minutes from ...".) Reason: a window that starts in the middle of the incident makes the first quarter already bad, and the list would name the wrong figure first. Check: `grep -L "starts earlier" internal/bbrank/testdata/rise-*.golden.json internal/bbrank/testdata/fall-*.golden.json` prints nothing, and `TestBL1012Words` (P-01) reads N from `basis`.

**REQ-021 A fixed sentence for every empty reason.** Each `emptyReason` has one fixed plain sentence that says what to do and holds no code word: `window-too-short` "This window is shorter than 20 minutes, so there is no quiet start to compare with. Choose a window of at least 20 minutes."; `window-too-long` "This window is longer than 24 hours or holds more than 1,200 figures, so nothing was ranked. Choose a window of 24 hours or less."; `no-readings` "No readings were recorded in this window. Choose a window in which the recorder was running."; `nothing-changed` "No figure moved far from its normal level in this window. If you expected a change, choose a window that includes it."; `no-quiet-start` "No figure had enough readings at the start of this window to set a normal level. Choose a window that starts earlier, while the recorder was running."; `nothing-judged` "No figure in this window could be judged: each had too few minutes with readings, or describes the recording rather than the server. Choose a window that is longer, or one in which the recorder was running throughout." `read-not-finished` "The read stopped before it held the whole of this window and of the time it is compared with, so nothing was ranked. Choose a window that is shorter." The closing sentence of REQ-013 follows each. Check: `TestBL1012EmptyReasonSentences` (P-01: all 7 reasons, each sentence has an action phrase, none holds a code word).

### Limits and footprint

**REQ-018 Cost.** No new collector, no recorder change, nothing written. The ranker runs inside a read that already exists. Bound: at most 1,200 figures and 1,440 minutes (24 h) per call; memory allocated by the ranker for 400 figures x 1,440 minutes stays under 8 MiB (benchmark `BenchmarkBL1012Rank`, `go test ./internal/bbrank -bench BL1012 -benchmem -run '^$'`; the limit is a test assertion on `B/op`). There is no time limit anywhere (`docs/blackbox/LOAD-NOT-DURATION.md`); the bound is on figures and minutes. The footprint rule for collectors does not apply (nothing is collected); the packet says so.

### States

**REQ-019 States.** Empty (no samples): `items` empty, note `no-readings`. Loading: not applicable (synchronous; BL-1009 adds the handle and the ranked field then rides inside the finished answer). Error: a failed read returns the door's existing error and no `ranked`. Long: 10 items cap. Many: over 1,200 figures nothing is ranked (`window-too-long`, REQ-012, REQ-018); `unranked` is capped at 20 and `unrankedOmitted` counts the rest.

## Non-goals

- A cause or blame. The list is order and size only.
- Ranking per-process lists, SQL statement texts, audit groups, other hosts.
- A screen. `docs/blackbox/` charts are not changed. A "what changed first" strip on the charts would be its own UI item with a prototype.
- Alerting.

## UI copy rules

BL-1012 has no screen. The words still reach a first-time reader through the agent and the CLI, so REQ-013 applies: short sentences, units named, UTC, no "onset", "baseline", "deviation", "anomaly", "root cause".
