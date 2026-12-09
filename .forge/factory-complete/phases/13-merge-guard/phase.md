# Phase 13 W11 L3 merge guard (built and tested, switched on only with evidence)

risk: high (authority, security or protected-path work: second reviewer required) | packet: W11 | release: R3

## Outcome
Merging is the highest authority. The guard is implemented and tested now but cannot act until its evidence and the owner ladder approval exist.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-13.1 | Guard policy with the exclusion list | M | high | 9 | TSK-03.3, TSK-09.1 |
| TSK-13.2 | Shadow comparator and the ten-plan counter | S | low | 10 | TSK-13.1, TSK-08.1 |
| TSK-13.3 | Merge executor through the PR API only | S | high | 11 | TSK-13.2, TSK-08.2 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 11 internal waves.

## Review focus
- Opus review of the authority, guard or launch logic; adversarial attempt to bypass each guard; every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
