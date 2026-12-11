# Phase 07 W6 Read-only control centre from the approved prototype

risk: medium (integration or compatibility risk) | packet: W6 | release: R1 | UI: built only from the approved prototype

## Outcome
One trustworthy screen for state, evidence, next actions and the few human decisions. Built only from the approved prototype (sha256 11be2f48006a07d9a99631ae9604d8326bda84ae7ff878641c3695a1180f3d1e); any change of look goes back to a prototype first.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-07.1 | Snapshot collector | M | low | 10 | TSK-03.5, TSK-05.2, TSK-09.3, TSK-06.5 |
| TSK-07.2 | Local read-only server and API | S | medium | 11 | TSK-07.1, TSK-00.3 |
| TSK-07.3 | UI build from the approved prototype source | M | medium | 13 | TSK-07.2, TSK-07.8 |
| TSK-07.4 | CLI twin and MCP tool | S | low | 12 | TSK-07.1, TSK-00.3, TSK-07.2 |
| TSK-07.5 | Register the screen with the build-fidelity gate | S | low | 14 | TSK-07.3 |
| TSK-07.6 | Playwright journeys, hidden and exceptional states, evidence report | M | low | 14 | TSK-07.3, TSK-07.4, TSK-07.8 |
| TSK-07.7 | Independent first-time-user review and design checks of the real build | S | low | 15 | TSK-07.6, TSK-07.5 |
| TSK-07.8 | Board actions: approve, answer, run, ask, tell | M | high | 12 | TSK-07.2, TSK-05.2, TSK-09.3, TSK-03.4, TSK-10.1, TSK-06.4, TSK-09.1 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 15 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
