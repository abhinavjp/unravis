# BL-1010 Central pull finished (R3): context

> **Replan 2026-12-08.** Everything in this item except P-06 (the audit actor helper) is deferred last: the owner's main flow has no central Unravis (the RC agent reaches the Salt master, the master reaches the minion, the minion reaches that server's own Unravis). Answered: D-2 and D-8 A. The other decisions stay open and are asked again only when the owner re-opens the central flow.

## Goal

**Problem.** R3 says one central dashboard must pull from the Blackbox on every server, with host names equal to each server's Salt name (its minion id, for example `BG-SRV-UK-01`), so an agent can join evidence with alerts. The pull itself works (BL-732, live 28 Nov: 52 of 52 files, 98.5 MB from BG-SRV-UK-01), but four things are missing:

1. A pulled Blackbox is saved under a time-stamped label such as `192.168.1.40 / BG-SRV-UK-01 (pulled 28 Nov 15:20)`, so MCP `host=BG-SRV-UK-01` finds nothing, and every pull adds one more saved Blackbox (the list holds 50).
2. Pulled logs are filed with no computer (`host: ''`), so a log that names no computer cannot be imported unless the person adds a computer by hand.
3. Nothing keeps a host current. Every pull is a manual click, and nothing remembers "last pulled" after the app restarts.
4. The screens cannot show "keep this host current" or the last pull time, and more than 8 hosts cannot be read together.

**Outcome.** A pulled host is one saved Blackbox named by its Salt minion id, updated in place by every re-pull. Logs that name no computer are filed under the minion id. The owner can switch "keep this computer current" on per machine; a bounded, low-priority, resumable pull runs while Unravis is open. The Servers screen and the Blackbox view show the last pull time. The CLI starts pulls and sets the choice (writes behind `--yes` with an audit line naming the actor); the CLI, MCP and Code mode read the pull state.

**Done when** (R3, owner wording: "coverage lists every Live app server and Live SQL server as collecting"):
- `unravis blackbox coverage --host <minion id>` and MCP `blackbox_get_coverage` answer for each Live host that the owner chose, by minion id, with no "more than one" error. Proven live on BG-SRV-UK-01 first, then the other Live hosts the ACL allows.
- A second pull of the same host leaves the saved Blackbox count unchanged and moves its last record time forward.
- `unravis servers list -o json` and MCP `servers_list` show `pullState` per machine; Code mode `unravis.servers_list` the same.
- Every item of REQ-001 to REQ-093 in `spec.md` passes its eval, and the live proof (W2) is recorded in `docs/blackbox/LIVE-CHECK-<date>.md` style.
- Your steps for the live proof: (1) ask the Salt master's administrator for the permission described under "Blocked on the owner" below; (2) type your go in chat before the first real pull on BG-SRV-UK-01; (3) for each further server, ask the administrator for the same permission (D-2).

**Not in scope.** MCP and Code mode pull (`later: BL-955`, needs BL-956 first); a new collector or agent (deferred by the owner, `CLAUDE.md`); direct SSH route (parked); Windows event-log export; gzip before base64 and append-resume of a growing file (named in `docs/remote/SKIP-COPIED-FILES.md`, deferred); the host-reading card (`BlackboxHostCard.svelte`, step 9) is not changed; remote writes of any kind to a server (this item only reads servers; it writes on the owner's PC).

## Evidence

All paths are in the worktree `D:\Scratch\rc-groom`. "Read" means I opened the file; nothing was run.

| Fact | Locator |
|---|---|
| R3 text and Done when | `docs/research/rc-agent-grooming/source/Unravis-Developer-Requirements.txt:195-201` |
| Item text, BL-979 open list, BL-731, BL-732 live proof, BL-952, BL-955, BL-956, BL-962, BL-992 | `docs/BACKLOG.md` (grep the ids); BL-1010 at line 1261 |
| Pull reads a file through `salt <id> cmd.run` (PowerShell or `dd`+`base64`), 128 KiB chunks (max 192 KiB) | `internal/remote/saltmaster/saltmaster.go:62-63, 605-629` |
| Functions the app uses on the master: `salt-key -L`, `salt-run manage.status`, `test.ping`, `grains.item`, `cmd.run` | `saltmaster.go:172, 216, 278, 297, 398` |
| No duration limit on a pull by default | `internal/remote/pull/plan.go:24, 30-32` (`MaxDuration` zero); wiring `cmd/audit-explorer/servers.go:40-49` uses `pull.DefaultLimits()` |
| Limits: 512 MiB a file, 4 GiB a job, 3 in parallel, 25 MiB/s, 2000 files | `plan.go:30-32` |
| A job folder is `StagingRoot/<server id>/<job id>`; staging root is the cache folder `APIAuditExplorer/pulled` | `cmd/audit-explorer/servers.go:67-81`, `internal/remote/pull/pull.go:178-180` |
| Job id is random per pull; resume uses the same id; `srvJobRe` is `^job-[0-9a-f]{16}$` | `internal/server/servers.go:1043-1049, 1069-1079, 116` |
| Job list is in memory only, capped at 30, one running job per server | `servers.go:110, 894-966` |
| Folder state on disk: `pull-origin.txt` (`machine|kind|folder`), `pull-record.json`, `<file>.state` | `pull.go:30-34, 163-170, 246-262` and `docs/remote/SKIP-COPIED-FILES.md` |
| A changed file (size or mtime differs) restarts from byte 0; unchanged done files are skipped | `pull.go:206-217, 451-454` |
| Earlier-job reuse (hard link) is by origin | `internal/remote/pull/reuse.go:24-105` |
| Pulled Blackbox is saved with a time-stamped label and no recorder name | `servers.go:1177-1202` (`bbsaved.AddInput{Name: label, Location: ...}`) |
| Saved list holds 50; two records are "same" by canonical place or by recorder host+name | `internal/bbsaved/bbsaved.go:36, 131-137, 245`; no method changes a location |
| MCP `host` matches the saved Blackbox NAME, ignoring case, and errors on 0 or 2+ matches | `internal/mcp/blackbox_host.go:69-110` |
| Case use of a Blackbox is by name | `web/src/lib/serversTimeline.ts:84` (`useInCase(caseUseApi, caseId, box.name)`) |
| Logs are imported with `host: ''` | `web/src/lib/serversTimeline.ts:94` |
| The check reports a computer name only for `needs-computer`; a log with none gets `no-computer` | `internal/server/import_check.go:366-376`; verdict list `:48-55` |
| An importer with a picked host and no name inside the file files it under the picked host | `internal/importer/iis/common.go:148-150` |
| Host list entry (label, aliases, role, tz) and 200 cap | `internal/hosts/hosts.go:37-70` |
| One saved server holds at most 20 minion ids (the master has 27 accepted) | `internal/remote/registry/registry.go:46, 225`; 27 in `docs/BACKLOG.md` BL-732 text |
| Audit record has no actor field; the chain hashes the JSON of the record | `internal/remote/audit/audit.go:33-47, 231-244` |
| Existing CLI read verbs run MCP tool code on the owner's bridge | `internal/clisrv/handler.go:51-60, 279-282`; `internal/clicore/cmdtree/servers_reads.go` |
| Owner-op write pattern: exact-path `InternalPOST`, dry run default, `--yes`, capability row "people at the keyboard only" | `internal/clisrv/sources_import.go:20-60`; BL-962 text in `docs/BACKLOG.md` |
| Parity rows today: `POST /api/servers/{id}/pulls` is `ui-only`, `GET /api/servers`, browse, plan are `cli` | `internal/server/testdata/parity-routes.txt:203-222` |
| MCP `servers_*` tools: allow-list of fields, 6 calls a minute, scoped bridge refused | `internal/mcp/servers.go:30-60, 100-130` |
| `ContractVersion` is 9 | `internal/mcp/contract.go:12` |
| Servers screen is `web/src/components/servers/*` (steps Connect, Trust, Pick, Reach, Has, Pull, Land) | `web/src/components/servers/ServersPage.svelte`, `SavedServers.svelte`, `LandStep.svelte`, `UseTimeline.svelte` |
| "Blackbox host card" in the item text: `BlackboxHostCard.svelte` is the two-window host READING card, not the saved-Blackbox row | `web/src/components/BlackboxHostCard.svelte:1-60` (UNVERIFIED which component the owner means; made a prototype question, D-9) |
| Tier 1 and tier 2 ACL text, "never grant `cp.*`", `cmd.run` equals SYSTEM PowerShell | `docs/ops/REMOTE-SALT-SUDOERS.md:7-76` |
| BL-992: the master refuses `cmd.run` for `rcagent` since 2026-12-06; browse and plan could not be live-checked | `docs/BACKLOG.md` BL-992 |
| Design: schedules run only while the app is open, under the owner's logon, never another identity | `docs/remote/SERVERS-DESIGN.md:4.7` |
| Owner rule: never a time limit on a slow server, limit our own load | `docs/blackbox/LOAD-NOT-DURATION.md` rules 1 and 2; BL-814 lists the remaining Salt `-t` timeouts as WRONG/NEEDS-DESIGN |
| Primary-source research on Salt `cp`, `-t`, `file.seek_read`, minion id | `docs/research/rc-agent-grooming/research/G-central-pull-primary.md` |

Searches that found nothing (so I say UNVERIFIED rather than guess):
- UNVERIFIED: any code that stores "keep current" or a schedule for pulls. `grep -rniE "keep.?current|keepCurrent|schedule" internal/remote internal/server/servers*.go` found none.
- UNVERIFIED: any code that persists last pull time across restarts, beyond the files in the job folder. `grep -rn "lastPull" internal web/src` found none.
- UNVERIFIED: whether the app's saved Servers sign-in uses the account `rcagent`. The ACL doc and BL-992 name `rcagent`; the registry entry user is typed by the owner (`registry.go` `User`).

## What is unavailable

- The live master: the ACL for `rcagent` on BG-SRV-UK-01 is not applied, so browse, plan and pull cannot be checked live today (owner step, section "Blocked on the owner" below).
- The owner's PDF: only the text copy of the requirements is on this PC.
- No build, test or Playwright run (freeze). Every statement about behavior is from reading code.

## Impact coverage

| Area | What this item touches |
|---|---|
| Actors | the owner at the keyboard (UI and CLI); the Unravis app's own timer (keep-current); AI hosts through MCP and Code mode (read only: pull state) |
| States | per computer: never pulled, running, up to date, Not caught up, Paused (will carry on), failed with a plain reason, off. Per run: skipped because another pull is running, or because the PC drive has under 5 GiB free (REQ-082); a run missed because the app was closed is shown as Not caught up (on a battery the run still goes ahead: not asked) |
| Permissions | the Salt account on the master (`cmd.run` on the chosen minion: SYSTEM PowerShell there); the owner's own typed message for any remote write (none planned); sealed server list and secret stay inside `internal/remote` |
| Integrations | Salt master over SSH; saved Blackbox list (`bbsaved`); host list (`hosts.json`); import check and import; case tags by Blackbox name; MCP, CLI, Code mode |
| Regressions to guard | existing pulls and resume (`pull_test.go`, `reuse_test.go`, `prune_test.go`); the 50-entry Blackbox list; case tags that carry the old time-stamped name; the "not on your computer list" fix for a log that names an unlisted computer; the audit chain verifies old lines; `parity-routes.txt` test; MCP schema goldens; `unravis.d.ts` golden |

## Blocked on the owner: the master ACL for `rcagent` on BG-SRV-UK-01

In plain words: ACL means the list on the Salt master of who may run which command on which computer. Right now the account `rcagent` is not allowed to run the copy command on BG-SRV-UK-01, so nothing can be proved live until the owner (or the master's admin) adds it. Nothing in the build waits for this; only the live proof (P-21) does.

What the owner must do (or ask the master's admin to do), exactly, from `docs/ops/REMOTE-SALT-SUDOERS.md` tier 2:

1. On the Salt master, create `/etc/salt/master.d/unravis-remote.conf` with a `publisher_acl` for `rcagent` on target `BG-SRV-UK-01` listing at least `test.ping`, `grains.item` and `cmd.run` (the doc's block also lists `test.version`, `grains.items`, `status.*`, `service.status`, `service.get_all`, `file.file_exists`, `file.stats`, `file.read`; the Servers code uses only `test.ping`, `grains.item` and `cmd.run`, `saltmaster.go:278, 297, 398`).
2. Run the doc's `chmod 755` line for `/var/cache/salt`, `/var/cache/salt/master`, `/var/cache/salt/master/jobs`, `/var/run/salt`, `/var/run/salt/master`, then restart the Salt master service.
3. Keep the tier 1 sudoers lines for `salt-key -L` and `salt-run` (they are separate from `publisher_acl`).
4. In Unravis, on the saved server, turn "Salt needs sudo" off (`SaltSudo`, `registry.go`), because with `publisher_acl` the `salt` calls run without sudo.
5. Know what this grants: `cmd.run` on UK-01 is any PowerShell as SYSTEM there (`REMOTE-SALT-SUDOERS.md:19`). The doc keeps it to the one server. Pulling the other Live hosts needs the same ACL on each: a second, separate owner decision (D-2).

The read-only check that proves it is done (run on the owner's PC, nothing is written to any server):
1. `unravis servers list` shows the saved server with the machine `BG-SRV-UK-01` ticked and host key `pinned`.
2. `unravis servers browse --id <srv id> --machine BG-SRV-UK-01 --dir D:\UnravisBlackbox` exits 0 and lists `bb-YYYYMMDD-HH.ndjson` files and `manifest.json`.
3. `unravis servers plan --id <srv id> --machine BG-SRV-UK-01 --kind blackbox --dir D:\UnravisBlackbox` exits 0 and prints `fits` true (with `-o json`).
Before the ACL, step 2 fails with a `salt-master` reason (BL-992).

## Open human decisions

Listed with options in `decisions.md`: D-1 pull and keep-current go to the BL-1011 round; D-2 which Live hosts and the ACL; D-3 more than 20 machines per saved server; D-4 how the schedule runs while the app is closed (R4 conflict); D-5 how far back and how long to keep a host's files; D-6 name clash with a live Blackbox of the same name; D-7 what to do with old time-stamped saved Blackboxes; D-8 server-side low priority needs a grammar change; D-9 which screen is the "Blackbox host card"; D-10 lowering the number of days deletes older copies on this PC, so the app asks first. D-5 now covers both how far back to pull (30 days) and when a local file is deleted (30 days after the server stops listing it). Words used in the decisions are defined in the box at the top of `decisions.md`. Of the ten, five are choices (D-2, D-4, D-5, D-8, D-10) and five are confirmations (D-1, D-3, D-6, D-7, D-9); each says what happens if you do not answer.
