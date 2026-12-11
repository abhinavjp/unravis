# Phase 08 W6b Shadow week and autonomy switch

risk: high (authority, security or protected-path work: second reviewer required) | packet: W6b | release: R1

## Outcome
Nothing acts until a week of plans has been compared with what actually happened.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-08.1 | Shadow recorder and report | M | low | 8 | TSK-03.5 |
| TSK-08.2 | Autonomy level file and guard | M | high | 7 | TSK-03.4, TSK-01.2, TSK-10.1 |
| TSK-08.3 | Run the shadow week and decide L1 | S | low | 14 | TSK-08.1, TSK-08.2, TSK-06.1, TSK-07.3, TSK-18.2, TSK-18.3 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 14 internal waves.

## Review focus
- Opus review of the authority, guard or launch logic; adversarial attempt to bypass each guard; every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
