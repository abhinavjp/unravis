# Phase 06 W5 Liveness, touches and snapshots

risk: medium (integration or compatibility risk) | packet: W5 | release: R1

## Outcome
A conductor nobody can see failing is the biggest unseen risk; the human touch baseline is the only honest way to prove the 90% claim.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-06.1 | Conductor status and liveness metric | S | low | 8 | TSK-03.5, TSK-01.2, TSK-02.5 |
| TSK-06.2 | Off-PC liveness workflow (no AI) | S | high | 9 | TSK-06.1 |
| TSK-06.3 | Installer hash check and task-time budget | S | low | 9 | TSK-06.1 |
| TSK-06.4 | Forward touch log | S | low | 8 | TSK-03.5, TSK-00.3 |
| TSK-06.5 | Daily snapshots and per-session records | S | low | 8 | TSK-03.5 |
| TSK-06.6 | Watchdog coverage inventory | S | low | 3 | TSK-02.5, TSK-06.8 |
| TSK-06.7 | Retrospective human-touch baseline (chat and threads) | S | low | 9 | TSK-06.4 |
| TSK-06.8 | Cloud thread census command | S | low | 2 | TSK-00.3 |

## Start-blocking edges
- Starts only after the PR on branch claude/hidden-consoles (thread "Stop terminal windows popping up") has merged: both edit the scheduled task installer and the launcher. Use its windowless launcher and `factory logs`.
- TSK-06.3: external: the PR on branch claude/hidden-consoles (thread "Stop terminal windows popping up") must be merged first
- Task-level edges are in each task file (Depends on); the phase has 9 internal waves.

## Review focus
- every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
