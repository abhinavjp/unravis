# Phase 00 Plan tools and housekeeping

risk: low (bounded and locally proven) | packet: W0 | release: R1

## Outcome
The eval runner and plan lint make every later task checkable by code; the stale profile is refreshed once, not per task.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-00.1 | Plan lint and task eval runner | L | low | 1 | none |
| TSK-00.2 | Refresh the stale hub-lane-models profile | S | low | 1 | none |
| TSK-00.3 | Command registry: one command per line | S | low | 1 | none |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 1 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Run every task eval block, then `bash tools/ci/prepush.sh`; review the diff against the Goal and this plan (at most two fix loops); stop before the commit. Phase evidence goes to docs/factory/vision/evidence/.
