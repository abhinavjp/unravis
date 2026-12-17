# External workstream progress

## Current authority and state

2026-12-17 (later, Claude cloud session): nachi asked to fix every issue the review found, then open and merge the PR. BL-630 (count cumulative capped at 10; refused crash folder never read; setup warning instead of failure; readers ignore unknown keys; crash report out of the v:1 sidecar) and SWP-1129-1 (review written down, deterministic M1 test) are fixed and integrated. BL-710 gained flag-wiring tests and the marker token in result.json; BL-806's G4 citation is corrected. develop `d08fa3b2e` is merged in. A fresh reviewer read the whole diff: no MUST, its five SHOULDs fixed. Linux build, vet, Windows cross build and vet, tests and race pass; Windows-only tests not run here. Backlog lines say "Merged: PR #1178" and what still needs a live check. Review: see the PR description.

2026-12-16: the user explicitly instructed: "create all patch and keep commit we will sort access later start and finish the work". Local implementation, task commits and integration now proceed without a published claim. **Local implementation proceeds.** A later PAT validated as colleague `abhinavjp`; its Git push dry-run passed and gh stored it in the Windows keyring. The user explicitly confirmed using that account. Publication followed on 2026-12-17: `external/integration` was pushed and draft pull request #1178 was opened. No develop/master merge, force push, tag, release, live-server/database write or GitHub settings change is authorized.

Local integration: `external/integration`, pushed with the gated tree `0564bf77a` and evidence-only commits after it; draft pull request
#1178 into `develop` (https://github.com/abhinavjp/unravis/pull/1178). Current merged upstream: `origin/develop` `683a5e397`. All 14
original IDs remain reserved to `external` through 2026-12-30. The new `external-2` reservations are NOT ours. Authentication evidence:
`external/evidence/authentication.txt`; no token is stored in project files or memory (the user-authorized token is in gh's Windows
keyring). A push needs `-c credential.helper= -c credential.helper='!gh auth git-credential'`: the machine's Git Credential Manager
holds a credential for `shahnachiketdipak-coder`, which this repository refuses with 403.

2026-12-17: the three delegated agents (BL-630, BL-CF-05, BL-806) stopped on the remote inference allowance before reporting; the user
instructed to continue with the session's own credits and to stop when they run out. Their uncommitted work was reviewed and finished
here, not assumed. Five items are integrated and published in the draft pull request: SWP-1126-5, BL-806, FID-17, BL-710 and BL-CF-05.
The complete gate was run four times on the integrated tree (`external/evidence/gate-integration-runs.md`); the run the pull request
reports ended `NOT ready to push` with step 9 failing in two packages this workstream does not touch. No gate is recorded as passed.

## Items

Branches below are planned until their creation/commits are recorded. Primary A/B/C can proceed in independent worktrees; shared-file items finish/integrate before starting the next. Reserve begins only when every primary item is done or blocked.

| ID | Status | Branch | Last item commit | Evidence | Next step / not proven |
| --- | --- | --- | --- | --- | --- |
| BL-630 | implemented; both reviews done (one MUST, seven SHOULDs); the fix round is checkpointed and pushed, not integrated | external/bl-630 | 19aba1c08 | `.forge/bl-630/{notes,red-tests,green-tests,green-race,race-blackbox-diagnostic,review-tests,review-race,review-fixes-build,review-fixes-vet}.log`, `review-adversarial.md`, `review-security.md` | the review documents say every finding was fixed; on the checkpointed state `go build ./...`, `go vet` and `go test -count=1` on `internal/blackbox` (91.930 s), `internal/bbsql` (69.863 s) and `cmd/unravis-blackbox` (52.438 s) are ok; nobody has checked the findings one by one against the code; no gate has run on this branch; then merge develop, integrate, gate |
| BL-710 | integrated and published; both reviews done, their findings fixed, the gate's lint findings fixed | external/bl-710 | f0571a15c | `.forge/bl-710/{notes,red-tests,green-tests,red-review-fixes,green-review-fixes,green-package}.log`, `review-adversarial.md`, `review-security.md` | `go test ./internal/blackbox/ -count=1` is ok after the lint fix; the `-race` run ends on the baselined footprint test and a checkptr fatal at `resolve_map_windows.go:126`, neither in this item's code; not proven: no real update, no killed helper, no test server |
| SWP-1129-1 | implemented; adversarial review done (one MUST: a scheduler race that makes the starting sample carry the catalogue) but never written into the worktree; the fix round is checkpointed and pushed, not integrated | external/swp-1129-1 | bcb573990 | `.forge/swp-1129-1/{notes,red-tick-waits,red-walk-panic,footprint,green-tests,green-race}.log` | the review's findings were relayed to the fix agent and are listed in `external/HANDOVER.md`; on the checkpointed state `go build ./...`, `go vet ./internal/blackbox` and `go test -count=1 ./internal/blackbox` (88.974 s) are ok; whether the checkpointed code answers the findings has not been checked; the `-race` log was not repeated; no gate has run on this branch |
| BL-CF-05 | integrated and published; both reviews done and their findings fixed | external/bl-cf-05 | 5af900bb0 | `.forge/bl-cf-05/{notes,go-red,web-red,go-green,go-full,go-race-cas,go-race-whole-package,web-green,e2e-green,web-review-fixes,go-review-fixes}.log`, `review-adversarial.md`, `review-security.md` | whole `internal/server` package ok (273 s), seven affected Playwright specs 59 passed / 1 skipped, CAS tests green under `-race`; the whole-package `-race` run dies on a checkptr fatal in `internal/discover` (untouched); not proven: no second browser profile, no live server |
| SWP-1126-5 | integrated and published; reviewed twice, delta re-reviewed | external/swp-1126-5 | 6744e19ce | `.forge/swp-1126-5/{red,green}-windows.log`, `review-*.md`, `gate-prepush-lf-first-run.log`, `gate-result-first-run.json` | its own first run failed only step 9, which this branch cannot affect (it changes no Go file and the failing tests' blobs are identical to develop); the integrated gate run covers it; not proven: no minion, no junction, no live ACL |
| FID-17 | integrated and published; reviewed twice | external/fid-17 | 59ce791d3 | `.forge/fid-17/{notes,red-*,green-*,packages,race,vet}.log`, `review-adversarial.md`, `review-security.md` | covered by the integrated gate run; needs nachi: an explicit "recorder could not be understood" state would be a visible change |
| BL-806 | integrated and published; documentation done, independent review done and fixed | external/bl-806 | 2062d779e | `.forge/bl-806/{notes,verify.mjs,red.log,green.log,primary-sources.md,review-independent.md,gate-prepush-lf-first-run.log,tool-prepush-result-alone.log}` | its own two runs failed only step 9, on a branch that changes no Go file, and named a different set of tests each time; not proven: no server, every row stays NLV |
| SWP-1125-1 | reserve waiting | external/swp-1125-1 | none | full requirement read | verify merged rate/ledger limits; finish only remaining gaps; security review |
| SWP-1125-3 | reserve waiting | external/swp-1125-3 | none | full requirement read | verify merged TTL/rate limits; remaining UI needs prototype approval |
| SWP-1206-2 | reserve waiting | external/swp-1206-2 | none | full requirement read | bounded manifest-only tray glance; before/after measurement |
| BL-712 | reserve waiting | external/bl-712 | none | full five-gap requirement read | reproduce a-d first; e needs standalone prototype, product unchanged |
| BL-750 | reserve waiting | external/bl-750 | none | full requirement read | no path zero-write in legacy sweep; real Windows junction test |
| SWP-1206-5 | reserve waiting | external/swp-1206-5 | none | full requirement read | anchored Mongo credential write and Windows junction/race proof |
| BL-714 | reserve waiting | external/bl-714 | none | full three-gap requirement read | encrypted ZIP denial; remove no-op; deterministic liveness test |

Backlog remains unchanged and open: no item is ticked. Five items are integrated and published in draft pull request #1178 (SWP-1126-5,
BL-806, FID-17, BL-710, BL-CF-05); the gate on that tree is not a pass (`external/evidence/gate-integration-runs.md`). BL-630 and
SWP-1129-1 are not integrated: their review-fix rounds stopped part-way, the state is checkpointed and pushed on `external/bl-630` and
`external/swp-1129-1`, and nothing in those rounds is claimed as verified here. `external/HANDOVER.md` says what the next person has to
check.

## Setup and baseline already established

Session-local Go 1.27.5, Node 22.22.0, gcc and Playwright 1.65.2/Chromium are available under `../toolchains`; web dependencies are installed in the integration worktree. Restore Bash paths with `export PATH="$PWD/../toolchains:$PWD/../toolchains/go/bin:$PWD/../toolchains/mingw64/bin:$PATH"`. Set `PLAYWRIGHT_BROWSERS_PATH` to the absolute `../toolchains/browsers` path. Worktrees need their own dependencies (or a verified shared setup). Node v22.23.5, the version every CI job pins, is under `../toolchains/node-22.23.5/node-v22.23.5-win-x64` and must come first on the PATH for a gate run: v22.22.0 fails six web tests on an untouched checkout of develop (`external/evidence/gate-step12-node-version.md`). A worktree's `web/node_modules` can be a directory link to the integration worktree's, but the target must be an absolute path — a relative one silently resolves inside the worktree and the gate then skips step 12.

Go/gcc archive hashes were verified against official/download-asset metadata: `external/evidence/toolchain-verification.txt`. The initial selected race configuration command compiled but ran **no tests**; `race-toolchain-compilation-only.log` is not concurrency evidence. No Playwright spec has run yet.

Clean develop prepush rejected an empty diff (`baseline-develop.log`). The first claim gate was behind upstream; merged it, then the full gate timed out after 1,200,000 ms at the affected-package test step. `claim-prepush-ended-early.log` is NOT a pass; `claim-prepush-stale-result.json` remains stale/running and cannot attest a gate.

The complete integration gate was then run to the end (`external/evidence/integration-claim-complete-gate.log`): steps 4 and 9 FAILED,
everything else was ok or skipped because this branch changes no Go, module or web file. Both failures were reproduced on a clean
detached checkout of the gate's base `a0869d662`; see `external/evidence/gate-failures-clean-develop.md`. No baseline entry was added
and no check was weakened.

**Step 4 is a line-ending artefact of this machine, not a defect** (`external/evidence/gate-step4-is-checkout-eol.md`): the three
failing CI-tool self-tests fail on a CRLF checkout (`core.autocrlf=true` here) and pass on an LF checkout of the same commit
`f870063c8`. The gate is therefore run for each packet in a detached LF worktree at the packet's committed HEAD. No git
configuration was stored or changed; the LF worktrees were created with a one-shot `git -c core.autocrlf=false worktree add`.
Step 9's four "new failures" are runtime/environment failures, not line endings: `TestKillDuringWriteReopens` fails twice on clean
develop, and the three packages pass on one clean run and fail on the next only because Windows refused to start the test binaries.
Re-run on a clean **LF** checkout of `origin/develop` `f870063c8` (`external/evidence/gate-step9-lf-clean-develop.md`):
`TestKillDuringWriteReopens` fails there too with the same file-mapping message, and `internal/pipesec`,
`internal/remote/sshdirect` and `internal/setup` pass (3.380 s, 21.378 s, 614.783 s).

On 2026-12-17 the same two packages, `internal/pipesec` and `internal/remote/sshdirect`, failed a gate run on the integrated tree with
`fork/exec …pipesec.test.exe: Access is denied`. Run back to back, an untouched checkout of `origin/develop` `2b99a1fbf` failed the same
way minutes after passing alone twice and in a whole-repository run (`1 failing, 39 in baseline, 0 new`): the tree did not change, the
host did (`external/evidence/gate-step9-process-start.md`).

Three CI-tool failures reproduced three times on clean `37c37ff13`:

| Command | Observed failure | Evidence |
| --- | --- | --- |
| `node tools/ci/test-fast-gate-jobs.mjs` | mutation unchanged with CRLF workflow text | `external/evidence/clean-fastgate-{1,2,3}.log` |
| `node tools/decisions/test-decisions.mjs` | JSON SyntaxError at position 2743 | `external/evidence/clean-decisions-{1,2,3}.log` |
| `node tools/factory/watchdog/test-watchdog.mjs` | installer sweep import closure assertion | `external/evidence/clean-watchdog-{1,2,3}.log` |

Do not fix unrelated CI tooling, add baselines or weaken checks. Complete the gate; the user's clean-develop exception is usable only with reproduced residual failures and all other required checks completed. The supplemental primary-package baseline was stopped; its partial results are not a pass. Independent review of the old documentation-only checkpoint found no new MUST defect; two SHOULDs fixed (`checkpoint-review.txt`). This is not product review.

## Reuse and scope notes

- BL-630: reuse `internal/crashlog`, keep raw dumps private under `sql/crash`; local SQL status only, not fixed HTTP /status or recording manifest. Preserve count/newest through tick/stop writes; mark only after durable status. Explicitly handle SQL relocking's subfolder refusal, reparse/hardlink protection and pinned virtual account ACLs. No production caller of `NewSQLPublisher` was found; do not silently fix unrelated parents.
- BL-710: reuse `service_update.go` verified swap/rollback and `selfupdate.go` one-retry guard; replace marker-age guess with bound helper outcomes. No tools/release change.
- SWP-1129-1: bounded 5,000-entry scanner is already merged; only remaining isolation/measurement, not a second scanner. Do not let a busy host stop core recording.
- BL-CF-05: immutable host JSON/schema stays unchanged; serialize expected-revision check with save. Thread revisions per read/modify/write operation, not a global tab ETag; wizard and discover share existing logic. No new screen or route needed.
- SWP-1126-5: the requirement explicitly calls for second-colon denial (including wildcard validator) and documenting non-user-writable log roots, not a new minion traversal feature.
- FID-17: use `blackbox.RecorderCapabilities()` as the vocabulary; reject unknown words at the recorder-to-app boundary.
- BL-806: catalogue already exists. Primary-source research at FRK `94c281ae29c042330ccf71246090bc4267caae7c` proposed 21 yes / 45 partly / 34 missing numbered collection rows; NOT yet independently checked or a committed re-score. Collection, diagnosis, readback and live proof are separate. Only SQL matrix section changes; unmerged `claude/bbx-sqlread` overlaps it.

## Per-item pipeline and completion

Start each factory item with executor external, commit `.forge/<id>/`, write notes/acceptance/failure states/reuse/plan before code. Test first and preserve the actual failure without the patch. Run targeted Windows tests and race for new concurrency; full prepush with real evidence; fresh adversarial independent review and a separate security review for credentials/deletion/network input/updates. Fix findings, rerun, merge updated integration into task, then `--no-ff` integrate and rerun impacted tests. No manual state.json edits; dispatcher attestations including packets-verified remain unrecorded.

Every behavior change answers backend/UI reachability, CLI/MCP/Code mode, Help/What's New, security/footprint and Windows, with commands/results or a specific N/A. New/visibly changed screens require nachi's standalone HTML prototype approval and stay unreachable or unchanged until then. No generated web folders or new baseline/known-failure entries. Tick no backlog item without actual live/reachability proof. Unfinished patches remain on task branches or unreachable. Final report includes all 14 statuses, evidence, unproven parts and needs nachi; PR remains pending access.
