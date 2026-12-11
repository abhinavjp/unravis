# Phase 01 W1 Structured gate results and per-PR statuses

risk: medium (integration or compatibility risk) | packet: W1 | release: R1

## Outcome
Today a prepush pass can mean skipped or stopped early and failed gates give no reason. Everything later reads these facts.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-01.1 | gate-result library, schema and failure classifier | M | low | 1 | none |
| TSK-01.2 | Statuses writer for per-PR gate facts | M | high | 1 | none |
| TSK-01.3 | prepush writes gate-result.json | M | medium | 2 | TSK-01.1 |
| TSK-01.4 | sync derives prepush from the result; evidence must resolve | M | medium | 3 | TSK-01.1, TSK-01.3 |

## Start-blocking edges
- tools/ci/prepush.sh is also edited by the thread "Cut all test and review gates to 15 min": rebase on develop before starting, keep changes additive, do not change which steps run or their order.
- Task-level edges are in each task file (Depends on); the phase has 3 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
