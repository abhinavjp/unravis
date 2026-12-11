# Phase 09 W7 Attestation path

risk: high (authority, security or protected-path work: second reviewer required) | packet: W7 | release: R2

## Outcome
Without this anyone can type a gate. After it only the dispatcher can, from a result tied to its request and revision.

## Tasks
| Task | Title | Size | Risk | Wave | Depends on |
|---|---|---|---|---|---|
| TSK-09.1 | Result schema and factory attest | M | high | 8 | TSK-03.5, TSK-01.2, TSK-00.3, TSK-10.1 |
| TSK-09.2 | Injection and trust rules for judging jobs | M | high | 9 | TSK-09.1 |
| TSK-09.3 | Hand records are labelled | S | low | 9 | TSK-09.1, TSK-03.2 |

## Start-blocking edges
- Task-level edges are in each task file (Depends on); the phase has 9 internal waves.

## Review focus
- Opus review of the authority, guard or launch logic; adversarial attempt to bypass each guard; every eval block re-run by the verifier, not by the builder; write scope checked against the diff.

## Phase gate
Every task is its own pull request and is accepted by its own eval. When every task of the phase is accepted, run all of its eval blocks and `bash tools/ci/prepush.sh` on develop, review the phase against the Goal and this plan (at most two fix loops) and tick the phase in progress.md. Phase evidence goes to docs/factory/vision/evidence/.
