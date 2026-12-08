# Phase 12 W10 Judge jobs and L2 switch-on

risk: medium (integration or compatibility risk) | packet: W10 | release: R2

## Outcome
Spec, plan, review, diagnosis and decision-round preparation are judgment work the factory can queue instead of waiting for a person.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-12.1 | Spec and plan judge jobs | S | low | 12 | TSK-10.4, TSK-00.1 |
| TSK-12.2 | Review and diagnosis judge jobs | S | low | 12 | TSK-10.4 |
| TSK-12.3 | Decision-round preparation and L2 switch-on check | S | low | 13 | TSK-12.1, TSK-08.2, TSK-00.3, TSK-10.5 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 13 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
