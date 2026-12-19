# Critical path: merge to published rc (measured 19 Dec 2026, BL-1209)

All times UTC. Sources: `gh run list/view` (job and step timestamps), the factory job log `%LOCALAPPDATA%\Unravis\factory\jobs\promote-rc96\log.txt`, pre-push results `.git/worktrees/*/factory/gate-result.json` (14 runs, 17 to 19 Dec), status-screen gate logs `D:\Scratch\hotfix-trust\gate*.log`. "Work" is a machine doing something; "wait" is nothing running on the path.

## The path, rc.96 (running while this was written) and rc.95

| # | Step | rc.96 (19 Dec) | Minutes | rc.95 (17 to 18 Dec) | Minutes | Kind |
|---|---|---|---|---|---|---|
| 1 | Pre-push on the PC, per pull request | 9 runs 17 to 19 Dec | 5.5 to 25.6, median 10 | | | work; step 9 (Go tests of affected packages) is 230 to 1,140 s, the biggest part every time; step 4 (CI tool tests) 65 to 277 s |
| 2 | Fast gate on the pull request | rc96-cut 09:14:31 to 09:22:40; What's new PR 10:04:40 to 10:08:25 | 8.2; 3.8 | | | work; the long pole is `go-tests-windows` (8.5 min on the hotfix PR) |
| 3 | Full CI on the develop push | 84524a8 10:08:35 to 10:20:26 | 11.9 | | | work; `go-tests (1/4)` ran 10.7 min while shard 4 ran 5.8 min (shard imbalance) |
| 3a | Red develop CI that the fast gate could not see | 08:26:56 to 08:37:49 and 08:52:16 to 09:05:40 (Windows `web` job, CRLF) | 2 x ~12, plus a fix PR | | | repeated verification: the web test matched text across lines and failed only on a CRLF checkout |
| 3b | Red develop CI, flake | ed78eba 09:53:43 to 10:08:37 (`go-race (4/4)`, `TestPromoteWhenHealthy_WritesAfterDelayWhenRunning`) | 14.9 | | | repeated verification |
| 4 | What's new preparation and its PR | PR fast gate 3.8 min, merged 10:08:35 | ~4 | | | work |
| 5 | Promote-Develop: completeness and click matrix | reused: "passed earlier on this exact tree (c8e885c9a489), 10 min ago" | ~0 | | | **already proven** (per-tree cache, 13 Dec) |
| 6 | Promote-Develop: Blackbox reliability on the develop tree | dispatched 10:22:06 (CI ended 10:20:26), run 50475762848 done 10:32:07 | 10.0 | run 50152504034, 20:39:39 to 20:49:53 | 10.2 | work, **in series** after CI |
| 7 | Promotion PR (rebuild web files, ci.yml `build` on the PR) | PR 1200 opened 10:34:24, waiting | (rc.95: 18) | PR 1185, 20:51:52 to 21:09:48 | 17.9 | **repeated verification**: the full `ci.yml` ran again (all go-tests, go-race, linux-tests, desktop-sidecar, package, web; jobs started up to 11 min late, runner queue) on a tree that differs from the already-tested develop tree only in the three generated web folders; `changes.outputs.reuse` did not skip it |
| 8 | Wait between promotion and release | | | 21:09:48 to 06:24:01 | 554 | **wait** (no cause recorded; the release needs the PC and the signing step) |
| 9 | Release.ps1: Blackbox reliability **again**, on the master tree | will dispatch | (~10) | run 50239656704, 06:24:01 to 06:34:25 | 10.4 | **repeated verification**: master's tree differs from develop's only in `web/dist`, `cmd/unravis-setup/ui`, `cmd/unravis-lite/ui` |
| 10 | release.yml (build, smoke, draft) | | | 06:36:31 to 06:42:51 | 6.3 | work |
| 11 | Sign, publish, feed | | | 06:42:51 to 06:44:31 | 1.7 | work |
| 12 | verify-release.yml | | | 06:44:31 to 06:50:13 | 5.7 | work |

Repeated builds on the same content: the web build in What's new preparation, the web rebuild in Promote-Develop, `web` and `package` in `ci.yml` on the promotion PR, and `build` in release.yml.

Work on the rc.95 path from the promotion start: 10.2 + 17.9 + 10.4 + 6.3 + 1.7 + 5.7 = **52 min**, of which 10.4 min (row 9) re-proved a harness result and up to 17.9 min (row 7) re-ran full CI for trees whose tested inputs had not changed. Wall time was 10 h 10 min because of the overnight wait (row 8).

Off the rc path but on every change that touches the status screen: the **status-screen fidelity gate** (BL-1209's original subject), measured on the BL-1208 hotfix:

| Run | States | Reused | Recaptured | Built capture (lane s) | Report (s) | Total (s) |
|---|---|---|---|---|---|---|
| gate2 | 10,792 | 0 | 10,792 | 27,019 | 269 | 4,474 (75 min) |
| gate3 | 10,804 | 0 | 10,804 | 26,113 | 0 | 3,763 (63 min) |
| gate4 | 10,804 | 10,778 | 26 | 62 | **1,378** | 1,400 (23 min) |
| gate5 | 10,795 | 0 | 10,795 | 25,288 | 0 | 3,635 (61 min) |
| gate6 | 10,795 | 0 | 10,795 | 25,306 | 1,380 | 5,033 (84 min) |
| gate7 | 10,792 | 10,791 | 1 | 30 | **1,573** | 1,605 (27 min) |

Two findings: (a) a shared-file change still recaptures everything (the `deps.mjs` table returns `all`), which is what BL-1209 item 1 fixes; (b) **when 99.99 % of states are reused, 23 to 26 minutes still go to the report stage**, so a one-state fix costs as much as a third of a full run. That stage was not looked into in this pass.

## What the brief assumed, and what the data says

- **"The 55-minute reliability run"**: the run takes 10.0 to 10.4 min (all dispatch runs, 17 to 19 Dec; pull-request runs 9.5 to 15 min). 55 min is only the checker's wait limit (`DEFAULT_WAIT_MINUTES`).
- The run is done **twice per release** (rows 6 and 9) and **after** CI, never alongside it.
- Pre-push is dominated by Go tests of the affected packages (step 9), not by the CI tool tests (step 4).
- On this PC `core.autocrlf=input`, so local pre-push sees LF like the Linux fast gate; only the Windows jobs of full CI (after the merge) see CRLF.

## Changed in this pass

1. **Reliability evidence carried across the promotion rebuild** (`tools/release/check-blackbox-reliability.mjs`). A verified run is reused for a tree that differs from the run's tree only in `web/dist/`, `cmd/unravis-setup/ui/`, `cmd/unravis-lite/ui/` (exact case, `git diff -z --no-renames`, so a rename into those folders lists its old path and is refused). Every other rule stays: `workflow_dispatch`, owner as the triggering actor, 7-day window, success, evidence artifact downloaded and validated against the candidate tree's `expectations.json`. An exact tree wins over a carried one. Any diff error, empty diff or missing diff function means no carry (it falls back to dispatching, as before). The reason text names both trees.
   - Why it is sound: the workflow builds `./cmd/unravis-blackbox` and runs `tools/blackbox-reliability`; a guard in `tools/release/test-check-blackbox-reliability.mjs` runs `go list -deps` for the binary and fails if any package lives in, or embeds from, those folders, and fails if the harness scripts or the workflow name them.
   - Tests: 21 new cases (carry hit; refused for recorder Go code, expectations, a scenario, the workflow, `go.sum`, `Web/Dist` case variant, `web/dist2`, `..` and backslash paths, `web/src`, a rename; fail closed on diff error, empty, non-list, no diff function; every metadata rule still applies to a carried run; a carried run with a failing scenario is refused; exact beats carried). Defect injection: five mutants (matcher accepts anything, case-insensitive matcher, carried run skips the evidence check, diff error treated as a carry, a harness script that names `web/dist`) each make the suite fail.
   - Real data, no dispatch: with rc.95's own master run hidden, the checker run against master `b8c44bed3` returned `verified run 50152504034 (29 scenarios ok) for tree 02f5aac..., carried to tree ffc5b3a...` in 4.8 s. All five promotions checked since 15 Dec (PRs 1120, 1123, 1134, 1157, 1185; master merges `4bf4c3a`, `f907955`, `ad9d8a7`, `0755cf4`, `b8c44be`) differ from their develop tree only in those three folders, so each would have carried.
   - Consumers checked: Release.ps1 only records the run id in its audit (`reliabilityRun`); nothing later compares that run's commit or tree with the released commit, so a carried run does not fail a later step. `Test-Release.ps1` was run after the change (see below).
   - Saving: **measured 10.4 min** (rc.95 row 9) of work removed from every release; the release path above goes from 52 to about 42 min. Not yet in effect for rc.96: its Release.ps1 runs from master, which does not hold this change.
2. **CRLF web tests in the fast gate** (`.github/workflows/fast-gate.yml`, job `web-crlf`, gated by `fast-build`). When a pull request touches the web scope, the same `npm test` runs again on a checkout converted with `core.autocrlf=true` (what the Windows runner has), in parallel with `web`. The step fails if `web/package.json` has no CR after the conversion, so it cannot silently repeat the LF run.
   - Proof: the parent of `ebf9bd6` (before the fix) fails `web/tests/blackbox.status.thispc.test.cjs` on a CRLF checkout (10 pass, 1 fail: "HOTFIX-TRUST the form is wired ...") and passes on LF (11 of 11), which is why the fast gate let it through; `ebf9bd6` passes on CRLF. The whole web suite at develop `84524a8` on a CRLF checkout in a Linux `node:22.23.5` container: 5,135 of 5,138 pass in 69 s; the 3 others read `git show` and failed only because the container could not reach the worktree's git folder; on a real CRLF checkout with git they pass (38 of 38 in `help.test.cjs`, `helpGuide.test.cjs`). `tools/ci/test-fast-gate-jobs.mjs` now runs the gate script with every `web-crlf` result (only success passes) and has mutants for leaving the job out of `needs` and not reading its result.
   - Saving: **estimated** one red develop CI cycle (about 12 min of CI plus a fix PR) each time this class of defect happens; on 19 Dec it cost two cycles during the rc.96 cut. Wall time of the fast gate: unchanged (about 2.5 min in parallel with an 8.5 min Windows job).

## Not done (ranked by measured size)

| Lever | Measured | Next step |
|---|---|---|
| Promotion PR re-runs full CI on a tree equal to the tested develop tree except the generated folders (row 7) | 17.9 min per release (rc.95) | Carry the develop push CI result to the promotion PR under the same three-folder rule, keeping `check-dist` and the build of the generated files; it changes what master's required check proves, so it is the owner's call |
| Run the reliability harness when the develop push CI starts, not after it (row 6) | 10.0 min on every promotion | Accept a `push` run on develop in the checker, or have the rc slot dispatch at the push; needs a look at the actor rule (a push run's actor is the merger) |
| Status-screen gate report stage on a reused run | 23 to 26 min per one-state fix | Profile `report` (it is not capture: capture was 30 s in gate7) |
| BL-1209 closure map and content-keyed carry | 61 to 84 min per shared-file change | as specified in `docs/BACKLOG.md` BL-1209 |
| Go test shard balance in ci.yml | shard 1 10.7 min, shard 4 5.8 min | `tools/ci/refresh-go-weights.mjs`; first check shard 1 is not one indivisible package |
| Pre-push step 9 | median about 6 min | memo by package content (the tool-test memo already does this for step 4) |
| Flakes that turn develop red | `go-race` `TestPromoteWhenHealthy_WritesAfterDelayWhenRunning`; fast-gate `ci-tools` `test-continuity.mjs` "frozen worker" (develop 84524a8, 10:13) | record in `docs/ci/flaky-tests.txt`, fix the timing |
| Automatic rc every 2 to 3 hours as packets | | BL-1214 |
