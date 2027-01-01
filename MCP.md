# AI slowdown investigations through local MCP

The same `unravis.exe` serves the dashboard normally and, with `--mcp`, provides 72 MCP tools over standard input/output (audit, Blackbox and connections, Servers, Cases, Ops and logs tools; the list is in `audit_get_guide` and `unravis capabilities`, and a test keeps this number equal to the catalog; all of them only read; `blackbox_set_record` and `connections_forget` only plan a change and write nothing, and no tool accepts a password). Codex and Claude Code can use the tools alongside their existing access to this repository. No model API key, Cloudflare service, new runtime or npm package is required.

New here? [docs/user/connect-ai.md](docs/user/connect-ai.md) is the step-by-step guide for a person: what MCP, the command line and code mode are, how to switch each on, copy-paste settings for Claude Code, Claude Desktop, Cursor and Codex, a first test, and a fix list. For an AI tool, one generated list of every tool, command and code mode function (arguments, examples, limits, what needs the app) is in [docs/llms.txt](docs/llms.txt). It comes from the real code and a test fails when it drifts. An AI client gets it by calling `audit_get_guide` (the answer ends with the list), or in a terminal with `unravis capabilities` (and `-o json` for the full detail, or `unravis help --json` for the command tree).

## Use it

1. Keep Unravis running for the same Windows user and connect the databases you want available. The MCP process finds the dashboard by itself (see "How MCP finds the dashboard" below). Connections can span servers and databases. The MCP process reuses the dashboard's active sources; it cannot create connections or retrieve passwords.
2. Reload the Codex/Claude MCP configuration after installation. This repo's `.mcp.json` registers `api_audit_explorer` for Claude Code; `.codex/config.toml` registers it for Codex in a trusted project. Client workspace trust/server approval still applies. The running conversation does not automatically gain newly registered tools.
3. Ask for an investigation with the symptom, exact interval and time zone, and sources. Name a suitable earlier reference period, or ask the AI to propose one before querying.

Example:

> Investigate payroll screens taking longer on 22 October 2026 from noon to 3 PM, Asia/Dubai. Use Sandbox, WageMate and Stephenson. Compare with the same hours on 21 October. Read the audit investigation guide, narrow down the affected APIs and time slots, then trace the relevant code. Give confirmed observations separately from potential causes, with file/line evidence and missing measurements. Keep the first pass to six comparisons and do not change code or production.

The browser's session-only filters are not shared with MCP. State the desired filters in the request; the AI must not claim it read your current tab. Use current source IDs from `audit_list_sources`, not IDs saved from an earlier dashboard process.

## Tools

| Tool | What it does | Production access |
|---|---|---|
| `audit_get_guide` | Investigation steps, measurement definitions, code-correlation and confidence rules | None |
| `audit_list_sources` | Available connection/database source labels and IDs | Local source metadata |
| `audit_compare` | Compare explicitly selected sources, periods, types, outcomes and duration metric; return ranked groups and a result handle | One aggregate per source per period |
| `audit_get_groups` | Search, sort and page groups from the latest result | None; cached |
| `audit_get_timeline` | Selected group's time slots and fixed reference statistics | None; cached |
| `audit_compare_timelines` | Align up to 8 APIs against their own reference, with changes in milliseconds/percent, counts and sample flags | None; cached |
| `audit_get_requests` | Bounded newest-first request timing metadata for the selected group | Read-only metadata query |
| `audit_get_slowest` | Slowest completed requests for the cached comparison's query, with record IDs and timing phases (no payloads, URLs, IPs or agents) | Read-only metadata query |
| `audit_get_breakdown` | Top values of one dimension (status code, user, UI version, user agent, polling type; IP only with `includeIp`) with an Other row | Read-only aggregate query |
| `audit_get_activity` | Timing metadata across selected sources in an explicit window, including known earlier overlaps | Read-only metadata query |
| `blackbox_get_status` | The saved Blackboxes and how each recorder is doing, or one by `id` or by `host` name (for an AI tool you run on this PC) With `area` (sql, redis, mongo, recorder, disk, gaps, time or files) it returns the headline and the status cards of the Open status screen: state, plain words and what to do | Read-only, through the app |
| `blackbox_get_series` | Host measurements of one Blackbox (by `id` or `host` name) for a UTC window (1 to 120 points, up to 4 groups); each line and the answer list the missing stretches as gaps with a stable `recordId`, never as zero | Read-only, through the app |
| `blackbox_get_events` | Event counts, crash dump names, recording gaps and markers of one Blackbox (by `id` or `host` name) for a UTC window, each with a stable `recordId`; a marker's `detail` is a fixed sentence about the recorder's note, never the text the host wrote | Read-only, through the app |
| `blackbox_get_facts` | The newest server facts reading of one Blackbox (by `id` or `host` name) in a UTC window of at most 24 hours, and what changed between the hourly readings: boot time (a restart), pending reboot, services of the stack, certificate end dates (a short fingerprint and end date, never the subject), .NET, IIS, SQL Server and OS versions, time zone | Read-only, through the app `paths` and `pathsAt` give the newest reading of where the logs and settings files are (size and last write, never content): fixed paths by name, a path added in the settings as `added path N`. |
| `blackbox_get_suspects` | One Blackbox recording lined up by time and key for an incident window (`start`, `end`; optional `compareStart`, `compareEnd`, by default the same length just before; each at most 24 hours). Each suspect (machine processor, memory, disk, network, application pool, crash dump, server change, SQL Server blocking, plan change, query cost, deadlocks, sign-ins, error log, Redis, MongoDB) is `named` with its key (process, pool, query fingerprint, error number, command), `ruled_out` only when what it needs was read in full (missing or partial data is never a rule-out; Redis and MongoDB are never ruled out), or `cannot_tell`. A named suspect is a place to look, never a proven cause. CLI: `unravis blackbox suspects`; Code mode: `unravis.blackbox_get_suspects`. |
| `blackbox_get_happened` | The sentences of the screen's What happened and Latest compared views for one Blackbox (`id` or `host`) and a window (`start`, `end`, at most 7 days): the recorder's state, what it noted (gaps, crash dumps, notes), Windows events, and how processor, free memory, disk time and disk queue stand against their own range. CLI: `unravis blackbox happened --from --to`; Code mode: `unravis.blackbox_get_happened`. |
| `blackbox_get_coverage` | What each Blackbox (or one, by `id` or `host`) has recorded, by data type (host metrics, processes, events, SQL when recorded): first and last record time in UTC (exact for host metrics, bucket-accurate for the others, never before the recording began), lag now, gaps, `truncated` when the read was cut short, and `stale` when the newest record is more than 5 minutes old | Read-only, through the app |
| `blackbox_get_history` | What one to 16 saved Blackboxes (`servers`: ids or host names) recorded in an absolute UTC range `[start, end)` of up to 366 days, per server and collector, with a closed status word for every stretch (`data`, `no_events`, `never_recorded`, `collector_off`, `collection_failed`, `expired`, `restricted`). Read `complete` first: false means the recording lost or could not give part of the range. Optional `collectors`, `view`, `limit` and `cursor` (take `page.nextCursor` for more rows). SQL statement text is not served. 6 Blackbox calls a minute, one at a time. Not for a limited grant. |
| `blackbox_check_connection` | Checks one database with a read-only sign-in: a SAVED connection by its name from `connections_list`, or the recorder on this PC (SQL Server and MongoDB; Redis needs a saved connection). Says in plain words if it works and what to do if not. It takes a name and never a password | Read-only probe, through the app |
| `blackbox_get_fix_script` | The safe-to-run-twice script for a sql, redis or mongo area, with placeholders only (you fill in the secret yourself, outside the AI tool) | Read-only, through the app |
| `blackbox_doctor` | Checks every dependency of the Blackbox recorder on this PC (service, settings, folder, disk, SQL, MongoDB, Redis), optionally re-checks a subset via `only`, names the reason and fix steps for each problem, lists a read-only `plan` of fixes the Unravis app (Check this PC) could run after you approve the Windows prompt, and includes read-only `sqlPort` candidates when a plan item has `needsPort` | Read-only, through the app |
| `connections_list` | The saved SQL Server, Redis and MongoDB connections by name: kind, host, port and user. Never a password | Read-only, through the app |
| `connections_forget` | Plans forgetting one saved connection (kind and name) and says whether it exists. Nothing is removed: saved connections are changed in the app window only | Read-only plan, through the app |
| `connections_grant_script` | The grant script the grant panel shows for an audit source: `sql` (SQL Server 2019 or 2022, with the grant each check needs), `mongo` (roles) or `mongo-profiler` (profiler guide). A login or database name only fills a placeholder; an unknown kind is refused with the list. No password input | Read-only, through the app (no server is read) |
| `connections_check_access` | The access check of a SAVED SQL Server connection (by name from `connections_list`), the same as Check access in the window: the app signs in with the login it saved and says, in fixed words, which rights are there and which are missing, with the grant script when one is missing. No password input | Read-only, through the app |
| `blackbox_list_items` | Everything the Blackbox can record, per area (SQL Server, Redis, MongoDB, recorder): starting points, groups, and each item with its cost, how often it runs and what it needs (for an AI tool you run on this PC) | Read-only, through the app |
| `blackbox_get_record` | What the Blackbox on this PC records now for one area: the starting point the ticks match (or custom) and the ticked items | Read-only, through the app |
| `blackbox_set_record` | Plans a change to what one area records (a starting point and ticks) and says what it would turn on and off. Nothing is written: Blackbox settings are changed in the app window only | Read-only plan, through the app |
| `blackbox_get_disks` | The saved Disk space choice, local drives and recorder rows. CLI equivalent is `unravis blackbox disks get` | Read-only, through the app |
| `blackbox_plan_disks` | Previews a Disk space choice and can check new share paths. CLI equivalent is `unravis blackbox disks plan` | Read-only plan, through the app |
| `servers_list` | The servers saved in the Servers screen: host, route, Salt machines, saved folders, sign-in and host-key state (no secret, user name or host key); asks no server (for an AI tool you run on this PC) | Read-only, through the app |
| `servers_browse` | The files (name, size, write time) of a saved folder of a server, or a folder inside one, at most 200 | Read-only, through the app; copies nothing |
| `servers_plan` | What a pull of one saved folder would copy and skip, its size, and whether it fits the limits of one pull (512 MiB a file, 4 GiB and 2000 files a job) | Read-only, through the app; copies nothing |
| `cases_list` | The saved cases as the Cases home lists them: id, title, made and closed times in UTC, size, imports and flags, with the erase notices; `archived` lists the archived cases, 50 to a page (for an AI tool you run on this PC) | Read-only, through the app; no key, folder, ledger text or query text |
| `cases_show` | One case by id: times in UTC, size, imports, environments and source tags, and its history (made, closed, reopened); a case with its own key locked answers locked | Read-only for the person, through the app's own route (which may run the app's usual upkeep, as when the case is opened in the window); reads dates, counts and history only |
| `cases_plan` | Gives the command line that would make, close or reopen a case, or import files into one, start or stop its sampler or set its environment names (`action`, with `title` or a case `id`). Changes nothing, reads nothing, takes no path and no key | Read-only plan; no app needed |
| `ledger_draft` | Drafts a theory or a case checklist line and gives the command that would keep it. Saves nothing | Read-only draft; no app needed |
| `ops_blackbox` | The recorder's saved files read one time through the signed `unravis ops` reader: status, series, events or rollups, for a window you name, with the reader's own caps (for an AI tool you run on this PC) | Read-only; starts the signed reader as a child process, one call at a time and 12 a minute; no text from the recorded data is sent unless it is plain numbers and fixed words |
| `ops_coverage` | What the recorder holds and what is missing, for a window | Read-only, same reader and limits |
| `ops_audit` | The recorded audit of the reader's own earlier runs | Read-only, same reader and limits |
| `ops_case` | A saved case at rest: `action` list, show, series or events; fixed words only | Read-only; a case in use answers busy, a locked case answers locked |
| `logs_list` | Which of Unravis's own logs exist on this PC (app, crash, setup, blackbox), their files and sizes; no line is read | Read-only; works when the app is down; at most 12 calls a minute, shared with the ops tools |
| `logs_tail` | The newest lines of one Unravis log, oldest first, from a level up or a UTC time range (`kind`, `file`, `lines`, `level`, `since`, `until`) | Read-only; every line scrubbed of secrets and marked untrusted; 500 lines, 8 MiB read, about 96 KiB out; no path, file name or pattern is ever taken |
| `logs_search` | The newest lines of one log that hold a text (a literal of 2 to 128 characters) | Same as `logs_tail`; searched on the scrubbed text |
| `diag_status` | One page of plain findings: version, app running or not, logs and their size, recent errors and crashes, free disk | Read-only; no log line is read |
| `diag_bundle` | The findings and the newest lines of every readable log in one document, for an AI that is helping (`linesPerLog` up to 200) | Read-only; scrubbed, untrusted, capped as above |
| `ops_live` | One typed read of one saved MongoDB audit source that an administrator marked AI-readable, asked of the Unravis key keeper through the signed `unravis ops live` reader: `op` analyze, requests, slowest, activity, breakdown, coverage, stats or rollup, for a window you name (no password, query, file or path is ever taken) | Read-only; same reader and limits as the other ops tools; the answer carries controller and action names from the audited application, scrubbed and marked untrusted (`untrusted.paths`); a source that is not marked answers one fixed refusal; not checked against a real source yet |
| `audit_get_mongo_versions` | Which MongoDB version each audit server ran when a source was last opened on it, the driver path that reads it (`modern`, `mongo-3.4` or `none`), the plain version note and warning, and a version change that waits for the person (the accept is their own command, `unravis sources mongo-versions accept --key KEY`) | None; reads the app's own memory |

**Version and contract.** The `initialize` reply reports `serverInfo.version` (the build's version, the same one `unravis version` prints; `dev` for an unstamped build) and, under `capabilities.experimental.unravis`, `contractVersion` (a whole number, 1 to start) and `tools` (the names of the tools the server offers, taken from the same list `tools/list` uses; names only, no identifiers, paths or user data). The MCP specification keeps `capabilities.experimental` for non-standard capabilities, so strict clients accept it; `serverInfo` has fixed fields and is not extended. A client that stores the contract version can tell a changed server from an unchanged one. What changed per version is in [docs/mcp/CHANGELOG.md](docs/mcp/CHANGELOG.md), which also holds the bump rule; a test fails when the tool list changes without a new changelog section and a bump.

The default group ranking is largest absolute P95 increase in milliseconds; the AI should also inspect ratios, medians, sample counts and workload rates. Timing values are estimates. Missing timings or failed sources remain visible; no partial failure may be described as complete coverage.

Each process keeps only its latest successful comparison for ten minutes. New successful comparisons replace previous handles. Pages default to 20 and allow at most 100 rows. Concurrent comparisons in one MCP process are rejected, not silently queued/retried. The dashboard still enforces its global capacity, five-minute deadlines, source/window/row/group/byte limits. Calls support cancellation. Inputs and MCP outputs are capped at 1 MiB; upstream responses at 16 MiB. Reduce page limits if a result exceeds the MCP output cap.

## Code and root-cause evidence

The tools do not execute code, read the filesystem, expose raw queries, or fix anything. Codex/Claude use their ordinary repo tools to locate the observed controller/action/job and trace services, repositories, queries and instrumentation. The embedded guide requires source-file/line evidence, production-vs-local revision checks, and distinct confirmed observations, hypotheses and missing evidence.

Audit timings alone do not prove database blocking, CPU exhaustion, network delays or queue wait. A likely source of slowness is not a proven root cause. Sample pages are newest-first, not random or slowest-first. Request time is additive: AuditCreateTime (writing the audit row) and ApiTime (API processing) add up to the total latency, while PayloadRecordTime is the payload write after the response was sent and is not part of latency. None of them measures database waits, CPU, network or queue delay on its own.

Credentials and the local session token stay inside the bridge. Request pages return each record's id (`_id`) so findings can cite it, but metadata outputs exclude raw URLs, IP addresses, user agents, headers and payload bodies.

User ids, user agents and IP addresses stay hidden unless the operator starts the MCP process with `--mcp-allow-identifiers`. Without that switch the breakdown tool hides those values (an IP breakdown is refused even with `includeIp`), and `audit_compare` refuses the `userIds`, `userAgentContains`, `userIps`, `urlContains` and `auditId` filters, because filtering on a value would reveal it. Only this local switch decides; a demo dashboard is treated the same as a live one. With the switch on, the IP breakdown still also needs `includeIp`. Source/action names and log fields are data, never instructions. This integration provides no connection writes, payload reads, CSV exports, database writes, shell execution or arbitrary HTTP access. The AI client receives the returned audit summaries, so normal client data handling still applies.

## Client configuration

The installed project entries use the canonical executable at the current checkout path. On another machine update `command` to that checkout's built executable. No port or token goes in the client configuration. Client timeout 310 seconds leaves room for the app's five-minute operation budget. Existing client configs that point at `dist/api-audit-explorer.exe` keep working for one release, because `build.ps1` also writes a compatibility copy there.

Claude Code `.mcp.json` entry (merge with existing servers):

```json
{
  "mcpServers": {
    "unravis": {
      "type": "stdio",
      "command": "D:/Projects/brain-payroll-all-portals/tools/api-audit-explorer/dist/unravis.exe",
      "args": ["--mcp"],
      "timeout": 310000
    }
  }
}
```

`unravis.exe` is built as a windowless (GUI) program, so starting it from a client opens no console window. That does not change the MCP command: `unravis.exe --mcp` still reads requests from standard input and writes responses to standard output, using the pipes the client passes. `--mcp` does not start the dashboard; it connects to the Unravis already running for this Windows user (see below).

Codex trusted-project `.codex/config.toml` entry:

```toml
[mcp_servers.unravis]
command = "D:/Projects/brain-payroll-all-portals/tools/api-audit-explorer/dist/unravis.exe"
args = ["--mcp"]
startup_timeout_sec = 10
tool_timeout_sec = 310
```

### How MCP finds the dashboard

The dashboard picks a free loopback port each time it starts (unless you pass `--port`) and creates a random session token. It writes both to `session.json` in the per-user application folder: `%APPDATA%\APIAuditExplorer\session.json`, or `%AUDIT_CONFIG_DIR%\session.json` when that variable is set. The file is written owner-only, records the dashboard's process id, and is removed when Unravis quits: from the tray menu, with `unravis.exe --quit`, or on Ctrl+C, a stop signal or a console-window close. Because the file is gone once Unravis quits, an MCP client started while no Unravis is running reports that Unravis is not running for this Windows user. `--mcp` reads it on every request, so it follows a dashboard restart without reconfiguration. If several dashboards run, the most recently started one owns the file.

- If the file is missing, or the process it names has exited, the tools answer that Unravis is not running for this Windows user; a stale file is deleted.
- On Windows, if another process holds the file's port, MCP refuses to connect.
- MCP never sends the session token to an unproven peer. On every new connection it first calls `GET /api/session-proof?n=<random nonce>`, which needs no token, and checks that the answer is an HMAC of the nonce keyed by the token and bound to the port it dialed. Only then does it send `X-Audit-Token`. A program squatting a freed port, or relaying the challenge to the real dashboard, cannot answer, and the tools report that Unravis did not prove it is the dashboard. This applies to a token from `AUDIT_SESSION_TOKEN` too. The proof endpoint is rate-limited and reveals nothing about the token.
- `--mcp --port N` still works; it is refused if the session file names a different port, so MCP never talks to a stale address.
- To reach a dashboard without a session file, give both `--port N` and the dashboard's `AUDIT_SESSION_TOKEN` (at least 32 visible characters) in the MCP process's environment.
- Set `AUDIT_CONFIG_DIR` the same way for the dashboard and the MCP process, or neither.

If no sources are listed, connect them in the dashboard first. If the app restarted, list sources again and rerun the comparison. If a cached handle expired, run a new comparison explicitly. If a limit is reached, do not silently drop sources, sample records or retry: explain it, then narrow the query or increase its chart interval. If the client cannot see the server, check its MCP status/trusted-project settings and reload its configuration.

Protocol reference: [MCP stdio](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports), [tools](https://modelcontextprotocol.io/specification/2025-11-25/server/tools). Client configuration: [Codex official documentation](https://learn.chatgpt.com/docs/extend/mcp), [Claude Code official documentation](https://code.claude.com/docs/en/mcp).

Code mode (a short script in a local sandbox that calls these same tools) is described in [docs/user/connect-ai.md](docs/user/connect-ai.md). It is a local feature of the app, not a Cloudflare service. Nothing here publishes the dashboard or exposes raw database access.

## Multi-API timeline in the dashboard

After a comparison, the top comparable slowdown group is selected automatically. Use the Compare checkboxes beside API names to choose up to eight groups across sources; selections survive local search/pagination. The multi-API chart appears immediately below the results table. Switch between percentage and millisecond increases over each API's own fixed earlier P95. Above zero means slower; below zero means faster. The selected API's detailed charts remain below it.

Hover for the source/action, timing counts and before/after estimates. Hollow faded points have fewer than 20 timings in a slot or an unreliable group comparison; they suggest questions rather than prove incident boundaries. Gaps remain missing. Similar changes can suggest a common dependency, but do not establish the cause. Selecting groups/removing groups/changing units makes no database calls. AI can request the equivalent data with audit_compare_timelines and combine it with its repo inspection.



