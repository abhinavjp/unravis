# RC pipeline timings (the table every speed-up is measured against)

Goal (nachi, 13 Dec 2026): the routine RC, merge to promote to build to sign to tag to auto-update, in under 10 minutes, then toward seconds, with no mandatory check skipped and no weaker evidence. Rule that gets there: **a check is a function of a tree; its pass is stored under the tree's hash and asked for, not re-run.** Every row below says where its time goes and which change removes it. Numbers are measured; "target" is what the change should reach and is replaced by a measured number when it lands.

## Release.ps1, last six releases (seconds, from `%LOCALAPPDATA%\Unravis\release\audit.jsonl`)

| Release | Start to CI green | Preflight | Tag to built (GitHub build) | Built to published | Feed | Verify | Total |
|---|---|---|---|---|---|---|---|
| rc.84 | 1333 | 45 | 302 | 61 | 32 | 158 | 1936 |
| rc.85 | 2056 | 178 | 346 | 141 | 48 | 187 | 2963 |
| rc.86 | 831 | 51 | 328 | 65 | 38 | 345 | 1664 |
| rc.87 | 820 | 68 | 355 | 68 | 29 | 328 | 1674 |
| rc.88 | 1465 | 66 | 366 | 66 | 29 | 139 | 2138 |
| rc.89 | 927 | 77 | 372 | 74 | 28 | 248 | 1734 |

Median total 1,900 s (about 32 min). "Start to CI green" is 14 to 34 min and is **not CI**: the master CI run reuses the develop tree proof and finishes in about 70 s (run 48735834160: `changes` 32 s, `build` 20 s). It is the completeness check (12.6 min, every item test) plus the click matrix, run in Release.ps1 before it looks at CI. The GitHub release build is a steady 5 to 6 min; verify-release is 2.3 to 5.7 min.

## Everything between "develop is final" and the tag (rc.90, 13 Dec, from `RELEASE-TRAIN-TIMES.md`)

| Stage | Where it runs | Measured | Why it takes that long | Change | Status |
|---|---|---|---|---|---|
| Screen gate, full capture | PC | 44 to 72 min per run, three runs for rc.90 | captured all ~11,000 states every time; reuse never matched a real report (fixture compared with a theme the report does not store) | PR 988: reuse that matches, clean-PASS reuse from an unclean baseline, capture-code hash, seal | open, held until rc.90 tags; replay on the real report: 5,351 of 6,497 base states match |
| Completeness check | PC, twice with tests (Promote, Release); Prepare ran them too until BL-1265 | 12.6 min each | every item test, whole tree | PR 991: pass stored per tree; Promote and Release hit when the tree is the same (the release commit's tree equals develop's: checked for rc.89, `git diff` of the two trees is empty) | open, held |
| Click matrix | PC, Promote and Release | about 2 to 3 min each | three Playwright specs | PR 991: same stored pass | open, held |
| Prepare-WhatsNew | PC | about 40 min | build, browser install, capture, even for words-only notes | PR 991: words-only notes skip all of it; `Invoke-WhatsNewWatch.ps1` runs it after the merge instead of at release time | open, held |
| CI-tool tests (pre-push step 4) | PC | 264 s median | 143 test files, cold per worktree | PR 985 (merged): pass sharing across worktrees, 90 of 143 skipped in a fresh worktree; 199 s to 180 s wall | merged |
| Master CI | GitHub | 70 s with tree proof | already reused | none needed | done before |
| GitHub release build | GitHub | 5 to 6 min | full build on the tag | target: build once on develop's tree, promote the same bytes | not started |
| Verify-release | GitHub | 2.3 to 5.7 min | clean-machine style checks of the published files | target: start while the feed update runs | not started |
| Completeness and click matrix, second time | PC, Preflight of Release.ps1 | 25 to 31 min (rc.98 to rc.100) | the promoted tree is new to the store | BL-1314: `rc-cadence.mjs` queues packet `verify-ahead-<sha12>` right after the gates; `Invoke-VerifyAhead.ps1` stores the passes, the release step waits at most 45 min for a pass that is already running | built, not yet seen in a real release |

## Where the time goes after the queued changes

Critical path for a routine RC once every pass for the release tree already exists: promote commit (seconds), tag, GitHub build 5 to 6 min, publish 1 min, feed 0.5 min, verify 2 to 5 min: about 10 min. Everything before the tag moves off the path by being done **when the change merges to develop** (verify-ahead), not when someone asks for a release. The remaining 10 minutes are the build and verify; they go next.

## Not measured yet (blank on purpose)

Waiting time between stages (who starts the next stage and when), tokens per release, PC CPU and memory per stage. The audit log has no per-stage CPU; this file gets those columns when the first stage-timing collector lands.
