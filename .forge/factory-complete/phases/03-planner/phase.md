# Phase 03 W3 Planner, reconcile and executor (shadow only)

risk: high (authority, security or protected-path work: second reviewer required) | packet: W3 | release: R1

## Outcome
This is the conductor: it turns facts into legal moves. It must be provably idempotent and unable to act while paused.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-03.1 | Gate derivation from facts | M | low | 4 | TSK-01.4, TSK-02.6, TSK-05.1, TSK-17.1 |
| TSK-03.2 | closedBy record and done-on-merge in state | M | medium | 4 | TSK-01.4 |
| TSK-03.3 | Planner: action list as a pure function | M | high | 5 | TSK-03.1, TSK-03.2, TSK-02.6 |
| TSK-03.4 | Executor: allow-list, log, PAUSE, commit rules | M | high | 6 | TSK-03.3, TSK-01.2 |
| TSK-03.5 | Conductor entry point and cache | M | medium | 7 | TSK-03.3, TSK-03.4, TSK-00.3 |
| TSK-03.6 | Chaos and replay suite | M | high | 8 | TSK-03.5 |
| TSK-03.7 | Real-state rehearsal on develop and open PRs | S | low | 8 | TSK-03.5 |
| TSK-03.8 | Planner actions: watchdog escalation and daily summary | S | low | 6 | TSK-03.3, TSK-02.5 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 8 internal waves.

## Review focus
- Opus review of the authority, guard or launch logic; adversarial attempt to bypass each guard; every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
