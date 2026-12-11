# Phase 05 W12 Decision rounds reader and answer ingest

risk: low (bounded and locally proven) | packet: W12 | release: R1

## Outcome
Decision rounds exist but nothing reads them; answers must reach the board and the planner without anyone copying them.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-05.1 | Rounds reader | S | low | 3 | TSK-02.2 |
| TSK-05.2 | Desk rows and answer ingest | S | low | 4 | TSK-05.1, TSK-00.3 |
| TSK-05.3 | "Claude asks" round type | S | low | 4 | TSK-05.1 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 4 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
