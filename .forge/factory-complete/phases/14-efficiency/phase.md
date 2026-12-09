# Phase 14 Learning, routing, resource and usage management

risk: medium (integration or compatibility risk) | packet: X2 | release: R1-R2

## Outcome
Turn recurring mistakes into checks, record what AI work costs and what it produced, and keep the factory inside its time, memory and usage budgets.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-14.1 | Ledger cost, token and verify fields | S | low | 1 | none |
| TSK-14.2 | Weekly failure-class report | S | low | 3 | TSK-01.1, TSK-01.3 |
| TSK-14.3 | Preventive-check proposal action | S | low | 6 | TSK-14.2, TSK-03.3 |
| TSK-14.4 | Advisory model router | S | low | 2 | TSK-14.1 |
| TSK-14.5 | Task-run resource measurement and budget test | S | low | 8 | TSK-03.5 |
| TSK-14.6 | No-timer rule and usage-wait lint | S | low | 12 | TSK-10.1, TSK-03.3, TSK-10.4 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 12 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
