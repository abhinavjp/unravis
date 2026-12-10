# Attestation residual risks

Malware or a hostile process running as the same Windows user could read the dispatch key file or the board's per-run confirmation token. Defence in depth: restrict the key file with a user-only ACL, never put the key or its path in a job bundle or environment, and require interactive confirmation for owner approval. These controls do not isolate hostile processes running as the owner.

Consumption precedes publication, so a crash, downgrade, pause or status-write failure after consumption can leave a result without a published status. It must not be replayed; recovery needs a new request.

The request store does not record launch transport, lane or model, so attestation cannot independently compare these signed result fields with launch metadata.

Judge bundle boundaries and quoting reduce delimiter injection but cannot guarantee that a model ignores hostile instructions. Secret scrubbing is heuristic. Truncated bundles cannot pass `canPass`, but the future dispatcher must actually enforce that check and the restricted launch spec.

`acceptJudgeResult` checks schema shape, not authenticity. Signature and authority verification remain in `attest.mjs`. The optional `bundleDigest` is a transport extension, not part of the current result schema or its signature, so its match alone does not authenticate a bundle or result. The future dispatcher must authenticate that binding before treating it as provenance; the existing attestation path does not accept the extension as a signed result field.

## Follow-ups from wave 6 (MVF engine)
- F-12.2-1 findings validation (file+positive line) at result time not enforced by dispatch/attest.
- F-12.2-2 diagnosis result (gate prepush, no attestation) cannot be carried back by dispatch ('invalid hub result').
- F-12.2-3 review: diff.head === request rev not checked deterministically (only prompt text); gate must match template kind (review->merge-sentinel); fill.mjs maxFact 8192 chars makes review of real PR diffs throw (fails closed; need chunking or larger cap for diff).
- F-12.2-4 scrubber redacts secrets inside the diff, reviewer not told.
- F-12.1-1 lint-spec-plan.mjs wired into nothing: attest handoff for spec-complete/plan-complete does not run it (only prompt text promises it). Wire into attest handoff or verifier before judge gates count.
- F-10.4/5 factory `dispatch` command should call dispatchWithRecovery (10.5); registration in factory.mjs; plain dispatch() has no resume of mid-job usage failure.
- F-conduct: enforcers must call autonomy.verify() before level>0 (already listed); merge guard must protect evidence paths.
- F-11.1-1: TSK-10.5 exposes no actor checkpoint read/write API or terminal-record creation; the implement actor keeps its own journal and mirrors each step through store requests. Add a checkpoint API for actors in the dispatch module.
- F-11.1-2: environment scrubbing of proof and prepush is not an OS sandbox; the untrusted-patch proof should run in a restricted process (job object, low integrity) before level 3.
- F-10.5-1: dispatch's `invalid hub result` and timeout paths use wall-clock expiry before polling in plain dispatch() (fixed only in the recovery path); wire `factory dispatch` to dispatchWithRecovery.

## Follow-ups from wave 7 (shadow-week recorders and glue)
- F-06.1-1: the liveness status is written once per 10-minute bucket on the develop head; the off-PC watch (TSK-06.2) is not built, so a dead scheduled task is only visible on the board and in the snapshot until then.
- F-06.4-1: the touch log counts entries with actor `human`; nothing yet records human touches automatically (retrospective baseline TSK-06.7 and chat/thread counts are not built), so the summary reads `unknown` until touches are logged.
- F-18.2-1: conduct budgets are placeholders (256 MB, 120 s) until TSK-14.5; measured 17.7 s and 150 MB peak RSS on the owner's PC on 9 Dec. Memory could be reduced by streaming the observer's PR list.
- F-18.3-1: the scheduled conductor runs from a sparse runtime worktree pinned to origin/develop and refreshed on every pass; evidence binding of that runtime to the autonomy files (TSK-06.3 installer hash check) is not built.
- F-18.6-1: the diff check before the actor commits is deterministic only; the independent verifier (TSK-11.2) is pending. Stage A items need the Factory backlog fields; none exist yet.
- F-observer-1: the observer reads at most 60 PRs, so ten items show `Pull list is incomplete` and wait; look PRs up by branch.
- F-08.1-1: realityFromFacts cannot yet capture human actions, so the shadow comparison stays incomplete until the touch log carries real entries (shadow compaction refuses incomplete reality by design).

## Follow-ups from wave 8 (liveness workflow, hash check, verifier, merge guard)
- F-06.2-1: the off-PC liveness workflow only runs when the repository variable FACTORY_LIVENESS_WATCH is `on`; it must be turned on when the scheduled conductor is installed (otherwise it stays skipped).
- F-06.3-1: the installed-copy hash check does not cover the runtime worktree's code (it moves with origin/develop by design); the runtime HEAD commit is recorded, not alarmed.
- F-11.2-1: the verifier request and its independence check exist (different lane and model family than the implementer, unknown refuses) but dispatch does not call them yet and `factory attest` on a verifier request is not blocked; wiring and lane selection by the transport are TSK-18.4.
- F-13.1-1: the merge guard is a deny list (strict, fail closed) and is not called by anything yet; a future change should consider flipping to an allow list of known-safe paths before level 2 merges are switched on. The caller must supply the autonomy level from autonomy.verify().
- F-13.2-1: the ten-plan counter requires ten consecutive agreeing plans for distinct PRs and any disagreement resets it (stricter than the spec text, which says ten correct plans); the owner may relax this. Its log lives under %LOCALAPPDATA% and only the report is committed.
- F-14.5-1: measure.mjs is not wired into the conductor entry point and the whole-task peak memory, child count and network bytes are not measured (unknown stays unknown); its 100 MB constant differs from the conductor's placeholder 256 MB.

## Follow-ups from wave 9 (merge executor, round prep, usage-wait lint, touch baseline)
- F-13.3-1: the merge executor is built and reviewed but not wired; before wiring (TSK-18.5) a dedicated non-admin token is preferred over the owner's admin token (branch-protection enforce_admins is checked and unknown refuses). Caps: 3 merges per hour, 10 per day.
- F-12.3-1: `autonomy.verify` must call `verifyL2Evidence` (tools/factory/judge/l2-evidence.mjs) for level 2, so a hand-written evidence file with a trivial test output cannot pass; the Opus review artifact is unauthenticated JSON in the repo, so anyone who can commit to develop could forge it (same property as the merge-plans evidence).
- F-14.6-1: the usage-wait lint is only run by its own test; run it on the live request store from conduct or prepush once requests exist.
- F-06.7-1: the retrospective touch baseline is a committed `unknown` placeholder; it needs the owner's chat and thread messages classified under the published rules (a human or reviewed session step), the tool cannot verify counts.

## Follow-ups from wave 10 (batched judge action, preventive proposals, live check runner)
- F-04.4-1: the batched judge action only proposes a judge request when five or more hub jobs older than 24 hours have no recorded outcome; planner wiring and the dispatcher guard (level 2) are TSK-18.4.
- F-14.3-1: a recurring failure class that keeps failing creates one new proposal key per day while an earlier proposal is open; suppress while a request for the same class is active (daily cap still applies). Run ids and evidence text reach the judge only through the quoted-data path; a strict run id pattern would harden it further.
- F-11.3-1: the read-only live check runner needs a transport with a `run(spec)` that honours timeoutMs, maxBytes, windowsHide and the scrubbed env (TSK-10.6 transport B); until then it fails closed. The only enabled check is `git rev-parse HEAD`; the remote Salt read-only check is not enabled and needs the owner's choice of check.

## Follow-ups from wave 11 (dispatcher wiring)
- F-18.4-1: a verifier request now picks a judge lane whose lane and model family differ from the implementer's (`mustDifferFrom`) and refuses to launch when none is configured; at least two judge lanes of different families must be configured before the first Stage A run, or verifiers will refuse.
- F-18.4-2: `factory attest` refuses verifier requests (they go through attestVerifier only) and a refused verifier result file is deleted.
- F-18.4-3: the batch (hub outcomes) and preventive-check proposals are planned but conduct skips them until a later task adds a runner; the executor rejects all claude actions by design.

## Follow-ups from wave 12 (merge wiring, chaos suite, transport B)
- F-18.5-1: the merge wiring is inert: nothing produces `mergeReality` or `mergeInputs` yet, so the shadow counter can never become eligible and no merge can run; an observer for human merge/close outcomes (trusted, base-bound, excluding the factory's own merges from merges.jsonl) is a follow-up before level 3 can be considered.
- F-03.6-1: the chaos suite found that the Stage A starter treated a ticked backlog dependency as satisfied while its PR was still open; fixed in the starter (a dependency needs its ticked line and no open or unmerged PR; unknown PR facts block). More chaos cases (clock jumps, torn files) can be added.
- F-10.6-1: transport B (headless PC session) fails closed because no backend can verify the token cap and exact-command isolation; live PC execution is not verified and nothing selects it.

## Follow-ups from wave 13 (rehearsal, board collector, server, UI first cut)
- F-03.7-1: the first real conductor dry run (10 Dec) planned 0 advances while the hand-recorded queue lists 27 ready; every difference is a missing verified PR branch. Items need the Stage A backlog fields or a linked PR before the conductor will move them. The task's "nine items" wording is stale.
- F-07.1-1: the board's live collection builds in about 19 s from git and GitHub (cached 20 s); speed is measured from the Fast gate runs, every other headline number is still `not measured yet`. The 07.1 packet scope was widened by live.mjs, collect-cli.mjs and a conductor export (`conductForBoard`); the eval scope check for 07.1 was not run.
- F-07.3-1: the UI first cut is NOT accepted (TSK-07.3 stays unticked): detail pages are simplified, Jobs, Activity and Approval show unavailable, the home counts and banner differ from the approved prototype, actions and persistence are disabled and the served token check is missing. The fidelity gate (TSK-07.5) must pass before anyone is shown this build.

## Follow-ups from wave 14 (board CLI/MCP twin, board fidelity gate)
- F-07.4-1: `factory board` CLI and the `factory_board` MCP tool read the same collector as the UI; parity test covers them (5 cases). Not yet registered in the user's Claude config; that is a nachi-side step.
- F-07.5-1: TSK-07.5 is NOT done. The per-screen gate module `tools/prototypes/gates/factory-board/` is new (it did not exist; the task assumed it), and its first run reported all 346 desktop fixture comparisons different from the approved prototype (text, controls, layout, unavailable views). Nothing was attested, and the gate was not edited to pass. Next: rebuild the served UI from the prototype's own source so the comparison converges, then run the gate on a machine with Playwright (the gate test skips cleanly when Playwright is missing), review the pairs and attest.
- F-07.5-2: no Playwright package resolves in the repo worktrees on this PC (browsers are installed under ms-playwright); the gate can only run on the hub or after `PRECHECK_PLAYWRIGHT` points at a package.

## Follow-ups from wave 15 (board actions, board UI fidelity pass 2)
- F-07.8-1: board POST actions (approve, run, answer, tell, ask-preview, ask-confirm) exist behind loopback Host/Origin, a per-process token, a revision that ignores volatile timestamps, PAUSE and autonomy-level checks, and an audit log. Approve calls the attest library with the owner's typed confirm and the shown build hash; it is the only call allowed to publish a GitHub status. The board refuses implement and diagnose ask requests unless they are built by the conductor's own shared builder. TSK-07.8 is ticked only after the independent Opus re-review below.
- F-07.3-2: second repair pass changed nothing measurable: 346 of 346 desktop comparisons still differ (docs/factory/vision/evidence/board-fidelity-run-2.json). Root cause seen in the data: the prototype's capture snapshot (docs/prototypes/factory-board/capture/snapshot.json) is a raw facts file (openPrs, sourceStatus, factoryStatus, ledger, hubs and so on) from which the prototype itself derives the headline, while the built UI is fed a collector-projected snapshot that derives its own headline (e.g. "Cannot tell" where the prototype shows "Needs you", main height 2113 against 1421, a missing "Show 1 folded" control). The contract between the prototype's facts and the live snapshot is therefore not the same data; the gate compares two different derivations. Fix direction: make the built UI consume the prototype's raw-facts shape (collector emits the facts, the prototype's core.js derives the headline), then re-run the gate on a machine with Playwright. TSK-07.3 and TSK-07.5 stay open; nothing is attested; the board is not shown to anyone until this passes.
- F-07.8-2: live Approve cannot work yet: no planner or conductor code emits a plan action whose `requestTemplate.kind` is `approve-prototype` (it must carry `requestId`, `commit`, `path` and `build` from a Working owner-approved request), so the board refuses with 409 "Approval evidence unavailable" on real data. The approve path is proven only against fixtures. TSK-07.8 therefore stays unticked until the planner emits that action and a live check passes.
- F-07.8-3: a board POST that dies mid-flight (Ctrl+C) can leave a `board-action` record Working or an unclaimed `board-audit` record Queued. They no longer count toward capacity, running jobs or start history anywhere (shared `isWorkRequest`), but nothing prunes them either; add pruning to the housekeeping script.

## Follow-ups from wave 17 (board data contract)
- F-07.3-3: the board's collector now emits the prototype's raw `facts` and the UI derives the display from them with the prototype's own code. Gate depth-zero run 4 (docs/factory/vision/evidence/board-fidelity-run-4.json): 316 of 346 still differ, 30 pass. The remaining differences are visible text (316: a truthful read-only footer replaces the prototype's browser-persistence footer), picture (104) and controls (36: write controls deliberately disabled while the page is read-only). These are deviations from nachi's approved prototype and must be decided by him: either approve them as recorded deviations in docs/prototypes/contracts/factory-board.md, or the UI must show the prototype's footer and controls as they are. TSK-07.3 and TSK-07.5 stay open until then.
- F-07.8-4: the board revision includes hub reachability and plan health summaries. The remote hub timed out in about half of this night's collections, so the revision changes between collections and an action can return 409 Stale revision; the user refreshes and retries. Safe failure, but worth stabilising by excluding pure reachability data from the revision and fixing the slow remote hub read.
- F-07.8-2 update (10 Dec): the planner now emits the live Approve action (`approve-actions.mjs`, fail closed, build hash recomputed through git, 8 tests). A real conductor dry run on this PC shows the Answer action live (rc87-plan decision round R1) but no Approve action, because no owner-approved request is Working right now; Approve is therefore proven on fixtures only. TSK-07.8 stays unticked until one real owner-approved request has produced and completed an Approve.

## TSK-07.7 first-time-user review (11 Dec 2026)
- F-07.7-1/2/3: overlapping check labels, numbers shown for unknown data, footer says "snapshot" while the header says Live. Build defects; fix in the board and re-run the review once (round 2).
- F-07.7-4: jargon (desk, conductor, Chip, Bar, Revision), no back link on Evidence, Health and the decision page, awkward stuck banner, hub load next to "0 running". These come from the approved prototype, so they need a prototype round with nachi before any build change.
- F-07.7-5: several journey screenshots look identical; the spec should assert a distinct visible state per journey.
