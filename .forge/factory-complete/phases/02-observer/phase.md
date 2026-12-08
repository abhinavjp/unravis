# Phase 02 W2 Observer

risk: medium (integration or compatibility risk) | packet: W2 | release: R1

## Outcome
The conductor must see git, GitHub, the hub, usage and sessions without ever treating a failed read as nothing.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-02.1 | Observer core: result envelope, runner injection, budget | S | low | 1 | none |
| TSK-02.2 | Git reader | S | low | 2 | TSK-02.1 |
| TSK-02.3 | GitHub reader | S | low | 2 | TSK-02.1 |
| TSK-02.4 | Hub reader | S | low | 2 | TSK-02.1 |
| TSK-02.5 | Usage and session readers | S | low | 2 | TSK-02.1 |
| TSK-02.6 | Observer index, budget and real read-only run | M | low | 3 | TSK-02.2, TSK-02.3, TSK-02.4, TSK-02.5 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 3 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
