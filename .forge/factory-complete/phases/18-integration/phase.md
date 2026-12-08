# Phase 18 Integration wiring

risk: high (authority, security or protected-path work: second reviewer required) | packet: X5 | release: R1-R2

## Outcome
Modules that are tested alone only matter when the conductor, scheduler and dispatcher call them. Each wiring task edits the already-built entry point and proves the wiring on the real entry point, not on a fixture of the module.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-18.1 | Conductor wiring: attestations, hand labels, escalation, summary | M | high | 10 | TSK-09.1, TSK-09.3, TSK-03.8, TSK-03.5, TSK-17.1, TSK-03.1 |
| TSK-18.2 | Conductor wiring: shadow, liveness, snapshot, measure, touch | M | medium | 11 | TSK-18.1, TSK-08.1, TSK-06.1, TSK-06.5, TSK-14.5, TSK-06.4 |
| TSK-18.3 | Scheduled invocation of the conductor | S | high | 12 | TSK-18.2, TSK-06.3 |
| TSK-18.4 | Dispatcher wiring: requests, verifier, batch and preventive actions, recovery | M | high | 15 | TSK-18.2, TSK-10.5, TSK-11.2, TSK-04.4, TSK-14.3, TSK-12.3, TSK-11.1, TSK-10.6, TSK-11.3, TSK-12.1, TSK-12.2 |
| TSK-18.5 | Merge guard wiring | M | high | 16 | TSK-18.4, TSK-13.3, TSK-13.2 |

## Start-blocking edges
- TSK-18.3: external: needs TSK-06.3, which needs the PR on branch claude/hidden-consoles
- Task-level edges are in each task file (Depends on); the phase has 16 internal waves.

## Review focus
- Opus review of the authority, guard or launch logic; adversarial attempt to bypass each guard; every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
