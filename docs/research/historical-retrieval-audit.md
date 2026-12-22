# Historical Blackbox retrieval: audit of what exists (18 Dec 2026)

Read-only audit of `origin/develop` at d4aac7f5c. No code changed. Facts carry `file:line`; anything not checked is marked UNVERIFIED.
Owner question: can the RC Agent get every relevant recording for 11 Dec 2026 15:00 to 17:00 UTC, from every collector, over every interface?

## 0. Verdict

**PARTIAL. The raw data path exists and is sound for one server and a window of 24 hours or less. The capability the owner described does not exist.**

- Every collector writes one NDJSON line per sample into hourly files, in UTC. One reader (`ReadSamples`) serves all of them. So a 2 hour window from one server, from any one collector, can be read today.
- Missing: a Blackbox chart range that can be typed (an absolute window can be typed only on the host-reading card, which returns a verdict, not recordings), any range over 24 hours on CLI/MCP/Code Mode, more than one server per call, a shared timeline, and a single answer that says expired / never recorded / collector off / failed / restricted / no events per collector for the requested range.
- The RC Agent is not a separate interface. It has two doors, both already built and both limited to one server per call: (a) central, the MCP/CLI/Code Mode tools `blackbox_get_series/events/facts/coverage` by `host` (the Salt minion id) and UTC window, requested as RC Agent wishes R2 and R7 (`docs/BACKLOG.md:1284`, BL-963; `docs/research/rc-agent-completion-triage.md`); (b) per server, Salt runs `unravis ops blackbox` and `unravis ops coverage` there (`docs/ops/OPS-READER-SPEC.md:9-11`). Central door: 24 h, 6 calls a minute. Per-server door: 24 h rows, 7 d summary.
- On a default host the 11 Dec 15:00 to 17:00 files are removed today (section 4).
- No live proof of any read older than 24 hours was found in `docs/blackbox/LIVE-CHECK-*.md` or `docs/ops/OPS-READER-LIVE-CHECK.md` (that file says STATUS: NOT RUN).

## 1. What the recorder keeps (the one data shape every collector shares)

| Item | Fact | Cite |
|---|---|---|
| Unit of storage | one NDJSON file per UTC hour `bb-YYYYMMDD-HH.ndjson`, one `Sample` line per tick | `internal/blackbox/manifest.go:189`, `store.go` |
| Sample time | `T` is UTC | `internal/blackbox/sample.go:38` |
| Default tick | 15 s | `config.go:33` |
| SQL service files | separate hourly files `bb-sql-*` read by `ReadSQLSamplesFor` | `sqlsamples.go:39,157,164` |
| SQL statement text | separate file `bb-sqlq-<hour>.ndjson`, never read by any reader | `sqltextpurge.go:14`, `bbsql/readback.go:42` |
| Manifest | files, runs, gaps (max 1000), events (newest 200), first/last sample | `manifest.go:27-29,140-160` |
| Gaps older than the oldest kept file are dropped | | `store.go:915` |

Collectors = the fields of `Sample` (`sample.go:36-103`) plus the SQL service, plus the manifest:

host core (cpu, memory, commit, handles, disk, network), volumes, procs (top list, starts, exits, names), logs catalogue (names, sizes, times), http (queues), iis (pools), iisLog, diskCpu, sqlHost, clr, proc10, procIO, events (Windows event id counts), tcp, aspnet, memPressure (includes time sync), vm, dumps, sqlLog (ERRORLOG and health), extraCounters, paths, facts (versions, services, certificates, time zone), redis, mongo, mongoOps; SQL service standard kinds (requests, waits, schedulers, semaphores, tempdb, filestats, ag), health/deadlocks, qhash; SQL Everything-tier extras (waiting, blocking, locks, latches, trans, grants, mem, memclerks, conns, workers, rg, perfctr, pendingio, agdetail, facts); SQL qtext; recorder gaps, events and runs (manifest). Catalogue of what can be ticked: `internal/blackbox/items/catalog.json`.

Not a recorder collector: raw server logs (IIS, Redis, SQL Server, app) are copied with `unravis servers pull --kind ...` and take `--since-hours N` only (relative to now, by file time, no absolute window): `clicore/cmdtree/servers_pull.go:46`, `remote/pull/plan.go:56-62`.

## 2. Interfaces and their doors

| Interface | Door for a past window | Cite | Window limit | Servers per call |
|---|---|---|---|---|
| UI | `POST /api/blackbox/{id}/series` (charts), `/coverage` (24 h overview screen), `/host-reading` (Blackbox host card: two typed absolute windows, incident and reference, each up to 7 d, answer is a host-lane verdict with onset, top process and gaps, not rows: `web/src/components/BlackboxHostCard.svelte:20-60,69-72`, route `server/blackbox.go:276`, handler `bbHostReading` at `:2306`). Not called by the web code: `/facts`, `/suspects`, `/coverage-window` | route `server/blackbox.go:281`, handler `blackbox_series.go:629`; web `lib/blackbox.ts:658`; grep of `web/src` found no `/facts`, `/suspects`, `coverage-window` | server accepts 7 d (`server/blackbox.go:202`, `valid()` at `:2070`) | 1 |
| CLI | `unravis blackbox series / events / facts / suspects / coverage` (all call the MCP tools through the bridge) | `cmdtree/blackbox_reads.go:59,82,97`, `blackbox_facts.go:14`, `blackbox_suspects.go:13` | 24 h (`mcp/blackbox.go:33,665`); coverage window up to keepDays | 1 (`--id` or `--host`) |
| MCP | `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_facts`, `blackbox_get_suspects`, `blackbox_get_coverage`, `ops_blackbox`, `ops_coverage` | dispatch `mcp/tools.go:336-367,398-399`; defs `mcp/blackbox.go:1227-1238` | 24 h | 1 ("exactly one of id or host", `blackbox.go:1200`) |
| Code Mode | the same tool names as typed functions over the same bridge | `codemode/host.go:36-62`, `bindings/testdata/unravis.d.ts:2923,2544,2634,3096,2317` | 24 h | 1 |
| RC Agent, per server | Salt runs `unravis ops blackbox` and `unravis ops coverage` on each server; also reads this PC only | `cmdtree/ops_blackbox.go:457-468`, `ops_coverage.go:124-125`; spec `OPS-READER-SPEC.md:9-11` | rows 24 h, `--summary` 7 d (`ops/window.go:15-17`) | 1 (the server it runs on) |
| RC Agent, central | the MCP / CLI / Code Mode rows above, by `host` = Salt minion id (BL-963: `host` on status, series, events; `blackbox_get_coverage` by host and window) | `docs/BACKLOG.md:1284`; `mcp/blackbox.go:1200` | 24 h, 1 to 120 points, 1 to 4 groups, 6 calls a minute | 1 |

Also: `unravis blackbox inspect --offline --input PATH --from --to` reads a copied folder, no length limit, streams one hour at a time (`cmdtree/blackbox.go:33-75`, `clioffline/blackbox_window.go:156-200`).

## 3. Collector by interface

Legend. EXISTS = a path returns that collector's recorded data for an absolute past `[from,to)` of 24 hours or less. PARTIAL = reachable, with the stated gap. MISSING = no path. Door codes: **U** UI series route; **C** `unravis blackbox series --group G` (or the named command); **M** MCP `blackbox_get_series` group G (or the named tool); **K** Code Mode, same function; **R** `unravis ops blackbox --group G` through Salt.

Cites for the series-walked groups: group list `mcp/blackbox.go:51-58` and `server/blackbox_series.go:41`; generic walk `blackbox_series.go:824`; ops group list `clioffline/blackbox_group.go:25-60`, `sqlrows.go:82`. Common limits that apply to every EXISTS cell: at most 4 groups per call (`mcp/blackbox.go:36,673`, `ops/caps.go:15`), 6 MCP Blackbox calls a minute and 1 in flight (`blackbox.go:44,245-251`), 12 ops calls a minute (`mcp/ops.go:39`). So 30 collectors need at least 8 calls per server per window.

| Collector | UI | CLI | MCP | Code Mode | RC Agent (ops = per-server door; the central door equals the MCP column) |
|---|---|---|---|---|---|
| host core (cpu, memory, disk, network) | PARTIAL: U, relative presets only | EXISTS C `--group host` | EXISTS M `host` | EXISTS K | EXISTS R `cpu/memory/disk/network` |
| volumes | PARTIAL: U | EXISTS C `volumes` | EXISTS M | EXISTS K | EXISTS R `volumes` |
| procs (top list, starts) | PARTIAL: U | EXISTS C `processes` | EXISTS M `processes` | EXISTS K | EXISTS R `procs` |
| logs catalogue (names, sizes, mtime) | MISSING (no `.Logs` read in `server/`) | MISSING online; offline only `inspect --offline --group logs` | MISSING | MISSING | EXISTS R `logs` (`blackbox_group.go:41`) |
| http, iis, iisLog, diskCpu, sqlHost, clr, proc10, procIO, tcp, aspnet, memPressure, vm, extraCounters | PARTIAL: U | EXISTS C | EXISTS M | EXISTS K | EXISTS R |
| Windows event id counts, dumps | PARTIAL: U (event lines) | EXISTS C `events` | EXISTS M `blackbox_get_events` (dumps max 50) | EXISTS K | EXISTS R `--events`, groups `events`, `dumps` |
| sqlLog (ERRORLOG, health counts) | PARTIAL: U | EXISTS C `sqlLog` | EXISTS M | EXISTS K | EXISTS R |
| redis and mongo figures | PARTIAL: U | EXISTS C | EXISTS M | EXISTS K | EXISTS R |
| redis slow commands, latency spikes, mongo operations (rows) | MISSING (no `slowCommands`, `latencySpikes`, `mongoOperations` anywhere in `web/src`; `SeriesRequest` has no `rows`, `lib/blackboxSeries.ts:33`) | EXISTS C `events` | EXISTS M `blackbox_get_events` (max 50 each, `blackbox.go:1139`) | EXISTS K | PARTIAL: R group `redis`/`mongoOps` returns group values; row lists UNVERIFIED |
| facts (versions, services, certificates, time zone, boot) | PARTIAL: latest facts from status card, no windowed read | EXISTS C `facts` | EXISTS M `blackbox_get_facts` (24 h, hourly readings, changes max 200) | EXISTS K | PARTIAL: R group `facts` raw values |
| paths (log and settings file locations) | MISSING | EXISTS inside `facts` | EXISTS inside `blackbox_get_facts` (newest hourly reading only, max 64) | EXISTS K | EXISTS R `paths` |
| SQL standard kinds (requests, waits, schedulers, semaphores, tempdb, filestats, ag) | PARTIAL: U (`readSQLSamples` with no extras, `server/blackbox.go:2272`) | EXISTS C `sqlDmv` | EXISTS M `sqlDmv` | EXISTS K | EXISTS R `sqlDmv` |
| SQL health (deadlocks) and qhash (busiest query hashes) | UNVERIFIED in UI (lines exist in the series answer; no check of what the screen lists) | EXISTS C `sqlDmv.health`, `sqlDmv.qhash` | EXISTS M | EXISTS K | EXISTS R |
| SQL Everything-tier extras | MISSING (UI sends no `sqlGroups`, `lib/blackboxSeries.ts:33`, `BlackboxCharts.svelte:123`) | EXISTS C `sqlDmv.blocking` etc. | EXISTS M (`bbSQLExtraAsked`, `blackbox.go:65`) | EXISTS K | EXISTS R |
| SQL statement text (qtext) | MISSING by design | MISSING by design | MISSING by design | MISSING by design | MISSING by design (see section 8) |
| recorder gaps and recorder events (manifest) | PARTIAL: U draws gaps | EXISTS C `events` (`gaps` max 100, `markers` max 100) | EXISTS M | EXISTS K | EXISTS R rows `gaps`, `--events` (manifest events, newest 200 only, `ops_blackbox.go:701`) |
| Suspect lining across collectors | MISSING in UI for a chosen range (case lane only) | EXISTS C `suspects` | EXISTS M `blackbox_get_suspects` (window 24 h, `server/blackbox_suspects.go:12`) | EXISTS K | MISSING (no ops verb) |
| Raw server logs (IIS, Redis, SQL Server, app) | PARTIAL: Servers screen pull | PARTIAL: `servers pull --since-hours` | PARTIAL: servers tools plan/check, pull is CLI | PARTIAL | EXISTS via Salt file access, outside Unravis (UNVERIFIED) |

No cell is MISSING for the collectors that the series route walks generically on CLI, MCP, Code Mode and the RC Agent. The gaps are therefore not per collector. They are range, server count, correlation, vocabulary and retention (sections 4 to 6).

## 4. Answers to the eight questions

### (1) Arbitrary absolute UTC range, boundaries

- The engine takes absolute `[from, to)`: a sample is kept when `!T.Before(from) && T.Before(to)` (`blackbox/reader.go:1077`); a file is opened when its hour starts before `to` and ends after `from` (`reader.go:921-927`). So a sample at exactly 17:00:00Z is not in a 15:00 to 17:00 request.
- Stated half-open: `ops` (`ops/window.go:29`), coverage spans (`coverage/window.go:9`), offline (`clioffline/blackbox_window.go:127`), CLI `coverage --to` "not included" (`blackbox_reads.go:115`). **Not stated** in the MCP/CLI descriptions of series, events, facts, suspects (grep for "exclusive", "not included", "half-open" in `mcp/blackbox*.go` found none for these). The UI sends `end = newest sample + 1 s` (`lib/blackboxSeries.ts:471`).
- Per interface:
  - UI charts: no way to type an absolute range. Presets 15m, 1h, 6h, 24h, 7d are anchored on the newest sample (`blackboxSeries.ts:457-476`) plus drag zoom inside the current view (`BlackboxCharts.svelte:146-163`). UI host card: an absolute incident and reference window can be typed with `lib/components/WindowPicker.svelte` (`BlackboxHostCard.svelte:69-72`), each at most 7 d (`:34-37`); the typed value is sent as `value + ':00Z'` (`:30`), so whether the picker value is UTC or the chosen zone is UNVERIFIED; the answer is a host-lane verdict, not collector rows. `DateTimeField.svelte` is used only by `filters/WhenGroup.svelte`.
  - CLI, MCP, Code Mode: absolute, RFC 3339 with a zone, at most 24 h (`mcp/blackbox.go:665`); coverage windows up to keepDays (`coverage/window_check.go:49,66`).
  - RC Agent: absolute, strict shape, 24 h rows or 7 d summary, end not more than 5 minutes after now (`ops/window.go:20,43-62`).
- Over 24 h on CLI/MCP/Code/ops rows: refused. A 2 hour window is fine.

### (2) Time zone

- Recorded in UTC everywhere (`sample.go:38`, `manifest.go:189`). The host's own zone is recorded hourly in facts (`blackbox_get_facts` "zone", change `time-zone`, `mcp/blackbox.go:1232`).
- MCP/CLI: a time without a zone is refused, an offset is converted to UTC (`mcp/blackbox_host.go:26-38`). Answers carry `"timeZone":"UTC"` (`blackbox.go:1001,1188`). `ops`: only `Z` or a numeric offset, leap second and bad offsets refused (`ops/window.go:35,66-90`), answer UTC.
- UI: shows and types in a chosen zone, default London, options include UTC (`web/src/lib/timeZone.svelte.ts:11-24`); requests go out as UTC ISO strings (`BlackboxCharts.svelte:123`). Ranges across a DST change name the zone at each end (`lib/chartTime.ts:52`). Handling of an ambiguous or skipped local hour when typing a time: UNVERIFIED (no typing field exists in Blackbox UI). 11 Dec is outside DST in London, so UTC equals London that day.
- The recorder's clock jumps are noted as events (`clock-jump`, `clock-back`, `manifest.go:66-67`); whether the series flags a window affected by a jump: UNVERIFIED.

### (3) Pagination, limits, cost of a multi-day range

- No pagination or cursor exists on any Blackbox read. Reductions are by downsampling and by per-list caps: points 1 to 120 default 60 (`mcp/blackbox.go:34-35`), 40 lines (`:37`), event ids 20, dumps 50, markers 100, gaps 100, row lists 50 (`:38-43`); UI uses M4 packed output (`server/blackbox_series_binary.go`). Rows from `ops` cap at 5000, 4 groups, 256 MiB read, 2 MiB out, 60 s (`ops/caps.go:14-18`).
- Cost, server path: `ReadSamples` decodes every group of every sample in the window (no group filter at read) and keeps all `[]Sample` in memory (`reader.go:912-970`), then buckets them. Bounds: 192 files, 128 MiB input, 100,000 decoded samples, 40 s read timeout, one read slot (`reader.go:76,88,92,934`, `server/blackbox.go:197`). A bound hit sets `Limited` / `Capped` and the answer says incomplete (`reader.go:895-903`).
- Arithmetic (not measured here): 7 days at 15 s is 40,320 samples (inside the bound); at a 5 s interval it is 120,960 (over). Recorder footprint doc: about 12 MB a day in `top` scope, about 490 MB a day in `all` process scope (`docs/blackbox/BL-1018-footprint.md:15`), so a 24 h read at `all` scope exceeds the 128 MiB budget and returns Limited.
- Cost, ops and offline path: streams one hourly file at a time, only one hour in memory (`clioffline/blackbox_window.go:156-200`). `ops` rows for 24 h at 15 s is 5,760 samples, above the 5000 row cap (arithmetic; exact truncation behaviour UNVERIFIED).
- Windowed coverage reads the whole window in 6 h chunks (`server/blackbox_coverage.go:17,119-140`), every sample, so it costs the same as a series read.
- SQL read bounds: 64 MiB, 150,000 lines, 192 hours (`sqlsamples.go:78-81`).

### (4) Retention and the six outcomes

Retention:
- Default 7 days, 2 GB; Live hosts 30 days by owner choice per host (`config.go:34,43`; `docs/blackbox/RETENTION-LIVE.md`). Range 1 to 365 (`config.go:48`).
- Housekeeping removes whole hour files: age (hour end older than keep days), then size (oldest first), then free space; the newest 24 h are protected only from the free-space rule (`housekeeping.go:25-36,93-125`). At most 6 age removals a pass (`:25`).
- **For the owner's example:** on a 7-day host the 15:00 file ends 16:00 and is removable once now is past 18 Dec 16:00 UTC; the 16:00 file once past 17:00 UTC (arithmetic from `housekeeping.go:95-108`). The window is therefore at or past expiry on 18 Dec for every host not set to Live. Which hosts are set to 30 days: UNVERIFIED.
- Mitigations that exist: `unravis servers pull --kind blackbox` copies files off the server (`--since-hours` only, `servers_pull.go:46`), a snapshot (`/api/blackbox/this-pc/snapshot`, `server/blackbox.go:271`). Neither is a "keep this window" pin; UNVERIFIED that either preserves the exact two hours.

Can the answer tell the six outcomes apart?

| Outcome | What exists | Gap |
|---|---|---|
| no events | series: a bucket with no reading is absent, "never zero" (`blackbox.go:1227`); SQL states `no_incident`, `no_data` (`state/state.go:55-56`); events follow host minutes (`coverage/window.go:116-135`) | no single word per collector for a past range; SQL only |
| never recorded | coverage window `BeforeRecording`, kind `not-recorded` (`coverage/window.go:60-95`); `retention.limitedBy = recording-started` (`mcp/blackbox_coverage.go:727-735`); `reason` for redis, mongo, iis_log | not in series/events/ops-blackbox answers |
| expired (kept then removed) | `retainedFrom`, `retention {keepDays, earliest, targetFrom, limitedBy age or size}` (`blackbox_coverage.go:703-736`); housekeeping event lists removed file names (`housekeeping.go:208`, newest 200 events only) | **No "expired" verdict.** `CheckWindow` tests only the length, not the age (`window_check.go:66-81`); a window before `earliest` reads `not-recorded`, the same as never recorded. `ReadSamples` returns no samples for a file the manifest no longer lists, with no flag |
| collector was off | `reason` (redis, mongo, iis_log), SQL `serviceState turned_off` / `disabled`, per-kind disabled (BL-1173, `ops_coverage.go:43-47`) | state is today's settings, not the setting at that time; config history is on the host (`config history`), remote reach UNVERIFIED |
| collection failed | per-sample `Missing` words (`sample.go:104-114`), series `groups[] {read, missing, slow, busy, partial}`; manifest events `collect-failed`, `collect-still-failing`, `host-slow` (`manifest.go:62-111`) | manifest events keep the newest 200 only, so an old failure can be gone; not in a per-collector verdict |
| restricted | SQL `not-allowed`, `insufficient_permissions`; `unread` SQL files make a coverage minute `cannot-tell` (`blackbox_coverage.go:96-140`); scoped bridge refusal (`mcp/blackbox.go:224-229`); text hidden unless `--include-text` | no uniform "restricted" per collector |

### (5) Partial coverage reporting

- Read-level: `ReadReport` {files, torn, dropped, missing, corrupt, newer, capped, omittedFiles, limited} and `CoverageIncomplete()` (`reader.go:855-903`) drive `state` and `read` in MCP answers (`mcp/blackbox.go:1001,1107`). `ops` turns them into fixed warning sentences and `truncated`/`caps` (`ops_blackbox.go:308-322`, `opsBlackboxData` at `:379`).
- Window-level: `coverage` windows give per kind `recorded / partly / not-recorded / cannot-tell`, minutes, missing spans max 100 (`coverage/window.go:15-38,48-60`). Judged kinds are only seven: host_metrics, processes, events, sql, iis_log, queue, services (`coverage/types.go:18`). redis, mongo, facts, paths, extra counters, diskCpu have a data type in the 24 h overview (`types.go:24-30`) but no windowed verdict. `services` is "not recorded yet by any recorder" (`mcp/blackbox.go:1238`).
- `ops blackbox` carries no retention or coverage verdict itself; the caller must also run `ops coverage`.

### (6) Several servers and a shared timeline

- One server per call on every interface (table in section 2). `UNVERIFIED`: no API takes a list of ids.
- A case reads only the first Blackbox: "This case uses N Blackboxes. Only the first ... is read for the host in this release." (`server/blackbox.go:2397`).
- Case door (checked): `GET /api/cases/{id}/series` and `/resource` (`server/cases.go:1872-1925`, `server/resource.go`), MCP `cases_resource`, `cases_lanes`, `cases_timeline` and `ops case series/events` read the events imported into the case file (`casestore`), not Blackbox recordings. The only case path into recordings is the investigation host lane, `applyBlackboxLane` (`server/investigation.go:244`, `server/blackbox.go:2397-2440`): one Blackbox, the case's incident and reference windows, a narrow set of fields (max core percent, pool recycles, events; `hostSamples`, `server/blackbox.go:2110-2140`), answer is a lane verdict. The case timeline (`POST /api/cases/{id}/timeline`) puts audit and imported events on one clock (`internal/timeline/timeline.go`); Blackbox samples are not on it.
- Correlation that exists, per server: `blackbox_get_suspects` lines up collectors by time and key for one window (`mcp/blackbox.go:1234`); the case host lane (`investigate/hostlane.go`); audit-versus-host correlate (`internal/correlate/host.go`).
- Shared timeline: `internal/timeline/timeline.go` merges audit intervals and imported events, not Blackbox samples. `blackbox_get_events` returns gaps, markers, dumps, event ids as separate lists, not one ordered list. No cross-server timeline exists in any interface.
- Central pull (BL-1010, Must, backlog line 1391): "pulled logs filed under the Salt minion id", re-pull updates, compare more than 8 hosts are listed as missing; not built.

### (7) Security

- qtext: recorded only when ticked, into its own file `bb-sqlq-*` (`bbsql/runner.go:1250`, `extras.go:490`). The reader skips that kind as `NotServedKinds` (`bbsql/readback.go:42`); the pull plan refuses the file (`remote/pull/plan.go:135-138`); MCP and ops print no text and refuse an answer marked untrusted (`mcp/ops.go:21-27`); Code Mode scrubs statement-shaped text with `querytext.Scrub` (`codemode/privacy/scrub.go:56-70`). So **no interface serves statement text today**. Backlog states it: BL-1066 "recorded and never served ... Won't, not scheduled" (`docs/BACKLOG.md:957`). **Conflict to settle before building:** the owner decision D3 of 18 Dec (qtext may be shown everywhere including AI tools) is not in the repo docs I searched (UNVERIFIED). The repo still carries the opposite, recorded owner rule: BL-1175 (`docs/BACKLOG.md:336`) allows scrubbed statement text only as explicit opt-in with the seven conditions of `docs/blackbox/BL-810-822-security-review-record.md` and an independent security record, and "never in cases, exports, support bundles or pulls, never to the RC Agent, ops reader, MCP, Code Mode or Salt"; it approves building the capability, not enabling it on a live server. BL-1066 (`:957`) is Won't. (A different "D3 17 Dec" is on BL-1195, `:1532`, a load warning.) Nothing is built for a wider rule. Blast radius when built: `bbsql/readback.go`, `blackbox/sqlsamples.go`, `remote/pull/plan.go`, `mcp/ops.go` untrusted rule, `codemode/privacy/scrub.go`, plus the tests that pin "never served" (`blackbox/sqlsamples_test.go` guard over `WrittenKinds`).
- Access control:
  - UI/app: every request carries `X-Audit-Token` (`lib/blackbox.ts:13`); the read key of each remote recorder is sealed per entry.
  - CLI: goes through the app; busy limit `OWNER_BUSY` after 6 calls a minute (live-check 13 Dec); `ops` is the one-shot SYSTEM reader with a load guard, a signed-caller policy, an audit log line per call and fixed caps (`OPS-READER-SPEC.md:17,36,100`; `ops.go:8-30`). Per the spec, the real limit on the RC Agent is its Salt identity.
  - MCP: Blackbox and ops tools exist only on the unscoped bridge; a bridge built for a host grant refuses them with `PermissionRequired` (`mcp/blackbox.go:224-229`, `mcp/ops.go:23`); the tier lists contain audit tools only (`mcpsrv/tiers.go:14-18`). Tests: `mcp/blackbox_host_test.go:914`, `blackbox_disks_test.go:184`, `blackbox_record_test.go:383`.
  - Code Mode: the same bridge. Surface `cli` is gated by a timed window the person opens (`codemode/cligate.go:25-35`); a run with a host grant is scoped, so Blackbox tools are refused there. Output passes the privacy guard (`codemode/privacy/doc.go`).
  - Authorised servers: access follows the saved Blackbox list and its read key; there is no per-user grant of "which servers" on any interface (UNVERIFIED beyond that).

### (8) Fixture versus live proof

Fixture / unit (examples, not a full list):
- Reader caps and budgets: `blackbox/reader_test.go:663,697,751,1175`.
- Housekeeping age, size, free-space, keep floor: `blackbox/housekeeping_test.go:65-125`, `housekeeping_floor_test.go:13-93`.
- ops window parse table: `ops/window_test.go:13`; MCP window needs a zone: `mcp/blackbox_host_test.go:216`; coverage window arguments: `mcp/blackbox_coverage_window_test.go:9`.
- Series route: `server/blackbox_series_test.go`.
- Whole-incident journeys over fixture recordings through the real command tree (blocking chain, plan change, CPU spike, SQL off): `clicore/cmdtree/ops_incident_journey_test.go:1-25`.
- Salt consumer (Python helper) test: `ops_salt_consumer_test.go`.

Live: `docs/blackbox/LIVE-CHECK-2026-12-13.md` (this PC, rc.89 CLI): status, series `--group host` 60 points, events, coverage by host name, rate limit. `LIVE-CHECK-2026-12-06.md`, `LIVE-CHECK-UK01-2026-12-02.md` earlier. No live check of: a window older than 24 h, a multi-server read, `ops blackbox` through Salt on UK-01 (`OPS-READER-LIVE-CHECK.md` is NOT RUN), a read after housekeeping removed the window, redis/mongo row lists.
Not tested anywhere I found: a time-boundary test at exactly `to`, an `ops blackbox` window across a UTC day change, a 7 day read at the byte budget (UNVERIFIED; searched test names only).

## 5. Gap list (what stops the owner's scenario)

1. No absolute from/to input on the Blackbox charts (only on the host card, which returns a verdict).
2. 24 h limit on CLI, MCP, Code Mode, `ops` rows; 7 d on the server route; no continuation or cursor to cover more.
3. One server per call on every door including both RC Agent doors; the case host lane reads the first of several.
4. No shared ordered timeline across collectors or servers; the case timeline carries audit and imported events only.
5. No expired / never recorded distinction; retention verdict exists only in `blackbox_get_coverage` / `ops coverage`.
6. Windowed coverage judges 7 kinds; redis, mongo, facts, paths, extras, diskCpu not judged for a window.
7. Boundary rule not stated on the MCP/CLI series, events, facts, suspects descriptions.
8. UI misses Redis/Mongo row lists and SQL Everything-tier extras.
9. qtext not served anywhere (decision D3 not built). Update 22 Dec: built as H10, off on every interface until reviewed (`docs/blackbox/STATEMENT-TEXT-PROTECTION.md`).
10. 7-day default retention expires the example window today; no pin or export of a window.
11. Manifest events keep 200 and gaps 1000, so "collector failed" evidence for old windows can be gone.
12. Server read path decodes every group, keeps all samples in memory, and hits the 128 MiB or 100,000-sample bound at `all` scope or a short interval.

## 6. Minimal shared query contract: `history.v1`

One engine behind four doors: new package `internal/bbhistory` (the existing `internal/history` is unrelated). The doors differ only in transport: UI route, CLI verb, MCP tool, Code Mode function, and an `ops` verb for the per-server read.

Rules fixed by the contract:
- Range is `[from, to)` UTC, both RFC 3339 with `Z` or offset, echoed back in UTC with `"bounds":"[)"`.
- Length limit per page, not per query: any span up to the retention, delivered in pages by `cursor` (cursor = last `(t, server, collector, seq)`), each page bounded by rows and bytes.
- `servers` is a list of ids or hosts; each is read independently and reported independently.
- Coverage is returned for every requested collector on every requested server, even when empty, using one closed vocabulary.
- Statement text is not in the response while the H10 doors are off. When one is on, a request names `sqlDmv.qtext` and gets `untrustedStatementText` (`docs/blackbox/STATEMENT-TEXT-PROTECTION.md`).

Request:
```
{ "contract":"history.v1",
  "range":{"from":"UTC","to":"UTC"},
  "servers":[ "bb-<24hex>" | "HOSTNAME" ],
  "collectors":[ "host","procs","iisLog","sqlDmv.qhash", ... ] | ["*"],
  "view":["coverage","timeline"] , "bucketSeconds": 60,
  "page":{"limit":500,"cursor":""} }
```
Response per server and collector `coverage.status`: `recorded`, `partial`, `no_events`, `never_recorded`, `expired`, `collector_off`, `collection_failed`, `restricted`, `unreachable`, `cannot_tell`; each with `spans`, `reason` (fixed word), `evidence` (`manifest`, `housekeeping`, `sample.missing`, `config`, `reader`). `read` carries the reader report. `timeline` is one list ordered by `(t, server, collector, seq)` with `recordId`s that match today's ids (`mcp/blackbox_recid.go`).

Example, the 11 Dec case (shape only; values illustrative, not from a live server):
```
{ "contract":"history.v1",
  "range":{"from":"2026-12-11T15:00:00Z","to":"2026-12-11T17:00:00Z","bounds":"[)"},
  "servers":["UK-WEB-01","UK-SQL-01"],
  "collectors":["*"],
  "view":["coverage","timeline"],
  "page":{"limit":500,"cursor":""} }
```
```
{ "contract":"history.v1",
  "range":{"from":"2026-12-11T15:00:00Z","to":"2026-12-11T17:00:00Z","bounds":"[)","timeZone":"UTC"},
  "servers":[
    { "host":"UK-WEB-01","id":"bb-0123456789abcdef01234567","retainedFrom":"2026-12-11T16:00:00Z","keepDays":7,
      "read":{"files":1,"limited":false,"capped":false,"dropped":[],"missing":[]},
      "coverage":[
        {"collector":"host","status":"partial","spans":[{"from":"2026-12-11T16:00:00Z","to":"2026-12-11T17:00:00Z"}],"missing":[{"from":"2026-12-11T15:00:00Z","to":"2026-12-11T16:00:00Z","status":"expired","evidence":"housekeeping"}]},
        {"collector":"redis","status":"collector_off","reason":"not-ticked","evidence":"config"},
        {"collector":"sqlDmv.qhash","status":"restricted","reason":"no-text-policy","evidence":"policy"},
        {"collector":"dumps","status":"no_events"} ] },
    { "host":"UK-SQL-01","status":"unreachable","reason":"timeout" } ],
  "timeline":[ {"t":"2026-12-11T16:02:15Z","server":"UK-WEB-01","collector":"events","recordId":"bb-0123456789abcdef01234567:event:...","say":"..."} ],
  "page":{"nextCursor":"" } }
```

## 7. Work packets (parallel, non-overlapping file areas)

| Packet | Scope | Depends on | File area (new unless noted) |
|---|---|---|---|
| H0 Contract and vocabulary | `history.v1` types, closed status words, cursor, JSON schema, docs; decide `expired` evidence rules | none | `internal/bbhistory/contract.go`, `docs/blackbox/HISTORY-CONTRACT.md` |
| H1 Retention truth | record removed hours (a retention ledger in the manifest or a sidecar) so `expired` is provable; raise event cap or keep removal ranges outside the 200 events | H0 vocabulary | `internal/blackbox/housekeeping.go`, `manifest.go`, `store.go` (recorder side) |
| H2 Engine, one server | streaming paged reader over `ReadSamples` / `ReadWindow` for all collectors and SQL files; per-collector coverage and read report; no full in-memory window; bounds stated | H0 | `internal/bbhistory/engine*.go` (reads `blackbox`, `clioffline`, no edits there) |
| H3 Coverage judge extension | windowed verdicts for redis, mongo, facts, paths, extras, diskCpu; `expired` vs `never_recorded` vs `collector_off` using H1 and config history | H0, H1 | `internal/blackbox/coverage/*` |
| H4 Multi-server and timeline | fan-out over saved Blackboxes, per-server failure isolation, merged ordered timeline with `recordId` | H2 | `internal/bbhistory/fanout.go`, `timeline.go` |
| H5 Server route | `POST /api/blackbox/history` under the existing token; reuses H2/H4 | H2, H4 | new `internal/server/blackbox_history.go` (+ one route line in `blackbox.go:281`) |
| H6 CLI | `unravis blackbox history`, flags `--from --to --server (repeat) --collector (repeat) --cursor`; golden help, schema | H5 contract frozen | new `internal/clicore/cmdtree/blackbox_history.go`, `internal/clicore/schemas/` |
| H7 MCP and Code Mode | tool `blackbox_get_history`, outputSchema, typed binding, rate limit; scoped bridge refuses | H5 | new `internal/mcp/blackbox_history.go`; `mcp/tools.go` dispatch line; `mcp/outputschema.go`; `codemode/bindings` regenerate |
| H8 `ops` verb for the RC Agent | `unravis ops history` on one server (uses H2 only, no server route); Salt module function | H2 | new `internal/clicore/cmdtree/ops_history.go`; `tools/salt/_modules/unravis.py` |
| H9 UI | custom range (date and time fields in a chosen zone, UTC shown), investigation timeline, coverage strip per collector, Redis/Mongo rows, SQL extras; prototype first per project rule | H5 | `web/src/components/BlackboxHistory*.svelte`, `web/src/lib/blackboxHistory.ts` (no edits to `BlackboxCharts.svelte`) |
| H10 qtext policy (D3) (built 22 Dec, every door off, review pending: `docs/blackbox/STATEMENT-TEXT-PROTECTION.md`) | first reconcile D3 (18 Dec, not in repo) with BL-1175 and BL-1066 (both forbid RC Agent, ops, MCP, Code Mode); write the decision into docs and mark those items superseded; then serve scrubbed text per interface; update every "never served" guard in the same change | H0 | `bbsql/readback.go`, `blackbox/sqlsamples.go`, `remote/pull/plan.go`, `mcp/ops.go`, `codemode/privacy/scrub.go` and their tests |
| H11 Proof | fixture recordings (boundary, DST-free UTC day change, missing hour, expired hour, torn file, SQL off, restricted), access-control tests per door, perf test at `all` scope and 7 days, live read on a real server; label fixture and live separately | H2 to H8 | `internal/bbhistory/*_test.go`, `testdata/`, `docs/blackbox/LIVE-CHECK-*.md` |

Order: H0 first; then H1, H2, H3 in parallel; then H4; then H5, H8 in parallel; then H6, H7, H9 in parallel; H10 on its own decision; H11 runs alongside each. Packets H6, H7, H8, H9 touch disjoint directories; the only shared lines are one route in `server/blackbox.go`, one dispatch case in `mcp/tools.go` and the generated binding, which should be done by their packet owners in the order H5 then H7.

## 8. Standing risks for whoever builds it

- The 11 Dec window may already be gone on a 7-day host. The first useful live action is `unravis ops coverage` on each server to read `retainedFrom`.
- Anything that lengthens a read must stay inside the recorder footprint and reader rules (read slot, byte budget, 40 s timeout); the Blackbox project rule "footprint negligible" applies.
- Do not present a missing hour as healthy or zero; the existing reader contract already forbids it (`reader.go:905-908`, `coverage/window.go:60`). Keep that in the new engine.
