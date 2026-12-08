# P-21 Live proof on BG-SRV-UK-01

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W2. Risk: medium. Release: rc.85 (the item stays unticked until this passes). Covers the Goal's Done when.

## Outcome

A written record, `docs/blackbox/LIVE-CHECK-<date>-central-pull.md`, with PASS, FAIL or SKIPPED for each step below, run on the owner's PC against the real master, and the footprint numbers in `docs/remote/CENTRAL-PULL-FOOTPRINT.md`. Only then are BL-1010 and its sub-items ticked.

## Write scope

- `docs/blackbox/LIVE-CHECK-<date>-central-pull.md` (new)
- `docs/remote/CENTRAL-PULL-FOOTPRINT.md` (fill the three tables)

## Must not change

- Product code (a failure becomes a new packet).
- Any server: the proof reads servers. The first pull and any command that runs on UK-01 (the footprint measurement) needs the owner's own typed message in chat.
- `docs/BACKLOG.md` ticks are made by the caller from this record.

## Changes

1. Step 1 (owner): apply the tier 2 Salt permission for `rcagent` and turn the sudo option off (`.forge/bl-1010-central-pull/context.md`, "Blocked on the owner").
2. Step 2 (LIVE: BG-SRV-UK-01, agent, read-only): `unravis servers browse --id <srv id> --machine BG-SRV-UK-01 --dir D:\UnravisBlackbox` exits 0 and lists `bb-*.ndjson`; `unravis servers plan ... --kind blackbox` exits 0 with `fits` true.
3. Step 3 (LIVE: BG-SRV-UK-01, owner types the go): write one line `Owner go: <UTC time of the owner's typed chat message>` at the top of the record; then `unravis servers pull ... --yes` or the screen; `unravis servers list -o json` shows `pullState.state` `up-to-date` and `blackboxName` `BG-SRV-UK-01`; the audit file's last lines carry the actor.
4. Step 4 (LIVE: BG-SRV-UK-01, agent, read-only): first check that `unravis blackbox status -o json` holds an entry named exactly `BG-SRV-UK-01` (if it shows `BG-SRV-UK-01 (pulled copy)` or none, the row is FAIL: a name clash, D-6, and no `--id` is used instead); then pull again; `unravis blackbox status -o json` lists the same count; `unravis blackbox coverage --host BG-SRV-UK-01` exits 0.
5. Step 5 (owner): switch "Keep this computer up to date" on with a 15 minute interval, leave the app open one interval, see a new `lastPullAt`; stop the app, reopen, see "Not caught up" then one run; the audit lines show actor `ui` for the switch and `schedule` for the run.
6. Step 6 (agent with the owner's approval of each command run on the server): the footprint measurement of `CENTRAL-PULL-FOOTPRINT.md` (idle, during, after), and the `-t` question of research note G section 4.
7. Step 7 (owner): import a real UK-01 HTTPERR log from "Use in this case"; it is filed under `BG-SRV-UK-01`; a log naming another computer is not.
8. Step 8 (owner, per D-2): the other Live hosts one at a time as the ACL is granted; 27 machines tick on one saved server (P-19).

## Proof

- The record states, per step, what ran on live data and what did not. A step that could not run is SKIPPED with the reason, never PASS.
- Data rule (SHARED-RULES R7): the record holds ids, counts, times and the computer names already shown on the owner's screen, never an address, a saved-connection label, a path outside the Blackbox folder, a token or a password.

## Depends on

P-20 PASS, the owner's Salt permission on the master (D-2 A), P-05 (it creates `docs/remote/CENTRAL-PULL-FOOTPRINT.md`, whose tables this packet fills), P-12, P-14, P-22, P-15, P-16, P-17, P-19. Needs `decisions.md` D-2 Status answered for any server other than UK-01. No lane place (SHARED-RULES R1).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-21-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `test -s docs/blackbox/LIVE-CHECK-*-central-pull.md` exits 0.
3. `grep -c '^| [1-8] .*| PASS' docs/blackbox/LIVE-CHECK-*-central-pull.md` is at least 5, `grep -c '^| [1-8] .*| FAIL' docs/blackbox/LIVE-CHECK-*-central-pull.md` prints 0 (a FAIL row means the item is not ticked and a new packet is opened), and every other row says SKIPPED with a reason.
4. `grep -c '^Owner go: 20[0-9][0-9]-[0-9][0-9]-[0-9][0-9]' docs/blackbox/LIVE-CHECK-*-central-pull.md` prints 1 (the quoted time of the owner's typed message, not a phrase).
5. `grep -c 'BG-SRV-UK-01' docs/blackbox/LIVE-CHECK-*-central-pull.md` is at least 5 (the record names the host for each live step); a live check is never the only eval of a packet: the build packets above each carry their own Go or Playwright evals.
6. `grep -ciE 'password|token|secret|BEGIN |mongodb://' docs/blackbox/LIVE-CHECK-*-central-pull.md docs/remote/CENTRAL-PULL-FOOTPRINT.md` prints 0 for each file, and `grep -cE '[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}' docs/blackbox/LIVE-CHECK-*-central-pull.md` prints 0 (no address).
7. `grep -c '| *[0-9]' docs/remote/CENTRAL-PULL-FOOTPRINT.md` shows the three tables hold numbers (at least 6 numeric cells).
8. `node tools/completeness/check.mjs --mode release` exits 0 on the build branch before the item is ticked.

## Parity

- CLI: `unravis servers browse`, `unravis servers plan`, `unravis servers pull`, `unravis servers list`, `unravis blackbox coverage --host`.
- MCP: `servers_list`, `blackbox_get_coverage` with `host`.
- Code mode: `unravis.servers_list`, `unravis.blackbox_get_coverage`.
- Eval: step 4 and step 3 each run the CLI and then the MCP tool and compare the same field (`pullState.state`, `blackboxName`).
