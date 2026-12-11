# Reconciliation: documents against reality (2026-12-08, develop c447b8d)

Method: ran `factory status`, `queue`, `profile-stale`, counted the ledger, listed `tools/factory`, read `routing.json`, read `factory-explained.md` (another thread) and the thread list. Nothing below is copied from a document without a check. Discovery, spec and prototype are not repeated: SPEC rev 4 and the prototype (sha256 11be2f48) stay approved.

| Claim | Reality | Verdict | Action |
|---|---|---|---|
| Spec rev 3/4 and `docs/factory/vision` exist | Only on branch `claude/project-thread-f4aaqt`; the explainer read rev 2 from project files. Branch now merged with develop (c447b8d) and pushed | working | recover: this branch is the source; nothing to copy |
| 25 open items, all at implement | 27 open: 25 at implement plus `factory-board` and `factory-complete` at prototype (`queue`) | working, doc outdated | W3 plans over all 27 |
| 9 items have every gate but were never advanced | Confirmed by `queue` ("next gate: advance"): ops-lint-windows, fix-bbpath-reader-race, ops-r4a-keeper-caller, ops-r4b-policy-keeper, localci-timeout-l1, ops-r4b-live-reader, ops-r4b-mark-cli, ops-auditlog-chain, bl1000-flaky-tests | confirmed | not advanced by hand: they are the first acceptance fixture for the W3 planner (it must plan exactly these nine advances) |
| Routing enforced from 12-08 (CLAUDE.md, memory) | `routing.json` says 2026-12-13 | docs stale | fix CLAUDE.md and memory line; `routing.json` stays the one source |
| `hub-lane-models` profile stale | 34 days, limit 30 (`profile-stale`) | confirmed | re-verify in W4 (hub work), not a separate chore |
| Ledger thin | 12 rows, no cost or tokens | confirmed | E2 and E4 instruments in W4/W5 |
| Decision app never used on a real round | R1 round was answered 7 Dec 18:22 (FAC-Q1..Q5) and read by hand | partly outdated | W12 adds the reader so rounds are read by code |
| Only the watchdog runs on a timer | confirmed in `tools/factory/watchdog` (10 min task) | working | conductor grows this task (W3, W5) |
| Terminal window flash is the scheduled tasks | the thread "Stop terminal windows popping up" reproduced it for FactoryWatchdog, Housekeeping, DiskSweep, Homestretch-AutoRedeploy, rc slot; fix on branch `claude/hidden-consoles` (not yet a PR) | owned elsewhere | connect: the conductor ships only behind that launcher (dependency below) |
| Not present in the repo | `observe.mjs`, conductor, `gate-result.json`, `Hub-Job` trailer, attest, dispatcher, board server | missing | W1 to W12 |

## Dependencies on active threads

- **Stop terminal windows popping up** (branch `claude/hidden-consoles`): W5 edits the same task installer (`tools/factory/watchdog/Install-Watchdog.ps1`). Rule: W5 starts after that PR merges, and uses its windowless launcher and `factory logs`. Until then W1 to W4 do not touch the installer.
- **Cut all test and review gates to 15 min** (X1): edits `tools/ci/prepush.sh`. W1 rebases on whatever is merged, keeps `gate-result.json` additive, and does not change which steps run.
- **Build factory progress board**, **Set up autonomous factory framework**: earlier work; reused, not replaced.

## First proofs the build must produce (no unsupported success claims)

1. W1: a prepush run with `--skip-tests` must leave `gate-result.json` with a skipped step and the `prepush` gate `uncertain`, not `pass`.
2. W2: with `gh` offline or rate-limited every reader returns `unknown` plus a reason, never an empty list that reads as zero.
3. W3 (next): the planner output on today's state names the nine advances above and nothing else that is legal.
