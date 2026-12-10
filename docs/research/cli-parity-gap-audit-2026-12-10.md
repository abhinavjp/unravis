# CLI, MCP and Code Mode gap audit (Unravis and Blackbox)

Date: 2026-12-10. Read-only audit of `origin/develop` at `c2467bbff` (the snapshot also read, but not rebuilt, by the web UI sources under `web/src`). Nothing was built or run; every verdict is "per the code" unless it says "live". Asked by nachi: "find out gaps in cli for features". Rule from nachi: everything gets a CLI equivalent, and done means CLI, MCP, Code Mode, guide, tooltips and help ship with the item.

Successor of `docs/research/ui-parity-gaps.md` (3 Dec, 56 rows, route level). That list is route-based and has gone stale: `cases_list`, `cases_show`, Blackbox reads, servers list/browse/plan, logs, diag, the `ops` reader and 38 tools shipped since. This audit adds what a route list cannot see: screens computed in the browser, what the recorder writes but nothing reads, query inputs, CLI-only features with no screen, and help, guide and tooltip completeness. A visual explorer with filters is next to this file: `cli-parity-gap-explorer.html` (open it by double click, it has the data inside).

## Result in five lines

1. **66 open gaps**: 59 where a screen has something a door lacks, 5 where a door has something the screen lacks, 2 stale lists. 2 more are closed on purpose (secrets, trust) and only need a clear refusal text.
2. **11 gaps are value 5** (they answer "when, where and why was it slow") and 17 are value 4. The top ones: `audit_compare` drops six answer fields the first screens use, so Pulse, Where and Traffic-and-slowness have no door; the Patterns, Daily/Hour-heat-map and Investigation-timeline screens have no door at all; the default ranking differs between screen and doors.
3. **The recorder writes more than anything reads**: the SQL service extras (memory grants, pending I/O, latches, workers) have no reader on any surface, and `ops blackbox` cannot open the SQL service files at all. CLI, MCP and Code Mode refuse the Redis, Mongo, SQL error log and extra-counter groups that the charts show.
4. **Reverse gaps exist**: the recorder's Redis and Mongo TLS settings, the AI-readable mark, config history and rollback are command line only; five built backends have no screen (`docs/ui/BACKEND-ONLY.md`).
5. **Help is behind the code**: the nine `audit` commands have no worked example, the MCP self-documentation test covers 10 of 38 tools, `MCP.md` says 33 tools, and no user page describes the analysis screens or their twins. 27 gaps have no backlog item yet.

## How the ranking works

Investigation value (1 to 5, how much the gap hurts someone finding the cause of a slowdown, including on a server run through Salt):

- **5**: Answers when, where, why it was slow.
- **4**: Gets data in reach or makes it trustworthy remotely.
- **3**: Trust, completeness, capture set-up.
- **2**: Organises or outputs findings.
- **1**: Housekeeping.

Size: **S** one small change on a handler that exists, **M** a new command plus tests, **L** many routes, long jobs or a review. Class: read only, write (needs `--yes` and a hash-chained audit line), or review (the Opus security review comes first, per BL-956 and OPS-S1). Ties are ordered small first.

Surface states: built, partial (some inputs or fields missing), none, closed by design, planned (named in the ops plan but not built).

## Ranked gap list

| # | Value | Size | Gap | Area | CLI | MCP | Code Mode | Backlog today | Class |
|---|---|---|---|---|---|---|---|---|---|
| GAP-01 | 5 | S | Default ranking "Extra waiting" (impact) is not a sort option | Analysis reads | partial | partial | partial | none | read only |
| GAP-02 | 5 | S | Redis, Mongo, SQL error log and extra counters refused by CLI, MCP, Code Mode | Blackbox reads | partial | partial | partial | none | read only |
| GAP-03 | 5 | M | Patterns panel (stalls, episodes, step days) | Analysis reads | none | none | none | none (ledger: undecided) | read only |
| GAP-04 | 5 | M | `audit_compare` drops overview, rollups, load windows, request volume, timings, warnings | Analysis reads | partial | partial | partial | none (ledger says /api/analyze is ui-only: stale, BL-957) | read only |
| GAP-05 | 5 | M | The server-side reader cannot open the SQL service files | Blackbox reads | partial | partial | partial | OPS-R2 (SQL files not covered) | read only |
| GAP-06 | 5 | M | Redis slowlog and latency rows, Mongo operation list | Blackbox reads | none | none | none | none | needs the Opus security review first |
| GAP-07 | 5 | M | Lanes with the reason text (and BL-612 IIS lane) | Investigation | none | none | none | OPS-13, BL-612, BL-953 | read only |
| GAP-08 | 5 | M | Slow call screen and call trace | Investigation | none | none | none | OPS-13 | read only |
| GAP-09 | 5 | M | Suspect verdicts are computed in the browser | Investigation | none | none | none | OPS-13 does not name it | read only |
| GAP-10 | 5 | L | SQL service extras are recorded and never read back | Blackbox reads | none | none | none | BL-792 (reader pending) | read only |
| GAP-11 | 5 | L | Investigation timeline, tracing paper, suspects | Investigation | none | none | none | OPS-13, BL-953 (nothing built) | read only |
| GAP-12 | 4 | S | Source detail: coverage, fields, schema, stats | Analysis reads | none | none | none | BL-951 (part 1 not built), ledger: undecided | read only |
| GAP-13 | 4 | S | Host map (labels, aliases, time zones) | Analysis reads | none | none | none | OPS-15 (planned) | read only |
| GAP-14 | 4 | S | Timeline answer lacks load correlation | Analysis reads | partial | partial | partial | none | read only |
| GAP-15 | 4 | S | Request pages: filter by quality state, oldest first, whole query | Analysis reads | partial | partial | partial | none | read only |
| GAP-16 | 4 | S | Breakdown: hour of day, request size, time zone, drill row | Analysis reads | partial | partial | partial | none (ops_live has both dims, for marked keeper sources only) | read only |
| GAP-17 | 4 | S | Host facts and watched paths have no reader on screen, CLI or MCP | Blackbox reads | none | none | none | none (only `ops blackbox --group facts --include-text`) | read only |
| GAP-18 | 4 | S | Per-volume free-space history | Blackbox reads | partial | partial | partial | none | read only |
| GAP-19 | 4 | M | Daily table, hour heat map, endpoint daily, roll-up | Analysis reads | partial | partial | partial | BL-951 (part 1 not built), ledger: undecided | read only |
| GAP-20 | 4 | M | Operation view (one row per API and kind) and "slower than reference" scope | Analysis reads | none | none | none | none | read only |
| GAP-21 | 4 | M | Activity: user and operation filters; per-minute stall counts | Analysis reads | partial | partial | partial | none | read only |
| GAP-22 | 4 | M | SQL ERRORLOG events as discrete rows | Blackbox reads | none | none | none | none | read only |
| GAP-23 | 4 | M | Diagnostics (why the recorder runs late) and host reading | Blackbox setup | none | none | none | OPS-14 | read only |
| GAP-24 | 4 | M | Case resource view and fired rules | Cases | partial | partial | partial | OPS-14; `ops case series\|events` read the events at rest | read only |
| GAP-25 | 4 | M | Find files on this PC / a server folder, with the reason per file | Data in | none | none | none | OPS-06 (`ops sources scan`), BL-611 | read only |
| GAP-26 | 4 | L | Import files into a case | Data in | none | none | none | OPS-12, BL-954 (`sources import-list` only saves linked sources) | write: --yes + audit line |
| GAP-27 | 4 | L | Live SQL and Mongo lanes | Investigation | none | none | none | OPS-13 | needs the Opus security review first |
| GAP-28 | 4 | L | Pull files from a server: start, progress, list, discard, fetch | Servers | none | closed by design | closed by design | BL-955, BL-732 | write: --yes + audit line |
| GAP-29 | 3 | S | Marker detail is dropped by CLI, MCP, Code Mode | Blackbox reads | partial | partial | partial | none | read only |
| GAP-30 | 3 | S | `ops coverage` folds Redis, Mongo, IIS log into host metrics | Blackbox reads | partial | partial | partial | none | read only |
| GAP-31 | 3 | S | This-PC read: state, drives, folders, targets | Blackbox setup | partial | partial | partial | OPS-05 (planned); `blackbox status` and `disks get` cover most | read only |
| GAP-32 | 3 | S | Case detail reads: sources, imports, environments, sampler, views | Cases | partial | partial | partial | none (ledger: undecided) | read only |
| GAP-33 | 3 | S | Case health and verify (read) | Cases | none | none | none | none (ledger: undecided) | read only |
| GAP-34 | 3 | S | Help debt on the investigation core | Help and guide | partial | partial | partial | BL-959, BL-960 | read only |
| GAP-35 | 3 | S | Guide and MCP.md say less than the code does | Help and guide | n/a | partial | n/a | BL-CONNAI-1 (list is drift-tested); text is not | read only |
| GAP-36 | 3 | S | In-app help missing on analysis screens | Help and guide | n/a | n/a | n/a | none | read only |
| GAP-37 | 3 | S | Test a server connection, check the audit chain | Servers | none | none | none | BL-834 (button not built) | read only |
| GAP-38 | 3 | M | Time and range convenience: zone, quick ranges, auto interval, cheap drills | Analysis reads | partial | partial | partial | none | read only |
| GAP-39 | 3 | M | Recorder self-cost and settings history are readable nowhere | Blackbox reads | none | none | none | BL-698 (history screen) | read only |
| GAP-40 | 3 | M | SQL statement text (qtext) is recorded and never served | Blackbox reads | none | closed by design | closed by design | none (privacy decision open) | needs the Opus security review first |
| GAP-41 | 3 | M | "What happened" and "Latest compared" are browser maths | Blackbox reads | partial | partial | partial | none | read only |
| GAP-42 | 3 | M | Save what is recorded and the Disk choice | Blackbox setup | partial | partial | partial | OPS-09 (needs the audit log); `record set` and `disks plan` only plan | needs the Opus security review first |
| GAP-43 | 3 | M | Create, close, reopen a case | Cases | none | none | none | OPS-11, BL-954 | write: --yes + audit line |
| GAP-44 | 3 | M | Add, edit, remove an audit source | Data in | partial | none | none | BL-955, BL-962 (`sources import-list`, linked sources only) | write: --yes + audit line |
| GAP-45 | 3 | M | Recorder TLS for Redis and Mongo (CLI before screen) | Reverse | built | n/a | n/a | BL-1040 (backend + CLI only) | write: --yes + audit line |
| GAP-46 | 3 | M | AI-readable mark of a saved Mongo source | Reverse | built | closed by design | closed by design | OPS-UI (planned, prototype first) | needs the Opus security review first |
| GAP-47 | 3 | M | Saved Redis connections, Check connection, evidence open, audit-chain check, settings history | Reverse | partial | partial | partial | BBRS-1, BBCHK-3, BL-349, BL-834, BL-698 | read only |
| GAP-48 | 3 | M | Remote Blackbox settings history | Servers | none | none | none | BL-698 (screen not built) | read only |
| GAP-49 | 3 | L | Install, start, stop, apply, update, remove, snapshot a recorder | Blackbox setup | partial | closed by design | closed by design | OPS-05, OPS-08, OPS-09; `unravis-blackbox` exe verbs exist | needs the Opus security review first |
| GAP-50 | 2 | S | Glossary and plain-words help as text | Access | none | partial | partial | none | read only |
| GAP-51 | 2 | S | Ledger is stale for case series and events | Cases | built | built | built | OPS-R3b built `ops case series\|events` and `ops_case` | read only |
| GAP-52 | 2 | S | Case sampler and environments (small writes) | Data in | none | none | none | none (ledger: undecided) | write: --yes + audit line |
| GAP-53 | 2 | S | SQL grant scripts and access check | Data in | none | none | none | none (ledger: undecided) | read only |
| GAP-54 | 2 | S | Parity ledger and register drift | Housekeeping | n/a | n/a | n/a | BL-957 (60 undecided routes, /api/analyze line) | read only |
| GAP-55 | 2 | S | Logs and diagnostics reads | Reverse | built | built | built | BL-1022 | read only |
| GAP-56 | 2 | S | Update status and check (read) | Updates | partial | none | none | OPS-04; `unravis --check-update` flag only (not in the command tree) | read only |
| GAP-57 | 2 | M | AI access: list hosts, stop and resume, evidence | Access | none | closed by design | closed by design | OPS-15, BL-956, BL-349 (no screen for evidence) | needs the Opus security review first |
| GAP-58 | 2 | M | Ledger of findings and the checklist | Cases | none | none | none | none (ledger: undecided) | write: --yes + audit line |
| GAP-59 | 2 | M | User pages do not name the doors | Help and guide | n/a | n/a | n/a | none | read only |
| GAP-60 | 2 | M | Recorder bundle, config history and rollback, probes | Reverse | built | none | none | none | write: --yes + audit line |
| GAP-61 | 2 | M | Update history, settings and offline folder verify | Updates | partial | none | none | OPS-04, OPS-15; installer `--verify` flag only | read only |
| GAP-62 | 2 | L | Export, case report | Cases | none | closed by design | closed by design | BL-955 | write: --yes + audit line |
| GAP-63 | 2 | L | Download, install, roll back, skip | Updates | none | closed by design | closed by design | BL-956, OPS-07, OPS-08, OPS-S1 | needs the Opus security review first |
| GAP-64 | 1 | S | Code Mode settings and cancel a run | Access | partial | none | n/a | OPS-15 | write: --yes + audit line |
| GAP-65 | 1 | S | Forget a saved remote Blackbox | Blackbox setup | none | closed by design | closed by design | OPS-14 | write: --yes + audit line |
| GAP-66 | 1 | L | Archive, restore, free space, erase, orphan files | Cases | none | closed by design | closed by design | OPS-11, BL-955 | write: --yes + audit line |

## Detail and proposed backlog item per gap

### GAP-01 Default ranking "Extra waiting" (impact) is not a sort option

- **Value 5, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Comparison table default sort
- **Routes or code:** POST /api/analyze sort
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none.
- **Why it matters:** The person and the AI see a different top suspect by default: the screen ranks by impact (mean change x count); the doors rank by P95 change, ratio or count.
- **Proposed item:** Add sort value `impact` (and make it the door default) in the CLI flag, MCP schema and Code Mode types; golden and contract updated.

### GAP-02 Redis, Mongo, SQL error log and extra counters refused by CLI, MCP, Code Mode

- **Value 5, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Charts groups redis, mongo, mongoOps, sqlLog, extraCounters
- **Routes or code:** unravis blackbox series --group; blackbox_get_series (allow-list blackbox.go:47-53)
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none.
- **Why it matters:** An AI cannot read a Redis memory, eviction or blocked-clients trend, or Mongo queue and cache pressure, that the chart shows.
- **Proposed item:** Add the five groups to the allow-list (numeric leaves only); update the unknown-group test, contract and changelog.

### GAP-03 Patterns panel (stalls, episodes, step days)

- **Value 5, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Patterns panel (PatternsPanel)
- **Routes or code:** POST /api/patterns
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** none (ledger: undecided).
- **Why it matters:** Finds the repeating slow episodes. Nothing else in the doors says "this happens every day at 06:10".
- **Proposed item:** unravis audit patterns --source S --from --to [--episode-gap --stall-seconds --step-days]; audit_get_patterns; unravis.audit_get_patterns.

### GAP-04 `audit_compare` drops overview, rollups, load windows, request volume, timings, warnings

- **Value 5, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Pulse, Where, Overview strip, Operation table, Traffic and slowness, Request volume
- **Routes or code:** POST /api/analyze (answer fields Overview, Rollups, LoadWindows, RequestVolume, Timings, Warnings)
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none (ledger says /api/analyze is ui-only: stale, BL-957).
- **Why it matters:** The first screens a person reads have no equal on any door. The tool text even tells the AI to use "the rollup" (schema.go:108), which is never returned. Per-API 4xx/5xx split, per-kind P50 to P99 and "is the slowness tied to load" are all in the dropped fields.
- **Proposed item:** Return the six fields (capped, marked untrusted) from audit_compare and `audit compare`, or add `audit overview|rollups|load` reading the cached result; fix the tool description; contract bump and changelog.

### GAP-05 The server-side reader cannot open the SQL service files

- **Value 5, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Charts (sqlDmv)
- **Routes or code:** unravis ops blackbox, ops coverage
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** OPS-R2 (SQL files not covered).
- **Why it matters:** On a server run through Salt, waits, requests, blocking and qhash are invisible to `ops blackbox`, though the screen, CLI and MCP show them.
- **Proposed item:** ops blackbox --group sqlDmv (+health, qhash) and a `sql` row in ops coverage with the same caps and untrusted marking.

### GAP-06 Redis slowlog and latency rows, Mongo operation list

- **Value 5, size M, needs the Opus security review first.** Screen has it, a door lacks it.
- **Screen:** Case timeline lanes only
- **Routes or code:** recorded rows with no name key (series walk skips them)
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** none.
- **Why it matters:** Says WHICH command or operation was slow. Only `ops` raw and the case timeline import them; the chart and every other door cannot.
- **Proposed item:** A row reader (slow commands, latency spikes, running ops) with caps; privacy review for command arguments and namespaces before any text is served.

### GAP-07 Lanes with the reason text (and BL-612 IIS lane)

- **Value 5, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Lane list under the tracing paper (CallLanes, BlackboxLanes, SqlLaneStatus)
- **Routes or code:** GET /api/cases/{id}/lanes
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** OPS-13, BL-612, BL-953.
- **Why it matters:** Answers "my IIS file is loaded but there is no IIS lane" without a person reading code (the UK-01 report).
- **Proposed item:** unravis case lanes CASE: per lane the rows, the window, and the reason when empty (no duration, zone rule not validated, host label mismatch, import not ok).

### GAP-08 Slow call screen and call trace

- **Value 5, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Slow call screen, call trace, minimap, nearby (SlowCallScreen, CallTrace, CallInspector)
- **Routes or code:** POST /api/call-trace, /api/cases/{id}/call-trace
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** OPS-13.
- **Why it matters:** One slow call, all sources around it in time. The step after "which API was slow".
- **Proposed item:** unravis call trace --record ID [--window S] with the three tool forms; every text field marked untrusted like the other audit tools.

### GAP-09 Suspect verdicts are computed in the browser

- **Value 5, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Suspects rail (SuspectsRail, lib/tracing/suspects.ts)
- **Routes or code:** none (client side)
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** OPS-13 does not name it.
- **Why it matters:** Ruled out / consistent / cannot test yet is the conclusion a person reads. If the rules stay in TypeScript no door can ever give it.
- **Proposed item:** Move the verdict rules into Go (shared by the screen through a route), then expose them in the case timeline door; add the missing docs/prototype parity answer.

### GAP-10 SQL service extras are recorded and never read back

- **Value 5, size L, read only.** Screen has it, a door lacks it.
- **Screen:** none
- **Routes or code:** perfctr, mem, memclerks, pendingio, latches, workers, rg, trans, grants, conns, agdetail, SQL facts (sqlsamples_test.go:583-591)
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** BL-792 (reader pending).
- **Why it matters:** Memory grants, pending I/O, latch and worker pressure are the usual SQL causes of a slow app. They are written on the Everything and Deep profiles and nothing reads them.
- **Proposed item:** Decoders and chart groups for the pending kinds, then allow them in series (CLI, MCP, Code Mode, ops); one item per family so each ships with its screen group.

### GAP-11 Investigation timeline, tracing paper, suspects

- **Value 5, size L, read only.** Screen has it, a door lacks it.
- **Screen:** Tracing paper, Suspects rail, zoom window (TracingPaper, TracingChart, SuspectsRail)
- **Routes or code:** POST /api/cases/{id}/investigation, /tracing, /timeline
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** OPS-13, BL-953 (nothing built).
- **Why it matters:** The product core: where the slow minutes are, which source leads, who the suspects are. An AI or a Salt run today cannot ask this at all.
- **Proposed item:** unravis case timeline|tracing|suspects CASE [--from --to --zoom], MCP cases_timeline, Code Mode unravis.cases_timeline; same builder as the screen; plain reason text when a lane is empty.

### GAP-12 Source detail: coverage, fields, schema, stats

- **Value 4, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Coverage drawer and source popover (CoverageDrawer, CoveragePanel, SourcePopover)
- **Routes or code:** GET /api/sources/{id}/coverage, /fields, /schema, /stats
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** BL-951 (part 1 not built), ledger: undecided.
- **Why it matters:** Coverage tells an AI whether an empty answer means "nothing slow" or "no data for that hour". The recorder side already has `blackbox coverage`; the audit source side has none.
- **Proposed item:** unravis sources show|coverage SOURCE [-o json]; tool audit_get_source_coverage; unravis.audit_get_source_coverage. Fields, schema and stats follow in the same tool as sections.

### GAP-13 Host map (labels, aliases, time zones)

- **Value 4, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Host map in Add files and the hosts editor
- **Routes or code:** GET /api/hosts (PUT stays on the screen)
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** OPS-15 (planned).
- **Why it matters:** Wrong time zone or alias is the usual reason two sources do not line up. A read of the map lets an AI explain a mismatch.
- **Proposed item:** unravis hosts list (labels, aliases, roles, zone, cores; no raw names); tool hosts_list. Writes stay on the screen.

### GAP-14 Timeline answer lacks load correlation

- **Value 4, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Comparison table "load" link
- **Routes or code:** Series.loadCorrelation
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none.
- **Why it matters:** Whether slowness follows load is the usual first question and the screen shows it; `audit_get_timeline` returns points only.
- **Proposed item:** Return loadCorrelation in audit_get_timeline and the CLI timeline table.

### GAP-15 Request pages: filter by quality state, oldest first, whole query

- **Value 4, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Incomplete panel, stale list, quality tiles
- **Routes or code:** POST /api/requests (state, order, empty apiKey)
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none.
- **Why it matters:** "Requests that never finished, oldest first" finds the stuck ones. Doors list only newest first and need an API key.
- **Proposed item:** Add --state, --order oldest and an all-APIs mode to `audit requests` and audit_get_requests.

### GAP-16 Breakdown: hour of day, request size, time zone, drill row

- **Value 4, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Breakdown panel
- **Routes or code:** POST /api/breakdown (dims hourOfDay, requestSizeBucket, tz; row filter)
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none (ops_live has both dims, for marked keeper sources only).
- **Why it matters:** 6 of 8 dimensions only, so "slow every day at 06:00 local" cannot be shown from a normal audit source.
- **Proposed item:** Add the two dims and `--zone` to audit breakdown; return each row's filter so the AI can drill without a new 5-minute compare.

### GAP-17 Host facts and watched paths have no reader on screen, CLI or MCP

- **Value 4, size S, read only.** Screen has it, a door lacks it.
- **Screen:** none (Record picker only turns them on)
- **Routes or code:** facts (pending reboot, boot time, services, certificates, links, .NET release, zone), paths
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** none (only `ops blackbox --group facts --include-text`).
- **Why it matters:** Restart, pending reboot and stopped services are cheap, high-value answers to "what changed on the host".
- **Proposed item:** blackbox facts --id|--host: latest facts and their changes in the window; screen card "Server facts".

### GAP-18 Per-volume free-space history

- **Value 4, size S, read only.** Screen has it, a door lacks it.
- **Screen:** only the recordings volume is charted
- **Routes or code:** volumes rows (no name key, so the series walk drops them)
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none.
- **Why it matters:** A data or log volume filling up is a classic slowdown; only live `disks get` shows state.
- **Proposed item:** Key volumes rows by drive letter in the series walk; same group in CLI, MCP, Code Mode.

### GAP-19 Daily table, hour heat map, endpoint daily, roll-up

- **Value 4, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Daily table, Hour heat map, Endpoint daily, Roll-up view (DailyTable, HourHeatmap, EndpointDaily, RollupView)
- **Routes or code:** GET /api/daily, /api/hourgrid, /api/endpoint-daily
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** BL-951 (part 1 not built), ledger: undecided.
- **Why it matters:** `audit activity` gives a part. The day and hour shape of slowness is how a person spots "Monday mornings".
- **Proposed item:** unravis audit daily|hourgrid|endpoint-daily; three read tools; one answer shape shared with the screen.

### GAP-20 Operation view (one row per API and kind) and "slower than reference" scope

- **Value 4, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Operation table, scope selector
- **Routes or code:** rollups in POST /api/analyze
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** none.
- **Why it matters:** Sort by 5xx change or completion change finds a failing API that is not the slowest. Needs the rollups of the item above.
- **Proposed item:** unravis audit operations [--sort traffic|p95|client|server|completion] and a `--state slower` filter.

### GAP-21 Activity: user and operation filters; per-minute stall counts

- **Value 4, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Activity context, Stall minutes (ActivityContext, StallMinutesPanel)
- **Routes or code:** POST /api/activity
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none.
- **Why it matters:** The server honours userId and operation; the doors do not offer them. The per-minute counts (started, finished, running, running slow) are browser maths over many pages.
- **Proposed item:** Add --operation (and --user-id where identifiers are allowed) and `audit stall-minutes --around RECORD --pm N` computed in Go.

### GAP-22 SQL ERRORLOG events as discrete rows

- **Value 4, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Case timeline only
- **Routes or code:** sqlLog
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** none.
- **Why it matters:** A restart or "I/O taking longer than 15 seconds" is the typical smoking gun; the chart turns it into anonymous numbers.
- **Proposed item:** blackbox events returns sqlLog rows (kind, time, severity, instance), fixed words only.

### GAP-23 Diagnostics (why the recorder runs late) and host reading

- **Value 4, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Diagnostics, Host card (BlackboxDiagnostics, BlackboxHostCard)
- **Routes or code:** GET /api/blackbox/{id}/diagnostics, POST /{id}/host-reading, POST /validate
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** OPS-14.
- **Why it matters:** A recorder that runs late makes every other answer suspect.
- **Proposed item:** unravis blackbox diagnostics --id; tool blackbox_get_diagnostics; fold host-reading into status --area recorder.

### GAP-24 Case resource view and fired rules

- **Value 4, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Resource panel (ResourcePanel)
- **Routes or code:** GET /api/cases/{id}/resource, /collect, /series
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** OPS-14; `ops case series|events` read the events at rest.
- **Why it matters:** The rule rows the server fired (what the screen shows as "this looks wrong") are not in any door.
- **Proposed item:** unravis cases resource CASE (rules fired and series), tool cases_resource.

### GAP-25 Find files on this PC / a server folder, with the reason per file

- **Value 4, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Find on this PC (DiscoverEntry), scans, locate
- **Routes or code:** /api/discover/scans*, /capabilities
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** OPS-06 (`ops sources scan`), BL-611.
- **Why it matters:** Answers the UK-01 Redis question: found, readable or not, and why (permission, locked, format, zone).
- **Proposed item:** unravis ops sources scan FOLDER and discover tools (read only), with the reason text of the importer refusals.

### GAP-26 Import files into a case

- **Value 4, size L, write: --yes + audit line.** Screen has it, a door lacks it.
- **Screen:** Add files popup: importers, check, run, progress, cancel, retries
- **Routes or code:** /api/importers, /api/cases/{id}/imports*, /retries*, /discover/imports
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** OPS-12, BL-954 (`sources import-list` only saves linked sources).
- **Why it matters:** Gets IIS, Redis and other logs in. The check step alone (read) answers "can this file be read, and why not" with no write.
- **Proposed item:** Split: unravis import check FOLDER (read, with a reason per file), then import run CASE FOLDER --yes with progress; same job code as the screen.

### GAP-27 Live SQL and Mongo lanes

- **Value 4, size L, needs the Opus security review first.** Screen has it, a door lacks it.
- **Screen:** SQL and Mongo lane runs
- **Routes or code:** POST /api/cases/{id}/lanes/sql, /lanes/mongo
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** OPS-13.
- **Why it matters:** Runs fixed read-only checks on the live database through saved connections. Valuable and the riskiest read, so it goes through the key keeper.
- **Proposed item:** After the timeline item: lanes sql|mongo through the keeper with the same fixed checks, Opus security review before any build, no free query text.

### GAP-28 Pull files from a server: start, progress, list, discard, fetch

- **Value 4, size L, write: --yes + audit line.** Screen has it, a door lacks it.
- **Screen:** Servers screen pulls with resume and hash check
- **Routes or code:** /api/servers/{id}/pulls*, DELETE pulls/{job}, GET pulls/{job}/files/{name}
- **Doors today:** CLI none, MCP closed by design, Code Mode closed by design. **Backlog today:** BL-955, BL-732.
- **Why it matters:** This is how server logs reach a case. `servers plan` exists; the pull itself is window only.
- **Proposed item:** unravis servers pull|pulls|pull-status|pull-discard --yes with the same limits and a load cap; MCP and Code Mode keep plan only.

### GAP-29 Marker detail is dropped by CLI, MCP, Code Mode

- **Value 3, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Markers lane
- **Routes or code:** blackbox_get_events
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none.
- **Why it matters:** Kind and time survive, the detail (what was throttled, which clock jump) does not.
- **Proposed item:** Return a fixed-words detail per marker kind.

### GAP-30 `ops coverage` folds Redis, Mongo, IIS log into host metrics

- **Value 3, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Coverage drawer (Blackbox)
- **Routes or code:** ops coverage, blackbox coverage
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none.
- **Why it matters:** "Was Redis actually recorded for this window" cannot be answered; four types only (host, processes, events, sql).
- **Proposed item:** One coverage type per recorded family, with the reason when it is off (no login, no TLS, not ticked).

### GAP-31 This-PC read: state, drives, folders, targets

- **Value 3, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Place a Blackbox wizard
- **Routes or code:** GET /api/blackbox/this-pc, /drives, /folders, /targets
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** OPS-05 (planned); `blackbox status` and `disks get` cover most.
- **Why it matters:** Mostly covered already; the wizard facts (service name, folder, port, bind) are not.
- **Proposed item:** Add the missing facts to blackbox status --area recorder; mark drives, folders and targets window-only pickers.

### GAP-32 Case detail reads: sources, imports, environments, sampler, views

- **Value 3, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Case home, Add files list, Run analysis
- **Routes or code:** GET /api/cases/{id}/sources, /imports, /environments, /mongo-sources, /sampler, /workspace, /views, /checklist
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none (ledger: undecided).
- **Why it matters:** `cases show` gives dates and counts only. Which sources and files a case holds decides whether a finding can be trusted.
- **Proposed item:** Extend cases_show with sections (sources, imports, environments, sampler); same fields as the screen minus paths and keys.

### GAP-33 Case health and verify (read)

- **Value 3, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Case health panel, Verify a case file (IncompletePanel, EnterCase)
- **Routes or code:** GET /api/cases/{id}/health, POST .../health/run, GET .../verify
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** none (ledger: undecided).
- **Why it matters:** Trust check before an AI draws a conclusion from a case.
- **Proposed item:** unravis cases health|verify CASE with cases_health; verify runs a read-only check only.

### GAP-34 Help debt on the investigation core

- **Value 3, size S, read only.** Screen has it, a door lacks it.
- **Screen:** -
- **Routes or code:** internal/clicore/cmdtree/testdata/help-debt.txt (21 commands), describe-debt.txt (10 inputs)
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** BL-959, BL-960.
- **Why it matters:** All nine `audit` verbs, the ones used in every investigation, have no worked example. The MCP self-documentation test covers only the 10 audit tools, not the other 28; the test accepts any text containing the word "Example".
- **Proposed item:** Clear both debt lists; extend the MCP test to all 38 tools and to nested query fields; check that examples use real flags.

### GAP-35 Guide and MCP.md say less than the code does

- **Value 3, size S, read only.** Screen has it, a door lacks it.
- **Screen:** -
- **Routes or code:** audit_get_guide, MCP.md, docs/llms.txt, docs/user/*.md
- **Doors today:** CLI n/a, MCP partial, Code Mode n/a. **Backlog today:** BL-CONNAI-1 (list is drift-tested); text is not.
- **Why it matters:** MCP.md says 33 tools (38 exist). The ten workflow steps never say when to use the Blackbox, ops, servers or cases tools. llms.txt shows required fields only, so ~20 optional audit filters are invisible. Nothing says which screens' facts have no door yet.
- **Proposed item:** Generate the MCP.md count; add a "which tool for which question" step and a "what has no door yet" note to the guide; show optional fields in llms.txt.

### GAP-36 In-app help missing on analysis screens

- **Value 3, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Traffic and slowness, Stall minutes, Daily and hour views, Slow call screen, Servers, Request volume
- **Routes or code:** HelpNote ids in lib/copy/helpCopy.ts
- **Doors today:** CLI n/a, MCP n/a, Code Mode n/a. **Backlog today:** none.
- **Why it matters:** These screens have no help note; the Glossary has no entry for "Extra waiting", load, heat map, lanes or suspects.
- **Proposed item:** HelpNote ids and Glossary terms, written for a first-time investigator, each naming the CLI and tool twin.

### GAP-37 Test a server connection, check the audit chain

- **Value 3, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Test button; Audit log Check (no button yet)
- **Routes or code:** POST /api/servers/{id}/test, GET /api/servers/audit/verify
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** BL-834 (button not built).
- **Why it matters:** Both read-only. A test tells a remote run why a server does not answer.
- **Proposed item:** unravis servers test ID; unravis servers audit-verify; the screen button for BL-834.

### GAP-38 Time and range convenience: zone, quick ranges, auto interval, cheap drills

- **Value 3, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Time zone toggle, quick ranges, auto chart interval, zoom strip
- **Routes or code:** POST /api/analyze
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none.
- **Why it matters:** Each drill costs a full comparison on a door (5 minutes, one at a time); the zone is only on ops live. Flags for the six range filters exist only through --request FILE.
- **Proposed item:** --zone on every audit command, --last 4h with automatic reference, bucketSeconds optional (auto), flags for the range filters, and a cheap re-read of a cached result for a narrower window.

### GAP-39 Recorder self-cost and settings history are readable nowhere

- **Value 3, size M, read only.** Screen has it, a door lacks it.
- **Screen:** none
- **Routes or code:** manifest `self` block, configchange history
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** BL-698 (history screen).
- **Why it matters:** "Did the recorder or a settings change cause this" and the footprint rule need a reader.
- **Proposed item:** blackbox self (cpu, heap, tick time) and blackbox config-history in the app CLI; both feed the same tab.

### GAP-40 SQL statement text (qtext) is recorded and never served

- **Value 3, size M, needs the Opus security review first.** Screen has it, a door lacks it.
- **Screen:** none
- **Routes or code:** bbsql qtext (Deep profile, sql.queryText on)
- **Doors today:** CLI none, MCP closed by design, Code Mode closed by design. **Backlog today:** none (privacy decision open).
- **Why it matters:** qhash points at a query; without the text a person cannot name it. Likely a deliberate privacy choice, not yet written down.
- **Proposed item:** Decide: serve scrubbed text to the person only (screen and CLI), never MCP; write the decision down.

### GAP-41 "What happened" and "Latest compared" are browser maths

- **Value 3, size M, read only.** Screen has it, a door lacks it.
- **Screen:** BlackboxCharts views
- **Routes or code:** POST /api/blackbox/{id}/series
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** none.
- **Why it matters:** The series answer is there; the plain-words summary a person reads is not, so an AI re-derives it.
- **Proposed item:** blackbox happened --id --from --to returning the same sentences from a shared Go function.

### GAP-42 Save what is recorded and the Disk choice

- **Value 3, size M, needs the Opus security review first.** Screen has it, a door lacks it.
- **Screen:** Record picker, Disk space dialog
- **Routes or code:** POST /api/blackbox/this-pc/record, /disks
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** OPS-09 (needs the audit log); `record set` and `disks plan` only plan.
- **Why it matters:** The CLI says --yes but only plans; the save is window only. A plan that cannot be applied is half a twin.
- **Proposed item:** After OPS-09: record set --yes and disks set --yes really save, with the audit line and the rollback the exe already has.

### GAP-43 Create, close, reopen a case

- **Value 3, size M, write: --yes + audit line.** Screen has it, a door lacks it.
- **Screen:** Create wizard, Close, Reopen
- **Routes or code:** POST /api/cases, /close, /reopen
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** OPS-11, BL-954.
- **Why it matters:** Prerequisite for import from the doors: no case, nowhere to put files. No key operations in the first cut.
- **Proposed item:** unravis cases create|close|reopen --yes with an audit line; MCP gets a plan-only tool; Code Mode the same.

### GAP-44 Add, edit, remove an audit source

- **Value 3, size M, write: --yes + audit line.** Screen has it, a door lacks it.
- **Screen:** Connections drawer, source wizard, Run analysis
- **Routes or code:** POST /api/sources, PUT/DELETE /api/cases/{id}/sources/{sourceId}, DELETE /api/sources/{id}
- **Doors today:** CLI partial, MCP none, Code Mode none. **Backlog today:** BL-955, BL-962 (`sources import-list`, linked sources only).
- **Why it matters:** File-based sources can go first. Connection sources hold a secret and stay on the screen by design.
- **Proposed item:** unravis sources add --file|--link NAME --yes; edit and remove with --yes; connection add stays a documented refusal.

### GAP-45 Recorder TLS for Redis and Mongo (CLI before screen)

- **Value 3, size M, write: --yes + audit line.** A door has it, the screen lacks it.
- **Screen:** Connect Redis, Connect Mongo (no TLS fields)
- **Routes or code:** unravis-blackbox set-redis-tls, set-redis-password --redis-tls, set-mongo-credentials --mongo-tls
- **Doors today:** CLI built, MCP n/a, Code Mode n/a. **Backlog today:** BL-1040 (backend + CLI only).
- **Why it matters:** The known example: the exe takes TLS mode, CA file and server name, but BlackboxRedisConnect and BlackboxMongoConnect have no TLS control, so a person on a TLS server is stuck on the screen.
- **Proposed item:** Prototype first: TLS choice (off, system, custom CA, insecure) on both Connect screens with the same words as the exe help.

### GAP-46 AI-readable mark of a saved Mongo source

- **Value 3, size M, needs the Opus security review first.** A door has it, the screen lacks it.
- **Screen:** no toggle (matrix GUI cell is closed)
- **Routes or code:** unravis sources ai-readable mark|unmark|list
- **Doors today:** CLI built, MCP closed by design, Code Mode closed by design. **Backlog today:** OPS-UI (planned, prototype first).
- **Why it matters:** A security policy (which saved logins the AI reader may use) that only a command line can change.
- **Proposed item:** Prototype a toggle with the key keeper administrator check; keep MCP and Code Mode closed.

### GAP-47 Saved Redis connections, Check connection, evidence open, audit-chain check, settings history

- **Value 3, size M, read only.** A door has it, the screen lacks it.
- **Screen:** no screen yet
- **Routes or code:** BBRS-1, BBCHK-3, BL-349, BL-834, BL-698 (docs/ui/BACKEND-ONLY.md)
- **Doors today:** CLI partial, MCP partial, Code Mode partial. **Backlog today:** BBRS-1, BBCHK-3, BL-349, BL-834, BL-698.
- **Why it matters:** Five built backends with no way in for a person (the register `entrypoints.json` backendOnly list).
- **Proposed item:** Keep the five open; each ships its screen with the door that already exists.

### GAP-48 Remote Blackbox settings history

- **Value 3, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Settings changes tab (not built)
- **Routes or code:** GET /api/servers/{id}/blackbox/config-history
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** BL-698 (screen not built).
- **Why it matters:** "Did a settings change cause it" cannot be answered anywhere (recorder agent finding 10). Route exists with no screen and no door.
- **Proposed item:** Build the approved tab and unravis servers blackbox-history ID; tool servers_blackbox_history.

### GAP-49 Install, start, stop, apply, update, remove, snapshot a recorder

- **Value 3, size L, needs the Opus security review first.** Screen has it, a door lacks it.
- **Screen:** Place wizard, Update, Remove, Snapshot
- **Routes or code:** /api/blackbox/this-pc/install, start, stop, apply, update, remove, snapshot; /pack
- **Doors today:** CLI partial, MCP closed by design, Code Mode closed by design. **Backlog today:** OPS-05, OPS-08, OPS-09; `unravis-blackbox` exe verbs exist.
- **Why it matters:** The exe already does all of it locally; `unravis` and the guide do not point to it, and remote use needs the audit line.
- **Proposed item:** unravis blackbox install|start|stop|apply|update|remove|snapshot as thin calls to the exe with --yes and the hash-chained audit line; MCP and Code Mode refuse with a pointer.

### GAP-50 Glossary and plain-words help as text

- **Value 2, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Glossary, Tour, ELI10 toggle
- **Routes or code:** none (static)
- **Doors today:** CLI none, MCP partial, Code Mode partial. **Backlog today:** none.
- **Why it matters:** `audit_get_guide` covers measurement words only; the glossary a person reads is not available to an AI.
- **Proposed item:** unravis glossary [TERM] generated from the same source as the screen; folded into the guide answer.

### GAP-51 Ledger is stale for case series and events

- **Value 2, size S, read only.** List or doc is stale.
- **Screen:** -
- **Routes or code:** GET /api/cases/{id}/series, /events (ledger: planned OPS-14)
- **Doors today:** CLI built, MCP built, Code Mode built. **Backlog today:** OPS-R3b built `ops case series|events` and `ops_case`.
- **Why it matters:** The reader at rest covers it; the ledger still says planned. Only the open-case path is missing.
- **Proposed item:** Update parity-routes.txt; add an open-case form only if an owner-bridge call is wanted.

### GAP-52 Case sampler and environments (small writes)

- **Value 2, size S, write: --yes + audit line.** Screen has it, a door lacks it.
- **Screen:** Sampler card, environment tags
- **Routes or code:** /api/cases/{id}/sampler, /environments
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** none (ledger: undecided).
- **Why it matters:** The sampler changes what is collected into a case.
- **Proposed item:** unravis cases sampler get|set|clear and cases environments get|set with --yes.

### GAP-53 SQL grant scripts and access check

- **Value 2, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Connections drawer, grant script
- **Routes or code:** GET /api/grant-scripts, POST /api/sql-connections/access
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** none (ledger: undecided).
- **Why it matters:** Script text is not a secret. `blackbox fix-script` covers the recorder; the audit-source side has nothing.
- **Proposed item:** unravis connections grant-script KIND; the access check reuses the saved login (no password input).

### GAP-54 Parity ledger and register drift

- **Value 2, size S, read only.** List or doc is stale.
- **Screen:** -
- **Routes or code:** internal/server/testdata/parity-routes.txt, docs/ui/entrypoints.json, docs/blackbox/COVERAGE-MATRIX.md, docs/research/ui-parity-gaps.md
- **Doors today:** CLI n/a, MCP n/a, Code Mode n/a. **Backlog today:** BL-957 (60 undecided routes, /api/analyze line).
- **Why it matters:** 60 routes are still "undecided"; `/api/analyze` is marked ui-only though it is built; planned OPS-03/OPS-14 rows are partly built; entrypoints lists the IIS log collector as CLI only; the 3 Dec gap list and the 28 Nov coverage matrix are stale.
- **Proposed item:** One docs pass: assign every undecided route a plan id or reason; mark this audit as the successor of ui-parity-gaps.md.

### GAP-55 Logs and diagnostics reads

- **Value 2, size S, read only.** A door has it, the screen lacks it.
- **Screen:** only /api/logs/info is read by the page
- **Routes or code:** unravis logs list|tail|search, diag status|bundle, doctor
- **Doors today:** CLI built, MCP built, Code Mode built. **Backlog today:** BL-1022.
- **Why it matters:** Built for the AI; a person on the screen has no logs viewer or bundle button.
- **Proposed item:** A small "Logs and health" drawer reusing the scrubbed reads, or a documented decision that the CLI is the door.

### GAP-56 Update status and check (read)

- **Value 2, size S, read only.** Screen has it, a door lacks it.
- **Screen:** Updates panel, banner, tray (UpdatesPanel, UpdateBanner)
- **Routes or code:** GET /api/update/status, POST /api/update-check
- **Doors today:** CLI partial, MCP none, Code Mode none. **Backlog today:** OPS-04; `unravis --check-update` flag only (not in the command tree).
- **Why it matters:** Fleet question "which servers are behind". Reads only; no download.
- **Proposed item:** unravis update status|check (throw-away state, like --check-update); tool update_status; guide line. The ops reader reports the version already.

### GAP-57 AI access: list hosts, stop and resume, evidence

- **Value 2, size M, needs the Opus security review first.** Screen has it, a door lacks it.
- **Screen:** AI access panel (McpAccessPanel, McpApprovalCard)
- **Routes or code:** /api/mcp/profiles*, /stop, /resume, GET /api/mcp/evidence/{alias}
- **Doors today:** CLI none, MCP closed by design, Code Mode closed by design. **Backlog today:** OPS-15, BL-956, BL-349 (no screen for evidence).
- **Why it matters:** Matrix rows `grant.list|approve|revoke` have no command. List and the kill switch are cheap; approve from a CLI needs a decision.
- **Proposed item:** unravis grants list and unravis mcp stop|resume first; approve and revoke after the decision; open-evidence field for BL-349.

### GAP-58 Ledger of findings and the checklist

- **Value 2, size M, write: --yes + audit line.** Screen has it, a door lacks it.
- **Screen:** Ledger panel, checklist, copy shared, reuse
- **Routes or code:** /api/cases/{id}/ledger*, /api/ledger*, /checklist*
- **Doors today:** CLI none, MCP none, Code Mode none. **Backlog today:** none (ledger: undecided).
- **Why it matters:** Where findings are kept. An AI should read it first and may draft entries; a person approves.
- **Proposed item:** Read first: unravis ledger list; then writes behind --yes. MCP gets read and a draft-only tool.

### GAP-59 User pages do not name the doors

- **Value 2, size M, read only.** Screen has it, a door lacks it.
- **Screen:** -
- **Routes or code:** docs/user/{blackbox,sources,cases,logs}.md; no page for the analysis screens
- **Doors today:** CLI n/a, MCP n/a, Code Mode n/a. **Backlog today:** none.
- **Why it matters:** Only connect-ai.md covers the doors. The main investigation screen has no listed user page and so no twin note; no test requires one.
- **Proposed item:** A "Doors" paragraph per page (CLI command, tool, function) and a page for the analysis screens; a drift test that every screen's page names its twin.

### GAP-60 Recorder bundle, config history and rollback, probes

- **Value 2, size M, write: --yes + audit line.** A door has it, the screen lacks it.
- **Screen:** none (snapshot exists)
- **Routes or code:** unravis-blackbox bundle, config history|rollback|validate, vm-probe, diag-probe, sql-fetch-cert
- **Doors today:** CLI built, MCP none, Code Mode none. **Backlog today:** none.
- **Why it matters:** Exe only. The history and rollback are what a person needs after a bad settings change.
- **Proposed item:** Screen: Settings changes tab with rollback (BL-698); doors: blackbox config history (read) first.

### GAP-61 Update history, settings and offline folder verify

- **Value 2, size M, read only.** Screen has it, a door lacks it.
- **Screen:** Update history list, settings, "update from folder"
- **Routes or code:** PUT /api/update/settings, /api/update/result/dismiss; setup --verify FOLDER
- **Doors today:** CLI partial, MCP none, Code Mode none. **Backlog today:** OPS-04, OPS-15; installer `--verify` flag only.
- **Why it matters:** Why is this server on rc.N and not rc.N+1 (paused, blocked, staged).
- **Proposed item:** unravis update history|settings get and update verify-folder DIR (wraps the installer check).

### GAP-62 Export, case report

- **Value 2, size L, write: --yes + audit line.** Screen has it, a door lacks it.
- **Screen:** Export panel (preview, confirm, file), case report
- **Routes or code:** /api/export*, /api/cases/{id}/export, /report
- **Doors today:** CLI none, MCP closed by design, Code Mode closed by design. **Backlog today:** BL-955.
- **Why it matters:** Output of an investigation. Writes a file with case data, so the scrub step must run and a person confirms.
- **Proposed item:** unravis export preview|run --yes; preview only for MCP and Code Mode.

### GAP-63 Download, install, roll back, skip

- **Value 2, size L, needs the Opus security review first.** Screen has it, a door lacks it.
- **Screen:** Update now, roll back
- **Routes or code:** POST /api/update/download, /install
- **Doors today:** CLI none, MCP closed by design, Code Mode closed by design. **Backlog today:** BL-956, OPS-07, OPS-08, OPS-S1.
- **Why it matters:** Operations value, high risk. Signed only, dry run default, health gate. Not before the review.
- **Proposed item:** unravis update apply|rollback --yes after OPS-S1 and the audit log.

### GAP-64 Code Mode settings and cancel a run

- **Value 1, size S, write: --yes + audit line.** Screen has it, a door lacks it.
- **Screen:** Code Mode popup (CodeModePopup)
- **Routes or code:** GET/PUT /api/code/settings, POST /api/code/runs/{id}/cancel
- **Doors today:** CLI partial, MCP none, Code Mode n/a. **Backlog today:** OPS-15.
- **Why it matters:** `code run|types` exist. Switching it on stays with the owner.
- **Proposed item:** unravis code settings get; set and cancel with --yes.

### GAP-65 Forget a saved remote Blackbox

- **Value 1, size S, write: --yes + audit line.** Screen has it, a door lacks it.
- **Screen:** Place a Blackbox
- **Routes or code:** DELETE /api/blackbox/{id}
- **Doors today:** CLI none, MCP closed by design, Code Mode closed by design. **Backlog today:** OPS-14.
- **Why it matters:** Removes a list entry only; the recorder is untouched.
- **Proposed item:** unravis blackbox forget ID --yes (plan only for MCP, like connections_forget).

### GAP-66 Archive, restore, free space, erase, orphan files

- **Value 1, size L, write: --yes + audit line.** Screen has it, a door lacks it.
- **Screen:** Archive, Erased list, Free space
- **Routes or code:** /api/cases/{id}/archive, restore-*, free, DELETE /api/cases/{id}, /orphan-files, /erased/{id}
- **Doors today:** CLI none, MCP closed by design, Code Mode closed by design. **Backlog today:** OPS-11, BL-955.
- **Why it matters:** Housekeeping; destroys data. CLI only, dry run first, never MCP or Code Mode.
- **Proposed item:** unravis cases archive|restore|free|erase --yes (dry run default); a documented refusal for MCP and Code Mode.

## Closed on purpose

These hold a secret or a trust decision. Parity for them means a refusal text that names the screen path (and the exe verb where one exists), not a command.

| # | What | Routes | Note |
|---|---|---|---|
| DSG-01 | Add, edit, remove a server; secrets; host key pin and replace | POST/PATCH/DELETE /api/servers*, PUT secret, /host-keys, /pin, /replace-key, /machines, /sources | Check each refusal names the screen path (Home > More > Servers). |
| DSG-02 | Recorder logins, read key, remote Blackbox add and test | /api/blackbox/this-pc/(sql\|redis\|mongo)/*, /reveal-key, PUT /{id}/key, POST /api/blackbox, /test, /check-connection | Check every refusal names the screen path and the exe verb; rc.89 added the password prompt to the uk-01 command. |

Also closed on purpose: payloads and record detail (`/api/record`, `/api/payload`), case key and master key, key keeper, saved connection passwords, opening a folder on this PC, and the page's own plumbing routes.

## What "done" means for each build item

An item is done only when all of these ship together, and it works on the real data path (CLAUDE.md, owner rule 2026-11-12):

1. **CLI**: a verb in `unravis` (or its documented place in `unravis-blackbox`), `-o json`, exit codes, a worked `Example:` that uses real flags.
2. **MCP**: a tool with a described input and a described output, marked untrusted where text comes from data; plan-only form for anything that writes.
3. **Code Mode**: the function in `unravis.d.ts`, regenerated, with the contract version bumped and `docs/mcp/CHANGELOG.md` updated.
4. **Guide**: `audit_get_guide` step or note, `docs/llms.txt` regenerated, `MCP.md` row.
5. **Tooltips and help**: HelpNote or Hint on the screen, a Glossary term where a new word appears, a sentence on the matching `docs/user` page that names the twin.
6. **Registers**: `parity-routes.txt` row, `docs/ui/entrypoints.json` entry, capability matrix row, the PR "## Parity" section.
7. **Writes**: `--yes`, dry run by default, one audit line naming the actor (ui, cli, mcp or code).
8. **Live check**: run on live data and say what was and was not verified.

## Counts behind this audit

| Source | Number |
|---|---|
| Routes in the parity ledger (`parity-routes.txt`) | 222: 27 cli, 64 planned (OPS-03 to OPS-15), 131 ui-only |
| ui-only routes by reason | 42 secret or credential, 60 undecided (no plan id), 29 other reason (window only, pickers, plumbing) |
| MCP tools, Code Mode functions | 38 and 38 (`docs/llms.txt`); `MCP.md` still says 33 |
| CLI commands that run | 63 in the generated list, 82 lines in `commands.golden` with groups |
| Recorder collectors in the entry-point register | 22: 21 reach a screen, 1 (IIS log) is listed as command line only, which is stale (a chart group exists) |
| Help debt | 21 commands without an example, 10 MCP inputs without a description |
| Built backends with no screen | 5: BBRS-1, BBCHK-3, BL-349, BL-834, BL-698 |

## What was checked and how

- Route level: `internal/server/testdata/parity-routes.txt`, `docs/ui/entrypoints.json`, `internal/clicap/matrix.go`, `internal/clicore/cmdtree/testdata/commands.golden`, `internal/codemode/bindings/testdata/unravis.d.ts`, `docs/ops/CLI-PARITY-PLAN.md`, BL-610 and BL-950 to BL-963 in `docs/BACKLOG.md`.
- Two read-only code reads by sub-agents (recorder read-back; UI features, query inputs and help) wrote their full tables with file and line citations. Their findings are folded in above; the raw reports are not committed.
- **Not done here**: nothing was run on live data, so no row says "live verified". The "inference" notes in the recorder read (the chart's numeric walk skipping list rows) should be confirmed with one live series call per group before the item is built. Not verified: whether table output prints UTC or a chosen zone; whether the doors report the keeper-mixed refusal in plain words; whether `extraCounters` shows on the Blackbox chart.
- **Out of scope**: the Homestretch and factory board products (their CLI twins are tracked in their own items), the installer window, and the tray menu. The installer and tray hold no investigation data.
- **Sources to ask about**: the `ui-only: undecided` routes were not given a ruling here; the "write" classes are proposals for nachi to approve, not decisions.
