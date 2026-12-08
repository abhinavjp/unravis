# Phase 10 W8 Request store and dispatcher

risk: high (authority, security or protected-path work: second reviewer required) | packet: W8 | release: R2

## Outcome
Claude jobs must start only from owner-visible events, under a usage guard, never twice, and survive a crash.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-10.1 | Durable request store | M | high | 2 | TSK-00.3 |
| TSK-10.2 | Prompt templates and filler | S | low | 10 | TSK-09.2, TSK-00.1 |
| TSK-10.3 | Usage guard, caps and cooldowns | S | high | 3 | TSK-02.5, TSK-10.1 |
| TSK-10.4 | Dispatcher loop with hub transport | M | high | 11 | TSK-10.1, TSK-10.2, TSK-10.3, TSK-00.3, TSK-01.2, TSK-08.2, TSK-09.2 |
| TSK-10.5 | Recovery: checkpoints and resume | M | high | 12 | TSK-10.4, TSK-02.4 |
| TSK-10.6 | Transport B: headless PC session | M | high | 12 | TSK-10.4, TSK-09.2 |

## Start-blocking edges
- TSK-10.6: external: the windowless launcher from branch claude/hidden-consoles must be merged first (fail-closed otherwise)
- Task-level edges are in each task file (Depends on); the phase has 12 internal waves.

## Review focus
- Opus review of the authority, guard or launch logic; adversarial attempt to bypass each guard; every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
