# Gate speeds: measured, and the plan to make every gate fast

Owner goal (nachi, 5 Dec 2026): every test and review gate fast. **Full gate at most 15 min. Partial (per pull request) gate at most about 5 min, ideally far less.** Quality must not drop: nothing is removed unless an equal or stronger deterministic check replaces it, and that is stated here.

Packet Q3 (7 Dec): 10 of the 12 red develop pushes measured on 6–7 Dec failed in Windows `go-tests` shards after passing the Linux-only fast gate. Required `go-tests-windows` now checks the affected packages on `windows-2022` in four shards, using the Windows weights and desktop-package lock runner; like full CI, every nonzero runner exit fails the job; `--solo-up-to 12` keeps small selections together and empty shards pass. Cost: four additional Windows runner starts on non-push runs, affected tests when Go is in scope, and up to 8 minutes per shard; `fast-build` waits for them alongside Linux. It restores the Windows shard cache saved by full CI on develop/master pushes, and the local window watcher leaves locking to the desktop package runner. Wall time and runner-minute measurements will be added after the first GitHub runs.

How the numbers were made: `node tools/ci/gate-times.mjs --runs 12 --steps` (new, read-only, uses `gh api`) on 5 Dec 2026, last 11 to 12 completed runs of each workflow. Local numbers are from the `unravis-ci` store (`%LOCALAPPDATA%\Unravis\ci\store\runs`, `index.jsonl` and each run's `run.json`). Seconds are medians unless said. Re-run the tool after each change and add a row to "Before and after" at the end.

## 1. Measured (GitHub Actions, wall-clock of the whole run)

| Gate (workflow) | Runs | Median | p90 | Max | Verdict against the goal |
|---|---|---|---|---|---|
| **Fast gate** `fast-build` (pull request into develop, push to develop) | 11 | 5 m 37 s | 9 m 54 s | 12 m 13 s | Over 5 min on a typical PR, 10 min when the selection is big |
| **Full CI** `build` (develop push, master push, promotion PR, nightly) | 11 | 8 m 57 s | 10 m 08 s | 16 m 08 s | Inside 15 min (max once over, a red run) |
| **Nightly e2e** (4 shards, Linux) | 11 | 22 m 04 s | 24 m 00 s | 24 m 56 s | **Over.** After PR 690 (balanced shards) one run (47554527124): shards 12 to 14 m |
| **UI audit** (3 shards x 2 OS) | 11 | 17 m 02 s | 28 m 48 s | 29 m 55 s | **Over.** Windows shard 2 is the long pole (832 s) |
| desktop-windows (Rust shell) | 12 | 8 m 44 s | 10 m 01 s | 10 m 03 s | Inside, but only a PR gate for `desktop/**` |
| Supply chain | 12 | 2 m 00 s | 2 m 20 s | 2 m 31 s | Fine (tool installs are 106 s of it) |
| Compat upgrade | 12 | 1 m 00 s | 1 m 02 s | 2 m 08 s | Fine |
| mutants (Rust) | 12 | 1 m 28 s | 1 m 54 s | 3 m 24 s | Fine (63 s is installing the tool) |
| Release (`release.yml`, build + smoke) | 12 | 5 m 32 s | 5 m 53 s | 7 m 17 s | Inside |
| verify-release | 12 | 4 m 31 s | 5 m 22 s | 5 m 31 s | Inside |
| Nightly fuzz (15 jobs side by side) | 12 | 3 m 28 s | 3 m 52 s | 5 m 13 s | Fine |
| Promote to verified release (end to end, `docs/ci/CI-SPEED.md`) | n/a | 38 to 56 min | | | **Over**: a promotion PR runs full CI, the push to master runs it again, then release and verify |

### 1.1 Where the time goes (median seconds per job; steps over 15 s)

**Fast gate (pull request)**: `go-tests` 2 shards 194 / 179 (the affected-package tests 166 / 150 plus 16 to 20 s cache restore), `go` 172 (vet plus cross-vet 75, tauri build 22, cache 17), `lint` 103 (advisory, not in the gate), `ci-tools` 68 (47 of it "checks that always run"), `go-cover` 14, `web` 12 (153 when it runs), `fast-build` 4. The critical path is the slowest of `go-tests` and `go`, about 3 m, plus 1 to 2 min of queueing and start-up. A big selection (p90) pushes shards to 336 s.

**Full CI**: `package` 363 (exe build 105, vet 62, screenshots 28 + 24 + 20, release-script self-test 25, three cache restores 56), `go-tests` shards 383 / 370 / 344 / 327, `go-race` shards 337 / 289 / 222 / 206, `linux-tests` shards 316 / 134 / 117 / 103, `web` 247 (web tests 180), `desktop-sidecar` 216 / 212, `powershell-syntax` 184 (Remote Salt self-test 104, release-manager self-test 45), `linux-lint` 113, `changes` 24, `build` 4. Critical path = `go-tests` shard 3 (383) plus `changes` plus the gate. `package` (363) is next. The shards are unbalanced: 383 against 327, `linux-tests` shard 1 is 316 against 103 for shard 2.

**Nightly e2e (before PR 690)**: shards 1295 / 872 / 638 / 356 s. After the rebalance (run 47554527124): 720 / 760 / 806 / 847 s. Fixed cost per shard: Playwright and Chromium install 20 to 40 s (up to 402 s once), demo build 16 to 20 s.

**UI audit**: Windows shards 832 / 696 / 645 s, Linux 682 / 488 / 479. Per Windows shard: the audit 436 to 530 s, strict-CSP run 272 s (shard 2 only, Windows), tool and Chromium install 61 to 67 s, web build 22 s.

**desktop-windows**: Rust release build 182, clippy 121, tests 89, building the sidecar 72.

### 1.2 Local gates (this PC, `unravis-ci`, since 1 Dec 2026)

| Local run | n | Median | Note |
|---|---|---|---|
| fast-gate, pull request, green | 76 | 10 m 08 s | GitHub does the same in 5 m 37 s: local is **slower**, max 79 min |
| fast-gate, push to develop, green | 57 | 3 m 17 s | |
| ci.yml (full), push, green | 3 | 7 m 47 s | |
| ci.yml (full), push, **red** | 49 | 40 m 33 s | most local full runs end red; the cause is the Windows host and the Linux leg, not the code (not analysed here) |
| Jobs inside local fast-gate (green runs) | | go-tests 332 (max 3822), ci-tools **225** (GitHub 68; max 1899), go 95, web 98, lint 66 | `ci-tools` and `go-tests` are 3x to 12x slower in the worst runs: runs on one PC wait for each other (the `desktop-first-instance` lock and shared CPU), see `docs/ci/CI-SPEED.md` |

### 1.3 Gates that are not Actions jobs

| Gate | Where | Time today | What it costs |
|---|---|---|---|
| Completeness checker, mode pr | pre-push, `ci-tools`, hooks | about 0.2 s | free, deterministic |
| Completeness, mode release with `--run-tests` | Promote-Develop, Release, rc slot | not timed here (runs the named tests and the click matrix) | deterministic, serial |
| Blackbox click matrix (3 spec files) | e2e, release stage | 699 s as one file before the split, now 3 files | deterministic, in e2e |
| Build-fidelity gate (`tools/prototypes/fidelity.mjs`, PR 692, `docs/prototypes/drift/`) | before a built UI is shown | script itself seconds to a minute (two pages, 1440 and 390 wide, per state); a drift write-up plus **two fresh model reviewers per round** in the five existing drift logs | the model reviewers dominate: minutes per round, tokens, and they vary |
| Prototype pipeline (research, build, goldfish reviewer, fix) | `docs/prototypes/PIPELINE.md` | up to two reviewer rounds per prototype | model time, not scripted |
| UI audit (`tools/uiaudit`) | `ui-audit.yml`, 17 min | see above | deterministic checks plus screenshots |
| Release scripts | Promote-Develop (waits for `build`, polls every 30 s), Release.ps1 (waits for the master push run, then `release.yml`, then verify) | the waits are the whole cost | see section 2.7 |

## 2. What can be deterministic, cached, sharded or incremental (and the time after)

Ordered by saving per effort. "Equal or stronger" says what replaces anything that stops running.

### 2.1 Tree already green: reuse instead of run again (Full CI, promotion, master push)
A promotion PR runs full CI (about 9 min). The merge to master then runs the same CI on a commit with **the same tree** (same bytes), which Release.ps1 waits for (another 9 min). Same bytes, same workflow file, same tests: the second run repeats the first. A deterministic check replaces it: `tools/ci/tree-green.mjs` finds a successful `ci.yml` run, for a pull request or a push, whose commit tree equals this commit's tree, and `changes` passes that to `build`, which records the proof run in its summary. Stronger than waiting, not weaker: the proof is a named green run on identical content, never a guess, and any difference in the tree (one byte) means a normal full run. Not used for nightly, manual or schedule runs (they exist to catch drift on the same content).
After: master push after a promotion about 1 min instead of 9. Promote to verified release drops by about 8 min.

### 2.2 Balance and add shards (Full CI, e2e, UI audit)
- `go-tests` and `linux-tests` have uneven shards (383 against 327; 316 against 103). Refresh the weights from this measurement and let `shard-go-packages.mjs` size shards to a target. Expected full CI critical path 383 to about 290 s.
- `package` is one 363 s job of independent steps. Split into `package-exe` (exe build, vet, root test) and `package-docs` (screenshots, release-script self-tests): each about 180 s. Critical path then comes from the Go shards, not `package`.
- e2e: 4 shards of 12 to 14 min become 6 shards of about 8 to 9 min (the planner takes `--of`; fixed cost 40 s per shard). Cache the Playwright browser by version.
- UI audit: 6 shards per OS and the strict-CSP run in its own job: the long pole 832 s becomes about 400 s. Run Windows only when the diff touches what Windows renders differently (the audit itself, `web/`), the Linux leg stays. Replaced check: none removed; Windows stays in the weekly and in every run that touches the audit.

### 2.3 Fast gate (partial gate) to about 3 min
- `go` job: vet Linux and cross-vet Windows run one after the other (75 s): run them as two parallel jobs; reuse the vet cache (cache restore is 17 s but vet is not cached across the two). Saves about 40 s.
- `go-tests`: pick the shard count from the planned seconds (target 100 s per shard) instead of a fixed 2. Big selection 336 s becomes about 130 s.
- `ci-tools` 47 s of "checks that always run": make each tool's self-test run only when the tool changed (the impact map already knows which files each tool reads; the checks that read the whole tree, such as action pins and backlog ids, stay always-on, they are cheap). Saves about 30 s.
- `lint` stays advisory but off the critical path (it already is).
- Expected PR gate: about 3 min typical, about 4 min big.

### 2.4 Local runner (Homestretch)
Local PR gate 10 min against 5.6 on GitHub. The causes are contention (jobs of several runs share cores and the first-instance lock), not the test content. Options: narrow the lock to the desktop-app packages (recommended in `CI-SPEED.md`, a Go change), run the Linux leg once per tree (see 2.1: the same tree-green result applies locally), and cap concurrent runs to the number of free cores. To be built after 2.1 to 2.3.

### 2.5 Fidelity gate and screenshot verdicts
- Everything the model reviewers look at that a script can see goes first: DOM inventory diff, pixel diff per state at both widths, text content diff, contract rules. The script already writes FAIL, WARN and side-by-side images. Add a cache: a state whose built and prototype inputs (file hashes, data fixture, viewport) are unchanged since the last accepted run reuses its recorded verdict and diff; only changed states are re-shot and re-judged.
- A model reviewer runs only for states that the script marks WARN or changed, on those images alone, not on the whole screen set. This is proposed together with the factory thread (PR 692 owns the gate; no duplicate here).
- Replaced check: the model's "does it look like the prototype" on an unchanged state is replaced by an equal-or-stronger pixel and DOM identity check against the accepted capture.

### 2.6 Completeness and release checks
`check.mjs --mode release --run-tests` runs the named tests serially. Cache the result by the content hash of the tests' inputs, and run them in parallel. Not started; second wave.

### 2.7 Release and verify (38 to 56 min end to end)
Promotion waits for `build` by polling every 30 s; Release.ps1 waits again for the master push run; `release.yml` rebuilds the package that `ci.yml` already built (176 s); verify-release `recorder` takes 268 s. With 2.1 the second CI is skipped. Further: reuse the `package` artifact in `release.yml` when the tree is the same (needs signing review: security change, Opus), start verify checks as soon as the feed is up. Second wave.

### 2.8 Not worth touching
Supply chain (2 min), compat-upgrade (1 min), mutants (1.5 min), fuzz (3.5 min, side by side): already under the goal. Tool installs (cargo-deny 106 s, osv 65 s, mutants 63 s) could be cached; low value.

## 3. Order of work

1. Tool `gate-times.mjs` and this document (done).
2. Tree-green reuse (2.1): biggest single saving, deterministic, small.
3. Full CI shard balance and `package` split (2.2), fast-gate parallelism and shard sizing (2.3).
4. e2e to 6 shards, UI audit to 6 shards (2.2).
5. Fidelity cache (2.5) with the factory thread, local runner lock (2.4), completeness cache (2.6).
6. After every step: re-run `gate-times.mjs`, add the row below.

## 4. Before and after

| Measure | Before (5 Dec 2026) | After | Run |
|---|---|---|---|
| Fast gate, PR with a small selection (wall) | 350 s median | 121 s (#694's own run) | #694 |
| Fast gate, PR with a big selection (wall) | 350 s median | about 350 s: shards 118 / 218 / 75 / 321 s; `internal/blackbox` sets the floor | #695 |
| Full CI `package` job | 339 s | 228 s (`package-checks` 218 s runs beside it) | #695 |
| Full CI Windows `go-tests` shards | 300 to 362 s | 307 to 436 s: noise about 25 %, no proven change | #695 |
| Nightly e2e (wall, PR run) | 22 min median (5 shards) | 12 min 06 s: 6 shards of 466 to 694 s plus a 26 s verdict job | #698, run 47580629749 |
| UI audit (wall) | 17 min median, p90 29 min (3 shards) | about 12 min 17 s: 6 shards of 247 to 471 s, CSP in its own job (423 s). **The audit is red on develop too (section 5), so this is the time to a failed verdict, not a green one.** | #698, run 47580629793 |
| Linux test shards (full CI, longest of 4) | 364 s (loads 364 / 276 / 148 / 138) | 240 s (229 / 240 / 152 / 125): `internal/blackbox` in two parts, weights from measured seconds | #701, develop run 47586880877 |
| Fast gate, PR with a big selection (wall) | about 350 s | 4 min 38 s (shards 235 / 251 / 152 / 159 s) | #701 |
| Full CI push (wall) | 479 s median | 466 s: Windows `go-tests` 320 to 410 s and `package` 318 s are now the floor | develop run 47586880877 |
| UI audit (wall, both systems, green) | 17 min median, red since 26 Nov | 10 min 21 s, green | #702, run 47587120172 |
| Tree-green reuse (promotion, master push) | 38 to 56 min promote-to-verified | not measured: #699 is an unmerged draft | #699 |

## 5. Progress and findings (6 Dec 2026)

Landed on develop: #694 (fast gate: 4 `go-tests` shards, Linux and Windows vet side by side), #695 (full CI: `package` split into `package` and `package-checks`, Windows shard weights refreshed from four real logs, per-package seconds kept as artifacts), #696 (a CRLF bug in `test-shard.mjs` that #694 exposed: develop CI went red on the Windows runners until it was fixed). #698 (e2e and UI audit on 6 shards each, the strict-CSP run as its own job, a Playwright browser cache that restores always and saves on a miss). Open: the tree-green reuse (#699, draft, unmerged until nachi confirms; Opus-reviewed twice, a HIGH hole found and closed).

What the numbers say, stated plainly:
- **Fast gate.** #694's own run took 2 m 01 s (small selection; before: 5 m 50 s median on PRs). #695's run (a big selection) took about 5 m 50 s: shards 1m58 / 3m38 / 1m15 / **5m21**. One package, `internal/blackbox` (125 s on Windows, about 300 s on Linux, 1,310 tests, many that wait 1 to 2 s), sets the floor of every Linux shard it lands in. Four shards cannot go below that package. This is the next real lever: run `internal/blackbox` as two `-run` halves, or find why its tests wait (the 20 slowest are 1 to 8 s each, `TestHostBusyKeepsCadenceAndSlowResults` 8.2 s).
- **Full CI.** The first full run with #695 (22:25 UTC) was green, wall-clock 21 m 32 s: 4 m 30 s waiting for the previous develop run (the push group queues, it never cancels), then 17 min from the first job to the verdict, in which the Windows jobs started between 22:31 and 22:39 although `changes` ended at 22:29:37. A full run starts 10 Windows jobs (4 `go-tests`, `package`, `package-checks`, `web`, 2 `desktop-sidecar`, `powershell-syntax`) and the repository's runner capacity is limited, so a branch dispatch, pull request gates and a develop run in the same minutes wait for each other. Job times in that run: `go-tests` 436 / 430 / 351 / 307 s (run-to-run noise is about 25 %: the same shards were 300 to 362 s before), `package` 228 s (was 339), `package-checks` 218 s, `go-race` 333 / 294 / 285 / 219. **Conclusion: job-level time is down (`package` 339 to 228 s), but wall-clock on GitHub is now bounded by Windows runner availability, and one run cannot separate a gain from noise.** Re-measure with `gate-times.mjs` after several quiet runs.
- **Lesson on Linux weights.** An estimated Linux weight file made `go-race` shard 2 slower (424 s against 206 s) and was reverted. Weights now come from measured numbers only: `go-timings-linux-shardN` and `go-timings-race-shardN` artifacts hold each shard's per-package seconds; refresh with `tools/ci/refresh-go-weights.mjs` once a few runs exist.
- **Local runner.** Pre-push and the local `unravis-ci` agent share the `desktop-first-instance` lock. In this work the lock was held by the agent for 10 to 25 minutes at a time (it was running local gates for the same pull requests), so `prepush.sh` waited up to 20 minutes and twice gave up. Narrowing that lock to the desktop-app packages (section 2.4) is worth more than any GitHub change for the owner's own wait.
- **e2e and UI audit (#698).** e2e on 6 shards: 12 min 06 s wall against a 22 min median; shard 5/6 (694 s against a planned 477 s) sets the wall time, so the e2e weights need one refresh from this run. UI audit on 6 shards: about 12 min wall. Its verdict is **red, and was red before this change**: the untouched 3-shard workflow on develop's base (run 47577060641) fails the same way (Checker tests, Strict-CSP run and Run the audit all fail; 150 to 180 new warnings and 8 to 20 newly unreachable screens per shard). The last green run was 25 Nov; every run since 26 Nov is red, including the 30 Nov develop schedule run. The strict-CSP run cannot reach three screens (`p9-wizard-4`, `x-blackbox-sql-collect`, `x-blackbox-sql-text`: the combobox "What to collect" is not found), so a UI change after 25 Nov moved those controls and the audit scripts and baseline were never updated. The audit is not a required check, so nothing blocked and nobody was told. **Needs an owner: fix the three screen scripts and re-baseline `tools/uiaudit/baseline.json`.** Until then the audit gates nothing.
- **Event split.** `gate-times.mjs` now reports one block per event kind; the combined medians in section 1 mix pull requests (fast gate 350 s) and pushes (197 s), CI pushes (479 s) and nightly (550 s).

Not done yet and why: tree-green (waits for the owner), the fidelity cache and the completeness cache (second wave, with the factory thread), `internal/blackbox` split, narrowing the local lock, Linux weights from measured artifacts (needs a few green runs).

### Round 2 (6 Dec 2026): what landed and what is left

Landed: #701 (`internal/blackbox` split into two `-run` halves, Linux weights from measured seconds), #702 (UI audit green again on both OSes after four independent causes were fixed, none baselined), #703 (e2e on 8 shards with weights from measured seconds: 12 min 06 s to 8 min 36 s wall, shards 6 to 8.5 min), #704 (local lock narrowed: only the 8 packages in `tools/ci/desktop-packages.json` take `desktop-first-instance`; estimated lock time per full Windows shard 0 / 182 / 91 / 2 s against about 450 s of whole-step exclusion each; the list is guarded by `test-desktop-packages.mjs`, which scans every `_test.go`).

Findings: two e2e tests failed once on the first 8-shard run and passed on retry (`bb-charts.spec.ts` "visible width uses binary M4": a Chromium `Network.getResponseBody` "No data found" error; `ui-layout.spec.ts` UIFIX-13a, a pixel-equality check). A re-run of only the failed shard jobs cannot make the verdict job green, because the verdict merges the artifacts of the run it reads; a fresh run (empty commit) was green, so they are flakes, not an effect of shard order. They are not quarantined.

Full CI wall after #701: 466 s on develop. The floor is now Windows `go-tests` (320 to 410 s) and `package` (318 s). Left: refresh the Windows and race weights from `go-timings-*` artifacts, the fidelity and completeness caches (factory thread, #692 owns the fidelity gate), release and verify, tree-green (#699, draft, waits for nachi). A real local measurement of #704 needs a few runs of the local agent.

### Tree-green reuse (#699, merged 6 Dec 2026 with nachi's go)

Merged after three independent Opus reviews. The third found that a PR proof could never be accepted: GitHub empties a run's `pull_requests` once the PR merges, and reuse happens after the merge (0 of 60 live `ci.yml` pull-request runs had it filled; the self-test fixtures had hidden that). Fix: the check reads the PR named by the proof's `refs/pull/N/merge` through `GET /pulls/N` (merged, base `master`, same repository on both sides, head branch and SHA equal to the run's), in Node and in `ReleaseLib.ps1`; PRs at the same head that are not N are never read, so nobody can block reuse by opening one. The kill switch now fails safe (any value other than empty or `false` disables reuse). The owner rule says only that the owner fired the event, not who wrote the commits; the repository owner's own login could still forge a proof.

**Before and after: not measured yet.** The first reuse needs a real promotion PR followed by its master push, and `pull-requests: read` for `GITHUB_TOKEN` is untested in Actions (if it is not enough, the lookup fails closed and a full run happens). Expected after: the master push after a promotion about 1 min instead of 9, promote to verified release about 8 min shorter. Record the real numbers here after the next promotion: run ids, the `changes` job's reuse line, wall time of the master push.

## 6. Why the cuts did not hold (7 Dec 2026)

nachi, 7 Dec: "full CI should be max 15 min". The reports that day: the rc.81 promotion full CI over 53 min, a `linux-tests` job at 1 h 05, PR 714's fast gate at 16 to 20 min and failing twice at the Parity step, PR 748's fast gate at 28 min, queue waits of 10 to 34 min. This section measures where the time went. All numbers are from GitHub run data (the last 100 runs of each workflow, 3 to 7 Dec) and from the local runner's own status lines (`local/*` on the PR head commits).

### 6.1 Two different pipelines, two different problems

| Pipeline | What the data says |
|---|---|
| GitHub Actions (the required checks) | Healthy when nothing breaks. Fast gate: median 238 s, p90 432 s, max 543 s (100 runs). Full CI: median 516 s, p90 930 s, max 1798 s (100 runs); queue wait median 3 s, p90 272 s, max 892 s (run 47698914962). The long ones are failures, reruns and one e2e runaway, not the happy path. |
| Local runner `unravis-ci` (the `local/*` statuses on a PR, what the Homestretch screen shows) | Slow by construction. It runs 2 requests at once and 2 jobs at once inside a request (`DefaultAgentSlots = 2`, `--job-slots` default 2) on a 32-core PC at 34 to 40 percent CPU. PR 750's local full CI (21 jobs, run `20261207-091346-pr750-ci`) was still at job 16 of 21 after 58 min. PR 714's local fast gate (10 jobs) took 16 min per run. |

PR 750 itself: GitHub `build` attempt 1 failed at 09:31 (go-tests 4/4, 444 s, run 47787792086), attempt 2 ran 09:34 to 09:39 and passed; the merge was at 10:15. The 53 min on the screen was the local full CI, which the merge does not wait for (required checks on master are `build`, `linux-gates`, `powershell-syntax`, all GitHub jobs).

Local runner job and step `timeout-minutes` limits are scaled 4x with a 45 minute floor (30 until 23 Dec 2026, when the tool tests reached it 10 times on a busy PC) to allow for shared-PC contention; unset limits remain 360 minutes, and timeout failures report the effective limit and workflow source.

The local runner now also scales Go test's `-timeout` through `go-test-run.mjs` when `LOCAL_CI_RUNNER=true` (4x, minimum 30 minutes, rounded up to whole minutes: `8m` becomes `32m`, GitHub stays at `8m`), after nachi's PC's local run `20261207-154957-pr767-fast-gate` on 7 Dec 2026 failed `go-tests-windows (3/4)` and `(4/4)` with `panic: test timed out after 8m0s` in `internal/server` and `internal/setup` (108 s and 91 s on GitHub's dedicated Windows runner) despite #764's scaled job deadlines.

### 6.2 Causes, each with the evidence

1. **A broken e2e shard ran 45 min.** `nightly-e2e.yml` shard 7/8 spent 44 min in the e2e step on the promotion PR (run 47787792100): 143 of 149 tests ran, 51 failed, most as the 60 s test timeout each (`ui-tour.spec.ts` at 390 px, `sec.spec.ts`, `docs-more.spec.ts`, `blackbox-status-other-server.spec.ts`). The same on runs 47768652968, 47762884374, 47715620169, 47698139869, 47688259841, 47677414564 (shard 7 at 2200 to 2650 s; healthy shards are 353 to 520 s). The job limit was 45 min, there was no `maxFailures`.
2. **A hung Go test held a Windows runner for 25 min.** Run 47697355831, job go-tests (2/4): `TestKillDuringWriteReopens` (cmd/audit-explorer) blocked in a channel receive for 23 min until the `go test -timeout 25m` alarm; the shard took 1708 s instead of 400.
3. **Job limits are 30 to 45 min for jobs that take 2 to 9 min.** Measured maximum per job (successful, 100 runs): go-tests 539 s, package 464 s, go-race 438 s, linux-tests 357 s, web 282 s; fast gate go-tests 360 s, everything else under 215 s. Limits today: go-tests 40, package 40, package-checks 40, linux-tests 30, go-race 30, web 30, fast-gate jobs 15, e2e 45, ui-audit 45. Nothing stops a hang or a runaway before that.
4. **Red develop and reruns.** 30 of the 100 full CI runs failed. Seven consecutive develop pushes (47691476112 to 47704051228) failed with about 150 failing tests in `internal/ops/auditlog`, `internal/blackbox` and `internal/clicore/cmdtree` on the Windows shards: a real regression that the pull request gate's affected-package selection did not catch before it reached develop. The reruns that followed (47709845588, attempt 2, 1016 s; 47787792086, attempt 2) double the wall time.
5. **The Parity failure is found at the end of a 16 min local run.** PR 714's local fast gate failed twice at `ci-tools` step 7 (Parity, "the pull request has no ## Parity section", run dirs `20261207-084028-pr714-fast-gate` and `20261207-090118-pr714-fast-gate`). The step is quick and deterministic (`tools/ci/check-parity-answer.mjs`), but the local runner kept running the other nine jobs for 8 more minutes after it failed, and it used the pull request body from the time the run was queued; the body had been fixed since (the same check passes on the current body and merge ref).
6. **Queue waits.** On GitHub: p90 272 s, max 892 s when a dispatch, pull request gates and a develop run overlap. Locally: PR 714 queued 14 min and PR 748 11 min behind the 60 min promotion run.
7. **New tests and weights.** The `internal/blackbox` split (#701) and the e2e weights (#703) hold: no shard is near its plan except where a failure inflates it. They are not the cause.

### 6.3 Fixes (this change set, each through the delegate skill)

| # | Fix | Replaces / guards |
|---|---|---|
| N1 | e2e `maxFailures` (6) in CI; a stopped shard is red with "stopped after N failures: X of Y tests did not run"; unrun known failures are never "fixed" | the 45 min runaway; stronger than before (an unrun test is never a pass) |
| N2 | `timeout-minutes` at 1.5x the measured maximum on every job of ci, fast-gate, ui-audit and nightly-e2e (full CI jobs at most 12 min, fast gate jobs at most 8, e2e shard 14); `go test -timeout 25m` to 8m; `tools/ci/test-job-timeouts.mjs` fails a missing or too large limit | hangs now fail at the limit with a message instead of after 25 to 45 min |
| N3 | local runner: `fail-fast` for `ci-tools` (a failed quick check stops the rest of the run and names the failing step line), fresh pull request body at run start, `--job-slots` 4, PR-body steps first in `ci-tools` | the 16 min Parity run, the stale body, the 60 min local full CI |
| N4 | `TestKillDuringWriteReopens`: every blocking wait gets a deadline and a message | the 23 min hang |
| N5 | fast gate: a Linux shard that gets no packages passes instead of failing with `go-test-run: empty package list` (a regression from #701, run 47804202659) | any small pull request failing `fast-build` in 20 s |
| N6 | `tools/ci/check-script-syntax.mjs`: parses every script under `tools/e2e`, `tools/uiaudit` and `tools/screens` in seconds in the `web` job of `ci.yml` and `fast-gate.yml`; mutant self-test and wiring test keep it from being removed | `blackbox.spec.ts` had a syntax error and a duplicated tail since commit be06700e (5 Dec): Playwright could not load the file, nightly-e2e shard 1 failed on every run (run 47804202726) and nothing before the 14 min shard looked at it. Repaired in the same change (1282 tests in 115 files load) |

The by-hand nightly e2e run has a `max_failures` input (default `6`); `0` runs every test for full triage with a 60 min per-shard timeout (other runs keep 14 min).

### 6.4 Before and after (GitHub Actions, run ids)

| Gate | Before (3 to 7 Dec) | After (7 Dec, after the merges above) |
|---|---|---|
| Fast gate (`fast-build` on a pull request) | median 238 s, p90 432 s, max 543 s over 100 runs; one failure mode (empty shard) from 5 Dec | 102 to 238 s on pushes (47809017689, 47808226508, 47807155788, 47806518712, 47804289710); 132 to 515 s on pull requests (47806118610, 47806550669, 47808278504, 47806665043); the only red run (47804202659) is the empty-shard regression, fixed by N5 |
| Full CI (`ci.yml`, GitHub) | median 516 s, p90 930 s, max 1798 s over 100 runs; 30 of 100 red | develop pushes 599 to 735 s wall (47808225644, 47806518605, 47804289661; 47809017641 had 321 s of queue); master push 504 s (47798315650); all green. Under the 15 min bar, but not faster than the old median: the saving is in the tail (no hung test, no rerun), not the happy path |
| Nightly e2e (8 shards) | run 2677 to 2777 s: shard 7 at 2200 to 2650 s (47801226176, 47787792100, 47768652968) | pull request 756 run 47812031614: 13 min wall (shards 3 to 13 min, shard 7 3 min); a shard now stops after 6 failures and says how many tests did not run |
| Hung Go test | 23 min on one Windows runner (47697355831) | every wait in `TestKillDuringWriteReopens` has a 30 s deadline; `go test -timeout 8m`; job limit 12 min |
| Local fast gate (Homestretch) | 16 min per run, failure at step 7 after 8 more minutes (PR 714) | fail-fast stops the run at the failing `ci-tools` step; the body is read fresh at run start; 4 job slots. Not yet measured on a quiet runner (see 6.5) |

### 6.5 What is still open (measured, not fixed)

1. **Nightly e2e is red for real, not for speed.** Run 47812031614: 205 of 1282 tests fail or did not run, across `ui-tour`, `tracing-screen`, `ui-lanes`, `keeper-update`, `wizard-guards`, `exports`, `bb-fidelity` and others (known list: empty). Shards 5, 6 and 7 stop at 6 failures. The verdict job is therefore red on every pull request. It is not a required check, so merges are not blocked, but the red hides new failures. Needs an owner decision (fix the specs or record a known-failures list), not a speed change.
2. **Shard 6 is the long pole**: 12 min 49 s of a 14 min limit while shard 7 runs 3 min (and 51 failures inflate shard 7 history). Weights should be refreshed once the e2e failures in item 1 are settled; refreshing them now would balance around failing tests.
3. **Local full CI on the PC is still long.** The rc.81 master push run (`20261207-102704-push-master-ci`) had run 92 min at 15:59 local, with go-race, linux-tests and the sidecar jobs finishing between 14:30 and 15:57, and nine runs queued behind it. It started before the 4-slot default was deployed, and it does not block merges (required checks are the GitHub jobs). Re-measure on a quiet runner after the promotion ends.
4. **UI audit and csp shards fail on develop pull requests** (run 47802569684 and others). Not required; not investigated here.
5. **The fast gate's affected-package selection missed the `internal/ops/auditlog` regression** (seven red develop pushes 47691476112 to 47704051228). Full CI caught it on develop; a check that the selection includes reverse dependencies would close it.
6. **Unmeasured**: the first real promotion after the tree-green reuse (#699), and whether the `pull-requests: read` token in Actions can read `GET /pulls/N` (it fails closed if not).


Not changed on purpose: no check was removed, skipped or quarantined; required check names are unchanged. Concurrency: a pull request run is cancelled by its own next push on `ci.yml`, `fast-gate.yml`, `ui-audit.yml` and `nightly-e2e.yml`; a push to master is never cancelled (the release manager pins its commit). A push to develop is queued, not cancelled (BL-719, so red results are not hidden); that queue is where GitHub-side waits of 5 to 15 min come from when several threads merge minutes apart. I left it: cancelling would hide red develop runs.

### 6.6 Result of the follow-up (7 Dec 2026, evening)

What was done about the open items of 6.5, with the run that shows it.

| Item | Result | Evidence |
|---|---|---|
| 1. Nightly e2e red | **Triaged and fixed, not listed.** The 205 were 87 real failures (35 in shards 1 to 6 and 8, 52 in shard 7; the rest never ran because of the stop after 6 failures). 84 were spec drift after the status modal rebuild (be06700e) and were repaired in 13 specs (#768); 3 were one **product bug** (the first-visit Connect step stopped starting when the status pop-up opens: commit c90f82e0 deleted `maybeStartConnect`; restored in #769, UIT-CTOUR-01 to 07 pass). Then BBST-8 (spec drift) and WIZG-08 (my own edit had changed the contract; now accepts the two messages the app gives, see below) in #772. The known-failures list is still empty. | run 47867435095 after #768 and #769: 1282 tests, 3 unexpected failures; run 47872038554 after #772: 1 unexpected failure (STORY-05, see below) |
| 2. Weights | Refreshed from the run above: planned shards are 334 to 335 s each (the old weights planned 366 s each and measured 283 to 379 s of test time per shard). Shard job time 6 min 36 s to 8 min 05 s; whole workflow 9 min 00 s from dispatch to verdict, against 44 min for shard 7 and a 22 min median before. | run 47867435095 (shards 4/8 6:36, 2/8 6:52, 5/8 7:12, 7/8 7:33, 8/8 7:36, 3/8 7:40, 6/8 8:03, 1/8 8:05) |
| 3. UI audit and csp shards | UI audit screens repaired for the rebuilt status modal (#765, all shards green). One csp flake seen once (`tooltips.spec.ts:60`, passed on rerun, PR 765), not seen again. **Fast-gate selection:** it already adds every package that imports a changed one, directly or not (`fast-scope.mjs`), so the `internal/ops/auditlog` miss was not a selection gap: 10 of the 12 red develop pushes failed in the Windows `go-tests` shards after the Linux-only fast gate passed. The fix is the Windows leg (below). | #759 (N-items), Q3 packet, `go-tests-windows` in `fast-gate.yml` |
| Windows leg of the fast gate | `go-tests-windows` (4 shards, windows-2022, `-p 2 -count=1 -timeout 8m`, same judging as `ci.yml`) is part of `fast-build`. Job time 61 to 80 s on a small change (PR 769), 5 to 7.5 min when the heavy packages (`internal/server`, `localci`, `casestore/sqlite`) are affected. Fast gate wall for PR 769: 4 min 25 s (web 2 min 43 s was the longest job). | run 47866401815 |
| Local runner | Two limits copied from GitHub were too tight for a shared PC. #764: the job deadline is `max(4 x timeout-minutes, 30 min)` and a timeout names itself in `failure_reason`. #770: `go test -timeout 8m` is scaled the same way on the local runner only (GitHub keeps 8m), after local run `20261207-154957-pr767-fast-gate` failed with `panic: test timed out after 8m0s` in `internal/server` and `internal/setup` (108 s and 91 s on GitHub). **Not yet measured on a quiet runner:** the local queue was never empty during this work (one full CI running since 15:12 local, two queued). | #764, #770 |
| 4. First promotion after #699 | **Still unmeasured.** The rc.81 master push logged "no recent matching full CI proof" because the green PR 750 run was attempt 2, and a proof is only written on `run_attempt == 1`. The next promotion needs a clean first attempt on the PR. The `pull-requests: read` token behaviour is not yet seen either. | rc.81 master push, run id in 6.4 |

Findings that are not CI but came out of the e2e work (for the product owner, none hidden):

- **"Press Connect" copy.** The Connect step says "Press Connect", but in the rebuilt status modal the button is "Save and check". The ring is on the right button; the words are the owner's decision.
- **Two messages for an erased case (WIZG-08).** When a case is erased elsewhere, the case home ("This case could not be found. It may have been erased.") and the Add data hub ("This case is not on this computer any more. It was erased somewhere else, so nothing can be added.") both answer; which stays on screen depends on which read returns first. The test accepts exactly those two and still checks that no source is posted.
- **STORY-05 layout shift.** The story panel was 1002 px wide before the person came back and 990 px after, with the right edge in the same place. The first explanation here (a late scrollbar gutter) was wrong: measured frame by frame, the browser drew the two-column layout with the 20 px gap of the one-column layout, then corrected it to 32 px. Fixed in the page on 24 December (BL-1317); the test is not weakened.

Packet T2 (7 Dec 2026): the ci-tools self-tests keep every case, assertion and output line. Temporary per-case profiling on this Windows worktree found about 82.13 s of serial promotion cases (including the known locked-folder cleanup failure), led by the offline npm promotion (7.46 s), clone config matrix (5.06 s) and repeated real Git/build processes (typically 2–4 s per integration case); the detached helpers do not impose their 60 s lifetime on the test. Four independent workers with private temp directories and copies of pristine clones now run the same 45 cases; directly killing the childless helpers fixes the observed sandbox taskkill/EBUSY cleanup failure. Original origin/develop baseline: promotion stopped at that failure after 42.53 s, impact passed in 21.81 s; three successful final runs: promotion 28.11 / 23.00 / 24.02 s, impact 6.97 / 6.66 / 6.64 s (115 specs, 39 checked commits; shared Windows host, warmed cache). Impact profiling measured context 3.18 s, dependency listings 4.29 s, sampled diffs/assertions 1.61 s and repeated buildability listings 2.90 s: one batched diff-tree replaces 40 Git spawns, and the existing two OS dependency listings also supply identical ordinary-package file counts, reducing six Go listings to four. Batched diffs matched the original reads for 400 commits, and reused file-count rows matched all 162 packages on each OS. Production code, real offline npm coverage, Linux/Windows dependency checks and all security/cleanup assertions remain; no check was removed. Ubuntu timing has not been measured here; its code path has the same serial Git/npm work and four additional shell-wrapper cases that Windows skips.
### 6.7 `ci-tools` runs its 53 self-tests in parallel (7 Dec 2026, evening)

The step "Checks that always run" ran 53 `node` commands one after another: 83 s on GitHub, 458 s on nachi's PC on a quiet moment, 1628 s loaded. It is now `node tools/ci/run-tool-tests.mjs`, which runs the same commands (list: `tools/ci/tool-tests.txt`, same order) with 4 workers, prints each command's output as one block, runs every command even when one fails, and exits 1 if any failed. Local measure on a busy PC: 296 s sequential, 112 to 115 s in parallel (two passes, 54 of 54 ok); the longest single command, `test-promote-dist.mjs` at 113 s, is now the floor. A test proves each line of the list runs once, a failure fails the run, and a missing script fails it.

**Result on GitHub (ubuntu).** The "Checks that always run" step took 92 to 106 s before (runs 47893918210, 47891567630) and 50 s and 67 s after (PR runs 47896076510 and 47904718095). Promote-dist went 113 s to 61 to 71 s and impact 38 s to 20 s locally on a busy PC (three runs). The hooks timing test (`test-hooks.mjs`, "no-op path median under 500 ms") is listed `serial` in `tools/ci/tool-tests.txt` so the other tests do not skew it. On nachi's PC it fails under 99% CPU load even when run alone (median 538 to 671 ms); it passes on GitHub. That is a load-sensitive assertion, not a regression, and it is not weakened.

### 6.8 Re-measure for the 15 min full CI and 5 min per-PR targets (7 Dec 2026, evening)

**GitHub.** Fast gate PR runs: 2.1 to 3.2 min on small changes, up to 5.9 min when the Windows shard 1 is heavy (4 m 47 s). Full CI on a develop push: 6.8 to 10.4 min of run time plus up to 7.6 min waiting. The wait is run-level: the `ci` workflow's concurrency group serialises develop pushes and never cancels (BL-719), so a push that lands while the previous full CI runs waits for it. Per-job queue time is small (2 to 55 s). Peak use was 19 of 20 concurrent job slots with about 74 job-minutes per full CI. No job can be dropped without weakening a check (`go-race` contains `linux-tests`, but removing it would lose the non-race run's separate reporting); the only cost-free cut found is merging the `linux-tests` shards 4 to 2, worth about 2 job-minutes, which does not change the wall time, so it was not done. Fix for the wait: do not land two develop pushes within one full-CI window (one promotion PR at a time), not a job cut.

**Local Homestretch runner.** One full CI on 4 job slots: 45.8 min. The best local fast gate was 8.2 min, bound by `ci-tools` (458 s); loaded it was 1628 s. With the parallel runner and the faster two tests `ci-tools` is about 110 s locally under load, so the local fast gate is now bound by the Windows go-test shards (13 to 26 min each locally against 4 to 5 min on GitHub, because three other threads' gates and e2e runs keep the CPU at about 99%). What blocks 15 min full CI and 5 min per PR locally: (1) 4 job slots for a 22-job workflow; (2) the PC is never quiet, the queue never drained (1 running and 5 queued at every check); (3) Windows jobs run 3 to 5 times slower than the GitHub Windows runners under that load; (4) the `desktop-first-instance` lock serialises the jobs that start the desktop build. The local runner cannot meet the SLA while other threads share it; GitHub meets the per-PR target and the full-CI run time (the wait for the previous run is the open part).

**Build-fidelity gate on the code of #769** (`tools/prototypes/fidelity-gate.mjs`, screen `blackbox-status`): 10056 of 10056 checks passed, about 50 minutes wall including the concurrent load. The 52 contact sheets were not reviewed by a person, so no attestation was written; #769 and #782 used the `Fidelity-Waiver` line. The Connect tour is not exercised by any gate state.

### 6.9 First master pushes after the tree-reuse change (9 Dec 2026)

Two master pushes (CI runs 48262530048 at 08:37 UTC and 48271819234 at 09:32 UTC) both found a green CI tree proof in the `changes` job ("CI tree proof: reuse true", proof runs 48260736198 and 48265477036), so the heavy jobs were skipped and only `changes`, `linux-gates` and `build` ran. Work time was 75 s and about 47 s. The second run took 242 s end to end because GitHub left it waiting: 59 s before `changes` started, 120 s between `changes` and `linux-gates`, 16 s before `build`. That wait is runner pick-up, not our jobs. The `desktop-windows` workflow (9.4 and 5.9 min) is separate and is not part of the CI run time.

The `Supply chain` workflow failed on both pushes in `cargo-deny` (`advisories FAILED`): `desktop/Cargo.lock` held four yanked crates (serde, serde_core, serde_derive 1.0.229 and pin-project-lite 0.2.18). That was ours; the lockfile is updated to serde 1.0.230 and pin-project-lite 0.2.19, no deny rule changed. Yanked crates will recur whenever upstream yanks a pinned version; the failure is the intended signal.

## 7. Runner slots (26 Dec 2026, BL-1370)

Measured over the runs from 08:30 UTC on 26 December: the pull request jobs of the fast gate waited 78 s on average (83 of 238 waited over a
minute), with 20 jobs running, the account's limit. Half of the slots held while they waited belonged to `ci.yml`'s push-to-develop run,
which is not a merge check. Changed, with no check removed:

- A push to develop runs `go-tests`, `go-race` and `linux-tests` two shards at a time (`max-parallel`). Master, the promotion pull request and the
  nightly run keep four. The cost: that develop run finishes later, and more often the pending one is replaced by a newer merge.
- A new push to a pull request cancels the older `blackbox-reliability` run.
- The Windows shard weights are refreshed (modelled slowest shard of a 101-package run: 579 s of package time to 535 s), and
  `internal/blackbox` runs in five parts instead of three, so no shard holds a third of its test names.

**15 minutes (27 Dec 2026).** The owner approved 15 minutes for the fast gate's Windows shards (decision D5, Owner-Cite:
cmsg_01VVUHoHEyyvssnDwyqE3iAcSYYSGWvrGHYzCB9yTJPg7H) with work on the slowness. Before: shards of a run of every package took 539, 660, 715
and 474 s.

**Scratch files on the runner's `D:` drive: much faster, not yet usable** (run 52028627298). With `TMP`/`TEMP` under `RUNNER_TEMP` the shards took
361, 431, 455 and 500 s (`clicore/cmdtree` 25 s in one shard, against 55 to 165 s before), but tests failed that pass on `C:`:
`TestSQLDataFolderRealLockOrUnchangedRefusal` (`NETWORK SERVICE` owns `D:\`, so the product rightly warns),
`TestRedisRefusedPasswordIsNotRetriedUntilTheFileChanges` and `TestBL1040MongoCollectorUsesAndClearsPin` (two saves land in one file-time tick),
and `TestOwnKeyArchiveRefusesATypedPassphrase` (its temp folder could not be removed). Fix those four first, then move the scratch files (BL-1370).

**The four tests fixed (27 Dec 2026).** The scratch step is back, with `D:\` handed to the administrators on the throwaway runner. The two save
tests give each save its own file time, and the own-key archive test waits for its last job. Also: a code download that stalls (265 s against a
median of 7 s, 3 of 209 checkouts) is given up by git after 45 s and fetched again.
