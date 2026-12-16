# External workstream progress

## Current authority and state

2026-12-16: the user explicitly instructed: "create all patch and keep commit we will sort access later start and finish the work". Local implementation, task commits and integration now proceed without a published claim. **Local implementation proceeds.** A later PAT validated as colleague `abhinavjp`; its Git push dry-run passed and gh stored it in the Windows keyring. The user explicitly confirmed using that account. Actual publication remains pending a completed applicable gate; the dry-run is not proof of an actual write. No develop/master merge, force push, tag, release, live-server/database write or GitHub settings change is authorized.

Local integration: `external/integration`. Current merged upstream: `origin/develop` `a0869d662`; integration merge `7aa5da427`. All 14 original IDs remain reserved to `external` through 2026-12-30. The new `external-2` reservations are NOT ours. No remote integration branch or PR exists. Authentication evidence: `external/evidence/authentication.txt`; no token is stored in project files or memory (the user-authorized token is in gh's Windows keyring).

2026-12-17: the three delegated agents (BL-630, BL-CF-05, BL-806) stopped on the remote inference allowance before reporting; the user
instructed to continue with the session's own credits and to stop when they run out. Their uncommitted work is still in the three
worktrees and is being reviewed and finished here, not assumed. The complete integration gate ran once and did **not** pass: steps 4 and 9
fail for reasons reproduced on a clean checkout of the gate's base (`external/evidence/gate-failures-clean-develop.md`). Nothing is
published; no gate is recorded as passed.

## Items

Branches below are planned until their creation/commits are recorded. Primary A/B/C can proceed in independent worktrees; shared-file items finish/integrate before starting the next. Reserve begins only when every primary item is done or blocked.

| ID | Status | Branch | Last item commit | Evidence | Next step / not proven |
| --- | --- | --- | --- | --- | --- |
| BL-630 | agent stopped; work in worktree | external/bl-630 | 7909c4385 (plan commit) | reservation; source trace; .forge/bl-630; uncommitted source and tests in the worktree | review the uncommitted diff, finish tests, independent + security review, gate |
| BL-710 | queued after BL-630 | external/bl-710 | none | reservation; source trace | durable helper outcome/reconciliation; tests, security review and gate |
| SWP-1129-1 | queued after BL-710 | external/swp-1129-1 | none | merged bounded scanner; historical footprint | remove remaining tick scan; before/after footprint; race |
| BL-CF-05 | agent stopped; work in worktree | external/bl-cf-05 | a9cfeac77 (contract + red tests) | host PUT/queue/caller trace; .forge/bl-cf-05; uncommitted source and tests in the worktree | review the uncommitted diff, finish tests, independent + security review, gate |
| SWP-1126-5 | implemented and reviewed; not integrated | external/swp-1126-5 | 99c3d0a94 | `.forge/swp-1126-5/{red,green}-windows.log`, `review-adversarial.md`, `review-security.md` | prepush on the task branch, then integrate; not proven: no minion, no junction, no second review pass over the review fixes |
| FID-17 | implemented; package tests running | external/fid-17 | 881ab9887 (red) + implementation in the worktree | `.forge/fid-17/{red,green}-server.log`, `{red,green}-blackbox.log`, `notes.md` | commit the implementation with its logs, independent + security review, gate, integrate |
| BL-806 | agent stopped; work in worktree | external/bl-806 | 409cebb58 (factory registration) | existing catalogue; primary-source research; .forge/bl-806; uncommitted doc edits and verifier in the worktree | check the re-score against the pinned sources, keep only the small SQL matrix edit, review |
| SWP-1125-1 | reserve waiting | external/swp-1125-1 | none | full requirement read | verify merged rate/ledger limits; finish only remaining gaps; security review |
| SWP-1125-3 | reserve waiting | external/swp-1125-3 | none | full requirement read | verify merged TTL/rate limits; remaining UI needs prototype approval |
| SWP-1206-2 | reserve waiting | external/swp-1206-2 | none | full requirement read | bounded manifest-only tray glance; before/after measurement |
| BL-712 | reserve waiting | external/bl-712 | none | full five-gap requirement read | reproduce a-d first; e needs standalone prototype, product unchanged |
| BL-750 | reserve waiting | external/bl-750 | none | full requirement read | no path zero-write in legacy sweep; real Windows junction test |
| SWP-1206-5 | reserve waiting | external/swp-1206-5 | none | full requirement read | anchored Mongo credential write and Windows junction/race proof |
| BL-714 | reserve waiting | external/bl-714 | none | full three-gap requirement read | encrypted ZIP denial; remove no-op; deterministic liveness test |

All three primary worktrees were created and their factory registrations committed. The delegated agents stopped before reporting, so no
agent result is claimed: their worktrees hold uncommitted changes that are reviewed here before anything is committed or integrated.
Backlog remains unchanged/open. No item gate, review, integration or live verification is claimed for BL-630, BL-CF-05 or BL-806.

## Setup and baseline already established

Session-local Go 1.27.5, Node 22.22.0, gcc and Playwright 1.65.2/Chromium are available under `../toolchains`; web dependencies are installed in the integration worktree. Restore Bash paths with `export PATH="$PWD/../toolchains:$PWD/../toolchains/go/bin:$PWD/../toolchains/mingw64/bin:$PATH"`. Set `PLAYWRIGHT_BROWSERS_PATH` to the absolute `../toolchains/browsers` path. Worktrees need their own dependencies (or a verified shared setup).

Go/gcc archive hashes were verified against official/download-asset metadata: `external/evidence/toolchain-verification.txt`. The initial selected race configuration command compiled but ran **no tests**; `race-toolchain-compilation-only.log` is not concurrency evidence. No Playwright spec has run yet.

Clean develop prepush rejected an empty diff (`baseline-develop.log`). The first claim gate was behind upstream; merged it, then the full gate timed out after 1,200,000 ms at the affected-package test step. `claim-prepush-ended-early.log` is NOT a pass; `claim-prepush-stale-result.json` remains stale/running and cannot attest a gate.

The complete integration gate was then run to the end (`external/evidence/integration-claim-complete-gate.log`): steps 4 and 9 FAILED,
everything else was ok or skipped because this branch changes no Go, module or web file. Both failures were reproduced on a clean
detached checkout of the gate's base `a0869d662`; see `external/evidence/gate-failures-clean-develop.md`. No baseline entry was added
and no check was weakened.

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
