# Thread gate: what every thread does before a push, and what every reviewer checks

Why: `docs/ci/CI-FAILURE-ANALYSIS-2026-11.md` (277 failed runs in 4 weeks; `develop` green on 13% of pushes). The causes are few and repeat. This page is the part a thread can act on. It is short on purpose.

## 1. The pre-push gate (builder)

Before `git push`, from inside the clone:

```bash
bash tools/ci/prepush.sh
```

It works in Git Bash on the PC and in a Linux container. It repeats what GitHub will say about the pull request, in this order:

1. The branch contains the tip of `origin/develop` (the Fast gate judges the merge with develop).
2. No generated web files (`web/dist`, `cmd/unravis-setup/ui`, `cmd/unravis-lite/ui`) in the change.
3. The tests of the CI tools.
4. `gofmt` of the changed Go files, on the committed text.
5. The Windows-risk scan of the Go lines the change adds (`tools/ci/windows-risk.mjs`).
6. `go vet` for this OS, `GOOS=windows` and `GOOS=linux`; the `tauri_sidecar` build.
7. Go tests of the affected packages, compared with the baseline, like `fast-build`.
8. `go mod tidy` when `go.mod` or `go.sum` changed.
9. `golangci-lint --new-from-rev` (the pull request's lint job).
10. Web type check and tests when `web/` or a file the web tests read changed (a worktree without `web/node_modules` gets it by `npm ci` first; a link to shared packages is used as it is). It never runs `npm run build`: that rewrites the generated folders.

Every check that waits for no lock and no slot runs first: steps 2, 3, 13, 5 and 6, then `go vet` (7) and lint (11). If one fails, the steps that wait (tool tests, Go tests, web) are skipped and the run ends (PREPUSH_FAILFAST=0 runs everything anyway). The step numbers are names, not the order (BL-1260).

`tools/ci/check-fidelity-attest.mjs`

Options: `--skip-tests` (the slow step; only when the change is docs or tooling and the scope says Go is not affected anyway), `--skip-web`, `--no-fetch`, `--base <ref>`. Exit 0 means "ready to push".

**Reading the output (BL-753).** Every step prints a start line (`== step 5/12 <name>`) and a result line (`step 5/12 <name> ... ok`, `FAILED` or `SKIPPED (<reason>)`), and the run ends with a `Steps:` list of all twelve, then the WARN and FAIL lines and the verdict. A step with no result in that list (`NOT RUN`, or `NOT FINISHED` for the one that was running) means the run ended early: a kill, a timeout or a crash. Such a run is not a pass, and the script says so when it can (Ctrl-C and a terminate signal print the list too). Steps 5 and 6 (gofmt, Windows-risk) say how many Go files they looked at, or that no Go file changed.

**The desktop lock (steps 8 and 9).** On Windows the two `go test` steps run under the machine-wide lock `desktop-first-instance`, the same one the CI agent's jobs take, so they never fight over the app's per-user first-instance name. When another thread's gate or an agent job holds it, the step is waiting, not stuck: it prints `exclusive: waiting for "desktop-first-instance", waited 1m0s so far (gives up at 45m0s): held by homestretch.exe (pid 4242), still running, since 4m10s ago` at once and then every 30 seconds, read from the lock file (`<LOCALAPPDATA>/Unravis/ci/store/locks/desktop-first-instance.lock`, content `<pid> <unix seconds>`). After 45 minutes it fails the step with exit code 75 from the lock helper (the script reports it as "did not run: the desktop-first-instance lock was not free in time", not as a failed test), names the holder and prints how to go on. A lock whose holder was killed, with nothing it started still running, is released and the step says so (BL-1099). The gate never removes any other lock: one that still looks stale (a live holder for over 6 hours) fails the step at once, which says so and prints the one `rm -f "<lock file>"` command to run yourself once you are sure. The agent's `desktop-sidecar` job holds it only around its ten app-starting steps (not the whole leg, BL-1081), and a process about to take the lock lets a waiter in another process have one poll first, so a pre-push waits for one step at most, not for several legs in a row.
Settings (environment): `PREPUSH_PR_BODY_FILE` (the written pull request description, so that a `Matrix: unchanged, <reason>` line answers matrix rule R3 before the push), `PREPUSH_LOCK_WAIT_SECS` (default 2700, the queue of the CI agent and other gates is often longer than 10 minutes, `0` = wait for ever), `PREPUSH_LOCK_PROGRESS_SECS` (default 30), `PREPUSH_LOCK_STATE_DIR` (a CI store folder other than the agent's, for trying this out with a fake lock). Not a number: the default is used and a line says so. To go on after a failed wait: wait for the holder and run the gate again, or `PREPUSH_LOCK_WAIT_SECS=5400 bash tools/ci/prepush.sh`. Each of steps 8 and 9 can wait that long, and steps 4, 9 and 12 can also wait for a heavy slot (below). A builder's own timeout should be longer than all of that plus the tests, or it should set a shorter `PREPUSH_LOCK_WAIT_SECS`, so the gate's message, not a kill, ends the run. Same command by hand: `homestretch ci exclusive <resource> --max-wait 10m --progress-every 30s --no-steal -- <command>`.

**The PC-wide limit on heavy checks (steps 4, 9 and 12, BL-1250).** On Windows the tool tests, the Go tests and the web checks each take one of two machine-wide slots (`tools/ci/heavy-slot.mjs`, locks `prepush-heavy-1` and `prepush-heavy-2` in the same lock folder as the desktop lock), run at below-normal priority and share the cores between the slots. A third pre-push run waits and says so once a minute. Step 9 holds its slot for the ordinary packages only: the desktop packages run after it, without a slot, so a run that waits for the desktop lock never blocks another run's checks (BL-1257). Steps 7, 8 and 11 take no slot but also run at below-normal priority. After 90 minutes without a slot the step fails as "did not run", never as a pass. A step that was stopped halfway fails as "cut off", and the Go step also fails when a package has no final result, one that never started included. A slot whose holder was killed is freed on its own, also when Windows gave the holder's process id to another program. A waiting run whose terminal was closed gives up. Order: slot first, desktop lock second.

**Memory (same helper).** On Windows a heavy check does not start while less than 8 GB of memory is free or more than 88% of the commit limit is in use; it waits and says why, and starts again at 10 GB and 85% (`PREPUSH_MIN_FREE_RAM_GB`, `PREPUSH_MAX_COMMIT_PCT`, `0` = off). The free memory limit shrinks on a PC with less than 64 GB. Running checks are not touched. The local CI agent holds new runs at the same limits (state `low-memory`).
Settings: `PREPUSH_HEAVY_SLOTS` (default 2, `0` = no limit), `PREPUSH_HEAVY_WAIT_SECS` (default 5400, `0` = wait for ever). Not covered: the Home Stretch agent's own CI jobs, which have their own limits, scoped runs, and the Factory implement worker (`tools/factory/actors/implement.mjs` runs the gate with `CI=1`, because its 30-minute limit is shorter than the wait for a slot). The queue has no fixed order: a run that looks at the right moment may go before one that waited longer.

Also run (not numbered above): the scope (`fast-scope.mjs`), the action-pin check, and `go test -tags tauri_sidecar .` like the Fast gate.

What it cannot do, so the rules below fill the gap:
- It does not run the web build (it rewrites the generated folders); the Fast gate does.
- It does not run the Windows test shards or the race job (they are in the full CI). Rules 3 and 4 below cover that.
- On the owner's PC, the baseline compare can show "new" failures that come from the PC (a full case folder, a running app). See the flaky policy; do not fix them in your change.

## 2. Rules

1. **Merge or rebase `develop` first, run the gate, push once.** Each push cancels the run in progress (261 cancelled CI runs, 114 cancelled Fast gate runs in 4 weeks) and a push that fixes only the last red one usually breaks the next check. Batch fixes: reproduce all failures locally, fix them together, run the gate, push.
2. **A red pull request is fixed from the log, not by guessing.** Read the failing step of the run, reproduce it with the command in the log, then fix. Do not re-run a failing job hoping for green (see the flaky policy).
3. **Windows is a target.** Tests run on a Windows PC and on Windows CI, not only on Linux. In a new or changed test: build paths with `t.TempDir()` and `filepath.Join`; do not check file modes (Windows says 0666) unless the test is a `_windows_test.go`; do not use `HOME`, `/tmp`, `sh`, `syscall.Kill`; compare text fixtures after normalising `\r\n`; do not use a wall-clock budget or a short sleep to prove an ordering (wait on a channel or a condition with a generous timeout). `windows-risk.mjs` flags these; a line that is fine ends with `// winok: <reason>`.
4. **Concurrency is a race until shown otherwise.** If the change adds a goroutine, lock, channel, timer or shared variable, run `go test -race` on those packages before the push (it needs a C compiler: `gcc` on the PC; Linux containers have one). Say in the pull request which packages you ran. Never put a real race in a baseline.
5. **Lint fixes are real fixes.** A `//nolint` needs the rule name and a reason (`//nolint:gosec // G304: path comes from t.TempDir()`). Test files: check the error of `Close`, `Remove`, `WriteFile` or say why not; use `0o600` and `0o750` unless the test is about modes.
6. **Never commit generated files.** If `git status` shows `web/dist/...`, restore them (the command is in the gate output). A build run in place rewrites them.
7. **Tests belong in the same change** as the code they cover, and the test name says what breaks, so the next reader of a red log knows.
8. **Evidence in the pull request.** The pull request body says which gate steps ran and the result (the template has the lines). If a step could not run, the body says which and why. A pull request that says "checked" with no evidence is sent back.
9. **A test never shows a real window.** A message box from a test stays on the person's desktop until someone clicks it (the "Unravis test" box, 2026-11-26), and the local CI runs the Windows tests many times an hour. Inject a fake (`askBox` in `internal/setup`, `showMessage` in `cmd/audit-explorer`, `env.notice` and `env.ask` in `cmd/unravis-setup`). `tools/ci/no-real-dialogs.mjs` fails the gate on a test that calls a box function (add `// dialogok: <reason>` only when the call cannot show a window), and `tools/ci/watch-test-windows.ps1` (started by `prepush.sh`) fails it when a `*.test.exe` opens a visible window while the tests run. It sees only windows whose own process is a `*.test.exe`: a box shown by a child process that a test starts is not seen when that child is not itself a `*.test.exe`, so such a test needs a fake too. When `prepush.sh` cannot find its own Windows process id (`/proc/$$/winpid`), it skips the watcher and prints a WARN line saying so. A test of the real box is allowed only behind `UNRAVIS_REAL_DIALOG_TESTS=1`, which CI and the local runner never set. The local runner watches the same way: `step-watch` in `.github/local-ci.yml` runs the watcher beside each Windows `go test` step (no root pid, so every `*.test.exe` counts) and fails the step if it logged a window.

## 3. Flaky and PC-state tests: quarantine and fix policy

A test is **flaky** when it fails on one run and passes on the next without a code change; it is **PC-state** when it fails on the owner's PC and passes on GitHub (or the reverse) because of the machine (disk, a running app, a profile).

- **Do not "fix" a failure that is not yours inside your change.** Run the failing test three times on a clean `develop`. If it fails on `develop` too, it is not yours: leave it, name it in the pull request, and open or find the backlog item for it.
- **Do not re-run until green** and do not merge on a re-run you did not understand. A green after a red re-run is a flaky test, not a pass.
- **Quarantine = an entry in the baseline file with a backlog id and a reason** (`docs/desktop/baseline-go-tests.txt` for Linux, `.windows.txt` for Windows, `baseline-go-race.txt` for the race job). Allowed only for a test that is flaky or host-dependent, never for a real race or a real regression. The line names the backlog item; the item names an owner and a date. Flaky tests (not host-failing ones that are stable) go in `docs/ci/flaky-tests.txt` instead: `<package>.<Test> <BL-id> until=<YYYY-MM-DD> <reason>`. The compare reports them and does not fail on them; after the `until` date (at most one release away) the line no longer counts and the test fails the gate again, so it is fixed or renewed with a reason.
- **A test whose only output is "TempDir RemoveAll cleanup" is not a new failure.** On a Windows PC a virus scanner or a child process can keep a file in a test's temp folder open for a moment; the compare prints a notice and does not fail the gate. Any other output from that test still fails it.
- **A quarantined test is fixed within one release.** A thread that sees the same test fail in two unrelated pull requests opens the item (title: the test name) in `docs/BACKLOG.md` with the two run links. Make the test deterministic: inject a clock, wait on a condition, use `t.TempDir()`, remove the host dependency. Never raise a timeout as the fix.
- The analysis lists the first suspects: `TestMaskLongNamesAreLinear`, `TestLockWaitHonoursContext`, `TestEventsTimeBudgetAndCancel` (casestore), the leakcheck ticker test, the CLI broker tests, `TestBucketCountsReadOneSnapshot`.

## 4. Reviewer checklist (fresh reviewer, one pass)

Check these first; they are where the 277 failures came from. Read the pull request body for the gate evidence, then the diff:

- [ ] Branch is current with `develop` (the diff shows only this change; no unrelated files).
- [ ] No generated files (`web/dist`, `cmd/unravis-setup/ui`, `cmd/unravis-lite/ui`).
- [ ] Every new or changed test would pass on **Windows**: paths, modes, `HOME`/`/tmp`, shell programs, CRLF fixtures, drive letters, sleeps and wall-clock budgets. Run `node tools/ci/windows-risk.mjs` yourself and read each line it prints.
- [ ] New goroutines, locks, channels, timers or shared state: a `-race` run is reported, and every goroutine has a stop and a wait (no leak, no test that leaves one running).
- [ ] Lint-prone code: unchecked errors in tests, `ReadFile` or `WriteFile` with a variable path, loose modes, `//nolint` without rule and reason, integer conversions (G115).
- [ ] The change has a test that fails without the fix. For a bug: the test name says the bug.
- [ ] Nothing was added to a baseline or a known-failure file without a backlog id and a reason. A real race or regression is never baselined.
- [ ] No timing test: no `time.Sleep` to order events, no `time.Since` budget under about 1 s.
- [ ] `go.mod` and `go.sum` changed together, and tidy.
- [ ] The pull request targets `develop`, and the pull request body has the gate evidence.
- [ ] **Reachable** (docs/BACKLOG.md, "Definition of done: reachable"): what this PR builds can be reached from the home screen by clicks, the PR body gives the click path (or the CLI or MCP call), and a Playwright test that starts at the home screen follows it. A backend-only slice is labelled `backend only`, is not ticked, and no What's new note or release note lists it as a feature. A new route, MCP tool, capability or collector has its entry in `docs/ui/entrypoints.json`.
- [ ] **Grouped feature:** a PR for one part of a split feature (backend, prototype, UI) has the same `Group:` in the BACKLOG as the others, and stays on a feature branch or behind an off-by-default flag (`Flag:`) until every part is ready. It is not merged to develop as a lone backend with a What's new note.
- [ ] **Parity** (owner rule 2026-12-03): a new or changed UI feature, screen, control or flow has its CLI, MCP and Code mode equivalent in this PR, or the "## Parity" section of the pull request body gives a written reason (`no: ...`) or a backlog item (`later: BL-...`) that the reviewer accepts. A reason like "not needed" is not accepted: the RC Agent and other tools can only do what the CLI, MCP and Code mode can do. A new `/api` route has its line in `internal/server/testdata/parity-routes.txt`. CI checks the section exists (`tools/ci/check-parity-answer.mjs`); the reviewer checks it is true: the named command, tool or binding exists and does what the screen does.
- [ ] **Flow continuity** (owner rule 2026-12-04): after any save or connect, the next step must show what happens next and let the user finish without going back. A UI PR that adds or changes a save, connect or setup flow has a Playwright check that counts clicks per area (next choice reachable with 0 extra clicks after Save, finished in 1) and fails if the user has to return to the card list. The final report after the Playwright run lists those click counts.
- [ ] **No dead ends** (owner rule 2026-12-04): a UI PR that adds or changes a connection, sign-in or failure state has a Playwright check that every failed state offers the targeted fix and "Change the whole connection", that the full form opens in place, that a good save lands on the next choice with Done, and a sweep over every card in every state (This PC and another server) that finds no screen without a way forward. The final report after the Playwright run lists the sweep totals.
- [ ] **Self-documenting** (owner rule 2026-12-03): every new CLI command has a Short line, an example and a usage line on each flag; every new MCP tool and input has a description; the Code mode typings come from those descriptions. The tests `TestEveryCommandIsSelfDocumenting` and `TestEveryToolIsSelfDocumenting` fail a new gap. The reviewer reads the help as a stranger would: could an AI use the command from `--help` alone? Never add a line to a `*-debt.txt` file to make the test pass.

Findings are labelled MUST (red on CI or breaks Windows) or SHOULD. A reviewer does not re-run the whole gate; one `windows-risk.mjs` run and the evidence lines are enough.

### Hand the merge to the Factory

When the review of the pushed commit is clean and written on the pull request, register it and end the turn. Do not keep a session open to wait for GitHub:

`node tools/factory/watchdog/merge-when-green.mjs register --pr <n> --head <full sha> --reviewed-by "<who>" --review "<verdict and where it is>"`

It waits for the required check on that exact commit, then merges it; a new commit needs a new review and a new registration.
Rules and limits: `docs/factory/DURABLE-DEVELOPMENT.md`, "Merging a reviewed pull request with no session open".

## 4a. Completeness: does a person reach this?
A ticked backlog item needs an entry point, a click path, a named test and a verified tag; a new route, MCP tool, CLI command or collector needs a caller or entry; backend-only work is never "done". `bash tools/ci/prepush.sh` step 13 and the `ci-tools` job run `tools/completeness/check.mjs`; only new gaps block, and the baseline may grow only with the PR label `gate-change`. Details: docs/ci/COMPLETENESS-GATES.md.
A web UI change also needs its parity answer (CLI, MCP, Code mode): `tools/ci/check-parity-answer.mjs`, "Parity" in docs/ci/COMPLETENESS-GATES.md.
## 4b. Every button is clicked

The owner found Blackbox "Fix" and "Set it up" buttons that led to the wrong place (a Servers screen, a drawer hidden behind a modal). The screen rendered, so every older gate was green. A button nobody clicked in a test can be wrong and nobody finds out. This gate makes that impossible to ship.

**The rule:** every button, link and clickable element in the watched screens needs (1) a stable `data-*` hook and (2) a Playwright spec that clicks it and then checks what happened.

**What is watched.** `WATCHED` at the top of `tools/ci/check-button-coverage.mjs`: `Blackbox*.svelte`, `blackboxCheck/`, `ConnectionsDrawer.svelte`, `sources/` and `wizard/`. To watch more screens, add a folder, a file or a file-name prefix there, run `node tools/ci/check-button-coverage.mjs`, and put what it lists on the allow list in the same change.

**The hook convention.** Give the control one of: `data-testid="bb-place-open"`, `data-check-fix`, `data-card-action="fix"`, `data-fix-kind`, `data-act="open"` (any `data-*` that names the control; `data-tone`, `data-state`, `data-tour` and the other state attributes do not count, the full list is `NON_HOOK_ATTRS`). A control with no hook is "unaddressable": the gate fails it by name (`file::tag text`).

**What counts as "clicked".** A file in `tools/e2e/specs/` that names the hook next to a `.click(`, with an `expect(` within 12 lines after it. Or a manifest line the click-matrix spec carries: `// covers: data-check-fix, data-testid=bb-place-open` (use it only where a loop clicks controls the text search cannot see; the line is checked, a name that no control has fails). Looking at a control (`toBeVisible`) is not clicking it.

**The allow list** is `tools/ci/button-coverage-allow.json`: `{hook, reason, backlogId}` for every gap known when the gate landed (backlog item BBMX-1). It may only shrink. CI compares it with the develop tip (`--check-allow --base HEAD^1`); an added entry fails unless the pull request has the label `gate-change`. The way to make a red control green is a hook and a click test, never a new entry. When a control gets covered its entry is stale and the gate prints a note; remove it with `node tools/ci/check-button-coverage.mjs --prune-allow`.
Note: the entry for a control with no hook is named after its text (`file::button Cancel`). Changing that text looks like a new entry, which counts as growth. Give the control a hook instead; that is the fix the gate wants anyway.

**How to add a control.**
1. Put a `data-testid` (or a `data-*` from the list above) on it.
2. In a spec, click it and `expect` what the person sees next: `await page.getByTestId('bb-place-open').click(); await expect(page.getByTestId('bb-place-panel')).toBeVisible();`. The check must be about where the button leads, not that the button exists.
3. Run `node tools/ci/check-button-coverage.mjs`. `--list` prints every control with its hook; `--json` prints the full result.

**Run-time half.** `tools/e2e/support/enumerateControls.ts` lists the visible controls on a real page and keeps score (`ClickTally`), so the click-matrix specs (`tools/e2e/specs/bb-click-matrix-this-pc.spec.ts`, `tools/e2e/specs/bb-click-matrix-status.spec.ts` and `tools/e2e/specs/bb-click-matrix-flows.spec.ts`) fail when they see a control in some state and never click it.

**Release gate.** The click matrix is backlog item BBMX-1, run by the completeness R4 mechanism (the spec must contain the id `BBMX-1` in its test titles and pass). `Promote-Develop.ps1` and the `Release.ps1` preflight run it (`Get-ClickMatrixVerdict`) and refuse when the spec is missing, has no `BBMX-1` test, cannot run, or is red (exit 7 from promote). `-CheckOnly` and a dry run report it and go on.

**Hosted reliability harness gate (BL-1102).** `Promote-Develop.ps1` and `Release.ps1` also call `Get-BlackboxReliabilityVerdict` (`tools/release/check-blackbox-reliability.mjs`) to prove a successful `workflow_dispatch` run of `blackbox-reliability.yml` for the exact git tree being released (`git rev-parse <sha>^{tree}`). It reuses a run only when it is from the same repository, completed successfully within the last 7 days, triggered by the repository owner (`abhinavjp`), on the exact same tree, and has exactly one unexpired `blackbox-reliability-evidence` artifact (<= 5 MB) whose `results.json` matches the expected scenario IDs from `git show <sha>:tools/blackbox-reliability/expectations.json` with every verdict `ok` (`pass` rows must pass; `skip-ok` may skip; `unexpected-fail`, `unexpected-skip`, `now-passes`, missing, extra, or duplicate IDs all fail). PR runs do not count because they test a synthetic merge commit rather than the branch tree. If no usable run exists, it waits on any queued or in-progress run for the same `head_sha` or dispatches `blackbox-reliability.yml` on a temporary branch at exactly that commit (`blackbox-check/<sha>`, deleted when the check ends, also after a failed dispatch or a timeout), so a later merge into develop cannot change what is tested (default wait 55 minutes); `-DryRun` / `-CheckOnly` pass `--no-dispatch`, report `would dispatch`, and exit 1 without dispatching. Every API, parse, timeout, or dispatch error fails closed (exit 2; promote exits 7).

CI: `test-button-coverage.mjs` (self-test) and the "Every button is clicked" step of the Fast gate's `ci-tools` job; `prepush.sh` step 13 runs both checks.

## 4c. Visual-fidelity release gate (owner rule 2026-12-05)

A PR that changes a built screen with an approved prototype (`docs/prototypes/registry.json`) is not ready, and the build is not shown to the owner, until:

- [ ] The enumeration found no uncovered control and no cap was hit (`node tools/prototypes/fidelity-gate.mjs --gate <slug> --enumerate-only`).
- [ ] The Playwright gate ran for every enumerated state, both themes, 1440 and 390, This PC and Another server where the prototype has them, with a screenshot per state and a pass/fail report (`report.html` kept, not committed).
- [ ] The author opened EVERY prototype/built pair and recorded a verdict (`matches`, or fixed and re-run); the committed attestation `docs/prototypes/fidelity/<slug>.attest.json` is clean (fail 0, missing 0, unreproducible 0, uncovered 0, every verdict matches) and its tree hash equals the built files. `tools/ci/check-fidelity-attest.mjs` enforces this; the reviewer opens at least the screens the diff touches and a random third of the rest.
- [ ] Anything the gate cannot cover (live recorder data, real servers, motion) is named in the PR as "not verified on live data".
- [ ] No open strike in `docs/prototypes/drift/` lacks its "check added" reference (`node tools/release/drift-gate.mjs`): an open strike blocks Promote-Develop and the rc slot.

Full rule: `docs/prototypes/PIPELINE.md` step 13.

## 5. Block to paste into a thread's instructions

```text
CI gate (docs/ci/THREAD-GATE.md): before every push merge origin/develop into the branch (when docs/BACKLOG.md conflicts, `node tools/ci/merge-backlog.mjs` settles it, or names the rows a person has to decide), run `bash tools/ci/prepush.sh`, fix everything it reports in one batch, and push once. Never commit web/dist, cmd/unravis-setup/ui or cmd/unravis-lite/ui. Tests must pass on Windows (t.TempDir and filepath.Join, no mode checks, no HOME or /tmp or sh, no sleeps or wall-clock budgets, normalise CRLF); add `// winok: <reason>` to a line that is fine. Concurrency changes: run go test -race on those packages. Do not re-run a red job hoping for green and do not fix a failure that fails on develop too: name it in the PR and open a backlog item. Fill in the PR template with the gate evidence.
```

Project-memory line: "Before any push: merge develop, run `bash tools/ci/prepush.sh`, push once; tests must be Windows-safe; flaky tests are quarantined with a backlog id (docs/ci/THREAD-GATE.md)."

## 6. What the gate costs
A change to a package that many others import (for example `internal/clock`) tests every dependent package: about 7 minutes on the owner's PC in the dry run. A change to one leaf package takes seconds to a minute. That is the price of one red run on GitHub, which is 10 to 20 minutes of CI plus a fix push that cancels the next run.
