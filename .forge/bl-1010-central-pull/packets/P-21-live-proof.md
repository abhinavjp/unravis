# P-21 Live proof on BG-SRV-UK-01

Wave: W2. Risk: medium. Release: rc.85 (the item stays unticked until this passes). Covers the Goal's Done when.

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

1. Step 1 (owner): apply the tier 2 ACL and turn the sudo option off (`context.md`, "Blocked on the owner").
2. Step 2 (LIVE: BG-SRV-UK-01, agent, read-only): `unravis servers browse --id <srv id> --machine BG-SRV-UK-01 --dir D:\UnravisBlackbox` exits 0 and lists `bb-*.ndjson`; `unravis servers plan ... --kind blackbox` exits 0 with `fits` true.
3. Step 3 (LIVE: BG-SRV-UK-01, owner types the go): `unravis servers pull ... --yes` or the screen; `unravis servers list -o json` shows `pullState.state` `up-to-date` and `blackboxName` `BG-SRV-UK-01`; the audit file's last lines carry the actor.
4. Step 4 (LIVE: BG-SRV-UK-01, agent, read-only): pull again; `unravis blackbox status -o json` lists the same count; `unravis blackbox coverage --host BG-SRV-UK-01` exits 0.
5. Step 5 (owner): switch keep-current on with a 15 minute interval, leave the app open one interval, see a new `lastPullAt`; stop the app, reopen, see "behind" then one run.
6. Step 6 (agent with the owner's approval of each command run on the server): the footprint measurement of `CENTRAL-PULL-FOOTPRINT.md` (idle, during, after), and the `-t` question of research note G section 4.
7. Step 7 (owner): import a real UK-01 HTTPERR log from "Use in this case"; it is filed under `BG-SRV-UK-01`; a log naming another computer is not.
8. Step 8 (owner, per D-2): the other Live hosts one at a time as the ACL is granted; 27 machines tick on one saved server (P-19).

## Proof

- The record states, per step, what ran on live data and what did not. A step that could not run is SKIPPED with the reason, never PASS.

## Depends on

P-20 PASS, the owner's ACL, P-12, P-14, P-15, P-16, P-17, P-19.

## Eval

1. `test -s docs/blackbox/LIVE-CHECK-*-central-pull.md` exits 0.
2. `grep -c '^| [1-8] .*| PASS' docs/blackbox/LIVE-CHECK-*-central-pull.md` is at least 5, and every non-PASS row says SKIPPED or FAIL with a reason.
3. `grep -c 'BG-SRV-UK-01' docs/blackbox/LIVE-CHECK-*-central-pull.md` is at least 5 (the record names the host for each live step); a live check is never the only eval of a packet: the build packets above each carry their own Go or Playwright evals.
4. `grep -c '| *[0-9]' docs/remote/CENTRAL-PULL-FOOTPRINT.md` shows the three tables hold numbers (at least 6 numeric cells).
5. `node tools/completeness/check.mjs --mode release` exits 0 on the build branch before the item is ticked.

## Parity

- CLI: `unravis servers browse`, `unravis servers plan`, `unravis servers pull`, `unravis servers list`, `unravis blackbox coverage --host`.
- MCP: `servers_list`, `blackbox_get_coverage` with `host`.
- Code mode: `unravis.servers_list`, `unravis.blackbox_get_coverage`.
- Eval: step 4 and step 3 each run the CLI and then the MCP tool and compare the same field (`pullState.state`, `blackboxName`).
