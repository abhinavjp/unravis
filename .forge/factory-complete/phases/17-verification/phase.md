# Phase 17 Verification speed, impact and regression evidence

risk: medium (integration or compatibility risk) | packet: X4 | release: R1-R2

## Outcome
The 5 and 15 minute targets and "no coverage lost" must be shown by data per run, whoever delivers the speed-up (thread X1).

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-17.1 | Impact and regression facts in gate-result | M | low | 3 | TSK-01.3 |
| TSK-17.2 | Step timing trend report | S | low | 3 | TSK-01.1, TSK-01.3 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 3 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
