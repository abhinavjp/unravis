# RC.90 versus rc.91..rc.97: measured release-train and fast-build times (BL-AUD-074)

Measured 2026-12-21 from real records only: the release audit log (`%LOCALAPPDATA%\Unravis\release\audit.jsonl`, written by Release.ps1), GitHub release and Actions timestamps (`gh release list`, `gh run list`, workflows `Release` and `Fast gate`). Baseline is rc.90 (`docs/ci/RELEASE-TRAIN-TIMES.md`, `docs/ci/RC-PIPELINE-TIMINGS.md`).

## Verdict

**Not materially faster than rc.90. BL-AUD-074 stays open.** Every release after rc.90 took between about the same time and 30 percent longer. The one stage the CI work was meant to remove (start to CI green, completeness check and click matrix, about 25 of 39 minutes) did not move.

## Release.ps1 run, successful run start to done (seconds)

Where a release needed more than one Release.ps1 run (retry or resume), the figure is the final successful run only; the earlier runs are listed under "Retries".

| Release | Start to CI green | Preflight | Tag to built | Signed | Published | Feed | Verify | Total (s) | Total (min) |
|---|---|---|---|---|---|---|---|---|---|
| rc.90 (baseline) | 1504 | 45 | 451 | 59 | 7 | 23 | 232 | 2327 | 38.8 |
| rc.93 | 1512 | 74 | 355 | 58 | 7 | 31 | 218 | 2261 | 37.7 |
| rc.95 | 1619 | 90 | 388 | 49 | 6 | 36 | 358 | 2551 | 42.5 |
| rc.96 | 2150 | 126 | 401 | 53 | 6 | 46 | 232 | 3021 | 50.4 |
| rc.97 | 1620 | 128 | 389 | 61 | 8 | 50 | 122 | 2383 | 39.7 |

Stage columns are the gap between consecutive audit events (`ci-green`, `preflight-ok`, `tagged`, `built`, `signed`, `published`, `feed-updated`, `verified`, `done`). rc.91 had no `done` (verify failed, control published, withdrawn); rc.92 and rc.94 were resumed runs: final-run totals 2183 s and 486 s, which are not comparable to a full train.

Retries (first run start to done): rc.87 4545 s, rc.89 3857 s, rc.92 24066 s, rc.94 3261 s.

Medians over complete single-run trains: rc.84..rc.90 (7 releases incl. rc.90) 1936, 2963, 1664, 1674, 2138, 1734, 2327 give a median of 1936 s (32.3 min); rc.93, 95, 96, 97 give 2467 s (41.1 min) median. rc.90 itself (2327 s) is above the pre-rc.90 median, and rc.93/rc.97 are level with it.

## Tag to published on GitHub (all releases, includes waiting)

| Release | Release created | Published | Minutes |
|---|---|---|---|
| rc.90 | 2026-12-13 15:49 | 16:27 | 38 |
| rc.91 | 2026-12-15 10:08 | 11:04 | 56 |
| rc.92 | 2026-12-15 23:27 | 2026-12-16 00:02 | 35 |
| rc.93 | 2026-12-16 05:30 | 06:34 | 64 |
| rc.94 | 2026-12-16 20:05 | 20:55 | 50 |
| rc.95 | 2026-12-17 21:09 | 2026-12-18 06:43 | 574 (held overnight) |
| rc.96 | 2026-12-19 10:48 | 11:35 | 47 |
| rc.97 | 2026-12-20 10:24 | 11:03 | 39 |

## GitHub `Release` workflow run time (tag build)

rc.90 baseline: run 49133198196, 7.3 min (16:18:39 to 16:25:59). rc.95 6.3, rc.96 6.6, rc.97 6.4 min. Level with rc.90 (the doc target "build once on develop's tree, promote the same bytes" was not started).

## Fast gate on pull requests (GitHub, successful runs, minutes, wall time)

rc.90 baseline: PR 982 fast-build 12:31:51 to 12:36:44, 4.9 min. Records after that (the `gh run list` window starts 2026-12-15, all successful `Fast gate` pull_request runs):

| Day | Runs | Median | Min | Max |
|---|---|---|---|---|
| 12-15 | 12 | 5.2 | 2.4 | 8.5 |
| 12-16 | 49 | 5.4 | 2.2 | 11.2 |
| 12-17 | 33 | 7.4 | 4.8 | 20.7 |
| 12-18 | 5 | 7.4 | 4.7 | 10.6 |
| 12-19 | 27 | 6.1 | 2.6 | 11.7 |
| 12-20 | 31 | 5.1 | 3.0 | 10.4 |

Fast gate time is level with the rc.90 baseline (4.9 min) or slower; no improvement is shown.

## What remains (why the item cannot be ticked)

1. Start to CI green is about 25 min per release (1504 to 2150 s) and is the dominant stage. It is the completeness check plus click matrix run by Release.ps1 before it looks at CI. The stored-pass-per-tree change (PR 991 in `RC-PIPELINE-TIMINGS.md`) has not produced a visible drop in any of rc.93..rc.97.
2. The GitHub release build (6 to 7 min) and verify (2 to 6 min) are unchanged; both targets are "not started".
3. Fast gate has no measured reduction versus 4.9 min.

Done when (owner words, 2026-12-13): a measured rc faster than rc.90 by a clear margin. A reasonable bar is total at or under 1500 s (25 min), i.e. start to CI green near 5 min once passes are stored per tree. Re-measure with the same method (`audit.jsonl` stage gaps, `gh release list`, `gh run list --workflow "Fast gate"`) on the first rc after the stored-pass change is confirmed live.
