# Overnight plan, 21 Dec 2026 (read-only analysis of origin/develop `aa664f1a8`)

Method: grep and targeted reads of the code, no build and no test run. "Verified" means read in code at the file and line given. Anything marked UNVERIFIED was not read. Counts: see section 5.

## 1. Time-window status

Verdict: a typed absolute window works on every Blackbox door through `history.v1` (BL-1211, built, fixtures plus one live PC). It is not consistent across the product: four window rules, two boundary rules, and the remote log pull has no real window.

### 1.1 Boundary rules found in code (the core inconsistency)

| Place | Rule | Evidence |
|---|---|---|
| Blackbox reader, `investigate.Window`, history engine, audit store, coverage, `ops`, `localread.WindowSpec` | half-open `[from, to)` | `internal/investigate/types.go:40`, `internal/ops/window.go:34`, `internal/discover/localread/window.go:62`, `internal/store/breakdown.go:548`, `internal/bbhistory` test `TestBL1211Boundaries` (`history_test.go:291`) |
| `importer.Window.Contains` and `Overlaps` (every import, `importRun` wraps all importers) | closed `[from, to]` | `internal/importer/importer.go:47,58`; applied in `internal/server/cases.go:1371-1376` |
| Case event store query | `ts_ms >= from AND ts_ms <= to` (closed, millisecond) | `internal/casestore/sqlite/case.go:1619-1626` |
| Bucket reads work around it with `To - 1ms` | `internal/casestore/buckets.go:199` |
| Redis, Mongo exports, dotnet counters, MEL importers | closed on `To` (`ev.Start.After(To)` drops, so an event at exactly `To` is kept) | `internal/importer/redis/common.go:125-129`, `dotnetcounters.go:228` |

Defect TW-A: an event stamped exactly at `to` is included by import, case store, and the Redis/Mongo importers, and excluded by the Blackbox, audit, `ops` and file slicing. The same request on two doors can differ by one record at the edge. Spans: `Overlaps` keeps an event that starts before `from` and ends after it, so a case view "inside the window" can show rows that began before it (by design for spans; not labelled on every door).

### 1.2 Window parsers (four, with different limits)

| Door | Parser | Limits | File |
|---|---|---|---|
| `unravis ops` / RC Agent | strict RFC 3339 `Z` or numeric offset, UTC output | rows 24 h, summary 7 d, end not more than 5 min in the future | `internal/ops/window.go:39-97` |
| MCP/CLI Blackbox series, events, facts, suspects | RFC 3339 with zone, offset converted to UTC | 24 h (`bbWindow`, `blackbox.go:671`) | `internal/mcp/blackbox_host.go:26-55` |
| MCP cases lanes/timeline/resource | RFC 3339, default "last hour" when both absent | at least 1 min, at most 186 days | `internal/mcp/cases_lanes.go:85-110` |
| Discover import (UI "read from this PC") | `cleanWindow`, both bounds required | at most 31 days | `internal/server/discover_import.go:248-258` |
| History (`history.v1`, CLI, MCP, Code Mode, server route) | absolute UTC `[from,to)` | `MaxRange` 366 d, cursor paging, 16 servers | `internal/bbhistory/contract.go:70-73,372` |

Defect TW-B: the same human request ("from 15:00 to 17:00 on 11 Dec") is accepted or refused differently per door; error words differ; only some descriptions state the half-open rule (audit finding 7 in `docs/research/historical-retrieval-audit.md`, not marked closed in code I read).
Defect TW-C: `unravis ops history` still refuses over 24 h (`ops_history.go:67`, via `ops.ParseWindow`) while the app route allows 366 d, so the RC Agent door cannot do the 11 Dec scenario for a multi-day range.

### 1.3 Per collector

| Collector | Window support | Evidence and gap |
|---|---|---|
| Blackbox recordings, all groups (SQL service lines, Redis, Mongo, IIS log counts, facts, extras) | Yes, absolute UTC, paged, per-collector coverage, `expired`/`never_recorded` words | `internal/bbhistory/engine.go`, `multi.go`; live check `docs/blackbox/LIVE-CHECK-2026-12-20-history.md`. Windowed coverage judging for redis, mongo, facts, paths, extras, diskCpu (packet H3) is not listed as built in BL-1211: verify before building |
| Blackbox recorder `missing` word for a collector that does not apply | wrong word in history | BL-1230 (`collection_failed` instead of not applicable) |
| IIS W3C / HTTPERR / WAS (import) | Yes, only through the generic `importRun` window (importers `iis`, `accesslog`, `sqlserver`, `wincounters`, `wincsv`, `winevents` do not filter themselves: no `Window` use in those packages) | `internal/server/cases.go:1366-1376`. File-level slicing by time uses `localread` for text logs; a timestamp-less file refuses with `ErrNoTimestamps` (`window.go:12`) |
| SQL ERRORLOG (recorded) | local-zone parse | `internal/blackbox/sqllog_errorlog.go:109` `ParseInLocation(..., loc)` with `time.Local` (`sqllog.go:207`). Defect TW-D (UNVERIFIED by test): in the repeated DST hour Go picks one pass, so lines are placed up to an hour off; no DST test found (`grep DST` in `sqllog*` found nothing). Zone-less imports are safe: `Options.TZ == nil` refuses host-local fields (`importer.go:38`) |
| MongoDB (`mongodlog`, `mongoexports`, live `ops live`) | Yes, in-importer `inWindow` and keeper read `Start/End` | `mongodlog.go:311,330`; `ops_live.go:284-295` |
| Redis | closed `To` (TW-A) | `redis/common.go:125-129` |
| Windows events, perf counters (recorded) | recorder reads forward by `EventRecordID` cursor only; history reads what was recorded. Nothing back-fills a past window from the live event log (new collector or agent behaviour: forbidden without owner go) | `internal/blackbox/events_windows.go:49,202` |
| Remote server log pull (`servers pull`, kinds blackbox, iis, redis, sqlserver, applog) | Relative only: `--since-hours N` on file mtime, no end, no absolute start, no zone | `internal/remote/pull/plan.go:62,117`; `internal/clicore/cmdtree/servers_pull.go:46,67`. Defect TW-E: cannot ask for "11 Dec 15:00 to 17:00 UTC"; mtime also includes files rotated after the window |
| Case timeline / lanes / series | Yes, from/to, closed query (TW-A) | `internal/server/cases.go:1964-1974`, `internal/mcp/cases_timeline.go:377` |
| Audit logs (Mongo audit store) | Yes, half-open, 24 h activity cap | `internal/audit/activity.go:28`, `internal/store/breakdown.go:548` |

### 1.4 Per surface

| Surface | State |
|---|---|
| UI | Zone choice (default London, UTC available), 24-hour box, DST skipped and repeated hours handled (`web/src/lib/zonedInput.ts:32-69`, `time24.ts`, `timeZone.svelte.ts`). Blackbox charts: presets and drag zoom only, no typed absolute range (H9, needs an approved prototype). Servers pull screen: no window. |
| CLI | `ops`, `blackbox history`, `cases` flags take RFC 3339 `--from/--to`. Audit commands have no `--zone` (BL-1054 partly, BL-1065 open). |
| MCP | `blackbox_get_history` (contract 27/28), blackbox tools 24 h, cases tools 186 d. |
| Code Mode | typed binding for history regenerated from the MCP schema (BL-1211 H7). |

### 1.5 Tests that prove it

`internal/ops/window_test.go` (table, never echoes input), `internal/discover/localread/window_test.go` (slice, before/after, torn line, skew, huge file probe bound, non-overlapping next window), `internal/bbhistory/history_test.go` (`TestBL1211Boundaries`, `TestBL1211SevenDaysStaysInsideMemoryBound`, `live_test.go` env-gated), `internal/mcp/blackbox_test.go:392` (bounds refused before any request), `internal/casestore/storetest/contract.go:674` (closed window on the store, which encodes TW-A). No test exists that sends one fixed window through every door and compares record sets (packet P1 below).

## 2. Parity matrix (CLI / MCP / Code Mode against the screen)

Source of truth: `docs/research/cli-parity-gap-audit-2026-12-10.md` (66 gaps; "Built so far" table through 14 Dec), plus `internal/clicore/cmdtree/parity_test.go` and `tools/ci/check-parity-answer.mjs`. Real remaining gaps (the doc's own "Remainder" table, checked against BACKLOG):

| Capability | Screen | CLI | MCP | Code Mode | Gap |
|---|---|---|---|---|---|
| Typed absolute window on Blackbox charts | no | yes (history) | yes | yes | UI only (H9, prototype) |
| Pull logs by absolute window | no | no | partly (`servers_*`) | partly | TW-E |
| Window on `ops` rows over 24 h | n/a | no | no | no | TW-C |
| SQL ERRORLOG rows | counts only | counts via series | counts | counts | BL-1059 (rows) |
| SQL statement text | no | no | no | no | BL-1066 / D3 / H10 (security review first) |
| Audit `--zone`, `--last 4h` | zone yes | no | no | no | BL-1065 |
| Case create, import, source add/edit/remove | yes | partly (`sources import-list`) | no | no | GAP-26/43/44, writes need audit line plus Opus review |
| Recorder settings, history, rollback | yes | partly | no | no | GAP-39/42/48 |
| Live SQL and Mongo lanes | yes | `ops live` (Mongo) | `ops` tools | no | GAP-27 (riskiest read) |
| TLS fields on Redis and Mongo connect | no (prototype) | built | n/a | n/a | GAP-45 UI |
| Help notes, glossary, doctor card, Check button | partly | n/a | n/a | n/a | GAP-36, screen work |
| Suspect rules | browser copy | Go | Go | Go | screen still calls its TS copy (follow-up) |

Everything else in the 66-gap list shows Built in the doc's table; the BACKLOG boxes stay open because of "owed live check" rules, not missing code (see section 5).

## 3. Collector gap review (ranked, value for a real investigation)

SQL Server
1. SQL statement text per D3 (BL-1066, H10): needs protection tests plus independent security review before any door; build tests and scrubber first, enable per door last.
2. ERRORLOG as rows (BL-1059): the "what did SQL say at 15:12" question.
3. `system_health` deadlocks and long waits (BL-790, built and taken off the recording path): decide where it runs; keep parked.
4. Time-zone safe ERRORLOG parse (new BL-NEW-D, TW-D).

MongoDB: 1) TLS fields (BL-1040/GAP-45, prototype); 2) live lanes (GAP-27); 3) pulled mongod log windows already covered by `mongodlog`.
IIS: 1) bindings, pool settings, per-site counters (BL-798, DEFERRED, owner go); 2) `time-taken` per request needs the same go; 3) site names beside ids everywhere (BL-1016/1045, built partly).
Redis: 1) remote Redis security fixes (BL-1196 built, BL-1205 review defects open: pop-up sends password to loopback); 2) window `To` rule (TW-A).
Windows: 1) event provider code (BL-1140, built, live check owed; UI BL-1141 needs a prototype); 2) time sync counters (BL-1152, built); 3) back-filling a past window from the live event log: new collector behaviour, not without owner go.
All: BL-1230 (not-applicable vs failed).

## 4. Ready packets (dependency order)

Rules applied: no prototype/UI, no remote server, no owner decision, no new collector or agent. New items need a BL number from the coordinator (shown as BL-NEW-x). Every packet needs: unit test, door parity (CLI, MCP, Code Mode, guide, What's new) where it touches a door, and the BACKLOG note written as "built, not live-verified".

| # | Packet | BL | Files and areas | Acceptance test | Size | Deps and conflicts |
|---|---|---|---|---|---|---|
| P1 | One window contract and a cross-door fixture test: shared `ParseUTCWindow` used by `ops`, MCP Blackbox, MCP cases, discover import (keep each door's own max span as a parameter); every description says "from included, to not included, UTC"; one golden test sends the same window through all parsers and compares accept/refuse | BL-NEW-A (Must, time window) | `internal/ops/window.go`, `internal/mcp/blackbox_host.go`, `cases_lanes.go`, `internal/server/discover_import.go` (one function), new `internal/timewin` | table test: 12 inputs (no zone, offset, leap second, DST dates, equal bounds, future end) same verdict on all four; descriptions contain the rule (MCP catalog test) | M | none. Conflicts with P3 (`ops` window) and P4 on `ops/window.go`; run first |
| P2 | Close the boundary: store and importer filters half-open `[from,to)`; drop the `-1ms` workaround; `Overlaps` strict on `to`; every importer that checks `To` uses one helper | BL-NEW-B (Must, time window) | `internal/importer/importer.go`, `redis/common.go`, `dotnetcounters`, `mel`, `mongo*`, `applog/core.go`, `internal/casestore/sqlite/case.go`, `buckets.go`, `series.go`, `storetest/contract.go` | store contract: event at exactly `to` excluded, at `from` included; one importer fixture per collector with an event at `to`; existing storetest updated | M | after P1 not required; conflicts with nothing in P1/P3. Do not run in parallel with P9 (casestore) |
| P3 | `servers pull` absolute window: `--from/--to` (RFC 3339, UTC output) next to `--since-hours`; plan keeps files that can overlap (mtime at or after `from`, and no file whose first-line date is after `to` when the name carries a date), reports the rule; same on MCP `servers_pull` and Code Mode; screen field stays out (prototype) | BL-NEW-C (Must, time window, parity) | `internal/remote/pull/plan.go`, `internal/clicore/cmdtree/servers_pull.go`, `internal/mcp/servers.go`, bindings regenerate | plan test with rotated files before, inside, after, and a file written after the window end; CLI/MCP parity test | M | uses P1 parser; conflicts with the Salt module trust work (BL-1176) only if `tools/salt` changes: do not touch it |
| P4 | `unravis ops history` over 24 h (up to the app limit, cursor paged, rows per page capped) | BL-1211 (rest of H8) | `internal/clicore/cmdtree/ops_history.go`, `internal/ops/window.go` (new `MaxHistoryWindow`), `internal/mcp/ops.go` | window test 36 h and 7 d accepted with cursor, 8 d refused; budget/caps tests unchanged | S | after P1 (same file as parser); not `tools/salt` |
| P5 | Windowed coverage for redis, mongo, facts, paths, extras, diskCpu (H3) so history says `collector_off`/`expired`/`never_recorded` correctly | BL-1211 (H3) | `internal/blackbox/coverage/*` | judge tests per kind with hole, off, expired hour | M | independent. Verify first it is not already built |
| P6 | Not-applicable versus failed: recorder writes an `absent` list; history/coverage read old files unchanged | BL-1230 (Should) | recorder collector files, `internal/blackbox/coverage`, `bbhistory/engine.go` | PC without IIS: history says not applicable, old fixture still `collection_failed`-free | M | conflicts with P5 on `coverage/*`: run after P5 |
| P7 | SQL ERRORLOG as discrete rows, fixed words only | BL-1059 (Should, P5) | `internal/server/blackbox*.go` (`bbRowsAnswer`), `internal/mcp/blackbox_rows.go`, CLI `blackbox events`, bindings | rows test with kind, time, severity; a test that no message text appears | M | independent of P1-P6 except the shared bindings file |
| P8 | ERRORLOG zone safety: parse with the SQL host's zone from the recording facts, mark the repeated hour; test across both DST changes | BL-NEW-D (Must, time window) | `internal/blackbox/sqllog_errorlog.go`, `sqllog.go`, tests | fall-back and spring-forward fixtures: monotone times, no line an hour off | S | independent |
| P9 | Rest of BL-1172 without screens: cross-collector correlation and suspect-or-rule-out in Go, exposed on CLI/MCP/Code Mode (chart picker part parked, prototype) | BL-1178 (Must) | `internal/correlate`, `internal/mcp`, `internal/clicore/cmdtree` | fixture with a Redis stall and SQL wait at the same minute names both; ruled-out case | L | after P2 (store boundary); conflicts with P5 on `blackbox_suspects.go` |
| P10 | Audit `--zone`, `--last 4h` with automatic reference, auto bucket | BL-1065 (Should, P9 phase) | `internal/clicore/cmdtree/audit*.go`, `internal/mcp/requests.go` and siblings | `--last 4h` equals the explicit window answer; zone output has the same instants | M | after P1; verify BL-1054 state first (it already adds `--zone` to breakdown) |
| P11 | Recorder self-recovery (corrupt settings do not stop the service) | BL-1104 (Must, backend) | recorder config load, `internal/blackbox/config*.go` | corrupt-file tests run on last good copy with a marker | M | independent |

Parallel set A (no shared files): P1, P5, P7, P8, P11 together. Then P2, P3 after P1; P4 after P1; P6 after P5; P9 after P2; P10 after P1.

Parked on the owner: H9 (typed range on the charts, needs prototype), H10 (qtext, needs security review), BL-798 (IIS, DEFERRED), writes GAP-26/43/44 (audit line and Opus review each), Windows event back-fill (new collector).

## 5. Counts (BACKLOG.md, `docs/BACKLOG.md` on develop)

Counted with a script over lines `- [ ] **BL-...** [tags]` where the first bracket contains the word Must or Should (Must and Should never co-occur):

| | Open `[ ]` | Done `[x]` |
|---|---|---|
| Must | 113 | 6 |
| Should | 113 | 3 |

Of the open Must, 86 contain words such as built, merged, awaiting or not ticked: the code is mostly there and the box waits for the live check or the reach rule (owner rule 2026-12-02). Only 27 open Must and 27 open Should have no such word and are candidates for a real build; each needs the check in packet rules. 135 open lines carry no Must/Should/Could tag; there are 805 open lines in all. The count is a text count, not a status oracle.
