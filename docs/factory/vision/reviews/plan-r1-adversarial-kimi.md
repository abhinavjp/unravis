# Adversarial review: factory-complete

Verdict: **not safe to execute as an autonomous-factory plan**. The deterministic acceptance layer is builder-controlled, attestation provenance is forgeable, and several acting paths bypass the stated evidence, PAUSE, or recovery guarantees. Review covered all 18 phases and 71 task files plus SPEC rev 4, ROADMAP, RECONCILIATION, and the named existing code.

## Blocker

1. **TSK-00.1 and every task with self-authored tests — TAP names are not evidence of behaviour.** The runner checks only exit status and the presence of `ok N - <name>`; each builder may edit the tests that produce those lines. **Failure:** a lazy builder prints all named TAP lines without assertions (or names empty `node:test` cases), implements none of the guard, and the independent verifier reruns the same vacuous test and accepts it.

2. **TSK-00.1 and every task's `sharedAppendOnly` — write scope neither covers untracked files nor protects shared code.** `git diff --name-only <base>` omits untracked files, while every builder may append to `factory.mjs` and `tool-tests.txt`. **Failure:** a builder adds an unlisted new workflow without scope detection; separately, appending `process.exitCode = 0` after the existing try/catch in `factory.mjs` makes later `factory validate` failures exit successfully. TSK-00.1 may also weaken the eval runner within its own scope.

3. **TSK-03.7 — its eval recursively invokes itself.** The sole command is `node tools/factory/plan/eval.mjs TSK-03.7`, which reads and executes the same command again. **Failure:** verification recurses until resource exhaustion and never accepts the real rehearsal, regardless of the evidence files.

4. **TSK-01.3 / TSK-01.4 / existing `tools/ci/prepush.sh` — sync reads the previous run's result.** TSK-01.3 writes `gate-result.json` only in the EXIT trap, but the existing script invokes `sync.mjs` before that trap. **Failure:** a passing run at HEAD is followed by `--skip-tests` at the same HEAD; sync reads the old passing file and records pass before the new skipped result is written, enabling an unsupported advance.

5. **TSK-01.4 / existing `tools/ci/prepush-lib.sh` — ordinary not-applicable steps become permanently uncertain.** Existing prepush uses `pp_skip` for unaffected Go and web steps, while TSK-01.4 permits pass only when every step is `ok` and treats every `skipped` state as uncertain. **Failure:** a routine docs-only PR records skipped Go/web steps and can never obtain a passing prepush gate, even though no requested test was skipped.

6. **TSK-09.1 — attestation authenticates fields, not the dispatcher or the producing job.** The result has no hub job id, transport identity, signature, artifact digest, or one-time consumption rule; `factory attest` has no dispatcher-only authentication requirement. **Failure:** a builder or injected judge writes `{requestId, gate, rev, status:"done"}` after the request timestamp and replays it to attest work never performed; matching request id and rev does not establish provenance.

7. **TSK-01.2 / TSK-03.1 — carry-forward trusts caller-supplied paths and notes instead of the actual diff.** `carryForward(oldSha,newSha,changedFiles)` receives `changedFiles` from its caller, and derivation accepts a carried-from note. **Failure:** code changes between SHAs are accompanied by a caller-supplied `["docs/x.md"]` list or forged note, so stale review and gate statuses are counted at the new head.

8. **TSK-10.4 / TSK-06.1 — acting paths do not enforce PAUSE or current autonomy.** The dispatcher checks usage and transport conditions only, has no dependency on TSK-08.2, and its eval has no PAUSE or lowered-autonomy case; liveness likewise writes a status without a PAUSE check. **Failure:** PAUSE is created while a request is queued, then the next dispatcher iteration starts Claude anyway; a queued job also survives an L2-to-L1 downgrade.

9. **TSK-10.1 / TSK-10.4 / TSK-10.5 — exactly-once dispatch is not established.** Atomic rename does not serialize duplicate-key check/create across processes, submission necessarily precedes learning and persisting the hub job id, and the recovery task cannot edit the dispatcher it claims to augment. **Failure:** two dispatchers create requests for one key, or a crash occurs after hub acceptance but before job-id persistence; restart submits a second Claude job and may open duplicate PRs.

10. **TSK-08.2 / TSK-12.3 / TSK-13.2 — autonomy evidence is not bound to the code and artifact revision it authorizes.** No evidence format binds the shadow report, dispatcher tests, ten-plan history, or Opus review to the planner/dispatcher/guard revision. **Failure:** an owner manually merges a later guard or dispatcher change, and the old clean evidence silently keeps L2/L3 active for unreviewed logic.

## Major

11. **TSK-03.5 — the conductor cache key omits mutable facts.** Caching expensive derivation by head SHA alone ignores checks, statuses, ledger, requests, usage, hub state, and decision answers. **Failure:** a failed check turns green without a push, but the cached plan remains failed; conversely a newly failed or invalidated fact can leave a stale advance action legal.

12. **TSK-04.4, 06.1, 08.1, 10.5, 11.2, 14.3 — required producers are isolated modules with no integration edge or caller write scope.** None can edit the already-built conductor, planner, or dispatcher that must invoke it. **Failure:** shadow mode records no per-pass plans, conductor passes set no liveness status, crashed dispatch never uses checkpoints, and implement results never queue the independent verifier while each isolated unit eval still passes.

13. **TSK-16.1 / TSK-16.2 — whole-factory proof starts before the factory exists.** These tasks do not depend on phases 09–13 or 17; the scorecard additionally omits the implement, judge, merge, and recovery tasks. **Failure:** “real” rehearsals and the final scorecard run while attestation, dispatch, independent verification, and merge recovery are unimplemented, then final documentation treats that partial system as the whole.

14. **TSK-07.2 / TSK-07.6 / TSK-09.3 / SPEC 2.2 and 6.3 — the approval journey has no writer.** The board is GET-only, no task implements the owner-approved desk attestation or its build-hash binding, and TSK-03.1 counts attested gates only from dispatcher results. **Failure:** the prototype-approval Playwright journey cannot approve anything, and an honestly hand-recorded owner approval remains unmet, blocking the stage the plan claims to automate.

15. **TSK-09.2 / TSK-10.4 — judging-job sandbox rules stop at bundle construction.** Quoting text and scrubbing bundle bytes do not enforce no network, no write tools, or no secrets in the actual hub transport; no launched-environment test exists. **Failure:** a PR title instructs the judge to use inherited network/tools or credentials to disclose repository data, while the bundle eval still reports the instruction as safely quoted.

16. **TSK-13.1 — a decision judge is outside the merge exclusions.** `tools/decisions/**` validates the rounds that satisfy `decisions-recorded`, yet an L3 PR touching it is not excluded. **Failure:** a factory-authored PR weakens answer validation and is auto-merged, after which unanswered or superseded rounds can be accepted as approval without touching any protected path.

17. **TSK-01.4 — the evidence cutover trusts a record's editable `at` date.** Validation exempts pre-cutover records without anchoring their creation to trusted history. **Failure:** a PR directly adds a new gate with an old timestamp and unresolvable evidence; it validates under the grandfather rule and defeats the post-cutover evidence requirement.

18. **TSK-06.4 / SPEC 3 A6 and section 4 — the human-touch baseline omits the interactions being measured.** The task counts git state, decision rounds, and ledger entries, whereas the governing baseline includes project chat and thread nudges/routine approvals. **Failure:** frequent coordination in chat is invisible to both baseline and later comparison, so the scorecard can claim a large hands-off reduction that never occurred.

19. **SPEC 2.7 / plan traceability — no task implements the cloud-thread census.** TSK-06.6 merely displays cloud threads as not seen, and no writer calls `list_threads` or produces `thread-census.json`. **Failure:** active but stalled cloud work remains permanently indistinguishable from an unsupported observation, so the promised cloud blind-spot recovery cannot occur.

20. **TSK-06.4 / TSK-07.6 — required evidence output is outside write scope.** The touch baseline path and `docs/factory/vision/evidence/board-evidence/` are named in Changes but absent from scope and `filesExist`. **Failure:** an honest builder creates the required artifacts and fails scope; a builder seeking a green eval simply omits the baseline and screenshot evidence.

21. **TSK-04.1 / TSK-04.2 — Hub-Job trailers are neither adopted nor enforced by CI.** The existing skill is explicitly left unchanged, and registering a unit test in `tool-tests.txt` does not run the range checker against commits; `range-empty-ok` also accepts an empty selection. **Failure:** production hub jobs continue using the old script without trailers, while CI runs only fixture tests and ledger/job traceability remains absent.

22. **TSK-16.2 — the scorecard grades itself with no value assertions.** The builder owns the measuring script, raw evidence, and report, while eval requires only `evidence.mjs --check` exit 0. **Failure:** the script emits “not measured” for every criterion (or copies self-generated evidence), writes a constraint note, and passes without demonstrating any acceptance target.

23. **TSK-17.1 / TSK-01.3 / TSK-03.1 — coverage facts have no producer-to-consumer path.** TSK-01.3 does not own or specify the presumed hook, TSK-17.1 is forbidden to add it, and gate derivation predates and does not depend on TSK-17.1. **Failure:** prepush never emits impact/regression sections and the conductor never derives `no-coverage-loss`, although the isolated helper tests pass.

24. **TSK-09.3 — hand-recorded labelling is not propagated to all named surfaces.** The task edits state and queue only, not statuses or the board collector, and has no board dependency. **Failure:** a manual gate is labelled in queue but appears as an ordinary attested success in commit status and on the board.

## Minor

25. **TSK-07.1 / SPEC 6.1 — the numeric cap is weakened from 12 to 14.** The spec says differences from rev 4 are clarification blockers. **Failure:** the eval accepts two extra counted numbers while claiming prototype/spec compliance.

26. **TSK-05.3 — the named template change is outside scope.** `tools/decisions/template.html` may be edited “additively” in Changes but is not in Write scope. **Failure:** implementing the required visible Claude-asks label causes a scope failure; omitting it lets eval pass.

27. **TSK-06.3 / TSK-14.5 — resource limits are observations, not enforced budgets.** One task turns over-budget runs into findings and the other tests only a fixture idle run. **Failure:** the real scheduled task repeatedly exceeds 120 seconds or 100 MB while all task evals remain green and the acceptance claim is based on a different workload.

28. **TSK-04.3 — accepted-outcome matching has no non-empty-patch case.** “Patch lines present unchanged” is vacuous for a job with no patch and vulnerable to coincidental line matches. **Failure:** an empty or unrelated merged branch becomes an accepted job and inflates first-pass and routing metrics.

29. **TSK-14.3 — the idempotency key does not cover the 14-day rule.** `class + ISO week` changes at a week boundary although the same three failures remain inside one 14-day window. **Failure:** Sunday and Monday passes emit two preventive-check judge actions for the same qualifying class, contrary to “exactly one.”

## Checks that hold on paper

- TSK-13.3 explicitly requires L3, PAUSE absence, a guard merge verdict, an expected head SHA at the API call, and no protected-branch push path; those local merge-call checks are correctly stated, subject to the provenance and evidence-revision defects above.
- TSK-02.1, TSK-02.5, and TSK-10.3 explicitly preserve unknown reader/usage states and make unknown usage wait rather than start.
- TSK-13.1 names every exclusion path listed in SPEC 2.6 and includes old-SHA and non-success-gate hold cases.
