# Instant: the measured baseline (11 December 2026)

Goal (nachi, 11 Dec 2026): a routine change gets trustworthy CI and regression feedback in about one second, with the comprehensive regression and security checks kept at the RC gates. One second is an engineering target, so every number below is wall-clock of the whole command, measured, with the spread. Explorer with filters: `docs/ci/instant-baseline-explorer.html` (double click, the data is inside). Raw data: `docs/ci/instant-baseline.json`. Re-measure with `node tools/instant/bench.mjs` (harness rules in its header).

## How it was measured

- This PC (32 logical cores, Windows 11), Go 1.27.4, Node 22, **below normal priority**, with other threads' release gates running: machine CPU load before each round was 38 to 96 percent. Numbers are therefore pessimistic and noisy; the median and the min to max range are both given.
- Scenarios are interleaved (round 1 of all, then round 2 ...), 5 runs each (3 for the two heavy ones). Cold means an empty throw-away `GOCACHE` that is deleted afterwards; the shared 13 GB cache was never cleared.
- Nothing was skipped to get a number: no scenario runs a test it does not name, and the benchmark never runs a desktop package outside the machine-wide lock (`tools/ci/desktop-packages.json`).
- Full-suite numbers for GitHub come from `tools/ci/gate-times.mjs` (hosted runners). A full local `go test ./...` was not timed under load because it would disturb the release gates.

## Findings

1. **The Go tool itself costs more than one second before it does any work.** `go list ./...` 1.5 s, the dependency graph 2.5 s, `go build ./...` with nothing changed 4.2 s (median, loaded PC).
2. **A fully cached `go test` still costs about 0.33 s per package.** Go proves a cached result only after re-linking the test binary: 1 package 0.25 s, 20 packages 2.8 s, all 146 safe packages 47.9 s (min 47.6, max 69.8; the first measurement did not verify go's `(cached)` markers, so the 69.8 s run was probably partly uncached. The harness now counts the markers per run and records them, `cached/ok` in its table). The cache saves the test run, not the overhead. A gate that asks Go "is it cached?" can never be one second.
3. **A real edit costs a compile and link before any test runs.** One small package (`internal/clock`): `go vet` 0.30 s, compile+link 1.19 s, with its tests 1.24 s. A medium package (`internal/store`): vet 0.70 s, compile+link 2.25 s, with its tests 19.5 s. So about 1 to 2 s is the floor for a changed package unless the binary is built before the developer asks (a background builder) or the test is not run.
4. **Today's selection is package-level and over-selects heavily.** For 8 real pull requests (`tools/instant/commit-set.json`): docs only selects 18 of 167 packages; web-only 90; a small leaf package 91; the store 91; a security package 93; the blackbox 91. `tools/ci` and workflow changes select everything (by design). Deciding this costs 3 to 3.5 s per call (`go list` plus Node), so the selector alone misses the target by 3x.
5. **Time is concentrated.** From the weights files, 16 packages carry 80 percent of the Go test seconds (blackbox 270 s under race, server, bbsql, casestore/sqlite, store, localci, setup, ...). Selecting individual tests inside those few packages is where the big win is.
6. **GitHub is minutes, not seconds, and cannot be one second.** Fast gate: pull request 382 s median (longest job `go-tests-windows 4/4` 338 s), push to develop 181 s. Full CI: 640 s median on push, 836 s nightly (a single run) (longest jobs: `go-tests 3/4` 397 s, `go-race 3/4` 421 s). The required check `fast-build` itself takes 3 s because it only collects results. Runner start, checkout and cache restore cost tens of seconds per job, so on GitHub the lever is **not running jobs whose inputs did not change**, not making them faster.
7. **Cold cache is not the problem.** A cold `go build ./...` of the whole module is 28 s (23 to 29), cold small-package test 7.3 s. Warm-versus-cold matters for CI cache restore (16 to 20 s per cache restore in the test jobs, 56 s for the three restores of the `package` job, from docs/ci/GATE-SPEEDS.md), not for the developer loop.

8. **The pre-push gate takes 268 to 282 s even when no Go file changed.** `bash tools/ci/prepush.sh --base origin/develop --no-fetch --skip-web` on this very change (tools and docs only; every Go step reported SKIPPED) ran 268 s (exit 0) and 282 s (exit 1, see finding 9), one run each, loaded PC. Almost all of it is step 4: a serial loop (`tools/ci/prepush.sh`, the `for t in tools/ci/test-*.mjs ...` line) over every CI-tool test plus the factory, decisions and prototype tests, regardless of which files changed. Selecting and parallelising the tool tests is the cheapest large win after the Go work.
9. **A Windows checkout can fake red.** With `core.autocrlf=true` (the Git for Windows default) three tool tests (`test-fast-gate-jobs`, `test-watchdog`, `test-decisions`) fail on CRLF line endings that Linux CI never sees; with `core.autocrlf=false` they pass. The 268 s run is from the second kind of checkout.

## What this means for the design

| Floor today | Needed for about one second |
|---|---|
| `go list` 1.5 to 2.5 s per decision | never call it per run: keep a cached import graph, re-parse only changed files |
| 0.33 s per cached package, 47.9 s for all | never launch Go for an unaffected package: own result store keyed by a hash of every input |
| 1 to 2 s compile and link per changed package | only run what the change can reach (declaration-level selection), build test binaries before they are asked for, report honestly by change class |
| 3 to 3.5 s to select, 91 of 167 packages chosen | declaration-level reach: a body edit reaches only the tests that name it |

Honest expectation by change class: docs, comment-only and already-proven inputs can be answered in about 0.1 to 0.3 s; a body edit in a small leaf package is bounded by one compile and link (about 1 s); a heavy package is bounded by its selected tests. GitHub stays minutes but shrinks by skipping proven-unchanged work.

## Gaps in this baseline (to be filled by later slices)

- Local `prepush.sh` end to end and `fast-scope.mjs` timings: needs the desktop lock, which the release gates hold; measured after rc.90 is merged.
- Web (vitest, tsc, vite), Playwright e2e and UI audit local timings: need `npm ci` in this clone; the GitHub numbers above and in `docs/ci/GATE-SPEEDS.md` stand in until then.
- Full local `go test ./...` and `go test -race`: GitHub numbers used.
