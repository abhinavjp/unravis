# Phase 16 Proof of the whole and documentation

risk: medium (integration or compatibility risk) | packet: X3 | release: R1-R3

## Outcome
The brief says done only with real evidence. This phase measures every acceptance criterion and rehearses the loop on real work.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-16.1 | Rehearsal on a merged PR, then on an open PR | S | low | 17 | TSK-03.7, TSK-08.3, TSK-18.4, TSK-09.1, TSK-10.4, TSK-13.2, TSK-10.6, TSK-11.3, TSK-12.2, TSK-18.5 |
| TSK-16.2 | Scorecard of every acceptance criterion | M | low | 18 | TSK-16.1, TSK-14.5, TSK-06.4, TSK-07.6, TSK-06.7, TSK-17.1, TSK-17.2, TSK-15.1, TSK-10.5, TSK-11.2, TSK-13.3, TSK-09.3, TSK-10.6, TSK-11.3, TSK-12.2, TSK-18.5 |
| TSK-16.3 | Documentation, routing date and handoff | S | low | 19 | TSK-16.2, TSK-04.1 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 19 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
