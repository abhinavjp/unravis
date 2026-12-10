# Rehearsal 1: conductor dry run on real develop and real open pull requests

Run: 10 Dec 2026 02:14 UTC on the owner's PC, `node tools/factory/conduct/conduct.mjs --dry-run --json`, live `gh`, read-only, temporary `LOCALAPPDATA` (so no log, status or shadow record was written to the owner's real folders). Raw output: [rehearsal-1-plan.json](rehearsal-1-plan.json) (an array of 67 plan entries).

## Result

- The plan has 0 `advance`-type actions, 66 `wait` entries and 1 `note`. Nothing was executed or proposed to run.
- Reasons for waiting: 48 "No verified open pull request branch", 9 "Pull list is incomplete, so the merged branch match is unverified", 4 "Unlinked work item", 1 "Multiple pull requests match this item", 1 "GitHub pull list is incomplete" (the observer reads at most 60 pull requests: follow-up F-observer-1).
- Three open pull requests were seen. The merge guard held all of them, correctly: #865 (rc.87 plan files), #876 (rc.87 counter and a web test) and #877 (this factory wave) are not factory-authored `claude/` branches, touch excluded paths, and the level is 0; trusted author policy, blockers, risk classification, required gate list and gate statuses are all "unknown", and unknown is never allowed. No shadow plan was recorded for #865 because the detail read did not return a complete answer.
- `factory queue --json` lists 27 items as ready to advance; the plan advances none of them. `node tools/factory/conduct/compare-queue.mjs rehearsal-1-plan.json` lists every difference with the plan's reason (see below). The direction is the safe one: the plan is stricter than the hand-recorded queue, and no item is legal in the plan that the queue does not also allow.

## What this shows

1. The conductor fails closed on real state: with only hand-recorded progress and no verified open PR per item it proposes nothing, which is what the design requires at level 0.
2. The queue's "ready" list is optimistic because it trusts hand-recorded fields; the conductor needs a verified PR branch per item (the Stage A starter's linked backlog items) before it advances anything.
3. Not covered (needs later tasks or the owner): the nine-item match in the task text was written before the planner existed and no longer applies; the plan schema is the conductor's array, not the `mode`/`writes` object the task's eval sketched, so that eval is not used; the 60-PR cap should be fixed so "Pull list is incomplete" disappears.
