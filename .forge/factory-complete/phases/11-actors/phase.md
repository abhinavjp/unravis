# Phase 11 W9 Implement and check actors

risk: high (authority, security or protected-path work: second reviewer required) | packet: W9 | release: R2

## Outcome
Lets the factory run a packet itself on the PC with the delegate tools, and run a live read-only check with evidence.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-11.1 | Implement actor recipe | M | high | 13 | TSK-10.4, TSK-01.3, TSK-10.5 |
| TSK-11.2 | Verifier request | S | low | 14 | TSK-10.2, TSK-11.1 |
| TSK-11.3 | Read-only live check runner | S | low | 13 | TSK-10.4, TSK-10.6 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 14 internal waves.

## Review focus
- Opus review of the authority, guard or launch logic; adversarial attempt to bypass each guard; every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
