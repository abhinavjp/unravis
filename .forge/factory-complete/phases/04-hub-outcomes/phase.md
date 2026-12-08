# Phase 04 W4 Hub outcomes and Hub-Job trailer

risk: medium (integration or compatibility risk) | packet: W4 | release: R1

## Outcome
17 hub jobs older than 24 h had no outcome. Outcomes must be derived from what was merged, with the basis stated.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-04.1 | Move hub-job into the repo and write the Hub-Job trailer | M | low | 1 | none |
| TSK-04.2 | Trailer check for commits and CI | S | low | 2 | TSK-04.1 |
| TSK-04.3 | Outcome matcher with basis and paging | M | low | 3 | TSK-02.4, TSK-00.3, TSK-14.1, TSK-04.2 |
| TSK-04.4 | Batched judge action for jobs without a PR | S | low | 6 | TSK-03.3, TSK-04.3 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 6 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
