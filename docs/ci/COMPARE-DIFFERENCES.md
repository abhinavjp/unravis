# Why Home Stretch and GitHub disagreed

Gate G2 of [CUTOVER.md](CUTOVER.md) wants a written reason for every `disagree` row. This page holds them (BL-1370).
Source: `unravis-ci compare --repo abhinavjp/unravis --limit 40` on 29 December 2026, 13:42 UAE time: 21 agree,
16 disagree, 3 local-only, 36 github-only. One agreeing pull request in a row, of the 20 that G1 needs.
Each reason below was read from the log of the run named with it.

A written reason does not repair the G1 count: a disagreement still starts it again.

## The 16 rows

| Commit | What | Gate | Local / GitHub | Reason |
|---|---|---|---|---|
| `56e054ff7f` | pr 1599 | fast-build | fail / pass | A |
| `bdd11b8f92` | pr 1595 | fast-build | fail / pass | A |
| `2593c798c9` | push develop | fast-build | fail / pass | A |
| `e387d6991e` | push develop | fast-build | fail / pass | A |
| `30b176cf8c` | push develop | fast-build | fail / pass | A |
| `5f1ec6c3dc` | push develop | fast-build | fail / pass | A |
| `e387d6991e` | push develop | build | fail / pass | B |
| `090c7f556a` | push develop | build | fail / pass | B |
| `c2e8db829a` | pr 1608 | fast-build | fail / pass | B |
| `daafe27e1e` | pr 1622 | fast-build | fail / pass | B |
| `2f12caa529` | push master | build | fail / pass | B and C |
| `dcacf8961f` | push develop | build | fail / pass | C |
| `220b6bbc82` | pr 1605 | fast-build | fail / pass | D |
| `ddb9b7ecdc` | pr 1640 | fast-build | fail / pass | D |
| `d2096bc788` | push develop | build | pass / fail | E |
| `52b287dff7` | push develop | build | fail / pass | F |

## The reasons

- **A. A test gave git half a second.** `tools/factory/board/test-live.mjs`, test 10: on a busy PC git needed longer than
  the board's 500 ms. Fixed by `ce4a2a0e6` (BL-1370) and `5d4857d8b` (BL-1660).
- **B. Go tests that measured the clock instead of the work.** GitHub's machine runs one job, this PC runs several.
  `TestMaskHostileInputIsFast` and `TestBL1009RecorderWritesSummariesOnlyWhenAsked` (`e387d6991e`),
  `TestSQLServiceHandlerStopsCleanly` (`090c7f556a`, pr 1608), the server's locate ceiling test (pr 1622) and
  `TestGlobalStopCancelsEveryRunningCall` (`2f12caa529`). None of them depends on the clock of a busy PC any more.
- **C. A real defect that only the Windows race check sees.** Reading the Windows integrity level stepped outside Go's
  pointer rules, in `golang.org/x/sys`. GitHub runs its race check on Linux, where that code does not exist, so Home
  Stretch was right. Fixed by `internal/wintoken` (PR 1645).
- **D. By design.** A pull request that changes the CI tooling is judged locally with the tooling of its base
  (BL-1180, an owner decision; section 6 of [LOCAL-PIPELINE.md](LOCAL-PIPELINE.md)), so a new test of that tooling
  fails until the merge. This will happen again, and each time it needs a line here.
- **E. GitHub stopped its own job.** `go-race (5/5)` was cancelled at its 12 minute limit. Home Stretch passed.
  Fixed by splitting that check into seven parts (PR 1640).
- **F. One race check reached its time limit here.** `go-race (5/5)` was stopped after 48 minutes in
  `20261228-131745-push-develop-ci`, with no failing test. No later run of the same check
  reached the limit. The likely cause is other heavy work on the PC; the records do not prove it.

The three `local-only` rows are pull requests that conflicted with develop when Home Stretch started
(pr 1632 twice, pr 1595).

## Why most pull requests have only a GitHub result (G3)

Pull requests merged 4 to 19 minutes after they opened, on GitHub's result. Home Stretch then dropped the ones still in the
queue, and stopped the ones it had started as soon as anything else had waited two minutes. Since 28 December 16:00 UAE
time, 20 started runs were stopped that way, 14 of them for a push or a scheduled run.

A started run now makes room at once only for an open pull request, or for a run a person asked for again. For a push or a
scheduled run it makes room only once it has run for 45 minutes, longer than most of these runs take. This raises the number of compared pull requests; it does not bring
`github-only` to 0, because a pull request merged while it is still in the queue is dropped as before. After the cutover
a merge waits for Home Stretch, so this gap exists only in phase 0.

A second cause was the update of Home Stretch itself. To install a new build it takes no new work until its running jobs
end, often 20 to 70 minutes. It did that for every changed file under the packages it is built from. Of the last 25
updates up to 29 December 14:00 UAE time, 4 changed only test files or nothing it is built from, and 3 changed only the app's own updater,
which Home Stretch contains but does not use. The first kind no longer causes an update, and the second waits until no
job runs. After six hours it stops waiting (`tools/ci/Update-LiveCiAgent.ps1`).

## 30 December 2026: the rows after the first report

`unravis-ci compare --repo abhinavjp/unravis --limit 60`, 30 December 18:15 UAE time: 44 agree, 15 disagree, one agreeing pull request in a
row (two into develop). The reasons below are for the rows from 30 December and for pr 1671, read from the logs of those runs.

| Commit | What | Gate | Local / GitHub | Reason |
|---|---|---|---|---|
| `c1e74cfba9` | pr 1671 | fast-build | fail / pass | G |
| `653b6b81b9` | pr 1693 | build | fail / pass | H: `TestBL1009RecorderWritesSummariesOnlyWhenAsked`, `TestAppWaitsAndStops` |
| `908e11508f` | pr 1689 | fast-build | fail / pass | H: `mcpsrv.TestAFollowerRunsItselfWhenTheLeaderIsCancelled` |
| `61e58074ae` | pr 1684 | fast-build | fail / pass | H: `casestore/sqlite.TestCloseWaitingForTheFolderLockDoesNotStallTheStore` |
| `343668b8b6` | push develop | build | fail / pass | H: `TestBL1009...`, `TestSDKValidJSONKeepsSession`; a shard passed its 72 minute limit |
| `a746060aa5` | push develop | build | fail / pass | H: `TestBL1009...`, `TestJSONAndJSONLBlockedWritesHonorTimeout`, `TestOpsCaseDatabaseVerbsReadARealCasesFolderAndWriteNothing`, `TestSlowBlackboxIsReadAndASilentOneIsGivenUp` |

- **G. Only GitHub ran the commit again.** Both first runs failed on the description (a "## Parity" section without its list
  marks). The description was corrected, the failed job on GitHub was re-run by hand and passed. Home Stretch never looked again,
  because it queued a pull request only for a new commit. Now an edited title, description or label queues the commit again when
  every step that failed reads them.
- **H. Tests that fail on a busy PC.** Not fixed here. Each passed on GitHub for the same commit; the records do not prove why they
  fail on this PC.

