# Release train times, rc.90 (13 Dec 2026, UTC)

Measured on the PC (24 cores, resource guard at level "high" during the gate) and on GitHub. Filled in as each step finishes; blank means not finished yet. Feeds `docs/ci/RELEASE-WASTE-LIST.md` and BL-1113.

| Step | Start | End | Minutes | Note |
|---|---|---|---|---|
| Blackbox screen gate, run 1 (screen12, 16 workers) | 10 Dec night | | 44 | 635 FAIL = Windows-first sign-in list (prototype amended), 72 MISSING |
| Screen gate, run 2 (screen13, 10 workers) | | | 72 | 65 FAIL, 78 MISSING, 0 uncovered |
| Screen gate, run 3 (screen14, 16 workers, final) | 12:26 | | | full run: an `approved` flag flip changed the gate-code hash, so nothing was reused |
| Offline replay of the 65 FAIL states (instead of a run) | | | under 1 | proved 0 left; saved one browser run |
| Pre-push, note-only PR 982 (13 steps) | about 12:27 | 12:31 | about 4 | step 4 (CI-tool tests) is most of it |
| GitHub fast-build, PR 982 | 12:31:51 | 12:36:44 | 5 | merged 12:37:21 |
| GitHub checks, draft PR 981 (first push 12:30) | 12:30 | | | |
| Completeness check with every item test (Prepare-WhatsNew dry run) | 12:37 | | over 13 | repeated again by Promote-Develop and Release |
| Prepare-WhatsNew (build, screenshots, PR) | | | | |
| Fast-build and merge of the What's new PR | | | | |
| Attest + pre-push of PR 981 | | | | |
| GitHub fast-build and merge, PR 981 | | | | |
| Drift gate | | | | |
| Promote-Develop (incl. completeness and click matrix) | | | | |
| Release.ps1 (build, sign, tag) | | | | |

## Per-state evidence reuse: design to hand to the CI-speed thread

Goal: a fix to one state should not force 11,000 captures. Sound rule (same standard as today, per state instead of per run):

1. A previous clean verdict is reused for a state only when all three hold: the state's own prototype `pairHash` is unchanged, its built-side input hash is unchanged, and the capture-path code hash is unchanged. Any difference recaptures the state.
2. The built-side input hash: the files the built page reads for that screen (`deps.mjs` classification already maps files to screens) plus the build commit's tracked tree for them. A file the classifier cannot place counts as "all".
3. The capture-path code hash must exclude fields that cannot change a capture: `approved` and `note` of a deviation. It must include `scope`, `kinds`, `pattern`, `after`, because `coverDeviations` runs inside capture and decides whether the picture check runs (`gate/capture.mjs:15-17,156,176`). Today any edit to any gate `.mjs` file (`gate/incremental.mjs:12-25`) forces a full run; flipping DEV-23 `approved` cost a 44 minute run.
4. Attestation still needs a complete, clean report built from verified-reused plus freshly captured states, every verdict current for its pictures, and the same `check-fidelity-attest.mjs` checks (that file is CI-owned: change it only through the CI thread).
5. Tests wanted: (a) a changed state (prototype pair, built input or capture code) is never reused; (b) mutation test: a baseline whose pictures, hashes, report or verdicts were altered after the run is refused and the state is recaptured; (c) a baseline with FAIL or MISSING states may supply its PASS states but never its FAIL or MISSING ones (today any non-clean baseline blocks all reuse, `incremental.mjs:41-50`, which made the fix loop 250 minutes); (d) the unchanged-inputs run reproduces the full run's report byte for byte except timings. The last rule relaxes one approved on 7 Dec, so it needs nachi's go.
6. Built pictures are not byte-stable (between screen12 and screen13, 1,808 states with the same path and fixture had a different built hash, 1,543 of them with the same status and diff shape), so reuse must key on inputs, not on picture bytes.
