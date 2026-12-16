# External workstream progress

Date: 2026-12-16. Integration: local `external/integration`, targeting `develop`. Initial base `0d66333637e0a2f82563db7263f2d3cf472cfad1`; merged origin/develop `37c37ff13fb76bfbb75eb08251d29cc09483cb53`. Claim commit `5d9895e72`; merge commit `56d3fbcf6`.

## Workstream blocked before implementation

**Publication prerequisite is blocked.** Both the configured Git credential and a one-command `gh auth git-credential` helper returned HTTP 403 when pushing `external/integration`. The signed-in account has account-level `push: true`, but actual Git push is refused; the cause is not proven. Strict SSH checking found no trusted GitHub host key, so no SSH authentication was established or used. No authentication settings, Git configuration or host trust were changed. Evidence: `external/evidence/authentication.txt`.

No remote integration branch or draft PR exists (`git ls-remote` returned no matching ref; `gh pr list` returned `[]`). The conditional `gh pr create` was never reached. Consequently the required published claim/progress board cannot be established. **No product implementation, item branches, factory work-item starts, item gates, independent product reviews or integrations have occurred.** All allocated items are blocked at this shared prerequisite, not individually implemented or proven. No claim of end-to-end delivery or green CI.

Follow-up: the user authorized testing/storing a replacement fine-grained PAT. It validated for the same account and was stored using gh's Windows keyring (not a file or memory record), but a Git push dry-run still returned 403. GitHub documents fine-grained PAT contributions to collaborator-owned repositories as unsupported; see the source and redacted results in `external/evidence/authentication.txt`. No actual push or PR creation occurred.

Needs nachi: use browser-based gh authentication or an appropriate classic PAT with working Git push access for `abhinavjp/unravis`, without assuming permission to change repository settings. Enter replacement credentials locally, not in chat; rotate the disclosed token. After that, resume from this board and create the authorized draft PR; do not redo setup or research unnecessarily.

## Completed setup and evidence

- All 14 allocated IDs are merged reservations to `external` through 2026-12-30; `node tools/factory/factory.mjs reserve list`, `external/evidence/reservations.txt`. Read CLAUDE.md, THREAD-GATE section 4, BACKLOG definition of done and PR template. No previous external branch/PR was found.
- Windows Git Bash, Git and gh are available. Session-local Go 1.27.5 and Node 22.22.0 are under `../toolchains`. Go zip SHA-256 `d32fac0b088b92c35df5c230fd5e8a71f3b68c5196c5c53dd349cbcb989e1847` matched Go's official download manifest. Portable gcc archive SHA-256 `db014a73b71907c6c778fd1c938056cddcae9023f89f8dfff7783d9e45baf975` matched its GitHub release asset digest; compiler at `../toolchains/mingw64/bin`. Source URLs, verification commands and observed hashes: `external/evidence/toolchain-verification.txt`.
- `(cd web && npm ci)` passed; `external/evidence/setup-web.log`. `tools/e2e` has no lockfile or declared dependencies, so its requested `npm ci` failed. Used `npm install --no-save --no-package-lock @playwright/test@1.65.2` (the version pinned in tools/screens) and Chromium installation with a session-local browser cache; `external/evidence/setup-e2e.log`. No manifest/lockfile changed. **No Playwright spec ran.**
- Race configuration check: `CGO_ENABLED=1 go test -race ./internal/blackbox -run '^TestReportPrevious' -count=1` exited 0 but explicitly printed **`[no tests to run]`**. It demonstrates compilation/toolchain availability only, not a passed concurrency test. `external/evidence/race-toolchain-compilation-only.log`. No new concurrency was implemented.

## Baseline and gate: not passed

Clean develop at the initial base: `bash tools/ci/prepush.sh` exited 1 because there is no diff beyond develop; every other step was skipped. `external/evidence/baseline-develop.log`. This is not a tested product baseline.

First claim gate fetched a newer develop tip and failed the behind-branch check (`external/evidence/claim-prepush.log`). Merged develop, then ran the full `bash tools/ci/prepush.sh` with no skips on `56d3fbcf6`. It timed out after 1,200,000 ms and was stopped. Log: `external/evidence/claim-prepush-ended-early.log`. Its result JSON still says `running` with initial ended-early steps (`claim-prepush-stale-result.json`); that stale result is not a verdict or a pass.

Before the timeout the log reported steps 1/2/3/13 and vet/sidecar as ok, Go formatting/Windows scan skipped because no Go file changed, and CI-tool step 4 failed (76 commands ok, 3 failed). Step 9 had started without a final result. Remaining Go/web/lint checks are not proven complete. A supplemental unchanged-product `go test -json ./internal/blackbox ./internal/server ./cmd/unravis-blackbox` was stopped after publication became blocked; do not count its partial output as a pass.

All three CI-tool failures reproduced three times on untouched develop `37c37ff13` in `../clean-develop`:

| Exact command | Observed failure | Evidence (runs 1, 2, 3) |
| --- | --- | --- |
| `node tools/ci/test-fast-gate-jobs.mjs` | `Windows job removed: the edit changed nothing, so it proves nothing (update the mutant)`; workflow text contains CRLF | `external/evidence/clean-fastgate-{1,2,3}.log` |
| `node tools/decisions/test-decisions.mjs` | JSON `SyntaxError` at position 2743 in `extractRound` | `external/evidence/clean-decisions-{1,2,3}.log` |
| `node tools/factory/watchdog/test-watchdog.mjs` | `sweep-import-closure-and-installed-layout`: installer must compute the sweep import closure; 13 pass, 1 fail | `external/evidence/clean-watchdog-{1,2,3}.log` |

These are pre-existing Windows check failures, not product regressions from this documentation-only branch. CRLF is directly visible for the first failure; do not assume it explains every failure without further reproduction. No unrelated CI fix, new baseline, known-failure entry or weakened check was added. No fast-build result exists for this branch because publication failed.

## Allocated item status

Evidence key **AUTH** = `external/evidence/authentication.txt`; it proves the shared publication block only. **NONE** = no implementation/test/review/footprint/live proof. Item branch names below are planned, not created.

| ID | Status | Planned branch | Last item commit | Evidence | Not proven / next step | Needs nachi |
| --- | --- | --- | --- | --- | --- | --- |
| BL-630 | blocked | external/bl-630 | none | AUTH; NONE | SQL crash capture/status, private-account Windows tests | working push authentication |
| BL-710 | blocked | external/bl-710 | none | AUTH; NONE | helper outcome and retry reconciliation; interrupted update proof | working push authentication |
| SWP-1129-1 | blocked | external/swp-1129-1 | none | AUTH; NONE | remaining tick isolation and measured before/after | working push authentication |
| BL-CF-05 | blocked | external/bl-cf-05 | none | AUTH; NONE | host lost-update contract and home-start e2e | working push authentication |
| SWP-1126-5 | blocked | external/swp-1126-5 | none | AUTH; NONE | ADS rejection and remote-folder security note/tests | working push authentication |
| FID-17 | blocked | external/fid-17 | none | AUTH; NONE | capability vocabulary filter and regression | working push authentication |
| BL-806 | blocked | external/bl-806 | none | AUTH; NONE | cited check-by-check SQL re-score and review, docs only | working push authentication |
| SWP-1125-1 | blocked | external/swp-1125-1 | none | AUTH; NONE | ledger flooding limit, security review | working push authentication |
| SWP-1125-3 | blocked | external/swp-1125-3 | none | AUTH; NONE | enroll budget/expiry, security review | working push authentication |
| SWP-1206-2 | blocked | external/swp-1206-2 | none | AUTH; NONE | bounded tray glance and before/after cost | working push authentication |
| BL-712 | blocked | external/bl-712 | none | AUTH; NONE | reproduce each unlock/erase gap, security review; UI approval if needed | working push authentication |
| BL-750 | blocked | external/bl-750 | none | AUTH; NONE | login-sweep junction failure and Windows proof | working push authentication |
| SWP-1206-5 | blocked | external/swp-1206-5 | none | AUTH; NONE | Mongo credential junction behavior and Windows proof | working push authentication |
| BL-714 | blocked | external/bl-714 | none | AUTH; NONE | encrypted ZIP and process/no-op regressions | working push authentication |

## Read-only research completed, not implementation or review

Primary A trace: only host startup installs crash capture (`internal/blackbox/host.go:95`); SQL runner proves its locked folder (`cmd/unravis-blackbox/sqlrunner.go:69`) but has no crash adapter. Local SQL crash fields can be separate from the fixed HTTP `/status` contract. Planning must also account for SQL relocking rejecting subfolders (`internal/blackbox/sqlservice_windows.go:615`); `NewSQLPublisher` has no production caller (a source search found only its definition/tests). Do not solve unrelated parent work silently. Existing crashlog grace/pruning and marking-after-durable-write must be tested. No SQL server was contacted.

BL-710 trace: `service_update.go:234` returns no helper outcome; `selfupdate.go:256-295` still uses the 30-minute marker-age stand-in. Reuse the existing verified swap/rollback and one-retry guard; do not touch tools/release.

SWP-1129-1 trace: bounded 5,000-entry scanner is already on develop (`logs.go`); `recorder.go:452` still runs it inline. Do not duplicate the merged scanner; isolate only remaining catalogue work, keep one read in flight and recording independent of host load. Existing footprint document is historical, not this workstream's measurement.

Primary B trace: host PUT still replaces the full map under a lock but has no expected revision; web wizard queue covers one tab only and discover uses its own read/modify/write. The remote requirement expressly needs only second-colon rejection (including wildcard validator) plus documentation of user-unwritable log roots, not a new remote junction traversal implementation. `recorderCapabilityWords` clones unfiltered status capabilities; reuse `blackbox.RecorderCapabilities()` as vocabulary.

BL-806 research: existing 100-row catalogue is present but matrix section 0 still says missing. A research agent checked primary First Responder Kit documentation/SQL at revision `94c281ae29c042330ccf71246090bc4267caae7c` and Microsoft Learn. Its proposed 21 yes / 45 partly / 34 missing collection-row counts are **not independently verified or committed as a rescore**; do not publish them without checking every row. Collection, diagnosis, readback and live proof need separate treatment. qhash readback and blocking/scalar-deadlock readers now exist; SQL file/config/index details remain limited. Eventual matrix edit stays small because unmerged `claude/bbx-sqlread` touches it too.

## Independent checkpoint review

A fresh-context reviewer found no new MUST defect in this documentation-only checkpoint. Two SHOULDs were addressed: checksum source/command provenance (`external/evidence/toolchain-verification.txt`) and a stricter completed-gate publication condition; the PR absence query was also rerun with `--state all` and returned `[]`. Review evidence: `external/evidence/checkpoint-review.txt`. This is a checkpoint review only, not review of any implemented item. At review time, no fresh push was attempted merely because the user asked about PATs. The later explicit authorization to test/store a replacement credential is recorded above; its dry-run also failed and publication remains blocked.

## Resume procedure and boundaries

1. Inspect local/remote branches and any new PR; fetch origin/develop, recheck every external reservation. Never restart an existing item without reading its state.
2. Restore session-local tool paths (Bash): `export PATH="$PWD/../toolchains:$PWD/../toolchains/go/bin:$PWD/../toolchains/mingw64/bin:$PATH"`. Chromium cache: `PLAYWRIGHT_BROWSERS_PATH` set to the absolute `../toolchains/browsers` path. Dependencies are already installed in this worktree.
3. With working push credentials, merge origin/develop (never rebase/force) and rerun full prepush to completion. Push only after a ready verdict, or under the user's explicit clean-develop-failure allowance with every remaining failure reproduced on clean develop and all other required checks completed. Mere disclosure is insufficient; an interrupted/incomplete gate is never a pass and must not be used to justify publication. Then push external/integration and open the draft PR titled `External workstream` into develop with all 14 IDs. No PR URL exists yet.
4. Work primary A/B/C in order; start each factory item with executor external and its own external/<id> branch/worktree. Finish/integrate shared-file items before the next. Reserve begins only once every primary item is done or blocked. Preserve all automatic .forge commits.
5. Test first; real gate evidence; fresh adversarial independent review and separate security review where needed; impacted integration rerun. Dispatcher attestations, including packets-verified, remain unrecorded. Never edit state.json manually.
6. Every changed capability needs actual backend/UI, CLI/MCP/Code mode, Help/What's New, security/footprint and Windows answers. No screen without nachi's standalone-prototype approval; keep it unchanged/unreachable while waiting. Backlog remains open without live/reachability proof.

No product/source/backlog/generated UI file changed. No live customer data, credentials, release command, server/database write, develop/master merge, force push, tag or GitHub settings change occurred. Other executor's allocation and tools/release, internal/cicli, internal/localci, usage status/hourly report were not edited.
