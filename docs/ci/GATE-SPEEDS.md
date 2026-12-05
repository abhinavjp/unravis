# Gate speeds: measured, and the plan to make every gate fast

Owner goal (nachi, 5 Dec 2026): every test and review gate fast. **Full gate at most 15 min. Partial (per pull request) gate at most about 5 min, ideally far less.** Quality must not drop: nothing is removed unless an equal or stronger deterministic check replaces it, and that is stated here.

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
| (filled in as each change lands) | | | |
