# BL-1010 Central pull finished: plan

Item folder: `.forge/bl-1010-central-pull/` (context.md, decisions.md, spec.md, packets/). Shared rules that override anything here: `docs/research/rc-agent-grooming/SHARED-RULES.md` (R1 lanes, R2 one contract bump, R3 `$BASE`, R4 standalone packets, R6 release split, R7 live reads, R8 ticks).

## Mode

**Detailed.** Deciding factors: 22 packets over backend, CLI bridge, a scheduler, a hash-chained audit change, a Salt command-text change and three screens; five of them touch credentials, remote reads or the audit chain and need the Opus security review (P-20); and shared hot files (`internal/server/servers.go`, `parity-routes.txt`, `matrix.go`) force an order.

## Waves and the owner's rule

Wave labels are only `W0`, `W1`, `W2`; order inside a wave is `step 1`, `step 2`, and so on. Two packets in one step never share a path, with one exception: the append-only files of SHARED-RULES R1b (`parity-routes.txt`, `docs/ui/entrypoints.json`, `docs/ui/BACKEND-ONLY.md`). A packet that only adds its own lines to them waits for nobody and keeps both sides on a conflict (P-09 and P-14 share them in step 3).

- **W0** (can start now; owner go not named for BL-1010 in the brief, so this plan assumes it only for read-only plumbing, docs and a prototype: confirm with the owner): step 1 P-01 pull state reader, P-04 prototype (docs only, feeds BL-1011), P-05 runbook and footprint doc. Step 2 P-02 its three doors, P-03 the check reports which computer a log names and whether the file was pulled.
- **W1** (waits for the owner's prototype approval for screens, and for the security review for the writes): every packet that writes anything on this PC, builds the scheduler, changes the audit chain or the Salt command text, or changes a screen. Screens are marked "(UI)" and need `Depends on: prototype BL-1011 approval`.
- **W2**: live proof, after the review passes and the owner has applied the Salt permission (P-21).
- **Release** (R6): W0 targets `rc.84`; W1 and W2 target `rc.85`. P-04 is docs only and targets `rc.84` ("prototypes for BL-1011"). Fallback written down once: P-02 sits after BL-1009 P-14 in lane D; if BL-1009 P-14 is not merged by the rc.84 cut, P-01 and P-02 move together to rc.85 (the field and its doors never ship apart); nothing else changes. BL-1010 is ticked only by P-21 (R8), so the rc.84 part needs no partial-group allowance: UNVERIFIED, read `docs/ci/COMPLETENESS-GATES.md` before the cut.

## Packets

| Id | Name | Wave and step | Risk | Release | Depends on |
|---|---|---|---|---|---|
| P-01 | pull-state-reader | W0 step 1 | low | rc.84 | none |
| P-04 | prototype-keep-current | W0 step 1 (docs only) | low | rc.84 | none |
| P-05 | runbook-and-footprint-doc | W0 step 1 (docs only) | low | rc.84 | none |
| P-02 | pull-state-twins (MCP, CLI, Code mode) | W0 step 2 | low | rc.84 | P-01; lane D: BL-1009 P-14 before it, BL-1009 P-17 (folds its fragment) after it |
| P-03 | check-names-computer | W0 step 2 | low | rc.84 | P-01 |
| P-06 | audit-actor | W1 step 1 | high | rc.85 | P-01 (`servers.go` order) |
| P-08 | local-trim | W1 step 1 | medium | rc.85 | none; D-5 |
| P-10 | patient-reads (retry, no time limit) | W1 step 1 | medium | rc.85 | none |
| P-19 | minion-cap | W1 step 1 | medium | rc.85 | D-3 |
| P-07 | stable-folder-and-name | W1 step 2 | medium | rc.85 | P-01, P-06; D-6 |
| P-11 | low-priority-chunk | W1 step 2 | high | rc.85 | P-10; D-8 A (not built with D-8 C) |
| P-13 | cli-bridge-writes | W1 step 2 | high | rc.85 | P-06; lane K: BL-1006 P-02 (`sources_import.go`) |
| P-09 | keep-current-store-and-api | W1 step 3 | high | rc.85 | P-01, P-06, P-07, P-08; D-5, D-10 |
| P-14 | cli-verbs-pull-and-rows | W1 step 3 | medium | rc.85 | P-13, P-02; lane K: BL-1007 P-03 (`matrix.go`, `drift_test.go`) |
| P-12 | scheduler | W1 step 4 | high | rc.85 | P-07, P-08, P-09, P-10, P-11 (only with D-8 A); D-4 |
| P-22 | cli-verb-keep-current | W1 step 4 | medium | rc.85 | P-14, P-09, P-13; D-10 |
| P-20 | security-review (Opus) | W1 step 5 | high | rc.85 | P-06, P-07, P-08, P-09, P-10, P-11, P-12, P-13, P-14, P-19, P-22; D-2 |
| P-16 | blackbox-pulled-line (UI) | W1 step 3 | medium | rc.85 | prototype BL-1011 approval, P-01, P-07; lane U: after BL-1009 P-18; D-1, D-9 |
| P-17 | log-filing-under-minion-id (UI) | W1 step 3 | medium | rc.85 | prototype BL-1011 approval, P-03; D-1 |
| P-15 | servers-screen-keep-current (UI) | W1 step 5 | medium | rc.85 | prototype BL-1011 approval, P-09, P-01, P-22, P-19; lane U: after BL-1009 P-18; D-1, D-10 |
| P-18 | batches-and-old-copies (UI) | W1 step 6 | medium | rc.85 | prototype BL-1011 approval, P-15, P-17, BL-1009 P-15 and P-16; D-1, D-7 |
| P-21 | live-proof | W2 | medium | rc.85 | P-20 PASS, owner permission on the Salt master, P-05, P-12, P-14, P-22, P-15, P-16, P-17, P-19 |

Count: 22 packets (P-01 to P-22).

## Which packet each decision blocks

| Decision | Kind | Blocks (packet ids of this plan) | If unanswered |
|---|---|---|---|
| D-1 screens join the prototype round | Confirm | P-15, P-16, P-17, P-18 | the screens join the one round |
| D-2 which servers and who widens the Salt permission | Choice | P-21 step 8; informs P-20 | A: UK-01 only |
| D-3 more than 20 computers | Confirm | P-19 | 60 |
| D-4 while the app is closed | Choice | P-12 | A: only while open |
| D-5 how far back and how long to keep | Choice | P-09 (starting numbers), P-08 (local trim), P-12 | A: 30 and 30 |
| D-6 name already taken | Confirm | P-07 | A: "(pulled copy)" name |
| D-7 old time-stamped copies | Confirm | P-18 | A: leave, offer remove |
| D-8 low priority text | Choice | P-11, and P-12 (which is written to use it) | P-11 not built, P-12 waits; D-8 C builds P-12 without it |
| D-9 which screen carries the line | Confirm | P-16 | A: saved Blackbox row and status pop-up |
| D-10 lowering the window asks first | Choice | P-09, P-15, P-22 | A: asks first |

## Dependency edges (real ones)

```
P-01 -> P-02, P-03, P-06 (servers.go order), P-07, P-09, P-15, P-16
P-06 -> P-07, P-09, P-13
P-07 -> P-09, P-12, P-16
P-08 -> P-09, P-12
P-10 -> P-11, P-12
P-11 -> P-12 (only with D-8 A)
P-13 -> P-14, P-22
P-09 -> P-12, P-15, P-22
P-02 -> P-14 (generated files and docs.go order)
P-14 -> P-22
P-22 -> P-15
P-19 -> P-15 (web/src/lib/servers.ts order)
P-03 -> P-17
P-15 + P-17 -> P-18
{P-06,P-07,P-08,P-09,P-10,P-11,P-12,P-13,P-14,P-19,P-22} -> P-20 -> P-21
P-05 -> P-21 (CENTRAL-PULL-FOOTPRINT.md)
prototype P-04 + owner approval (BL-1011) + the contract file `docs/prototypes/contracts/servers-keep-current.md` (written right after approval, PIPELINE step 9, by the prototype's author) -> P-15, P-16, P-17, P-18
owner permission on the Salt master for BG-SRV-UK-01 -> P-21
BL-1009 P-14 (lane D) -> P-02 -> BL-1009 P-17 (P-17 folds P-02's fragment)
BL-1006 P-02 (lane K, sources_import.go) -> P-13
BL-1007 P-03 (lane K, matrix.go, matrix_test.go, drift_test.go) -> P-14
BL-1009 P-18 (lane U) -> P-15, P-16
BL-1009 P-15, P-16 (batch planner and doors) -> P-18
BL-1010 P-01 -> P-06 -> BL-1006 P-02 (the actor helper; the BL-1006 side states it)
```

No edge exists only for an append-only file (R1b): `parity-routes.txt`, `docs/ui/entrypoints.json` and `docs/ui/BACKEND-ONLY.md` are shared by P-09, P-14, P-22 and P-15 without any wait between them, except that P-22 flips the row P-09 added and P-15 flips the entries P-09 added (both already depend on P-09).

How a builder knows the prototype is approved: `docs/prototypes/registry.json` has a screen with `"slug": "servers-keep-current"` and the file `docs/prototypes/contracts/servers-keep-current.md` exists. If either is missing, stop.

## Merge lanes this item takes a place in (SHARED-RULES R1)

| Lane | BL-1010 packets and their place |
|---|---|
| K clicap matrix and parity (SHARED-RULES R1 as written there) | `matrix.go`, `matrix_test.go`, `drift_test.go`: BL-1006 P-02 -> BL-1007 P-03 -> P-14 -> P-22. `internal/clisrv/sources_import.go`: BL-1006 P-02 -> P-13. `parity-routes.txt` is append-only (R1b), so P-09, P-14 and P-22 are in no lane for it. P-09 is in lane K for no file |
| D doors (`internal/mcp/outputschema.go` and the other door files) | BL-1009 P-14 -> P-02 -> BL-1009 P-17 (P-17 folds every contract fragment, so it is last in the lane) |
| U web screens (`BlackboxPanel.svelte`, `BlackboxStatusDialog.svelte`, `web/src/lib/blackbox.ts`, and `docs/ui/entrypoints.json` for an edit of existing lines) | after every earlier item's lane U packets, the last of which is BL-1009 P-18 -> P-16 and P-15 (both rc.85, after approval). P-15 is in lane U because it flips the two `keep-current` entries P-09 added; P-09, P-14 and P-22 only add lines and are not |
| S series route, C coverage | none |

Inside the item, files that more than one packet edits and their order:

| Shared file | Order |
|---|---|
| `internal/server/servers.go` | P-01 (W0) -> P-06 (W1 step 1) -> P-07 (W1 step 2) -> P-09 (W1 step 3; only the `Keep` field of `ServersDeps`) |
| `internal/server/testdata/parity-routes.txt` (append-only, R1b) | P-09 writes two `ui-only <reason>` rows; P-14 flips two other rows (`POST .../pulls` and the pull-status `GET`); P-22 flips the row P-09 added (`PUT .../keep-current`). Each changes only its own rows, so no wait except P-22 after P-09 |
| `internal/clicap/matrix.go`, `matrix_test.go`, `internal/capabilities/drift_test.go` | BL-1007 P-03 -> P-14 (adds `servers.pull`, `servers.pullStatus`: 1 changing command, `servers pull`) -> P-22 (adds `servers.keepCurrent`: 1 changing command, `servers keep-current`) |
| `internal/capabilities/docs.go`, `internal/capdata/*`, `docs/llms.txt`, cmdtree goldens | P-02 (W0) -> P-14 -> P-22. Generated files are never merged by hand: after a conflict re-run the generator named in the packet (R2) |
| `internal/clisrv/servers_write.go`, `handler.go` | P-13 -> P-22 |
| `docs/ui/entrypoints.json` | P-09 adds two `backendOnly` route entries, P-14 two `cli` entries, P-22 one `cli` entry (all additions, append-only, no wait between them). P-15 flips the two route entries to `ui` (an edit of existing lines: lane U, after P-09) |
| `docs/ui/BACKEND-ONLY.md` | P-09 adds two lines; P-15 removes them (after P-09) |
| `web/src/lib/servers.ts`, `internal/remote/registry/registry.go` | P-19 (the 20 to 60 constants) -> P-15 (comment at line 727 only) |
| `internal/remote/saltmaster/saltmaster.go` | P-10 -> P-11 |
| `internal/remote/pull/*` | P-08 (new trim files) and P-07 (new origin and lock files) add files and share none |
| `web/src/components/servers/UseTimeline.svelte`, `web/src/lib/serversTimeline.ts`, `web/src/lib/copy/serversKeepCopy.ts` | P-17 -> P-18 for the first three files; `serversKeepCopy.ts` (new in P-15, P-18 adds its sentences): P-15 -> P-18 |

The contract (R2): BL-1010 adds fields only (`pullState`, `keepCurrent`). That is additive, so there is no `ContractVersion` bump (`docs/mcp/CHANGELOG.md` lines 5 and 49). P-02 writes the fragment `docs/mcp/contract-fragments/BL-1010-P-02.md`; BL-1009 P-17 folds it and deletes it, and lane D puts P-17 after P-02 (SHARED-RULES R1), so the fragment is never left behind. If P-02 is cut from rc.84 (it then moves to rc.85 with P-01), P-17 does not wait for it and its fragment is folded by the rc.85 bump. No BL-1010 W1 packet adds a tool, field or group after P-02 (P-02 already declares `keepCurrent`, `skipped`, `trimNote`), so none writes a second fragment or bumps. If a builder finds a W1 change to a door's output, it writes a fragment `docs/mcp/contract-fragments/BL-1010-<packet>.md` and does not touch `contract.go`.

## Eval conventions (every packet, stated once, repeated in each packet in full)

1. Run every Eval in Git Bash from the repository root, except a line that starts with `powershell`.
2. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the packet's first commit message (R3). Stacked packets use the parent's tip.
3. The scope check of packet `P-NN` is: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-NN-*.md) | wc -l` prints 0.
4. A test the packet creates is counted: `go test <pkg> -run '<names>' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints N, where N is the number of names the packet lists. A subtest family is counted with `grep -c -- '--- PASS: <Test>/'`.
5. Playwright specs run as `cd tools/e2e && npx playwright test specs/<file>`; the web unit tests as `node web/tests/<file>`.
6. `LIVE:` lines name the host and the exact read and are never the only eval of a packet.

## Names used on screens (one name per thing)

| Thing | Screen word | Not used on screens |
|---|---|---|
| a server Unravis copies from | computer | machine, minion, host, node |
| the switch | Keep this computer up to date | keep current, keep-current (that is the CLI verb only) |
| the copy action | Pull now / "copy" in sentences | job, origin, stable folder |
| states | Up to date, Not caught up, Paused, will carry on, Failed, Never pulled, Unknown | Behind, Stopped (those two belong to recorder health, BL-1005) |
| a saved Blackbox that came from a pull | "Pulled from <computer>" | pulled copy (only in the D-6 clash name) |

## The parity rule for this item (every packet repeats its own line)

| Door | Reads | Writes |
|---|---|---|
| CLI | `unravis servers list` (+ `pullState`, `keepCurrent`), `unravis servers pull-status`, `unravis blackbox coverage --host` | `unravis servers pull`, `unravis servers keep-current` (behind `--yes`, audit line with actor) |
| MCP | `servers_list` (+ `pullState`, `keepCurrent`) | none: `later: BL-955` (needs the BL-956 security decision) |
| Code mode | `unravis.servers_list` | none: `later: BL-955` |
| UI | Servers screen and Blackbox view lines | the switch and "Pull now" |

## Backlog lines to add (I may not edit `docs/BACKLOG.md`; the caller adds them)

- BL-1010.1 pull state read from disk in `servers_list`, CLI and Code mode (P-01, P-02).
- BL-1010.2 one saved Blackbox per host named by the minion id; re-pull updates it (P-07).
- BL-1010.3 logs that name no computer filed under the minion id (P-03, P-17).
- BL-1010.4 keep-up-to-date choice, scheduler, trim, patient reads, low priority, low-disk skip, pause after refusals (P-08 to P-12).
- BL-1010.5 CLI `servers pull`, `servers pull-status` and `servers keep-current` with `--yes` and actor in audit (P-06, P-13, P-14, P-22).
- BL-1010.6 screens (P-15, P-16, P-18) and raise of the 20-computer limit (P-19).
- BL-1010.7 live proof on BG-SRV-UK-01 after the Salt permission (P-21). Items tick only when live-verified (CLAUDE.md), by a small separate PR (R8).

## Live-proof steps and who does them (P-21, W2)

| # | Step | Who |
|---|---|---|
| 1 | Apply the tier 2 Salt permission for `rcagent` on BG-SRV-UK-01, restart the master, turn the sudo option off on the saved server (`context.md`, "Blocked on the owner") | owner or the master's admin |
| 2 | Read-only proof of the permission: `unravis servers browse` then `unravis servers plan` exit 0 on UK-01 | the PC agent, read-only |
| 3 | Manual pull through the screen, then `unravis servers list -o json` shows `pullState.state` `up-to-date` and `blackboxName` `BG-SRV-UK-01` | owner at the keyboard (the owner's own typed go for the first pull; its time is quoted in the record) |
| 4 | Pull again: `unravis blackbox status` lists the same number of Blackboxes (an entry named exactly `BG-SRV-UK-01`; if the status shows `BG-SRV-UK-01 (pulled copy)` the record says FAIL, D-6 name clash); MCP `blackbox_get_coverage host=BG-SRV-UK-01` answers | agent, read-only |
| 5 | Switch "keep up to date" on (UI), wait one interval with the app open, see a new `lastPullAt` and an audit line with actor `ui` (the pull line then carries `schedule`) | owner |
| 6 | Measure the footprint on UK-01 (before, during, after) and write `docs/remote/CENTRAL-PULL-FOOTPRINT.md` numbers | the PC agent through the owner's chosen read-only route; the owner approves any command that runs on the server |
| 7 | A log with no computer in it from UK-01 is imported from "Use in this case": filed under `BG-SRV-UK-01` | owner |
| 8 | Other Live hosts one by one after D-2 | owner grants the permission per host |

Nothing in this plan writes to a server. Any later remote write needs the owner's own typed message in chat.

## What is verified and what is not

Verified by reading code: every path in `context.md` evidence, and (this pass) the parity checker rejecting a `cli` row whose op is not in the matrix (`internal/server/parity_routes_test.go:64`), the matrix test that needs a command for every Human-Allow row (`internal/clicore/cmdtree/parity_test.go:704`), and the drift set of changing commands (`internal/capabilities/drift_test.go:407`). Not verified: anything on the live master; Salt behavior on a missed `-t`; the cost per chunk; the real name of the account the app signs in with (`rcagent` is named in the docs and BL-992); which generated files each generator touches (P-02 and P-14 list the ones found by grep).

## Replan 2026-12-08: deferred last

New direction from the owner: the RC agent reaches the Salt master, the master reaches the minion, the minion reaches that server's own Unravis. There is no common Unravis for now, so anything that needs one Unravis reaching many servers moves to the very end (release label "later").

| Packet | Decision | Why |
|---|---|---|
| P-01 pull state reader, P-02 pull state twins, P-03 import check names the computer | later | they read the files a PC Unravis pulled (`pull-record.json`, saved Blackbox per computer) |
| P-04 prototype, P-05 runbook and footprint doc | later | prototype and runbook of the central pull |
| P-06 audit actor | STAYS rc.85 | generic helper; BL-1006 P-02 needs it; its file-order edge from P-01 is reversed |
| P-07 stable folder and name, P-08 local trim, P-09 keep-up-to-date store and routes, P-10 patient reads, P-11 low-priority chunk, P-12 scheduler | later | the PC-side pull machinery |
| P-13 CLI bridge writes, P-14 and P-22 CLI verbs, P-15 Servers screen, P-16 Blackbox pulled line, P-17 log filing, P-18 batches and old copies, P-19 minion cap | later | doors and screens of the central pull |
| P-20 security review, P-21 live proof | later | review and proof of the central pull |

Owner answers recorded: D-2 any server can be selected (no UK-01-only restriction), D-8 A. Questions left for the owner are in `docs/research/rc-agent-grooming/REPLAN-2026-12-08.md`. BL-1005 REQ-016 (a saved copy is judged as of `pulledThrough`) reads a file that already exists today and is left in place.


## Cross-reference update 2026-12-08

**Update 2026-12-08 (owner chose BL-1007 D-1 B).** Wherever this file says BL-1007 P-03, read BL-1007 P-13 then BL-1007 P-15 (the old P-03 is held); BL-1007 P-05 is now BL-1007 P-17 (lane U); BL-1007 P-07 is now BL-1007 P-19 (the Opus code review). The lane order is in `docs/research/rc-agent-grooming/SHARED-RULES.md` R1.

