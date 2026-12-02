# Homestretch polish: queue count, Retry, spacing, disagreements

Date: 2026-11-28. Screen types: queue/tabs, job actions, dropdowns.

## 1. Goal and real data
- Queue tab and header counts mix running and waiting jobs. One running job shows "1" and reads as "one waiting".
- Retry shows on Passed rows and on rows the allow-list refused, where a repeat fails the same way.
- Project dropdown text runs together; Machines and Queue headers have uneven gaps.
- Shadow compare: 37 agree, 21 disagree, streak 2 of 20 needed (`unravis-ci compare -json -limit 60`, 2026-11-28).

## 2. What similar screens do
- Buildkite splits job states: In progress, Starting up, Scheduled (needs agent), Waiting on user input, Waiting on dependency; capacity is shown apart as in use, idle, paused, draining. https://buildkite.com/changelog/247-better-visibility-for-jobs-waiting-on-concurrency-groups , https://buildkite.com/docs/apis/webhooks/pipelines/job-events
- Buildkite's build API returns per-state counts (`job_state_counts`), never one merged number. https://buildkite.com/docs/api/builds
- Jenkins keeps the Build Queue (waiting) and Build Executor Status (running) as two separate boxes. GitHub Actions and GitLab filter by Queued / In progress / Pending / Running as separate states.

## 3. Patterns to copy
- Two numbers, two words: "1 running · 3 waiting". Reason: a single count cannot say which; the user asked for exactly this.
- Tab badge counts what the user must act on or wait for: waiting jobs. Running shows as a dot plus word on the tab only when something runs.
- Retry only where a repeat can change the result; the confirm says who runs it, where it goes in the queue and what happens to the old result.

## 4. Patterns to avoid
- One merged count. A "0 queued" and "0 waiting" pair (same thing, two names).
- Retry on a passed run, or on a refusal that repeats itself.

## 5. Visual style
ADHD-friendly defaults: one idea per row, count words always beside the number, spacing from the existing token scale (no new tokens), no new colours.

## Disagreement analysis (real data, 21 rows)
| Cause | Rows | Class |
|---|---|---|
| Windows tests that need an elevated process (`settings_open_windows_test.go`, SeRestorePrivilege) fail on the non-elevated PC agent; GitHub runners are admin | 3 + 7 shard rows | environment, fixable by skipping when not elevated or by running the agent elevated (UAC, nachi) |
| Fast-gate Linux tests: `appctl_test.go` ENDPOINT_UNAVAILABLE, `crash_runhost_windows_test.go` file lock on TempDir | 8 | environment/flaky on PC, from 27 Nov; none newer than 28 Nov 00:33 |
| `app/dependabot` refused by the author allow-list | 2 | policy refusal, not a test result: should read "not run here", not "disagree" |
| One local pass, GitHub fail | 1 | genuine difference (PR 480) |

Only 4 of 21 are from 28 Nov after 00:33, so the streak resets are recent and mostly one cause (elevation).

## UI audit findings (1440 px, real data, 2026-11-28)
| Screen | Problem | Fix |
|---|---|---|
| Project dropdown | name and `.sub` text run together (`components.css:53` has no block/gap) | `.menu .sub` block, 2 px gap |
| Tab strip + header + Overview card + Queue page | one merged count (`Queue 2`, "1 running · 1 waiting"), plus a contradictory "1 queued / 0 waiting for a machine" pair | "1 running · 1 waiting" everywhere; tab badge = waiting only; drop the "0 waiting for a machine" twin |
| Queue, Recently finished | Retry on Passed rows (a repeat cannot change a pass); confirm does not say what happens | Retry only on Failed/Stopped with a run; confirm: new run, who runs it, priority, old result stays |
| Overview, Main branches | Waiting cell squeezes 5 lines of reason into a narrow column; branch name, sha and chip stack tight | reason moves under the row at full width, one short line in the cell |
| Overview, Queue card | "1 running, 1 queued." then "local, slot 1 of 2 · local: 1 of 2 slots busy" says slot twice, no gap | one line per fact: counts, then machine and slot |
| Machines | header and chips uneven spacing | use `--s-2/--s-3` gaps from the token scale |
| Activity | "(owner <name>)" shows a placeholder | show the real owner or hide the parenthesis |
| Runs, Waiting row | "Waiting for a machine" cell fine, but the reason paragraph crowds the Run title | spacing under the title |
