# P-05 Runbook for the owner's Salt permission step and the footprint document

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W0 step 1 (docs only). Risk: low. Release: rc.84. Covers the owner blocker in `context.md` and REQ-043, REQ-082.

## Outcome

Two documents: `docs/remote/CENTRAL-PULL.md` (what the owner does for the Salt master permission, the read-only proof, how to run a manual pull, what each state word means) and `docs/remote/CENTRAL-PULL-FOOTPRINT.md` (the budget, the measure commands and empty before and after tables).

## Write scope

- `docs/remote/CENTRAL-PULL.md` (new)
- `docs/remote/CENTRAL-PULL-FOOTPRINT.md` (new)

## Must not change

- `docs/ops/REMOTE-SALT-SUDOERS.md` (it stays the source of the permission text; link to it, do not copy a second version).
- `docs/BACKLOG.md` (the caller adds the lines proposed in `plan.md`).

## Changes

1. Copy the five permission steps and the three-command read-only proof from `.forge/bl-1010-central-pull/context.md` (section "Blocked on the owner: the master ACL for `rcagent` on BG-SRV-UK-01"), each with the expected result (exit 0, `bb-*.ndjson` listed, `fits` true) and the failure that means it is not done (a `salt-master` reason, BL-992). Write them for a person who has never used Salt: "Salt master = the one server that passes our requests on".
2. State that `cmd.run` on UK-01 is any PowerShell as SYSTEM there, and that this document applies the grant to UK-01 only (D-2).
3. Footprint doc in the pattern of `docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md`: read set, budget table (REQ-043, REQ-044, marked PROPOSED), measure commands, three empty tables (idle, during, after), the `skipped` marker (REQ-045, with the values `busy`, `waiting`, `cap-reached`, `low-disk`, `paused`), link to `docs/blackbox/LOAD-NOT-DURATION.md`. Include the disk rule of REQ-082 (a run is skipped when the PC drive would have under 5 GiB free) and the PC-side numbers (one file open for write, 64 KiB buffer).
4. Plain words for the state names, exactly those of REQ-063: Up to date, Not caught up, Paused (will carry on), Failed, Never pulled, Unknown. For each: what it means and what to do.

## Proof

- Real data path: not applicable (docs). The numbers stay empty until P-21 step 6; the doc says so.

## Depends on

None.

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-05-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `test -s docs/remote/CENTRAL-PULL.md && test -s docs/remote/CENTRAL-PULL-FOOTPRINT.md` exits 0.
3. `grep -c 'publisher_acl' docs/remote/CENTRAL-PULL.md` is at least 1 and `grep -c 'servers browse' docs/remote/CENTRAL-PULL.md` is at least 1 and `grep -c 'servers plan' docs/remote/CENTRAL-PULL.md` is at least 1.
4. `grep -c 'SYSTEM' docs/remote/CENTRAL-PULL.md` is at least 1.
5. `grep -c 'PROPOSED' docs/remote/CENTRAL-PULL-FOOTPRINT.md` is at least 2, `grep -c 'throttled\|skipped' docs/remote/CENTRAL-PULL-FOOTPRINT.md` is at least 1 and `grep -c 'low-disk' docs/remote/CENTRAL-PULL-FOOTPRINT.md` is at least 1.
6. `grep -c 'Not caught up' docs/remote/CENTRAL-PULL.md` is at least 1 and `grep -c 'Behind' docs/remote/CENTRAL-PULL.md` is 0 (the state words of REQ-063).
7. `grep -rn 'BEGIN \|password=\|secret=' docs/remote/CENTRAL-PULL.md docs/remote/CENTRAL-PULL-FOOTPRINT.md | wc -l` prints 0.
8. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.

## Parity

- CLI: `unravis servers browse` and `unravis servers plan` are the proof commands (exist).
- MCP: `servers_browse`, `servers_plan` (exist).
- Code mode: `unravis.servers_browse`, `unravis.servers_plan` (exist).
- Eval: docs only; eval 3 proves the three commands are named.
