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

Packet P adds a deterministic syntax-only TypeScript guard and mutant self-test for all e2e, UI audit and screenshot scripts in both web jobs (a few seconds expected plus the existing web install cost on previously scoped-out fast-gate runs, to be measured on GitHub), with fast-gate's web install now unconditional so e2e-only changes are checked too.

Packet Q3 adds required `go-tests-windows` affected-package tests on `windows-2022`: 10 of the 12 red develop pushes measured on 6–7 Dec failed in full CI's Windows shards after passing the Linux-only fast gate. Four shards use the same scope and `--solo-up-to 12`, Windows weights and desktop-package lock runner; like full CI, every nonzero runner exit fails the job; empty shards pass. This costs four Windows runner starts per non-push run and tests only when Go is affected, with an 8-minute ceiling per shard; the slowest Windows shard can extend `fast-build`. The cache restores full CI's Windows OS/shard keys, saved by `ci.yml` on develop/master pushes; fast gate adds no Windows cache writer. Locally the window watcher matches full CI and only desktop packages take the lock. Actual wall time and runner-minute costs will be recorded after the first GitHub runs.

### Job timeout budgets (Packet N2, 7 Dec 2026)

Limits use the 3–7 Dec measurements (100 latest runs per workflow) and allow headroom above healthy jobs. Every limit is at job level, including each matrix leg.

| Workflow | Job limits (minutes) |
|---|---|
| `ci.yml` | `changes` 3; `web` 8; `go-tests` 12; `package` 12; `package-checks` 8; `build` 3; `desktop-sidecar` 8; `linux-lint` 6; `linux-tests` 10; `linux-gates` 2; `go-race` 12; `powershell-syntax` 6 |
| `fast-gate.yml` | `go` 5; `go-tests` 8; `go-tests-windows` 12 (shards took 402 to 612 s on 15 Dec on a runner up to 1.5x slower, 1457 s of Go work in 4 shards); `go-cover` 3; `ci-tools` 8 (171 to 266 s when green, one cut off at 306 s on 24 Dec); `web` 5; `lint` 5; `fast-build` 2 |
| `ui-audit.yml` | `shard` 12; `csp` 8; `merge` 5 |
| `nightly-e2e.yml` | `e2e` 14; `verdict` 3 |

A job over its limit is a hang or a regression. Raise a limit only with a measured number in the same change, updating the ceiling in `tools/ci/test-job-timeouts.mjs`. This guard reads every workflow and enforces these four workflows' job budgets and Go test timeouts of at most 10 minutes; fixtures reject missing and 45-minute job limits.

The Go shard commands use `-timeout 8m`, per test binary rather than per shard. The largest package in `go-shard-weights.json` is `internal/localci` at **189.714 seconds**, below 480 seconds. Go's own timer can print a goroutine dump before the full CI job limit; fast-gate's 8-minute total includes setup, so its job timer can fire first. Prepush already uses 10 minutes and discovers `test-*.mjs` automatically. The guard runs in fast-gate's always-run tool checks and full CI's `changes` job, including notes-only runs.

Healthy runs should take the same time. A stalled full CI job now holds a runner for at most 12 minutes instead of 30–40; UI audit shards stop at 12 instead of 45 and nightly e2e shards at 14 instead of 45. Go's hung-binary timeout drops from 25 to 8 minutes in full CI (17 minutes sooner). Actual cancellation timing, dumps and runner release must be checked on GitHub.

1. **`go-race` in shards.** `ci.yml` job `go-race` is a matrix of 7 (4 until 27 Dec 2026 and 5 until 29 Dec; both times single shards ran into the 12 minute limit, because the same package can take 60 % longer on a slower runner). The step name carries no shard count: `local-ci.yml` finds the step by its name, and on master the two files gave different counts, so the race step of a release pull request ran on the Windows host. Each shard takes its packages from `tools/ci/shard-go-packages.mjs` with `tools/ci/go-race-shard-weights.json` (seconds per package under `-race` on a 4-core runner; packages not listed count as 2). Kept as before: the `--check` guard (every package in exactly one shard, an empty shard fails), the same `-skip`, `-timeout`, the data-race grep and the baseline comparison (`baseline-go-tests.txt` + `baseline-go-race.txt`) per shard, and the JSON artifact on failure (`go-race-json-shardN`). New: a race build cache (restore always, save on develop and master pushes only, key = OS, shard, `go.sum`, week and Go version). `build` still needs `go-race`, and a matrix job is only `success` when all four shards are, so any failed, cancelled or skipped shard fails `build`.
2. **`go-tests` in 4 shards**, weights refreshed from the green develop run 46881523578 (the old file was missing `internal/localci` at 178 s). The step names in `.github/local-ci.yml` follow the rename ("of 4").
3. The self-test `node tools/ci/test-shard.mjs` now also checks that both weights files are well formed and balanced, that every `--of N` in `ci.yml` equals the size of its matrix, and that `local-ci.yml` names the shard step the workflow has.

### Fast gate (pull requests)

`fast-gate.yml` is a set of parallel jobs, like build steps that wait only on what they need. `fast-build` (the required check) needs all of them and still has `if: always()`, so a failed, cancelled or unexpectedly skipped job fails it.

4. **Jobs.** `go` = checks that always run (gofmt, vet and cross-vet in parallel, tauri sidecar build and test, mod tidy). `go-tests` = affected-package tests in 4 shards, compared with the baseline (skipped on push events only). `go-cover` = joins the shard profiles and prints the diff-cover report (report only, as before). `ci-tools` = the node self-tests and the action-pin check. `web` and `lint` as before. `tools/ci/shard-go-packages.mjs --solo-up-to 12` keeps up to 12 affected packages in one shard (the other three shards stay empty and pass). `tools/ci/test-fast-gate-jobs.mjs` guards the wiring (fast-build needs every non-advisory job, reads every result, the matrix size equals `--of`, jobs that read `HEAD^1` run the merge script).
5. **golangci-lint binary cached** in the `lint` job (same cache steps as `ci.yml` `linux-gates`). Saves the 40 to 54 s source build on a warm cache.
6. `tools/ci/fast-gate-merge-develop.sh` holds the manual-run merge logic, shared by every job that reads `HEAD^1`. `.github/local-ci.yml` step-exclusive and step-watch keys moved from job `go` to job `go-tests`.

### Fast gate sharding

Empty Go shards print zero bytes and fast-gate checks `mine.txt` with `grep -q .`, so small affected-package selections pass without invoking the test runner on an empty list.

Packet A expands the affected Go tests from two to four shards, keeps `--solo-up-to 12` and the baseline comparison per shard, and joins all four coverage profiles (empty files are valid; missing files fail the report). Linux vet and Windows cross-vet now run in parallel in the same `go` job, using the same packages, flags and cache; both are waited for and either failure fails the step. From the 19-run wall median of 350 s and heaviest shard of 319 s (p90 334 s), the planned effect is about 150 s for the heaviest shard, 45 s for vet and about three minutes typical for the gate (five minutes maximum target). These are estimates to measure on GitHub after rollout; runner setup, cache state and package balance still affect them.

### Not done, on purpose

- **`linux-gates` split (item 5, done 2026-12-02 in a follow-up).** The one 9 to 10 minute job set the length of the whole run. It is now three jobs side by side: `linux-lint` (vet, lint with the cached tool, the comparer self-test), `linux-tests` (the Linux Go tests with the baseline compare, in 4 shards that use the go-race weights) and `linux-gates`, a thin `always()` gate over both with the same result rule as `build`. The required check name `linux-gates` is unchanged. The web install, type check, tests and build are no longer repeated on Linux: the `web` job runs the same four commands. Nothing else was dropped; the Linux test compare against `docs/desktop/baseline-go-tests.txt` stays, per shard. The coverage profile artifact is now `go-linux-cover-1` to `-4`.
- **Local pipeline (unravis-ci), Packet H:** the measured whole-step lock was about 450 s per shard. The package runner now locks only the desktop call after ordinary tests; details and estimates below.

Weights only balance the load. Refresh them from a green run when a shard drifts (the per-package time is the last column of `go test` output, or the `Elapsed` of the package line in `go test -json`).

### Full CI parallel split (6 Dec 2026; awaiting GitHub measurement)

Packet B starts from 26 develop/master pushes: wall median 479 s, p90 640 s; `package` median 339 s. `package-checks` now runs vet, changed-file formatting, tidy, the release checksum self-test and screenshot-tool tests in parallel with `package`. The sole exe build, tagged root test, UPX checks, screenshot compare/regeneration, baseline/difference artifacts and subsequent docs check stay together in `package`; each job installs its screenshot dependencies. This removes the 62 s vet, 25 s checksum test and vet-cache restore from the exe path without duplicating the 105 s exe build. `powershell-syntax` is unchanged (not a required check, off the critical path). Both package jobs feed `build` with the same success/notes-only-skip rule; required check names are unchanged.

Windows weights were merged from all four saved GitHub text logs dated 5 Dec (138 packages now recorded), keeping every unobserved package. Refresh as described in the next paragraph (the first version of the tool took single logs); repeated timed `ok`/`FAIL` results use their median, cached lines are ignored, and an input with no timings fails without overwriting the file. Do not commit the logs. The 150-package Windows plan now totals about 388 weight units per shard. Linux has no recorded package timings: the original race-weight plan totals 633/633/632/633, but its measured Linux shard medians are 316/134/117/103 s. Scale each old shard's package weights by measured seconds / old load, retaining relative costs within it, including default-weight packages. The expensive first shard contains Blackbox and codemode; the revised shared Linux/race plan totals 167.3/167.4/167.6/167.6. These are balancing proxies, not measured per-package race times. Every job still plans from `go list` and retains its existing coverage/empty-shard guards. Expected wall time is about 5–6 minutes with warm caches and available runners; measure develop/master pushes, a promotion PR and manual baseline regeneration on GitHub, and recheck race balance before treating that target as achieved.

**24 Dec (BL-1320): the Windows weights are now the whole package, not one part.** `go-tests-windows (3/4)` hit its 12 minute limit in run 51476864840 while the other three took 7.6 to 10.2 minutes. The refresh tool had stored the median of a single part for packages that run in parts, for example 20 s for `internal/server`, which takes about 163 s. Refresh the Windows weights with whole runs, one `--run` for each: `node tools/ci/refresh-go-weights.mjs --weights tools/ci/go-shard-weights.json --serial 2 --run <the 4 shard logs of run A> --run <the 4 shard logs of run B>`. The tool now refuses a package in parts without `--run`, and refuses a log that was cut off. Replaying the measured seconds of the full run 51469673025 with the new split (a model, not a measured run; it assumes that running two ordinary packages at a time saves 38% of their time, as the logs show): slowest shard about 507 s of tests before, 448 s after. Set-up and compiling come on top, about 2 to 4 minutes. The limit stays 12 minutes.

## Full CI: e2e and UI audit in shards

Two workflows that ran as one long job on one runner are now split. Nothing was lowered: the same tests and screens run, the same gates judge them, nothing is skipped or quarantined, and the required checks `build` and `fast-build` are not touched. Both workflows are scheduled or path-limited, so this shortens the wait for their verdicts, not the pull-request path.

### `nightly-e2e.yml`: 8 shards and a verdict job

Nightly sets `E2E_MAX_FAILURES=6` so a broken shard stops after six failures instead of spending up to 45 minutes on repeated 60-second test timeouts. Local runs leave the limit off by default. A shard that hits the limit is always red, even if all observed failures are known; unrun tests never count as passes or as known failures now fixed.

- Job `e2e` is a matrix of 8 with `fail-fast: false`. Every shard checks the complete spec plan, builds the web files and demo, runs its assigned files and always uploads `e2e-report-shardN-of8` (14 days).
- `verdict` keeps the check name `e2e (ubuntu-24.04)` and needs every shard. It merges reports 1 through 8 with the same known-failures file and unchanged `--max-skipped 31`. Expected Linux skips remain 29 across the entire suite: file-based assignment does not duplicate them. The comparer tests exercise 31 skips passing and 32 failing across six reports.
- A missing, garbled or empty report, a run error, a shard result other than success, or a failure outside the known-failures file fails the verdict. Only a manual title filter permits individual empty reports; an entirely empty run still fails. The merged summary remains `e2e-summary`.
- `node tools/ci/shard-e2e-specs.mjs --check --of 8` plans **362 s per shard** over 108 spec files (6 shards plan 482 s). The weights in `tools/ci/e2e-shard-weights.json` are the measured seconds of run 47580629749 (6 Dec 2026, the sum of every test's duration per spec file; one worker, so a shard's sum is its test time): the older estimates put shard 5 at 477 s when it ran 586 s of tests, and shard 6 at 477 s when it ran 376 s. The heaviest file (`bb-click-matrix-status.spec.ts`, 281 s) is below the planned shard time, so no spec was split. Refresh the weights from the `e2e-report-shardN-of8` artifacts (`report/results-shardN.json`) the same way after a few runs.

### `ui-audit.yml`: OS x 6 shards, parallel CSP and a merge per system

- `shard` runs 6 shards on each of Linux and Windows, unconditionally. `run-audit.mjs --shard N/6` deals sorted screen ids round-robin; every screen runs exactly once per OS. Checker tests and the self-test stay in shard 1 of each OS.
- Each shard always uploads `ui-audit-shard-<os>-N-of6` with data, screenshots and job status. `merge` expects six reports and keeps the check name `audit (<os>)` and artifact `ui-audit-report-<os>`. Missing, failed, empty, garbled or overlapping shard reports fail the verdict.
- Strict CSP runs once per OS in a separate parallel `csp (<os>)` job. The merge needs both `shard` and `csp` and explicitly rejects any result other than success from either matrix, including cancelled or skipped jobs. Both OS legs remain required.
- E2e, screen shards and CSP restore a shared platform-specific Playwright/Chromium cache every run and save successful misses immediately after installation, using the existing pinned actions/cache restore/save. The key includes OS, architecture, the exact `@playwright/test` version and the audit lockfile hash. Both tools and browser downloads are cached; OS libraries are still installed/checked. There is no `tools/e2e/package-lock.json`: e2e uses `tools/uiaudit/package-lock.json` and its installed Playwright.
- Guards: `tools/ci/test-compare-e2e.mjs` checks counts, artifact wiring, skip aggregation, cache wiring and the CSP dependency/result rule, including mutants. `tools/ci/test-shard.mjs` enforces six-shard balance within one second. `tools/uiaudit/tests/shard.test.mjs` covers six-shard distribution and merging, plus missing, failed, empty, overlapping, duplicate and garbled reports. Existing failure cases remain.

### Expected time

Measured before this change: e2e **14 min**, four shards **720/760/806/847 s**, including 20 to 40 s installing Playwright/Chromium and 16 to 20 s building the demo. Six planned shards at 476 to 477 s plus setup and merge target **8 to 9 min wall** on a warm cache; **to be measured on GitHub**.

UI audit measured **17 min median, 29 min p90** with three shards per OS. Windows shard jobs were 832/696/645 s (audit 436 to 530 s, CSP 272 s serially in shard 2, tool/browser install 61 to 67 s, web build 22 s); Linux 682/488/479 s. Six shards plan roughly **218 to 265 s of audit work per shard**, with the **272 s CSP run in parallel**, plus setup and merging, targeting **about 7 min wall**; **to be measured on GitHub**. Screen counts balance, but per-screen runtime may vary. More runners and repeated setup increase runner minutes; queue time and cold-cache costs need measurement.

## After

### Split a big package (parts)

Add `"parts": {"api-audit-explorer/internal/blackbox": 2}` to the relevant weights JSON to split a package. The planner balances `package@K/N` units at weight `seconds/N`; a complete set assigned to one shard becomes the whole package. `--solo-up-to` keeps small affected lists whole. Unselected packages are never added by the weights.

`go-test-run.mjs --packages-file file -- <go test flags>` runs all whole packages together, then each part sequentially. On the runner, `go test -list '.*'` uses the same build tags, instrumentation and environment. Sorted Test, Example and Fuzz names are dealt round-robin; anchored, escaped `-run` expressions include each top-level name and its subtests once. Benchmark names are excluded. The original `-skip` applies only to execution, preserving the existing skip rules. A failed listing or empty part fails loudly. Coverage profiles retain one mode line and all blocks (diff-cover ORs repeated set-mode blocks).

Before adding a package, run `node tools/ci/go-test-parts.mjs --check --package <package> --of N` on each target OS; this rejects empty parts and checks every name appears once. Planner `--check` rejects missing or duplicate parts, whole-plus-part overlap and unknown units. `test-shard.mjs` includes CLI mutants and guards the matrices, local step names, runner wiring and weights selection. The parts and runner self-tests always run in fast-gate. No gate, step name, flag, timeout or baseline allowance changes.

Linux and race weights now use all four `go-timings-<kind>-shardN` artifacts from develop run **47582112415**. Linux has its own `go-linux-shard-weights.json`, also used by fast-gate; race retains unmeasured old entries. Default weight is 2 seconds; measured zeros use 0.001. Refresh with `node tools/ci/refresh-go-weights.mjs --weights <weights.json> <shard1/go-timings.json> ... <shard4/go-timings.json>` (Linux; for the race weights see 29 Dec below). Supply artifacts from **one run** together: repeated package results sum within a shard, then across shard artifacts, without encoding part names in timing data. Text logs still use the median of repeated results.

**29 Dec (BL-1659): race weights count a part 3.5 times.** A part runs alone and the other packages run side by side, so shard 5, with three parts, hit its 12 minute limit. Refresh the race weights from one or more green runs with `node tools/ci/refresh-go-weights.mjs --weights tools/ci/go-race-shard-weights.json --shards 5 --run <all five go-timings-race-shard files> [--run ...]`; the factor is kept in the file as `serial`.

For the current 150-package list, four-shard planned loads before/after are Windows **387.6/387.6/387.6/387.6 → 387.6/387.6/387.6/387.6**, Linux **633/633/632/633 → 232.4/232.4/232.3/232.4**, race **633/633/632/633 → 637.0/637.9/637.6/636.9** seconds. Before values use the previous configured weights, rather than observed wall time. Measured Linux loads were **364/148/138/276**, race **658/487/739/639**. Balanced parts target roughly **232 s Linux** and **637 s race** of package work per shard; actual test costs, repeated package setup, build/cache costs and runner queues must be measured on GitHub. A name-based split balances test counts, so equal elapsed time for the two halves remains an estimate.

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
- The nightly e2e verdict was red every night from at least 27 Nov to 5 Dec, before sharding: 14 failures outside `tools/ci/e2e-linux-known-failures.txt` (docs-more, help, import-popup, sources-ui, timeline-sources, ui-lanes, ui-layout specs; stale specs and two small product bugs, fixed in the triage PR) and 35 skips against a limit of 25. A full Linux run now expects 29 skips (10 Windows-only, 9 LIVE-only, 5 opt-in, 4 matrix cells the demo cannot produce, 1 wizard Redis fixme); the limit is 31, with room for 2 extra. The merge job now reads all six reports.

### Promote, release and verify

From a promotion pull request to a verified release took 38 to 56 min. Ideas, not done: re-run only failed jobs, run the first verify check at once instead of after a wait, reuse the package artifact in `release.yml`, poll faster.

Master pushes can reuse the same full CI workflow's green result for an identical Git tree, matching lint base and both CI file hashes. The proof must be at most seven days old, and `build` and the release manager re-verify it. See [CI tree proof](TREE-GREEN.md) for the proof format and disable switch.

**Linux weights, corrected (6 Dec).** A branch run of full CI showed that the Linux weights estimated in Packet B made `go-race` shard 2 slower (424 s against about 206 s), so `go-race-shard-weights.json` is back to its earlier values. The Windows weights (measured from four real logs) stay: `go-tests` shards 317 / 336 / 312 / 325 s against 362 / 349 / 325 / 300. `linux-tests` and `go-race` now keep their per-package seconds as artifacts (`go-timings-linux-shardN`, `go-timings-race-shardN`, `tools/ci/go-test-timings.mjs`); refresh the Linux weights from those after the next run instead of estimating.

### Local desktop lock narrowed (Packet H; awaiting local measurement)

The host Go shard steps no longer use `step-exclusive`. The existing `exclusive:` and `step-exclusive:` mechanisms and tests remain; desktop-sidecar retains its job lock and the Go steps retain their window watcher. The CLI supplies the host?s own engine command and shared lock store through an optional runner setting, exposed as `UNRAVIS_CI_EXCLUSIVE_CMD`. Docker steps do not get it. GitHub runners have no prefix: they run the same packages, flags, JSON reporting and coverage through separate ordinary and desktop calls without a lock wrapper. No job/check name or gate dependency/result rule changes.

`desktop-packages.json` lists cmd/audit-explorer (real launches and instance ownership), internal/instance (mutex and events), internal/pipesec and internal/pipesrv (real pipes), internal/locator (real pipe probes), plus conservative instance/attachment/executable-marker matches internal/setup, internal/clicore/cmdtree and internal/shelllink. Several conservative matches currently use private names or fixtures. The explicit marker rules in `test-desktop-packages.mjs` prefer serializing a possible desktop user over silently running it unlocked. Its failure names the package to add, with a reason; it also rejects nonexistent entries. The guard runs next to test-shard in fast-gate?s checks that always run.

Desktop packages cannot be split into parts. `--only-desktop` and `--skip-desktop` partition each planned shard after splitting, and `--check` validates the full plan regardless of filters. Tests include dropped-filter-package mutants, missing list entries, host/Docker environment checks, literal command argv, lock-busy exit 75, and coverage merging. Prepush step 9 uses the same runner with its previous flags and lock wait limits; step 8 stays under desk_lock. A busy lock still fails loudly and keeps the existing prepush message.

From `go-shard-weights.json`, the eight packages sum to **275.064 s**. Current full Windows shards hold **0 / 181.703 / 90.890 / 2.471 s** of additive desktop weight (total 275.064), replacing about **450 s per shard / 1,800 s total** of whole-step exclusion. This removes about **1,525 s (25.4 min)** of serialized lock demand across a full four-shard run, not necessarily 25.4 min of elapsed wall time: ordinary work can overlap, CPU capacity, helper/build overhead and job timing still matter. Fast-gate?s full Linux-weight assignment on this Windows PC has Windows desktop weights **90.890 / 0 / 16.578 / 167.596 s**; a small affected solo list holds only its selected desktop weight (at most 275.064 s). Actual local lock time and queue reduction need measurement on the owner?s PC. GitHub workflow execution and resulting wall-clock costs can only be verified on GitHub.
