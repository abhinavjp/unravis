# Release train times, rc.90 (13 Dec 2026, UTC)

Measured on the PC (24 cores, resource guard at level "high" during the gate) and on GitHub. Filled in as each step finishes; blank means not finished yet. Feeds `docs/ci/RELEASE-WASTE-LIST.md` and BL-1113.

| Step | Start | End | Minutes | Kind | Note |
|---|---|---|---|---|---|
| Blackbox screen gate, run 1 (screen12, 16 workers) | 10 Dec night | | 44 | exec | 635 FAIL = Windows-first sign-in list (prototype amended), 72 MISSING |
| Screen gate, run 2 (screen13, 10 workers) | | | 72 | exec | 65 FAIL, 78 MISSING, 0 uncovered |
| Offline replay of the 65 FAIL states (instead of a run) | | | under 1 | exec | proved 0 left; saved one browser run |
| Screen gate, run 3 (screen14, 16 workers, final) | 12:26 | about 13:19 | 53.4 | exec | 10964 states PASS; capture summed over lanes 703 min, diff 46 min; full run because an `approved` flag flip changed the gate-code hash (reused 0, recaptured 10964, 31 retried, all recovered) |
| Pre-push, note-only PR 982 (13 steps) | about 12:27 | 12:31 | about 4 | exec | step 4 (CI-tool tests) is most of it |
| GitHub fast-build, PR 982 | 12:31:51 | 12:36:44 | 5 | wait | merged 12:37:21 |
| Completeness check with every item test (Prepare-WhatsNew dry run) | 12:37 | about 13:13 | 36 | exec | under gate load; Go 1.27.4 vs go.mod 1.27.5 and 90 s test cap gave 62 false open questions |
| Wait for Proton Pass sign-in (owner) | 12:54 | 12:58 | 4 | idle | nachi had to log in |
| Verdict review by eye (72 pairs in 24 montages) | about 13:20 | 13:24 | about 15 | exec (me) | tiered attestation under the approved review scope; verdicts written by script, no accept shortcuts |
| Attest | 13:24:35 | 13:24:36 | under 1 | exec | |
| Pre-push, PR 981, try 1 | 13:25 | 13:30 | 5 | exec | FAILED: matrix check (spec cited by no item), gosec G101 in a test |
| Fix of those two (hub job 107215, apply, local checks) | 13:30 | 13:38 | 8 | exec + wait | cloud hub lane |
| Pre-push, PR 981, try 2 | 13:38 | 13:46 | 8 | exec | green; pushed 13:46:49 |
| Prepare-WhatsNew run 1 (completeness from pass cache, build, screenshots) | 13:22 | about 13:27 | about 5 | exec | stopped at push: branch name of the merged earlier rc.90 What's new PR (#957) still on origin; committed locally, pushed under -b |
| What's new PR 986: create, fast-build, merge | 13:42 | 13:47:06 | 5 | wait | fast-build only |
| GitHub checks, PR 981 (24 jobs) | 13:46:54 | 14:12:26 | 25.5 | wait | fast-build green 13:59:04 (12 min); e2e aggregate red (3 doctor specs red on plain develop too), whole workflow re-run once (about 13 min) with the same result |
| Local reproduction of the e2e failure (web build, go build, spec run, develop comparison) | 14:15 | 14:25 | about 10 | exec | proved failure is on develop, not in 981 |
| Merge of PR 981 | 14:25:10 | 14:25:10 | 0 | | squash by abhinavjp |
| Drift gate | 14:26 | 14:26 | under 1 | exec | no strikes |
| Promote-Develop attempt 1 | 14:26 | 14:28 | 2 | exec | refused: 9 What's new notes from 981 waiting; no builds ran |
| Prepare-WhatsNew run 2 | 14:28 | 14:35 | 7 | exec | refused by completeness: 6 e2e items failed (demo exe built from the committed web files, which are stale on develop), 1 R5 (BL-1100 tagged backend only, named in the rc.90 notes) |
| Diagnosis: stale web files, BL-1100, BL1018 titles, BL-1108 doctor spec | 14:35 | 14:55 | 20 | exec (me) | fresh web build + exe, 40 + 17 spec runs; hub job 107229 for title rename |
| Pre-push + PR 993 for the data fixes (BL-1100 tag, BL-1018 titles) | 14:54 | 15:10:40 | 16 | exec + wait | prepush, fast-build, squash merge |
| Wait for Harden thread: doctor spec fix PR 992 | 14:58 | 15:00 | 2 | idle | merged 15:00 |
| Prepare-WhatsNew run 3 (fresh exe) + PR 994 fast-build + merge | 15:10 | 15:19:39 | 9.5 | exec 5 + wait 4 | run 15:12-15:15, PR 994 merged 15:19:39 |
| Promote-Develop (drift gate, completeness, dist rebuild, promote PR 995, full CI, merge) | 15:19 | 15:49:06 | 30 | exec + wait | completeness about 14, dist build + push about 3, build check about 10 |
| Release.ps1: lock, pin, PC work before the tag push (not timed in its log; consistent with a completeness re-run) | 15:50 | 16:18:39 | 28.7 | exec (PC) | master CI itself took 15:49:19-15:52:12 (3 min, reused from run 49128666247); the 26 min gap 15:52-16:18 has no log line, ask the CI thread to timestamp it |
| Release workflow on GitHub (build, smoke x2, draft) | 16:18:39 | 16:25:59 | 7.3 | wait | build 4.9 min, smoke 0.5, draft 0.5 |
| Sign, publish, feed update (PC) | 16:26:07 | 16:27:36 | 1.5 | exec | signing gates 16:26:26, signed 16:27:06, published 16:27:13 |
| verify-release run | 16:27:42 | 16:31:26 | 3.7 | wait | audit: verified + done 16:31:28 |
| TOTAL rc.90, screen gate start to done | 12:26 | 16:31:28 | 245 | | owner clock: from last dispatched work order 11:xx to tag 16:27 |

## Builds and repeated checks in this release (so far)

| What | Count | Detail |
|---|---|---|
| Web build (vite) | 6 | gate exe, Prepare-WhatsNew run 1, my local reproduction x3, fresh exe for the completeness check; Promote built once more (dist), Release built once on GitHub (4.9 min) |
| App exe build (go build) | 8 | gate exe, demo exe by each completeness run (3 so far), Prepare-WhatsNew build.ps1, my local reproductions, fresh exe; Promote and Release build more |
| Completeness check runs | 5 so far | dry run (36 min), Prepare run 1 (answered from the pass cache), Prepare run 2, my 2 local checks; Promote and Release still to come |
| Pre-push runs (13 steps) | 4 | PR 982, PR 981 x2, the data-fix PR |
| Playwright runs | gate 10964 states; 8 shards x 2 on GitHub; local specs 40 + 17 + 26 + 23 + 3 | |
| Signing / verify | 1 sign, 1 verify-release | sign 40 s, verify 3.7 min |

Finding (data, for the CI-speed thread): the completeness check's pass cache is keyed on the test file bytes and the changed-files digest, not on the exe or web build under test. Run 1 therefore passed the six screen items from a cache made against the stale web files; run 2 (no cache) failed them. The same web files are stale on develop for every checkout, because develop does not commit them (Promote rebuilds them), so any e2e item run before promotion tests an old screen.

## Per-state evidence reuse: design to hand to the CI-speed thread

Goal: a fix to one state should not force 11,000 captures. Sound rule (same standard as today, per state instead of per run):

1. A previous clean verdict is reused for a state only when all three hold: the state's own prototype `pairHash` is unchanged, its built-side input hash is unchanged, and the capture-path code hash is unchanged. Any difference recaptures the state.
2. The built-side input hash: the files the built page reads for that screen (`deps.mjs` classification already maps files to screens) plus the build commit's tracked tree for them. A file the classifier cannot place counts as "all".
3. The capture-path code hash must exclude fields that cannot change a capture: `approved` and `note` of a deviation. It must include `scope`, `kinds`, `pattern`, `after`, because `coverDeviations` runs inside capture and decides whether the picture check runs (`gate/capture.mjs:15-17,156,176`). Today any edit to any gate `.mjs` file (`gate/incremental.mjs:12-25`) forces a full run; flipping DEV-23 `approved` cost a 44 minute run.
4. Attestation still needs a complete, clean report built from verified-reused plus freshly captured states, every verdict current for its pictures, and the same `check-fidelity-attest.mjs` checks (that file is CI-owned: change it only through the CI thread).
5. Tests wanted: (a) a changed state (prototype pair, built input or capture code) is never reused; (b) mutation test: a baseline whose pictures, hashes, report or verdicts were altered after the run is refused and the state is recaptured; (c) a baseline with FAIL or MISSING states may supply its PASS states but never its FAIL or MISSING ones (today any non-clean baseline blocks all reuse, `incremental.mjs:41-50`, which made the fix loop 250 minutes); (d) the unchanged-inputs run reproduces the full run's report byte for byte except timings. The last rule relaxes one approved on 7 Dec, so it needs nachi's go.
6. Built pictures are not byte-stable (between screen12 and screen13, 1,808 states with the same path and fixture had a different built hash, 1,543 of them with the same status and diff shape), so reuse must key on inputs, not on picture bytes.
