# BL-1010 Central pull finished: plan

## Mode

**Detailed.** Deciding factors: 21 packets over backend, CLI bridge, a scheduler, a hash-chained audit change, a Salt command-text change and three screens; five of them touch credentials, remote reads or the audit chain and need the Opus security review (P-20); and two shared hot files (`internal/server/servers.go`, `parity-routes.txt`) force an order.

## Waves and the owner's rule

- **W0** (can start now, owner go not needed because it is read-only plumbing, docs or a prototype): P-01 pull state reader, P-02 its three doors, P-03 the check reports which computer a log names, P-04 prototype (docs only, feeds BL-1011), P-05 runbook and footprint doc.
- **W1** (waits for the owner's prototype approval for UI, and for the security review for the writes): every packet that writes anything on this PC, builds the scheduler, changes the audit chain or the Salt command text, or changes a screen. BL-1010 was not named by the owner as a W0 backend item, so I mark every build packet W1 unless it is read-only plumbing. P-01, P-02 and P-03 are the three exceptions: they add read-only fields (no write, no new route that changes anything) and have no screen.
- **W1 steps**: W1.1 to W1.6 only order packets that share a file or need an earlier packet. Two packets in one step never share a path. The UI packets are W1.U1 and W1.U2 and need the prototype approved (`Depends on: prototype BL-1011 approval`).
- **W2**: live proof, after the review passes and the owner has applied the ACL (P-21).
- **Release**: W0 targets `rc.84`. W1 targets `rc.85` (the rc after the owner's prototype round). If the owner approves the prototype before rc.84 is cut, the backend part of W1 can ride rc.84 and only the UI moves; the packets do not change.

## Packets

| Id | Name | Wave | Risk | Release | Depends on |
|---|---|---|---|---|---|
| P-01 | pull-state-reader | W0 | low | rc.84 | none |
| P-02 | pull-state-twins (MCP, CLI, Code mode) | W0 | low | rc.84 | P-01 |
| P-03 | check-names-computer | W0 | low | rc.84 | none |
| P-04 | prototype-keep-current | W0 (docs only, for BL-1011) | low | rc.85 | none |
| P-05 | runbook-and-footprint-doc | W0 (docs only) | low | rc.84 | none |
| P-06 | audit-actor | W1.1 | high | rc.85 | none |
| P-08 | local-trim | W1.1 | medium | rc.85 | none |
| P-10 | patient-reads (retry, no time limit) | W1.1 | medium | rc.85 | none |
| P-19 | minion-cap | W1.1 | medium | rc.85 | D-3 |
| P-07 | stable-folder-and-name | W1.2 | medium | rc.85 | P-01, P-06 |
| P-09 | keep-current-store-and-api | W1.3 | high | rc.85 | P-01, P-06, P-07 |
| P-11 | low-priority-chunk | W1.2 | high | rc.85 | P-10, D-8 |
| P-12 | scheduler | W1.4 | high | rc.85 | P-07, P-08, P-09, P-10, P-11 |
| P-13 | cli-bridge-writes | W1.4 | high | rc.85 | P-09, P-06 |
| P-14 | cli-verbs-and-rows | W1.5 | medium | rc.85 | P-13, P-02, P-09 |
| P-20 | security-review (Opus) | W1.6 | high | rc.85 | P-06, P-09, P-10, P-11, P-12, P-13, P-14, P-19 |
| P-15 | servers-screen-keep-current | W1.U1 | medium | rc.85 | prototype BL-1011 approval, P-09, P-01 |
| P-16 | blackbox-pulled-line | W1.U1 | medium | rc.85 | prototype BL-1011 approval, P-01, P-07 |
| P-17 | log-filing-under-minion-id | W1.U1 | medium | rc.85 | prototype BL-1011 approval, P-03 |
| P-18 | batches-and-old-copies | W1.U2 | medium | rc.85 | prototype BL-1011 approval, P-15, P-17, BL-1009 batch reader |
| P-21 | live-proof | W2 | medium | rc.85 | P-20 PASS, owner ACL, P-12, P-14, P-15, P-16, P-17 |

## Dependency edges (real ones)

```
P-01 -> P-02, P-07, P-09, P-15, P-16
P-06 -> P-07, P-09, P-13
P-07 -> P-09
P-09 -> P-12, P-13, P-14, P-15
P-07 -> P-12, P-16
P-08 -> P-12
P-10 -> P-11, P-12
P-11 -> P-12
P-13 -> P-14
P-02 -> P-14
P-03 -> P-17
P-15 + P-17 -> P-18
{P-06,P-09,P-10,P-11,P-12,P-13,P-14,P-19} -> P-20 -> P-21
prototype P-04 + owner approval (BL-1011) + the contract file `docs/prototypes/contracts/servers-keep-current.md` (written right after approval, PIPELINE step 9, by the prototype's author) -> P-15, P-16, P-17, P-18
owner ACL for rcagent on BG-SRV-UK-01 -> P-21
BL-1009 batch reader packet (set by that groomer) -> P-18
```

Shared files and who owns them in which step (so no two packets in one step collide):

| Shared file | Order |
|---|---|
| `internal/server/servers.go` | P-01 (W0) -> P-06 (W1.1) -> P-07 (W1.2) |
| `internal/server/testdata/parity-routes.txt` | P-09 (W1.2) -> P-14 (W1.4) |
| `internal/capabilities/docs.go`, `internal/capdata/capabilities.json`, `internal/clicore/schemas/*` | P-02 (W0) -> P-14 (W1.4) |
| `internal/remote/saltmaster/saltmaster.go` | P-10 (W1.1) -> P-11 (W1.2) |
| `docs/mcp/CHANGELOG.md`, `internal/mcp/contract.go` | P-02 only. Every RC item (BL-1008, BL-1009, BL-1012) also bumps the contract: whoever merges second takes the next free `## Contract N` and renumbers. This is the one cross-item hot spot. |
| `web/src/components/servers/UseTimeline.svelte` | P-17 (W1.U1) -> P-18 (W1.U2) |

## The parity rule for this item (every packet repeats its own line)

| Door | Reads | Writes |
|---|---|---|
| CLI | `unravis servers list` (+ `pullState`), `unravis blackbox coverage --host` | `unravis servers pull`, `unravis servers keep-current` (behind `--yes`, audit line with actor) |
| MCP | `servers_list` (+ `pullState`, `keepCurrent`) | none: `later: BL-955` (needs the BL-956 security decision) |
| Code mode | `unravis.servers_list` | none: `later: BL-955` |
| UI | Servers screen and Blackbox view lines | the switch and "Pull now" |

## Backlog lines to add (I may not edit `docs/BACKLOG.md`; the caller adds them)

- BL-1010.1 pull state read from disk in `servers_list`, CLI and Code mode (P-01, P-02).
- BL-1010.2 one saved Blackbox per host named by the minion id; re-pull updates it (P-07).
- BL-1010.3 logs that name no computer filed under the minion id (P-03, P-17).
- BL-1010.4 keep-current choice, scheduler, trim, patient reads, low priority (P-08 to P-12).
- BL-1010.5 CLI `servers pull` and `servers keep-current` with `--yes` and actor in audit (P-06, P-13, P-14).
- BL-1010.6 screens (P-15, P-16, P-18) and raise of the 20-machine cap (P-19).
- BL-1010.7 live proof on BG-SRV-UK-01 after the ACL (P-21). Items tick only when live-verified (CLAUDE.md).

## Live-proof steps and who does them (P-21, W2)

| # | Step | Who |
|---|---|---|
| 1 | Apply the tier 2 ACL for `rcagent` on BG-SRV-UK-01, restart the master, turn the sudo option off on the saved server (`context.md`, "Blocked on the owner") | owner or the master's admin |
| 2 | Read-only proof of the ACL: `unravis servers browse` then `unravis servers plan` exit 0 on UK-01 | the PC agent, read-only |
| 3 | Manual pull through the screen, then `unravis servers list -o json` shows `pullState.state` `up-to-date` and `blackboxName` `BG-SRV-UK-01` | owner at the keyboard (the owner's own typed go for the first pull) |
| 4 | Pull again: `unravis blackbox status` lists the same number of Blackboxes; MCP `blackbox_get_coverage host=BG-SRV-UK-01` answers | agent, read-only |
| 5 | Switch "keep current" on (UI), wait one interval with the app open, see a new `lastPullAt` and an audit line with actor `ui` | owner |
| 6 | Measure the footprint on UK-01 (before, during, after) and write `docs/remote/CENTRAL-PULL-FOOTPRINT.md` numbers | the PC agent through the owner's chosen read-only route; the owner approves any command that runs on the server |
| 7 | A log with no computer in it from UK-01 is imported from "Use in this case": filed under `BG-SRV-UK-01` | owner |
| 8 | Other Live hosts one by one after D-2 | owner grants ACL per host |

Nothing in this plan writes to a server. Any later remote write needs the owner's own typed message in chat.

## What is verified and what is not

Verified by reading code: every path in `context.md` evidence. Not verified: anything on the live master; Salt behavior on a missed `-t`; the cost per chunk; the real name of the account the app signs in with (`rcagent` is named in the docs and BL-992); `internal/capdata/capabilities.json` generated or hand-edited (the builder runs the drift test named in P-14).
