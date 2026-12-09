# Phase 15 W15 Impact-scoped local run (conditional)

risk: medium (integration or compatibility risk) | packet: W15 | release: R1

## Outcome
Only if the CI-speed thread has not delivered an impact-scoped local run by the end of release 1; otherwise this phase is closed as not needed.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-15.1 | Scoped prepush run | M | low | 4 | TSK-01.3, TSK-17.1, TSK-01.4 |

## Start-blocking edges
- Start only when per-step seconds from gate-result.json (TSK-01.3) show impacted verification above 300 s and the thread "Cut all test and review gates to 15 min" has no scoped run merged.
- Task-level edges are in each task file (Depends on); the phase has 4 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
