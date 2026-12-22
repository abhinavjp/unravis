# Factory recovery audit, 22 Dec 2026

Read-only audit. No code or state was changed. Question: why did last night need a person, and do the same patterns exist elsewhere?
Evidence is quoted from the factory state folder (`%LOCALAPPDATA%\Unravis\factory`, `...\rcslot`, `...\ci\store`) and from the code on `origin/develop` (8672af5c7). Times are UTC.
Classes: **transient** (clears by itself or on rerun), **recoverable** (software can repair it within today's authority), **approval-dependent** (needs a standing owner decision), **permanent** (needs a code or process change, retry never helps).
Marked *(unverified)* where a conclusion is inferred, not read.

## 1. What happened to rc.98 (timeline, all from logs)

| UTC | Evidence | Meaning |
|---|---|---|
| 12-20 11:03 | `gh release list`: v0.1.0-rc.97 published | last release; at 05:00 on 12-22 that is 42 h ago |
| 12-20 11:13 to 12-21 07:17 | `rc-slot.log`: 12 identical `skipped only docs/tests changed since v0.1.0-rc.97` | 20 h with no cut; see F15 |
| 12-21 09:22 | `skipped release scope rolled forward: ... 72 item(s) carried to rc.99` | scope roll, no cut |
| 12-21 11:18, 13:18 | `failed promote check: Promote refused: pre-flight check failed (see table above)` | two slots lost; gate not named (F6) |
| 12-21 14:53 | `failed prepare notes: 37. Which passing test proves BL-994?` | same 37-spec completeness text (F4) |
| 12-21 16:37 / 18:36 | notes PR opened, then merged (#1257) | fragments gate, two more slots (section 3) |
| 12-21 21:07 | `frozen froze f746141 as v0.1.0-rc.98` | freeze |
| 12-21 21:07:49 to 21:23:01 | `jobs/...promote.1/done.json`: `status failed, exitCode 7` after 15 min | completeness gate refused: 37 specs "failed" |
| 12-21 21:23 to 05:03 | `watchdog.log`: `"packet-escalated":1`, `"actions":[]` on every 10-min pass (46 passes) | same row, no action |
| 12-21 22:34, 00:34, 02:34, 04:34 | `rc-slot.log`: identical `failed rc packet ... needs a person at step promote` | slot repeats, never progresses |
| 12-22 05:03 | `actions: packet stopped by the owner (stop file)` | a person finally intervened |

Measured now: the frozen tree `D:\Scratch\rc-cadence\f746141` compiles `internal/blackbox` and `internal/mcp`, and `TestBL994KeepChangesApplyHistoryAndRollback` (item 37 of the refusal) passes in 0.23 s. So the 37 "failed" specs were **transient**, not a code defect. The log keeps only the table, not the Go output (F4).

## 2. Findings

Priority P1 = stops unattended release or hides it; P2 = wastes slots or reports misleadingly; P3 = hygiene. "Approval" = touches an owner approval boundary.

| # | Finding and evidence | Class | Minimal fix on existing architecture | Approval | Effort | Prio |
|---|---|---|---|---|---|---|
| F1 | **A refused promote is treated as an unknown repository change.** `rc-cadence.mjs:77` sets `mutates: true, maxAttempts: 1`; `packets.mjs:447-452` `failOrHold` escalates every non-zero exit; `packets.mjs:816` and `packet.mjs:64` need an interactive owner console to retry. Exit 7 is a pre-merge refusal (`Promote-Develop.ps1` lines 51, 226-240), so nothing was changed. Same hold applies to a usage limit on a mutating step (`packets.mjs:606`). | transient exit, treated permanent | Per-step `retryExitCodes` (promote: 7 and other "refused before merge" codes) with the existing 5/15/45 min backoff and a bounded count. Another worker owns this fix. | no, if retries re-run the same gates and only for exits that provably precede any merge | S | P1 (owned) |
| F2 | **The slot repeats one failure forever.** `Invoke-RcSlot.ps1:396-406` `Step-Cadence` returns `failed` for an escalated packet on every slot, and blocks any new packet ("so a failed release is never retried by the slot", line 397). Four identical log lines, four hours apart, no age, no count, no change of action. No supersede path when develop has moved on. | recoverable | Slot compares the packet's step against `git`/`gh` facts (master lacks G, no promote PR open, no tag). If nothing was merged, mark the packet `superseded` and freeze the newer green commit. Count consecutive identical failures and report once with the count. Another worker owns the supersede part. | no (supersede only when the repository is provably unchanged); a merged promote PR stays a person's | M | P1 (owned) |
| F3 | **Repairs cannot reach a frozen packet.** `packet.json` has `cwd: D:\Scratch\rc-cadence\f746141` and runs `node tools/release/rc-cadence.mjs ...` relative to it, so every step runs the tooling of the frozen commit. A fix merged after the freeze is never used until a new freeze, and F2 blocks the new freeze. | permanent by design | Run the orchestration (`rc-cadence.mjs`, `Promote-Develop.ps1`, completeness) from the current tooling checkout and pass the candidate as `--sha`; keep the frozen tree only as the content. Or allow refreeze after F2. | no | M | P1 |
| F4 | **Completeness gate fails hard on one bad run and keeps no cause.** `tools/completeness/lib/specs.mjs:78-110`: any non-zero `go test` returns `'failed'`; stderr is `stdio: 'ignore'`; line 123 remembers passes only, so every attempt re-runs all 37 specs. 37 specs in 12 packages failed together at 21:23 and at 14:53 and pass now. Cause not recoverable from logs. | transient | In `runNamedSpec` retry a failed spec once alone, keep the last 40 lines of stderr in the verdict, and print them in the refusal. Gate stays mandatory. | no (same check, same pass required) | S | P1 |
| F5 | **The costly gates run only inside the mutating step.** The slot's dry run shows `Completeness INFO will run, about 30 minutes, on promote`, so the check that failed cannot fail before `promote` starts (15 min lost, then F1 locks it). | recoverable | Add a non-mutating `gates` step before `promote` (completeness, click matrix, using the existing cache), so a refusal is an ordinary retryable failure and `promote` runs only after green. | no | M | P1 |
| F6 | **Pre-flight failure does not name the failing gate.** 12-21 11:18 and 13:18: `Promote refused: pre-flight check failed (see table above)`. `last-output.txt` is overwritten each slot, so the table is gone. | recoverable | Parse the `FAIL` rows into the reason (the code at `Invoke-RcSlot.ps1:679-682` already tries); append each run's output to `rc-slot.log.d/` instead of overwriting. | no | S | P2 |
| F7 | **No AI worker can run unattended.** `factory/continuity.json` holds only `{"isolation":...}` (no `ai.command`), `workers.json`: `aiSlots {max:1, headless:false}`. In `packets.mjs` every `needs: ai` step with no command becomes `waiting-ai` ("waiting for intelligence"); a desktop session must pick it up. | approval-dependent | Standing authorisation for a headless worker (command, allowed roots, usage cap, branch/PR-only rights, audit trail), then set `ai.command`, `ai.allowedRoots`, `maxConcurrent`. The code path exists; only the grant is missing. | **yes** (the consolidated decision) | S once decided | P1 |
| F8 | **No timeout and no progress check for AI steps.** `packets.mjs:731`: `timeoutMs: step.timeoutMinutes ? ... : null`, and `maxConcurrent` defaults to 1. A worker whose supervisor still beats holds the only AI slot for ever; the heartbeat proves the process lives, not that work moves. Loose jobs (`job.mjs run`) share the gap. | recoverable | Default `timeoutMinutes` for ai steps, plus "transcript did not grow for N min" using the existing `transcript-tail.mjs`, then the existing interrupted/resume path. | no | S | P1 |
| F9 | **A down dependency waits for ever.** `packets.mjs:655-662` sets `blocked-external` with no counter; `MAX_EXTERNAL` counts only usage waits. | transient to permanent | Age cap, then escalate with the probe's reason. | no | S | P2 |
| F10 | **Dashboard rc source can say healthy while release is stuck.** `dashboard/collect.mjs` `rc()`: an open non-escalated packet is `healthy` with no age; `cadence` uses `compare ...ahead_by`, which counts docs/test commits the slot ignores; the slot's own `status.json`/`rc-slot.log` outcome is never read, so `failed promote check` (12-21 11:18) would show "ready to cut / healthy" with auto on. It is truthful only for an escalated packet (`needsPerson` to `failed`). | recoverable | Read the slot `status.json` and count consecutive `failed`; add "hours since last release with a product change waiting" and a packet-step age limit. | no | S | P1 |
| F11 | **Constant false alarm hides real alarms.** `watchdog.mjs:286-291` raises `task:watchdog-budget` when the conductor peak exceeds 100 MB; the conductor runs at 155-225 MB every pass, so `open >= 1` since 12-20 10:28 (`escalation.json`). Also `dead-record: 4` appears in all 60+ log lines of the night and is never closed. `open: 2` means nothing. | permanent (wrong threshold) | Set the threshold from measured peak with margin; auto-close dead records after a day. | no | S | P2 |
| F12 | **Local CI mirror: half of the fast-gate runs fail and nothing classifies them.** `ci/store/runs/index.jsonl` since 12-20: `fast-gate.yml` 22 failures of 45, `ci.yml` 5 of 16. Repeats: `ci-tools` "176 ok, 1 failed" x11 (the factory's own packet/job tests: `killed worker`, `usage limit`, `restart`, `stale evidence`; error `Cannot read properties of undefined (reading 'result')`, wall 985-1704 s) and 2 timeouts at 30 min; `web-crlf` x5 (`web/package.json has no CRLF after the CRLF checkout`); `go-tests-windows` on `internal/setup` (283-443 s). The slot's step 4 needs the newest `ci.yml` push success, so these also delay G. Queue is empty now (`queued/` 0, `running/` 0), so a sitting queue was not reproduced. | transient and permanent mix | Mark a failure signature seen 3 times as "recurring" with a named owner, one automatic rerun for infra signatures, and fix the two deterministic ones (`web-crlf`, the packet tests' timing). | no | M | P1 |
| F13 | **Silent skip hides the cause.** `Invoke-RcSlot.ps1` `skipped` is exit 0, no output. 12-20 11:13 to 12-21 07:17 logged `only docs/tests changed` 12 times, while `ci.yml` push had failed at 12-20 20:56 and 12-21 08:02. If G is the newest *green* commit it may lag develop (status.json `gSha 3f5c928` vs develop `8672af5`). | recoverable *(unverified: G values per slot not logged)* | Log G, tag, and the product-file count in every skipped line. | no | S | P2 |
| F14 | **Escalation notices back off but never converge.** `episodes.mjs:104-111`: doubling to 6 h; unlimited; no "unchanged for N hours" summary; `stalled`, `hub-stalled-job`, `disconnected` rows carry only text ("No recovery command has run"). Only release-resume, limit-reset and packet retries act. | recoverable | One consolidated "needs you" list with age and a count of unchanged reports, instead of repeated rows. | no | S | P3 |
| F15 | **Slot `running` status never expires.** Header of `Invoke-RcSlot.ps1`: "a killed run leaves it". At 05:02:26 `status.json` says `running` while the log's last line is 04:34. | recoverable | Treat `running` older than the slot's own maximum as `interrupted` in the dashboard and the next slot. | no | S | P3 |
| F16 | **Stale work items are listed, not acted on.** `status.json`: `bl1031-mongo-own-host`, `bl1040-screen`, `bl1045-site-names`, `bl1048-whatsnew-build` stale 11 days in `implement`; `blackbox-wizard-popup` 15 days; `charts-engine-hardening` 15 days. Starvation (`queue.mjs`) covers only items with `Moved:`. | permanent until triaged | After N days with no commit, mark the item "no worker" and either re-offer it or ask once. | no | S | P3 |
| F17 | **Usage guard fails closed with no time limit.** `dispatch/guard.mjs:52-79`: `wait('usage stale')` / `wait('Usage proxy is unknown')`; no age cap or escalation. *(No occurrence found in logs; unverified risk.)* | transient | After N min of unknown, raise one row. | no | S | P3 |

## 3. Why the What's new gate costs two slots (question b)

Sequence in `rc-slot.log`: 14:53 `Prepare-WhatsNew` (failed on the 37-spec text), 16:37 PR `whatsnew/0.1.0-rc.98` opened, then `skipped`; 18:36 PR #1257 merged, then `skipped`; 21:07 freeze at a green develop commit that holds the notes. `Invoke-NotesPr` (`Invoke-RcSlot.ps1:462-482`) always ends the slot with `skipped` after each step, and the freeze needs a *new* green `ci.yml` push run on the merge commit. Slot interval is 2 h, so the gate costs two slots plus the CI run: 6 h here (14:53 to 21:07).

It can be done in the same pass without weakening the gate. Options, cheapest first:
1. Re-run the slot decision on the merge event (watchdog tick every 10 min calls `schtasks /run` when slot state is "waiting for notes" or "waiting for green"). Cuts the 2 h granularity; gate unchanged. S.
2. Compile the fragments into `notes.json` on the promote branch, as `dist-on-promotion` already does for `web/dist` (message in the promote log: "Web files will be rebuilt ... and committed to the promote branch"). The screenshots step (demo build, `capture.mjs`) is the cost; text-only fragments need no build. M. Approval: no new boundary, because the notes still go through the promote PR and its required checks; the wording is a person-visible change already covered by the fragment review at PR time.

## 4. Does a blocked rc packet block other work (question c)

- **Packets:** no. `advancePackets` (`packets.mjs:357-381`) loops every packet; `advanceOne` returns only from its own packet. The night's log shows `healthy-long-run` and 17 merged PRs beside the escalated packet.
- **Real coupling:** (1) the single AI slot (`slots.max` 1, F8): one hung AI step blocks every other AI step; (2) the rc packet blocks **release** of all merged work, which blocks any "owner tests the release" acceptance for everything after rc.97.
- **Dashboard:** truthful for an *escalated* packet (`health: failed`, gate "No rc packet needs a person"). Not truthful for the slot-level failures and long in-progress states in F10, and the watchdog `open` count is noisy (F11).

## 5. Detectors: present and missing (question d)

| Detector | Present | Missing |
|---|---|---|
| Stalled work | session `stalled` (45 min idle, report only, `classify.mjs`); job heartbeat/dead pid (`jobs.mjs:293-319`) | progress-based check for AI steps (F8); stale work items (F16) |
| Stale claims | job `stale` with pid + start-time match before kill (`jobs.mjs` finishStale); packet lock 10 min stale (`episodes.mjs` STALE_LOCK) | branch/reservation claims were **not reviewed** in this audit; slot `running` expiry (F15) |
| Failed jobs | packet `fail` with 5/15/45 backoff; `job-interrupted` rows | failure classification by exit code (F1); gate-retry (F4) |
| Missing progress | `waiting-event` max wait (`packets.mjs:640-648`) | slot-level: same failure N times (F2); dependency wait cap (F9); release age vs waiting product changes (F10) |
| Duplicate execution | fresh job id per attempt; packet lock; AI slot lock; slot lock file | none found |
| Retry loops | `maxAttempts`, `MAX_EXTERNAL` 6, `MAX_REOPENS` 3, `MAX_RESUMES` 2 | the slot itself loops without bound (F2); escalation reports without bound (F14) |

## 6. Could not explain

1. Why 37 specs in 12 packages failed together at 21:07-21:23 and 14:53 and pass now (cause not logged; F4). Load from the local CI mirror running at the same time is a guess.
2. Which gate failed at 11:18 and 13:18 (F6); the output is gone.
3. Why `rc-slot.log` has no line between 12-03 and 12-20. `collect.mjs:382` says the task is Disabled while automatic release is off, which would explain it *(unverified)*.
4. Whether `only docs/tests changed` on 12-20/21 was true or a lagging G (F13).
5. Why the factory's own packet tests fail only on the CI runner (`reading 'result'`, F12).
6. "Local queue sits queued": not reproduced; queue is empty and runs finish.

## 7. Top 8 fixes, in order

1. F1 + F2: bounded retry of a refused promote, supersede when nothing was merged (owned by another worker).
2. F5 + F4: run the heavy gates in a non-mutating step first; retry a failed spec once and keep stderr.
3. F3: run orchestration from current tooling so a repair reaches a stuck candidate.
4. F7: decide the headless AI worker authorisation (the one owner decision; scope, caps, audit log).
5. F8: AI step timeout and no-progress detector.
6. F10: dashboard reads the slot outcome, counts repeats and release age with waiting product changes.
7. F12: classify recurring CI-mirror failures; fix `web-crlf` and the packet-test timing.
8. Section 3 option 1: re-run the slot on the notes-merged and green events (saves about two slots per release).

## 8. Owner decision needed

Only F7. Proposed standing grant for a headless worker: `claude` command by name, allowed roots under `C:\UnravisWorker`, one worker (raise to 2 after a week), no push, merge, tag, release (already refused by `AI_BASH_REFUSED`), usage guard on, every start and stop in `factory/actions`. Everything else above stays inside existing authority; no gate is weakened.
