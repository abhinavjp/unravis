# UI parity gaps: web UI vs CLI vs MCP vs Code mode

Written 2026-12-03 from `origin/master` (read only, nothing was run, so nothing here is "verified on live data").
Owner rule: whatever a person can do in the web UI must also be possible through the command line, the MCP tools and Code mode.

## Words used

- **CLI** = the `unravis` command (`cmd/audit-explorer`, command list in `internal/clicore/cmdtree/testdata/commands.golden`). `unravis-blackbox` is a separate exe for the recorder.
- **MCP** = the 33 tools (10 `audit_*`, 13 `blackbox_*` and `connections_*`, 3 `servers_*`, 2 `cases_*`, 5 `ops_*`; this line was written for 13 and updated for the Open status twins only) in `MCP.md` and `internal/mcp/tools.go`. The 3 Blackbox tools run only on the person's own stdio AI tool, not for a host grant (`internal/clicap/matrix.go`, BBM-1). Two more tools, `unravis_types` and `unravis_execute`, run Code mode for a host that holds a grant (`internal/mcpsrv/codetools.go`).
- **Mod** = Code mode: a short script in a local sandbox that calls `await unravis.<tool>(input)` (`internal/codemode`, `cmd/audit-explorer/codemode.go`, `unravis code types|run`, `docs/user/connect-ai.md`). Its functions are the same 33 tools (`internal/codemode/bindings/testdata/unravis.d.ts`). There is no Claude Code plugin in this repo, only `.claude/settings.json`.
- **Built** = code is on `origin/master`. **Planned OPS-nn** = in `docs/ops/CLI-PARITY-PLAN.md` and the route ledger, not built. **GAP** = nothing exists.
- Gap size: **S** one small read command on a handler that already exists. **M** a new command plus tests, or a write that needs `--yes`. **L** many routes, long jobs, or a security review is needed.
- Safety note "secret" means the action holds a password, key or token. Those stay in the window on purpose: the right parity is a clear refusal message, not a command. They are marked **By design** and not counted as gaps.

## Where the repo already tracks this

- `internal/server/testdata/parity-routes.txt` lists all 209 route and method pairs. A test (`internal/server/parity_routes_test.go`) fails if a route has no line. Count: 11 `cli`, 65 `planned`, 133 `ui-only` (42 of those are secrets or credentials, 60 are "undecided, no plan item yet").
- `docs/ops/CLI-PARITY-PLAN.md` (2026-11-26) and `BL-610` in `docs/BACKLOG.md`: `unravis ops ...` and OPS-01..15. Only OPS-01 (the ledger test) exists. No `ops`, `update`, `import`, `timeline` or `servers` command is in `commands.golden`.
- `internal/clicap/matrix.go` has rows for `grant.list|approve|revoke` and `code.replay` but no command is behind them.

## The table

| # | UI action | HTTP route | CLI | MCP | Mod | Gap | Safety note |
|---|---|---|---|---|---|---|---|
| **Sources and data** | | | | | | | |
| 1 | List sources | `GET /api/sources` | `unravis sources list` (built) | `audit_list_sources` (built) | `unravis.audit_list_sources` (built) | none | read only |
| 2 | See a source's fields, schema, stats, coverage (Coverage drawer) | `GET /api/sources/{id}/fields`, `/schema`, `/stats`, `/coverage` | `unravis sources show`, `sources coverage` (built, BL-951) | `audit_get_source_coverage` (built) | `unravis.audit_get_source_coverage` (built) | none | read only; not live-verified |
| 3 | Add a source (file or connection) to a case | `POST /api/sources`, `POST /api/cases/{id}/sources` | none | none | none | L | the connection form holds a secret; a file-only path could go first |
| 4 | Edit a source | `PUT /api/cases/{id}/sources/{sourceId}` | none | none | none | M | write, needs `--yes` |
| 5 | Remove a source | `DELETE /api/sources/{id}`, `DELETE /api/cases/{id}/sources/{sourceId}` | none | none | none | M | destroys data; `--yes`; never MCP or Mod |
| 6 | Set case environments | `GET/PUT /api/cases/{id}/environments` | `unravis cases environments get, set` (built, BL-1069) | `cases_show`, `cases_plan` (plan only) | `unravis.cases_show`, `unravis.cases_plan` | none | small write; not live-verified |
| 7 | List and read Mongo sources of a case | `GET /api/cases/{id}/mongo-sources` | none | none | none | S | read only, no secrets shown |
| 8 | Case sampler (set, read, clear) | `GET/POST/DELETE /api/cases/{id}/sampler` | `unravis cases sampler get, set, clear` (built, BL-1069) | `cases_show`, `cases_plan` (plan only) | `unravis.cases_show`, `unravis.cases_plan` | none | writes a setting; not live-verified |
| 9 | Connections drawer: saved SQL/Mongo connections, remember, forget, test | `/api/connections/*`, `/api/sql-connections*`, `/api/probe/reachable` | none | none | none | **By design** | credentials; at most add a read-only "is it reachable" check (S) |
| 10 | SQL grant scripts and access check | `GET /api/grant-scripts`, `POST /api/sql-connections/access` | none | none | none | S | script text is not a secret; access check uses a saved login |
| **Importing** | | | | | | | |
| 11 | Find files on this PC (Discover, Find on PC) and locate | `/api/discover/*` | none | none | none | M | read only; planned OPS-06 |
| 12 | Import popup: importer list, check files, run import, progress, cancel | `GET /api/importers`, `/api/cases/{id}/imports*`, `/discover/imports` | none | none | none | L | writes into a case; long job; planned OPS-12 |
| 13 | Retry a failed file | `PUT/DELETE /api/cases/{id}/retries*`, `.../retry` | none | none | none | M | planned OPS-12 |
| **Cases** | | | | | | | |
| 14 | List cases | `GET /api/cases` | `unravis cases list` (built) | `cases_list` (built, BL-951, stdio only; fake dashboard and real handler tests, not live-verified) | `unravis.cases_list` (built) | none | read only; the matrix rows `cases.*` keep MCP Deny for a host grant on purpose (the two tools are for the person's own AI tool, like Servers), which still needs an owner ruling |
| 15 | Open one case | `GET /api/cases/{id}` | `unravis cases show` (built) | `cases_show` (built, BL-951, stdio only; not live-verified) | `unravis.cases_show` (built) | none | same ruling for a host grant |
| 16 | Create a case (Create wizard) | `POST /api/cases` | none | none | none | M | planned OPS-11; no key setting in the first cut |
| 17 | Close, reopen a case | `POST /api/cases/{id}/close`, `/reopen` | none | none | none | S | planned OPS-11 |
| 18 | Archive, restore, free space, erase a case; orphan files | `/api/cases/{id}/archive`, `/restore-*`, `/free`, `DELETE /api/cases/{id}`, `/api/cases/restore`, `/orphan-files`, `/erased/{id}` | none | none | none | L | deletes data; `--yes`, dry run first; never MCP or Mod |
| 19 | Case key and master key (lock, unlock, set, change, remove, rewrap, reset), key keeper | `/api/cases/{id}/key*`, `/api/master-key/*`, `/api/keeper/*` | none | none | none | **By design** | secrets; refusal text only |
| 20 | Verify a case file | `GET/POST/DELETE /api/cases/{id}/verify` | none | none | none | S | read only |
| 21 | Case health panel and run | `GET /api/cases/{id}/health`, `POST .../health/run` | `unravis doctor` is about the app, not a case | none | none | S | read only |
| 22 | Workspace and saved views | `/api/cases/{id}/workspace`, `/views*` | none | none | none | S | per-case UI state; low value for AI |
| 23 | Checklist items | `/api/cases/{id}/checklist*` | none | none | none | S | small write |
| 24 | Ledger (findings) per case and shared; copy, reuse | `/api/cases/{id}/ledger*`, `/api/ledger*` | `cases show --section theories` (one case), `unravis ledger list, add, set, remove`, `cases theories`, `cases checklist` (built, BL-1071; reuse and copy are app only) | `cases_show`, `ledger_list`, `ledger_draft` (draft only) (built) | `unravis.cases_show`, `unravis.ledger_list` (built) | M | writes stay in the app; a person approves; not live-verified |
| 25 | Export (preview, confirm, file) and case report | `/api/export*`, `/api/cases/{id}/export`, `/report` | none | none | none | L | writes a file with case data; scrub step must run; `--yes` |
| **Analysis (read)** | | | | | | | |
| 26 | Compare sources, groups, one API's timeline, compare timelines, guide | `POST /api/analyze` | `audit compare, groups, timeline, timelines compare, guide` (built) | `audit_compare`, `audit_get_groups`, `audit_get_timeline`, `audit_compare_timelines`, `audit_get_guide` (built) | same names in `unravis.*` (built) | none | read only. The route ledger still says `/api/analyze` is "ui-only, undecided": fix the ledger |
| 27 | Requests list, slowest calls, breakdown, activity | `POST /api/requests`, `/slowest`, `/breakdown`, `/activity` | `audit requests, slowest, breakdown, activity` (built) | `audit_get_requests`, `_slowest`, `_breakdown`, `_activity` (built) | same (built) | none | read only, scoped by grant |
| 28 | Record detail and payload | `POST /api/record`, `/api/payload` | none | none | none | **By design** | payloads are private; tools refuse them on purpose |
| 29 | Patterns panel | `POST /api/patterns` | `unravis audit patterns` (built) | `audit_get_patterns` (built) | `unravis.audit_get_patterns` (built) | none | read only; not live-verified |
| 30 | Daily, hour heat map, endpoint daily, roll-up views | `GET /api/daily`, `/hourgrid`, `/endpoint-daily` | `unravis audit daily, hourgrid, endpoint-daily` (built) | `audit_get_daily`, `_hourgrid`, `_endpoint_daily` (built) | same (built) | none | read only; not live-verified |
| 31 | Slow call screen and call trace | `POST /api/call-trace`, `/api/cases/{id}/call-trace` | none | none | none | M | read only; planned OPS-13 |
| 32 | Investigation, tracing paper, timeline, lanes, suspects (Guided analysis) | `/api/cases/{id}/investigation`, `/tracing`, `/timeline`, `/lanes`, `/lanes/sql`, `/lanes/mongo` | none | none | none | L | lane runs open saved connections; planned OPS-13 |
| **Blackbox** | | | | | | | |
| 33 | See Blackboxes and how each recorder is doing, and the eight status cards of Open status | `GET /api/blackbox` | `unravis blackbox status [--area ...]` (BBCK-8, built, unit-tested only) | `blackbox_get_status` with `area` (built, stdio only) | `unravis.blackbox_get_status` (built) | S | read only |
| 33a | Check a saved SQL, Redis or Mongo connection; list and forget saved connections; read a fix script | `POST /api/blackbox/check-saved`, `GET /api/(sql-connections, redis-connections, connections/recent)` | `unravis blackbox check`, `unravis connections list|save|forget`, `unravis blackbox fix-script` (BBCK-8, BBRS-3, built, unit-tested only) | `blackbox_check_connection`, `connections_list`, `connections_forget`, `blackbox_get_fix_script` (built, stdio only) | `unravis.<same names>` (built) | S | no password anywhere; `save` is a refusal and `forget` only plans, because the window owns the credential and the delete |
| 34 | Charts: host measurements for a window | `GET /api/cases/{id}/series` | none | `blackbox_get_series` (built, stdio only) | `unravis.blackbox_get_series` (built) | S | read only; planned OPS-14 |
| 35 | Events, dumps, gaps, markers | `GET /api/cases/{id}/events` | none | `blackbox_get_events` (built, stdio only) | `unravis.blackbox_get_events` (built) | S | read only; planned OPS-14 |
| 35a | What each Blackbox has recorded, by data type, with lag and stale (RC R7); `--host` name on the three reads (RC R2) | `GET /api/blackbox`, `POST /api/blackbox/{id}/series` | `unravis blackbox coverage`, `--host` on `status`, `series`, `events` (built, BL-963) | `blackbox_get_coverage` (built, stdio only) | `unravis.blackbox_get_coverage` (built) | S | read only; built on a fake dashboard, not live-verified |
| 36 | Blackbox diagnostics, host reading, resource panel, collect | `/api/blackbox/{id}/diagnostics`, `/host-reading`, `/api/cases/{id}/resource`, `/collect` | `unravis blackbox diagnostics`, `blackbox host-reading`, `cases resource` (built); collect none | `blackbox_get_diagnostics`, `blackbox_get_host_reading`, `cases_resource` (built); collect none | `unravis.blackbox_get_diagnostics`, `unravis.blackbox_get_host_reading`, `unravis.cases_resource` (built); collect none | M | read only; collect still open (it writes into a case) |
| 37 | Add, validate, check, test a Blackbox; set or show the read key | `POST /api/blackbox*`, `PUT .../key`, `POST .../reveal-key` | none | none | none | **By design** | read key is a secret |
| 38 | Remove a Blackbox from the list | `DELETE /api/blackbox/{id}` | none | none | none | M | `--yes`; planned OPS-14 |
| 39 | Place wizard on this PC: install, start, stop, apply, update, remove, snapshot, pack | `/api/blackbox/this-pc/*`, `/api/blackbox/pack` | `unravis-blackbox install, start, stop, apply, update, remove, snapshot` (built, other exe, not under `unravis`) | none | none | M | needs admin; changes a service; MCP and Mod stay Deny; planned OPS-05 |
| 40 | Wizard pickers: drives, folders, targets, Mongo and Redis checks | `/api/blackbox/this-pc/drives, folders, targets, mongo/check, redis/check` | `unravis-blackbox` has `mongostatus`, `redisstatus`, probe commands (built) | none | none | S | window helpers; the exe covers the checks |
| 41 | Recorder SQL, Mongo, Redis logins (set, clear) | `/api/blackbox/this-pc/(sql, mongo, redis)/...` | `unravis-blackbox` `sqllogin`, `mongopassword`, `redispassword` (built) | none | none | **By design** | secrets; never MCP or Mod |
| **Servers (Salt)** | | | | | | | |
| 42 | List, add, edit, remove a saved server | `GET/POST/PATCH/DELETE /api/servers`, `PUT .../secret` | list: `unravis servers list` (built, BL-952, fake route only); add, edit, remove, secret: none (the PowerShell `tools/remote/Invoke-RemoteSalt.ps1` is a dev tool, not `unravis`) | list: `servers_list` (built, stdio only) | list: `unravis.servers_list` (built) | L | add and secret hold a password; remove could come next |
| 43 | Test a server, pin or replace its host key | `POST /api/servers/{id}/test`, `/host-keys`, `/pin`, `/replace-key` | none | none | none | M | trust decision; a person must approve; `--yes` |
| 44 | Browse the server's files | `POST /api/servers/{id}/browse` | `unravis servers browse` (built, BL-952, fake route only) | `servers_browse` (built, stdio only) | `unravis.servers_browse` (built) | M | read only on a production server, a saved folder or a folder inside one (never a path with ..) |
| 45 | Plan a pull (what would be copied) | `POST /api/servers/{id}/plan` | `unravis servers plan` (built, BL-952, fake route only) | `servers_plan` (built, stdio only) | `unravis.servers_plan` (built) | M | read only; safe first step |
| 46 | Pull, watch progress, resume, discard, read pulled files | `/api/servers/{id}/pulls*` | none | none | none | L | copies logs from a live server; load limits; `--yes` |
| 47 | Add a machine or source from a server; Blackbox settings history; check the audit chain | `/api/servers/{id}/machines`, `/sources`, `/blackbox/config-history`, `GET /api/servers/audit/verify` | history and audit check: `servers config-history`, `servers audit-verify` | history and audit check: `servers_config_history`, `servers_check` | history and audit check: yes | M | adding holds a secret and stays in the window; the history read is built (BL-1073, not live-verified), rollback is not |
| **App, updates, settings** | | | | | | | |
| 48 | Start, stop, status of the app | (`app` verbs, launch) | `app start, stop, status` (built) | none | none | S | MCP and Mod should stay Deny (stopping the app kills the tool) |
| 49 | Version and about | `GET /api/version`, `/api/info` | `unravis version` (built) | none | none | S | read only |
| 50 | Updates: status, check, download, install, dismiss, history, settings | `/api/update*`, `/api/update-check` | none (`checkupdate.go` is the tray) | none | none | L | signed update only; rollback; Opus review (OPS-07) |
| 51 | Code mode settings, switch on, command line window, cancel a run | `GET/PUT /api/code/settings`, `POST /api/code/runs/{id}/cancel` | `unravis code types, run` (built); settings none | `unravis_types`, `unravis_execute` (built, grant only) | this is the Mod | M | switching on stays owner only |
| 52 | AI access panel: approve, deny, revoke a host, stop and resume, see evidence | `/api/mcp/profiles*`, `/stop`, `/resume`, `/evidence/{alias}` | none (matrix rows `grant.*` have no command) | none (an AI must not approve itself) | none | M | security; CLI side is the only parity worth building |
| 53 | Logs info, diagnostics | `GET /api/logs/info` | `unravis doctor` (partial) | none | none | S | scrub secrets; planned OPS-03 |
| 54 | Glossary, help, tour, "what's new", plain-words toggle | none (static pages) | none | `audit_get_guide` covers measurement words only | none | S | text only; a `unravis glossary` read command would close it |
| 55 | Time zone toggle, filters, chips, ranges, zoom | none (view state) | flags `--start --end --source ...` (built) | tool inputs (built) | same | none | not a real action, covered by inputs |
| 56 | Open a folder on this PC | `POST /api/local/open-folder` | none | none | none | **By design** | window only |

## Counts

- UI actions listed: 56.
- Fully covered (CLI, MCP and Mod all there): 4 rows (1, 26, 27, 55; row 55 is view state, not a real action).
- By design (secrets, payloads, window only), not counted as gaps: 6 rows (9, 19, 28, 37, 41, 56).
- Real gaps: 46 rows. Size: L 8, M 18, S 20 (counted from the Gap column).

## Biggest gaps, suggested order

1. Read-only first, one pass: Blackbox status, series, events for the CLI (rows 33 to 35) and cases list and show for MCP and Mod (rows 14, 15; built as `cases_list`, `cases_show`, BL-951 part 2). The handlers and the Mod/MCP bindings already exist, so this is small.
2. Source detail, coverage, patterns, daily and heat-map reads (rows 2, 29, 30) as CLI plus MCP plus Mod tools. Pure reads.
3. Servers read steps: `servers list`, `browse`, `plan` (rows 42, 44, 45). They are what the owner uses on live servers and nothing in `unravis` reaches them today.
4. Investigation timeline and lanes (rows 31, 32): the largest read feature with no CLI, MCP or Mod. Also unblocks BL-612.
5. Import from the CLI, with `--yes` (rows 11 to 13), then case create, close, reopen (rows 16, 17).
6. Writes behind `--yes` and a hash-chained audit line: servers pull (row 46), export and report (row 25), source add, edit, remove (rows 3 to 5), archive and erase (row 18).
7. Updates (row 50) and grants (row 52) last, because they need the security decision (OPS-S1) and an Opus review.
8. Housekeeping: fix the ledger line for `/api/analyze` (row 26), and give the 60 "undecided" routes a plan id.
