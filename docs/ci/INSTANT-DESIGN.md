# Instant: design

Goal (nachi, 11 Dec 2026): routine changes get CI and regression feedback in under one second, with the confidence of the full suite. One second is an engineering target. It is never a reason to skip work, and nothing here changes what the RC release gates run.

Measured starting point: [INSTANT-BASELINE.md](INSTANT-BASELINE.md). The numbers that shape the design:

- A cached `go test` still costs about 0.33 s per package, because Go re-links every test binary. All 146 safe packages cached: 47.9 s. "Go says it is cached" is therefore never sub-second at scale.
- Compile and link of one edited small package: 0.6 to 1.2 s. That is the floor for any run that must execute changed Go code.
- 16 to 22 packages carry 80 percent of Go test seconds. Selection has to cut inside those packages, not only between packages.
- A tools-only change spends 268 s in prepush, mostly in a serial loop over tool tests.

## Layers

1. **Index** (`tools/instant/goidx`, `lib/index.mjs`). A go/parser-only indexer (no type check) that records every declaration, a comment-free hash of it, the names it references, imports, routes it serves and special constructs. 2,885 files in about 0.9 s cold, 0 s when stat and hash caches hit. State lives in `%LOCALAPPDATA%\Unravis\instant` (override with `INSTANT_HOME`), never in the repo.
2. **Change classification** (`lib/graph.mjs`). Base index against head index gives, per file, the declarations whose body changed and the changes that coverage cannot reason about (a method added or removed, a method whose receiver changes between value and pointer, `init` and package-level effect vars including their order, imports, build tags and the implicit constraint of a `_windows.go` style file name, embeds, cgo preambles and any `//go:` directive with its owner, a predeclared name shadowed, a type, const or var changed, a syntax error). The second kind is called pkgLevel and always widens to the whole package.
3. **Matrix** (`matrix/`). Code, dependencies, features, user journeys, risks and tests joined into one byte-stable JSON. See [INSTANT-MATRIX.md](INSTANT-MATRIX.md).
4. **Selection** (next slices). Recorded per-test coverage chooses which tests of an affected package run. Structural changes, risk tiers and uncertainty widen the run. See below.
5. **Result store** (next slices). Content-addressed pass records. A test run is skipped only when every input hash is identical to a recorded pass.

## Why not a static call graph

It was built first and measured. `tools/instant/experiments/static-reach.mjs` follows references from a changed declaration through identifiers, package-qualified names, selector names (any method or field of that name, because without types the receiver is unknown) and shared route literals.

Result on develop at 766288d3c, 400 random function-body edits, 11,044 tests:

| | tests reached |
|---|---|
| p10 | 38 |
| median | 10,927 |
| p90 | 10,927 |
| share reaching more than 5,000 | 89 percent |
| share reaching 10 or fewer | 8 percent |

The graph is sound and useless: the module is one tightly connected blob (server, store, setup and clock are reachable from almost everything). Using it would be an honest fallback to "run everything" for nine edits in ten. Type-aware graphs (go/types, `go list -deps`) cut package edges but cannot cut inside a package, which is where the seconds are.

So test selection must come from what tests actually execute.

## Selection by recorded coverage

For each Go test, record which declarations its run executes (coverage blocks mapped to declaration line ranges; goidx already emits `line` and `end`). A body edit selects the tests whose recorded set contains the edited declaration, plus the fallbacks below. The map refreshes itself: any test that is re-run because a declaration it covers changed is re-run with coverage, so its entry is rewritten from fresh evidence.

Widen to the whole package (never narrow) when any of these hold:

- the change is pkgLevel (see layer 2), or touches a non-function declaration (type, const, var: they have no statements, so coverage cannot map them), or a test file, or testdata, or go.mod/go.sum;
- the package defines `TestMain`, uses cgo or linkname, or its tests spawn processes that run built code (about 33 packages import `os/exec`; most spawn `cmd /c` or re-exec `os.Args[0]`, 10 build or run executables) until their spawn dependencies are declared;
- a test is new, or has no recorded entry;
- the package carries a risk tag (below);
- the coverage map for that package is older than its last structural change.

Risk tiers (`tools/instant/risk-map.json`):

- **critical** (keys and secrets, trust boundaries, update and release): the whole package and every package that imports it run in full, with the race detector.
- **sensitive** (case data, connections, HTTP surface, crypto imports): the whole package runs in full, with the race detector.

Tiers only widen. A change that cannot be classified runs the package, and if the package cannot be determined it runs everything. The existing `impact.mjs` package-level selection stays as the outer net: Instant may only produce a subset of what it chooses when it can prove the cut, and never a superset-free result for a file it does not understand.

### What is built (12 Dec 2026)

`tools/instant/covmap/`:

- `build.mjs` runs each Go test package once with `-coverpkg=<module>/...` and records the functions it executed (package-level granularity, not per test). A package whose run fails or times out is "unmapped". Heavy: it runs in the `Instant coverage map` workflow (nightly, four shards), never on a developer machine.
- `select.mjs` diffs the working tree against the commit the map was built at and returns the test packages to run: the packages whose recorded coverage includes a changed function, the changed package itself, and, widened, the importers of anything coverage cannot map (types, consts, vars, init order, build constraints, imports, embeds), every unmapped package and every package whose tests start child processes when it imports changed code, and the importers of a critical-tier package. It steps aside (exit 3, "fallback") on a non-Go change, a commit missing from the clone, an unparseable file, or another module. A comment-only edit selects nothing.
- `recall.mjs` is the check that the selection cannot silently miss a failure: it breaks sampled functions with a panic, runs an oracle (every test package on GitHub, the reverse-import closure locally) and fails if any package that fails is outside the selection. The workflow runs it nightly after the map.
- `fetch.mjs` downloads the latest map. `test-covmap.mjs` proves all of it on a small real Go module (17 checks).
- `tools/instant/linux-leg.mjs` runs a Node tool test in a Linux container with the CI's Node version, because the PC is Windows and the CI is Linux.

Not wired into prepush or the pull request gate yet: the selector is opt-in until the nightly recall has run clean for a while.

### First measurement of coverage precision (11 Dec 2026)

`tools/instant/experiments/coverage-reach.mjs <import path>` runs every direct importer's tests with `-coverpkg=<package>` and reports, per function, how many importers execute it. First target, `internal/clock` (32 direct importers, 4 functions; median 3.6 s per importer, 641 s of test time in total on a saturated PC at 3 jobs):

| function | importers that execute it |
|---|---|
| `offsetInLayout`, `ParseLocal` | 13 of 32 (41 %) |
| `WindowsZone` | 3 of 32 (9 %) |
| `BiasLocation` | 0 of 32 (no test reaches it from an importer) |

Mean 7.3 of 32 (23 %). So an edit to one function of a package with many importers would run roughly a quarter of the importer packages instead of all, and an edit to an uncovered function runs none of them (its own package still runs). One package is a sample of one: the claim is "coverage selection is worth building", not a measured gain. Building the map costs a full instrumented run (minutes per importer here), so it belongs in the nightly job on GitHub runners, not on a developer machine. Not built yet: the map builder, the selector, and the recall check against full regression.

## Never silently missing a failure

Selection is a claim that the skipped tests would have passed. Three mechanisms keep that claim honest:

1. **Matrix checks** (live now, run in the tool tests): wrong mappings fail hard (a map naming a spec, path, package or risk-rule directory that no longer exists, a critical package with no tests); gaps (untested routes, packages without tests) are ratcheted against `matrix/baseline.json`, so new ones fail and fixed ones must be removed from the baseline.
2. **Mutation recall** (next slice, GitHub runners, nightly): replace sampled function bodies with `panic`, run the full affected package set, and compare the tests that fail with the tests selection chose. Recall below 100 percent on any sample fails the job and names the missing mapping.
3. **RC gates stay full**: the RC release gates run every test with race and the security checks, never selection. Selection is for push and PR feedback only.

## Honest expectations

Routine docs, comment-only and already-proven changes can finish in 0.1 to 0.3 s. A body edit in a small package is bounded below by compile and link, 0.6 to 1.2 s. Edits in heavy packages are bounded by the selected tests. GitHub runners cannot be sub-second; the lever there is skipping unchanged work, and only CI may write a shared result cache (local results are never evidence for CI). Every claim is measured with `tools/instant/bench.mjs` on the fixed commit set, cold and warm reported separately.

## Delivery order

1. Baseline (PR 940).
2. Index and matrix with checks (this slice).
3. Prepush: parallel and selected tool tests (biggest measured win), result store, coverage map and selection runner, watch mode.
4. Playwright: changed handler to route to specs that call it, web path to area to specs, warm browser and server reuse.
5. Mutation recall validation and persisted history.

## Where it stands (12 December 2026, morning)

Merged: baseline harness, matrix and Go indexer, parallel tool-test pool, memo (warm repeat skips 55 to 59 of 71 Node tool tests), coverage map with selector and mutation-recall check, scope narrowing.

Measured on GitHub (the only place full-suite numbers are taken):

- Coverage map: 143 of 151 test packages mapped (8 are the known Linux failures), 8,301 functions, 0.5 MB, built in 4 shards of about 2 minutes. Mutation recall on the first run: 8 sampled breakages, 0 missed, selection 1 to 15 of 151 packages. Eight samples is a smoke test, not proof; the nightly adds samples.
- Scope narrowing (PR 963), replaying the last 60 develop merges with the new map: every Go package selected 41 → 13 times, every e2e spec 45 → 19 times. A Fast gate on a tools-only change took 155 s; PR median over the last 29 successful runs is 339 s (baseline 382 s was a different window, so no improvement is claimed from the median yet).

Not built, and why:

- **Go result store.** Go's own test cache already is a content-addressed result store at package level, and a result recorded on one machine is not evidence for another (OS-gated and skipped tests). A second store would add risk and only save the 0.33 s per cached package re-link, which the selector already avoids by not launching Go for unselected packages.
- **Per-test (not per-package) selection and Playwright per-test selection.** The area-to-spec map in `impact-map.json` is already used for e2e; the replay above is its measurement. Finer selection needs per-test coverage and a warm server, which was not measured.
- **Selector in the PR gate.** Opt-in until the nightly recall has run clean for a few nights.
- **Final cold/warm re-measure on this PC.** Needs the desktop lock after rc.90.
