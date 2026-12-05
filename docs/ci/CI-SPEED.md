# CI speed (December 2026)

Goal: cut the wall-clock of Unravis CI without lowering any gate. No test is skipped or quarantined, and the required check names `build` and `fast-build` do not change.

## Before (GitHub, last 10 develop and master CI runs, 2 Dec 2026)

| Job | Time |
|---|---|
| `ci.yml` wall-clock | 11 to 16 min |
| `go-race` (one Linux job, no race build cache) | avg 12.6 min, max 15.8 (critical path of `build`) |
| `go-tests` shards (Windows, 3 shards) | avg 5.7 / 8.1 / 7.4 min (unbalanced) |
| `package` | 5.0 min |
| `web` | 3.8 min |
| `linux-gates` (not in the gate) | 9.4 min (one job; now split into `linux-lint` and 4 `linux-tests` shards, new numbers in "After" once measured) |
| fast-gate `go` job (pull request) | 215 to 393 s (serial) |
| fast-gate `web` | 140 to 160 s |
| fast-gate `lint` (advisory) | 130 to 160 s (golangci-lint built from source, 40 to 54 s each run) |

## Changes

1. **`go-race` in 4 shards.** `ci.yml` job `go-race` is a matrix of 4. Each shard takes its packages from `tools/ci/shard-go-packages.mjs` with `tools/ci/go-race-shard-weights.json` (seconds per package under `-race` on a 4-core runner; packages not listed count as 2). Kept as before: the `--check` guard (every package in exactly one shard, an empty shard fails), the same `-skip`, `-timeout`, the data-race grep and the baseline comparison (`baseline-go-tests.txt` + `baseline-go-race.txt`) per shard, and the JSON artifact on failure (`go-race-json-shardN`). New: a race build cache (restore always, save on develop and master pushes only, key = OS, shard, `go.sum`, week and Go version). `build` still needs `go-race`, and a matrix job is only `success` when all four shards are, so any failed, cancelled or skipped shard fails `build`.
2. **`go-tests` in 4 shards**, weights refreshed from the green develop run 46881523578 (the old file was missing `internal/localci` at 178 s). The step names in `.github/local-ci.yml` follow the rename ("of 4").
3. The self-test `node tools/ci/test-shard.mjs` now also checks that both weights files are well formed and balanced, that every `--of N` in `ci.yml` equals the size of its matrix, and that `local-ci.yml` names the shard step the workflow has.

### Fast gate (pull requests)

`fast-gate.yml` is a set of parallel jobs, like build steps that wait only on what they need. `fast-build` (the required check) needs all of them and still has `if: always()`, so a failed, cancelled or unexpectedly skipped job fails it.

4. **Jobs.** `go` = checks that always run (gofmt, vet and cross-vet in parallel, tauri sidecar build and test, mod tidy). `go-tests` = affected-package tests in 4 shards, compared with the baseline (skipped on push events only). `go-cover` = joins the shard profiles and prints the diff-cover report (report only, as before). `ci-tools` = the node self-tests and the action-pin check. `web` and `lint` as before. `tools/ci/shard-go-packages.mjs --solo-up-to 12` keeps up to 12 affected packages in one shard (the other three shards stay empty and pass). `tools/ci/test-fast-gate-jobs.mjs` guards the wiring (fast-build needs every non-advisory job, reads every result, the matrix size equals `--of`, jobs that read `HEAD^1` run the merge script).
5. **golangci-lint binary cached** in the `lint` job (same cache steps as `ci.yml` `linux-gates`). Saves the 40 to 54 s source build on a warm cache.
6. `tools/ci/fast-gate-merge-develop.sh` holds the manual-run merge logic, shared by every job that reads `HEAD^1`. `.github/local-ci.yml` step-exclusive and step-watch keys moved from job `go` to job `go-tests`.

### Fast gate sharding

Packet A expands the affected Go tests from two to four shards, keeps `--solo-up-to 12` and the baseline comparison per shard, and joins all four coverage profiles (empty files are valid; missing files fail the report). Linux vet and Windows cross-vet now run in parallel in the same `go` job, using the same packages, flags and cache; both are waited for and either failure fails the step. From the 19-run wall median of 350 s and heaviest shard of 319 s (p90 334 s), the planned effect is about 150 s for the heaviest shard, 45 s for vet and about three minutes typical for the gate (five minutes maximum target). These are estimates to measure on GitHub after rollout; runner setup, cache state and package balance still affect them.

### Not done, on purpose

- **`linux-gates` split (item 5, done 2026-12-02 in a follow-up).** The one 9 to 10 minute job set the length of the whole run. It is now three jobs side by side: `linux-lint` (vet, lint with the cached tool, the comparer self-test), `linux-tests` (the Linux Go tests with the baseline compare, in 4 shards that use the go-race weights) and `linux-gates`, a thin `always()` gate over both with the same result rule as `build`. The required check name `linux-gates` is unchanged. The web install, type check, tests and build are no longer repeated on Linux: the `web` job runs the same four commands. Nothing else was dropped; the Linux test compare against `docs/desktop/baseline-go-tests.txt` stays, per shard. The coverage profile artifact is now `go-linux-cover-1` to `-4`.
- **Local pipeline (unravis-ci):** measured over the last 20 local runs: the `go-tests` shards serialize on the `desktop-first-instance` step-exclusive lock (about 450 s per shard), so more shards do not help locally. `go test -p` already defaults to the core count. A real local win needs the lock narrowed to the desktop-app packages. That is a Go/workflow change and is only recommended here.

Weights only balance the load. Refresh them from a green run when a shard drifts (the per-package time is the last column of `go test` output, or the `Elapsed` of the package line in `go test -json`).

### Full CI parallel split (6 Dec 2026; awaiting GitHub measurement)

Packet B starts from 26 develop/master pushes: wall median 479 s, p90 640 s; `package` median 339 s. `package-checks` now runs vet, changed-file formatting, tidy, the release checksum self-test and screenshot-tool tests in parallel with `package`. The sole exe build, tagged root test, UPX checks, screenshot compare/regeneration, baseline/difference artifacts and subsequent docs check stay together in `package`; each job installs its screenshot dependencies. This removes the 62 s vet, 25 s checksum test and vet-cache restore from the exe path without duplicating the 105 s exe build. `powershell-syntax` is unchanged (not a required check, off the critical path). Both package jobs feed `build` with the same success/notes-only-skip rule; required check names are unchanged.

Windows weights were merged from all four saved GitHub text logs dated 5 Dec (138 packages now recorded), keeping every unobserved package. Refresh with `node tools/ci/refresh-go-weights.mjs --weights tools/ci/go-shard-weights.json <log1.txt> <log2.txt> ...`; repeated timed `ok`/`FAIL` results use their median, cached lines are ignored, and an input with no timings fails without overwriting the file. Do not commit the logs. The 150-package Windows plan now totals about 388 weight units per shard. Linux has no recorded package timings: the original race-weight plan totals 633/633/632/633, but its measured Linux shard medians are 316/134/117/103 s. Scale each old shard's package weights by measured seconds / old load, retaining relative costs within it, including default-weight packages. The expensive first shard contains Blackbox and codemode; the revised shared Linux/race plan totals 167.3/167.4/167.6/167.6. These are balancing proxies, not measured per-package race times. Every job still plans from `go list` and retains its existing coverage/empty-shard guards. Expected wall time is about 5–6 minutes with warm caches and available runners; measure develop/master pushes, a promotion PR and manual baseline regeneration on GitHub, and recheck race balance before treating that target as achieved.

## Full CI: e2e and UI audit in shards

Two workflows that ran as one long job on one runner are now split. Nothing was lowered: the same tests and screens run, the same gates judge them, nothing is skipped or quarantined, and the required checks `build` and `fast-build` are not touched. Both workflows are scheduled or path-limited, so this shortens the wait for their verdicts, not the pull-request path.

### `nightly-e2e.yml`: 4 shards and a verdict job

- Job `e2e` is a matrix of 4 with `fail-fast: false`. Each shard checks the spec file plan, builds the web files and the demo exe, runs its assigned files, writes `tools/e2e/report/results-shardN.json` and uploads the artifact `e2e-report-shardN` (always, 14 days).
- New job `verdict` (keeps the old job name `e2e (ubuntu-24.04)`; `needs: e2e`; runs when the workflow is not cancelled, even after a failed shard). It downloads all shard reports and runs the same `tools/ci/compare-e2e-failures.mjs` on the merged result: same known-failures file (`tools/ci/e2e-linux-known-failures.txt`), same `--max-skipped 25`, with the skips of all shards added. It uploads the merged summary as the artifact `e2e-summary`.
- A missing, unreadable or empty shard report FAILS the verdict (exit 2), never passes it, and so does a shard job that did not end as `success`. Only a by-hand run with a title filter may leave a shard empty (`--allow-empty-inputs`).
- `compare-e2e-failures.mjs` takes several `--json` files (one file works as before). `tools/ci/test-compare-e2e.mjs` has the mutants: a failing test in shard 3 fails the merged verdict, a missing report of any of the 4 shards fails, as do a garbled report, an empty shard, the same file twice, a run error, and skips over the limit only when added up. It also checks that the matrix size matches the shard planner's `--of` and the verdict's `seq 1 4`.
- `tools/ci/shard-e2e-specs.mjs` assigns the longest spec files first using `tools/ci/e2e-shard-weights.json`. The planned test times are **715, 715, 715 and 714 s**. Files without a recorded time count as 5 s. To refresh the weights, use a recent full run and sum the elapsed time (`results[].duration` in milliseconds) of every test result per spec file across the four shard JSON reports. Convert each sum to seconds and round it before updating the file. Run `node tools/ci/shard-e2e-specs.mjs --check --of 4` to see the new plan.

### `ui-audit.yml`: OS x 3 shards and a merge job per system

- Job `shard` is a matrix of 2 systems x 3 shards. `node run-audit.mjs --shard N/3` sorts the screen ids by name and deals them out round-robin (`tools/uiaudit/lib/shard.mjs`), so every screen is in exactly one shard and neighbours of one group land in different shards. A shard with no screen fails (exit 2), and so does a bad `--shard` value.
- Each shard uploads `ui-audit-shard-<os>-N` (data, screenshots and `shard-status.json` with how its job ended).
- Job `merge` per system keeps the old name `audit (<os>)` and the old artifact `ui-audit-report-<os>`. `tools/uiaudit/merge-shards.mjs` puts the data files together and rebuilds the one REPORT.md with the same baseline and the same verdict rule. It FAILS when a shard report is missing (its screens come back as not reached), a shard job did not end as `success`, a shard has no results, or two shards overlap.
- Kept: the checker tests and the self-test (in shard 1 of each system), the strict-CSP run (in shard 2 of each system only, as before once per system) and the build of the web files and demo exe per shard.
- Tests: `tools/uiaudit/tests/shard.test.mjs` (`npm test` in `tools/uiaudit`) checks that every real screen is in exactly one shard for 1 to 8 shards, balance, determinism, empty shards, and the merge with a missing, failed, empty and overlapping shard. `tools/ci/test-compare-e2e.mjs` checks the `ui-audit.yml` wiring (matrix size equals `--shard N/3` and `--expect 3`, CSP in one shard only).

### Expected time

Planned figures (the measured ones are under "After"). The e2e job should drop from the length of one serial run towards that of its biggest shard, and the UI audit from about 20 minutes towards a third of the screen time plus the fixed set-up (checkout, `npm ci`, web build, Go build, Chromium) that every shard now pays. The set-up cost is why the gain is less than 3x. Runner minutes used go up a little for the same reason. Fill this in after the first scheduled run, and rebalance if one shard is far behind.

## After

Measured on GitHub on 2 Dec 2026 (develop push runs 46920489629 and 46929213792, pull request runs 46923794876, 46928153514 and 46931594919).

| Measure | Before | After |
|---|---|---|
| `ci.yml` wall-clock, push to develop (green) | 11 to 16 min | 7 m 55 s and 7 m 58 s |
| `go-race` | one job, avg 12.6 min, max 15.8 | 4 shards, 3.7 to 5.1 min (221, 274, 280, 304 s) |
| `go-tests` | 3 shards, avg 5.7 / 8.1 / 7.4 min | 4 shards, 5.0 to 7.2 min (300, 316, 317, 432 s) |
| `linux-gates` (one job) | 9.4 min | `linux-lint` plus 4 `linux-tests` shards, 1.6 to 5.3 min each (95, 102, 113, 317 s) |
| `package` | 5.0 min | 5.0 min (299 s, now off the critical path) |
| `web` | 3.8 min | 3.2 min (190 s) |
| fast gate on a pull request | `go` 215 to 393 s, serial | 5 m 41 s to 5 m 57 s end to end, jobs in parallel |

Notes, stated plainly:

- One earlier run (15:21 to 15:33 UTC, 12 min) was red and slower. A `linux-tests` shard failed on a flaky test (`TestExecRunner` stdin) and the longest `go-tests` shard took 6 m 30 s. The flakes found on the way (and fixed) were the stdin test, a cover-mode time bound (PR 624), a data race under `-race` (PR 621) and the clock-offset check of `TestWindowsScriptsAgainstARealPowerShell` (PR 626). Both green runs above came after those fixes.
- **Narrow selection, live (4 Dec, develop pushes).** Run 47383132108 selected nothing for Go (`run_go=false`, a change with no Go impact): `go-race`, `go-tests` and `linux-tests` were `skipped`, `build` and `linux-gates` ended `success`, and the run took 6 m 03 s (the `package` job, 329 s, was the longest). Runs 47384366976 and 47375364976 selected 87 and 85 of 149 packages and took 7 m 59 s and 8 m 31 s: every shard still starts, the long pole is still `package` plus the slowest shard, so a partial selection saves little wall-clock and mostly saves runner minutes. The dry run on the PR 626 change selects 84 of 145 packages and 26 of 86 e2e specs.
- Develop pushes on 4 Dec, seven runs, all green: 6 m 03 s, 6 m 44 s, 7 m 08 s, 7 m 17 s, 7 m 59 s, 8 m 31 s and 10 m 09 s (the slowest, a full run).
- **Nightly CI (develop, `schedule`), first run 5 Dec 09:07 UTC: green in 7 m 01 s**, full selection, `go-race` shards 207 to 385 s, `go-tests` shards 327 to 399 s, `linux-tests` shards 105 to 316 s. It started before the nightly safety net (PR 628) was merged, so the net has not yet run on GitHub.
- **Master push, 3 Dec (run 47057464904): green in 9 m 11 s**, the same full CI that a promotion runs, under the 15 minute target and with no job above 10 minutes. A promotion pull request run was not measured in this window.
- The race build cache effect is not isolated: it saves only on develop and master pushes, and no run was compared cold against warm.
- **e2e (nightly, 4 shards).** Shard times were 931, 673, 1295 and 342 s on 5 Dec (610, 566, 1164 and 354 s on 4 Dec). The Blackbox click matrix took 699 s in one file and the Redis and Mongo connection tests took 431 s in another. The matrix now runs in `bb-click-matrix-this-pc.spec.ts`, `bb-click-matrix-status.spec.ts` and `bb-click-matrix-flows.spec.ts`. The connection tests now run in `ui-connect-redis.spec.ts` and `ui-connect-mongo.spec.ts`. Playwright's own four-shard cut would still have grouped them (estimated 801, 591, 1209 and 258 s), so the shards are now planned by spec-file time (715 s each, planned).
- The nightly e2e verdict was red every night from at least 27 Nov to 5 Dec, before sharding: 14 failures outside `tools/ci/e2e-linux-known-failures.txt` (docs-more, help, import-popup, sources-ui, timeline-sources, ui-lanes, ui-layout specs; stale specs and two small product bugs, fixed in the triage PR) and 35 skips against a limit of 25. A full Linux run now expects 29 skips (10 Windows-only, 9 LIVE-only, 5 opt-in, 4 matrix cells the demo cannot produce, 1 wizard Redis fixme); the limit is 31, with room for 2 extra. The merge job reads all four reports.

### Promote, release and verify

From a promotion pull request to a verified release took 38 to 56 min. Ideas, not done: re-run only failed jobs, run the first verify check at once instead of after a wait, reuse the package artifact in `release.yml`, poll faster.

Master pushes can reuse the same full CI workflow's green result for an identical Git tree, matching lint base and both CI file hashes. The proof must be at most seven days old, and `build` and the release manager re-verify it. See [CI tree proof](TREE-GREEN.md) for the proof format and disable switch.

**Linux weights, corrected (6 Dec).** A branch run of full CI showed that the Linux weights estimated in Packet B made `go-race` shard 2 slower (424 s against about 206 s), so `go-race-shard-weights.json` is back to its earlier values. The Windows weights (measured from four real logs) stay: `go-tests` shards 317 / 336 / 312 / 325 s against 362 / 349 / 325 / 300. `linux-tests` and `go-race` now keep their per-package seconds as artifacts (`go-timings-linux-shardN`, `go-timings-race-shardN`, `tools/ci/go-test-timings.mjs`); refresh the Linux weights from those after the next run instead of estimating.
