# P-05 Runbook for the owner's ACL step and the footprint document

Wave: W0 (docs only). Risk: low. Release: rc.84. Covers the owner blocker in `context.md` and REQ-043.

## Outcome

Two documents: `docs/remote/CENTRAL-PULL.md` (what the owner does for the master ACL, the read-only proof, how to run a manual pull, what each state word means) and `docs/remote/CENTRAL-PULL-FOOTPRINT.md` (the budget, the measure commands and empty before and after tables).

## Write scope

- `docs/remote/CENTRAL-PULL.md` (new)
- `docs/remote/CENTRAL-PULL-FOOTPRINT.md` (new)

## Must not change

- `docs/ops/REMOTE-SALT-SUDOERS.md` (it stays the source of the ACL text; link to it, do not copy a second version).
- `docs/BACKLOG.md` (the caller adds the lines proposed in `plan.md`).

## Changes

1. Copy the five ACL steps and the three-command read-only proof from `context.md` (section "Blocked on the owner"), each with the expected result (exit 0, `bb-*.ndjson` listed, `fits` true) and the failure that means it is not done (a `salt-master` reason, BL-992).
2. State that `cmd.run` on UK-01 is any PowerShell as SYSTEM there, and that this document applies the grant to UK-01 only (D-2).
3. Footprint doc in the pattern of `docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md`: read set, budget table (REQ-043, REQ-044, marked PROPOSED), measure commands, three empty tables (idle, during, after), the `skipped` marker (REQ-045), link to `docs/blackbox/LOAD-NOT-DURATION.md`.
4. Plain words for the state names: up to date, behind, stopped (will carry on), failed, never.

## Proof

- Real data path: not applicable (docs). The numbers stay empty until P-21 step 6; the doc says so.

## Depends on

None.

## Eval

1. `test -s docs/remote/CENTRAL-PULL.md && test -s docs/remote/CENTRAL-PULL-FOOTPRINT.md` exits 0.
2. `grep -c 'publisher_acl' docs/remote/CENTRAL-PULL.md` is at least 1 and `grep -c 'servers browse' docs/remote/CENTRAL-PULL.md` is at least 1 and `grep -c 'servers plan' docs/remote/CENTRAL-PULL.md` is at least 1.
3. `grep -c 'SYSTEM' docs/remote/CENTRAL-PULL.md` is at least 1.
4. `grep -c 'PROPOSED' docs/remote/CENTRAL-PULL-FOOTPRINT.md` is at least 2 and `grep -c 'throttled\|skipped' docs/remote/CENTRAL-PULL-FOOTPRINT.md` is at least 1.
5. `grep -rn 'BEGIN \|password=\|secret=' docs/remote/CENTRAL-PULL.md docs/remote/CENTRAL-PULL-FOOTPRINT.md | wc -l` is 0.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0

## Parity

- CLI: `unravis servers browse` and `unravis servers plan` are the proof commands (exist).
- MCP: `servers_browse`, `servers_plan` (exist).
- Code mode: `unravis.servers_browse`, `unravis.servers_plan` (exist).
- Eval: docs only; eval 2 proves the three commands are named.
