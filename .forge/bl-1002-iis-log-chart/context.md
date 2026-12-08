# BL-1002: IIS request log chart group in the Blackbox charts (R1d)

Groomed 8 Dec 2026 on branch `claude/rc-agent-grooming` (develop e17e9178). Read-only on product code. Research: `docs/research/rc-agent-grooming/research/A-iis-log-and-queue-primary.md` (primary sources, supersedes the hub note).

## Goal

**Problem.** The recorder already reads the IIS request logs of every site into numbers (group `iisLog`), but nobody can see them. The Blackbox charts show unnamed raw lines at the bottom of the picker, most of what was recorded is not in the answer at all, and a site with no line gives no reason. The owner needs to see, per website, how many requests there were, how many failed, how many were slow, and why a line is missing, then check the same numbers through the CLI (command line), MCP (the tool AI agents call) and Code mode (the scripting door).

**Outcome.**
1. In Open charts, a group "IIS request logs" with one card per website: how many requests succeeded (2xx), were redirected (3xx), failed because of the visitor (4xx) or because of the server (5xx); the exact 500, 502, 503 and 504 counts; how many were slow (over 1, 5 and 30 seconds); and how long the slowest few percent took (p95 means 95 of 100 requests were faster; p50, p95, p99 and the maximum of the `time-taken` column). Plain names, with website names as Windows Performance Monitor (Perfmon) shows them.
2. A site, or a stretch of time, with no line says why in plain words (reset, rollover, no time-taken column, layout not confirmed, behind, unreadable, log format not read). A gap is a gap, never a zero.
3. The same group has an entry in the lane picker (Investigation timeline) and in the check picker (What to record).
4. CLI `unravis blackbox series --group iisLog`, MCP `blackbox_get_series` (group `iisLog`) and Code mode `unravis.blackbox_get_series` return every key the chart draws, flags included, proven by tests that share one key list.
5. A read on a real IIS host (BG-SRV-UK-01) confirms the numbers against the IIS log file.

**Done when** (all on the real data path): the card shows live UK-01 numbers; **Your task:** open one IIS log file on UK-01 for one chosen minute, count the requests, and tell me the number. I compare it with the card; they must differ by at most 1 request; the three doors return the same keys; the prototype was approved (BL-1011) and the build-fidelity gate passed; the PR has its `## Parity` section; BL-1002 is ticked in `docs/BACKLOG.md` only after the live read.

**Not in scope.** HTTPERR rows (rejections before the app, separate requirement, not built); per-URL or per-API-route timing (the recorder stores no URL, by privacy test); a new collector or agent (deferred items stay deferred); NCSA, IIS-format, hourly, weekly or size-based log formats (the reader reads daily W3C only); central logging; remote writes of any kind; the other BL-1003 queue chart (own item).

## What is already true (evidence)

| Fact | Locator |
|---|---|
| Group `iisLog`, collector `web.iislog`, light, 15 s cadence, numbers only, on unless switched off | `internal/blackbox/catalogue.go:67`, `:141-146`; `internal/blackbox/iislog.go:56` |
| Recorded per site: requests; 2xx, 3xx, 4xx, 5xx; exact 500, 502, 503, 504; timed count; over 1, 5, 30 s; p50, p95, p99, max ms; skipped lines; behind bytes; flags `reset`, `rollover`, `noTimeTaken`, `layoutUnverified`, `behind`, `unreadable` | `internal/blackbox/iislog.go:83-135` (types `IISLogGroup`, `IISLogSite`, `IISLogCounts`, `IISLogTimes`; `sample.go:65` only holds the pointer); flags `internal/blackbox/iislog.go:74-79` |
| Group level: `coverSec`, `omitted` (sites over the limit of 32), `readCapped` | `internal/blackbox/iislog.go:83-91`; limit `iislog.go:60` |
| Reads daily W3C only; hourly, weekly, size-based, NCSA, IIS-format and logging-off sites are counted in `off` and `other` and then dropped (`iislog.go:173-183`), so in a mixed host they vanish with no trace; when no site is readable the group is "not applicable" and its reason (`IISLogDiscovery.Why`) goes once per run to the recorder diagnostics line `group ... not-applicable ... why` (`internal/blackbox/host.go:157-160`, `groups.go:313-322`), never into the recording or the series |
| Counts are per sample window, percentiles are the upper edge of a duration bucket, a row that counted nothing adds no point | `internal/server/blackbox_series_iislog.go:12-18` |
| **The series answer charts only 11 of the recorded numbers per site**, plus `coverSec` and `omitted`: requests, status5xx, p95Ms, maxMs, over1s, over5s, status4xx, over30s, p99Ms, skipped, behindBytes | `internal/server/blackbox_series_iislog.go:55-83` |
| **Not in the answer:** 2xx, 3xx, exact 500/502/503/504, p50, timed count, every flag, `readCapped`. The file says so itself | `internal/server/blackbox_series_iislog.go:53-54` |
| Key cap of the group is 400 lines; 32 sites at the current 11 keys is 352, at 11 plus the missing 8 plus up to 6 flags it is 800 | `internal/server/blackbox_series_iislog.go:23`; arithmetic mine |
| Web has no title or plain names for the group; `GROUP_TITLES` lacks `iisLog`, so the picker lists it last under the raw word `iisLog`, and fields such as `requests`, `status5xx`, `p95Ms` have no entry in `FIELD_NAMES` | `web/src/lib/blackboxSeries.ts:158-164`, `:171-215`, `:395-409` |
| The MCP tool and CLI cut the answer to at most 40 lines and at most 4 groups; the CLI runs the same tool code | `internal/mcp/blackbox.go:32-34`, `:626-640`; `internal/clisrv/handler_test.go:99-110` ("run the MCP tools"); `internal/clicore/cmdtree/blackbox_reads.go:53-69` |
| MCP and CLI help describe iisLog as "requests, 4xx and 5xx counts, requests slower than 1, 5 and 30 seconds, 95th and 99th percentile and slowest time taken..." | `internal/mcp/blackbox.go:784`; `internal/clicore/cmdtree/blackbox_reads.go:56` |
| Code mode name `unravis.blackbox_get_series` (declared as `blackbox_get_series(input: BlackboxGetSeriesInput)`) | `internal/codemode/bindings/testdata/unravis.d.ts:3615` |
| Existing tests of the group: key, label, unit and order; no crowd-out; adversarial rows | `internal/server/blackbox_series_iislog_test.go:19,113,158` |
| No test runs the real series code through the MCP tool; the MCP tests use a fake server (`bbFake`). The MCP package can import the real server (existing tests do) | `internal/mcp/blackbox_test.go:51-56`; `internal/mcp/bridge_test.go:5,465` |
| Check picker: the Recorder area has no iisLog row, only an always-on "Web server (IIS)" row listing four figures; facts and paths are the rows that map to collectors | `internal/blackbox/items/catalog.json` (id `web` at line 966); `internal/blackbox/items/recorder_map.go:4` |
| The check picker is read by CLI `unravis blackbox items`, MCP `blackbox_list_items`, and set by `blackbox_set_record` / CLI `blackbox record set` | `internal/clicore/cmdtree/blackbox_record_reads.go:29,54`; `internal/mcp/blackbox_record.go:464-468` |
| Lane picker (Investigation timeline) reads the case store, not `/series`: lanes are importer counters with selectors `kind=counter;source=blackbox-source;...`. The importer reads `http` but not `iisLog` (BL-798 says "the timeline importer does not read it yet") | `web/src/lib/tracing/bbLanes.ts:58-62,71-75`; `internal/importer/bbsource/groups.go:165-192`; `internal/importer/bbsource/bbsource.go:55-61` |
| Demo Blackbox `web-a` carries no iisLog and no http rows (only host, disk/cpu, tcp, procs, dumps, events, optional SQL) | `internal/server/blackbox_demo.go:145-200`, `:817-821` |
| Charts UI: one strip per unit, group titles in `GROUP_TITLES`, "not read" notes from group cover counts (`read`, `missing`, `slow`, `busy`, `partial`), quick questions by field name | `web/src/components/BlackboxCharts.svelte:190,295,565-568`; `web/src/lib/blackboxSeries.ts:425-438`; `web/src/lib/blackboxCompare.ts:117-141` |
| Charts spec exists and reads the demo recording `web-a` | `tools/e2e/specs/bb-charts.spec.ts` (titles at lines 19, 40, 62, 76, 177) |
| Footprint doc, budget and measured numbers | `docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md` (44,000 B and 290 allocs budget, measured 21,958 B and 140 allocs, per `BACKLOG.md` BL-798) |

## What is unavailable

- **No real iisLog data anywhere.** This PC has no `C:\inetpub\logs` (checked 8 Dec). `docs/blackbox/LIVE-CHECK-UK01-2026-12-02.md` and `LIVE-CHECK-2026-12-06.md` have no iisLog line (grep). BL-798 says "NOT verified on a real IIS host". Whether the recorder on BG-SRV-UK-01 is a build that has the group, and whether IIS logs are daily W3C there, is UNVERIFIED (grep for `iisLog` in the two live-check docs returned nothing).
- The status table `RC-AGENT-STATUS-2026-12-08.md` is not on this PC.
- Perfmon's own first screen and any tool that charts percentiles from IIS logs (research note section 5).
- Whether `unravis` can read UK-01's recordings for `--group iisLog` today depends on the saved Blackbox entry and the recorder build there (UNVERIFIED; the read is the first step of the live packet).

## Impact coverage

| Area | Notes |
|---|---|
| Actors | Investigator (first-time reader, in the app); RC Agent and other tools (CLI, MCP, Code mode); the owner (live proof on UK-01) |
| States | Empty (no IIS, no sites, group off), loading, error (recording unreadable), one site, many sites (up to 32), long site names, no durations (`noTimeTaken`, `layoutUnverified`), reset, rollover, behind, unreadable, left out (log format), group cut at the line cap, keyboard only, 390 px wide |
| Permissions | Series route is the existing owner read. The recorder account must read the log folders (`Needs` text, `catalogue.go:67`); a refused folder shows as `unreadable`. No new permission; no remote write in any packet |
| Integrations | Series route, MCP tool, CLI, Code mode, case-store importer (lane picker), items catalog (check picker), demo recording, e2e |
| Regressions | Raising the group's line cap and adding keys must not push other groups' lines out of the answer, must not break the binary M4 route's size limit (`maxResponseBytes` 16 MiB, `server.go:35`) and must not change the order of the existing 11 keys (the MCP cut keeps the first lines) |
| Privacy | Numbers only, no URL, query, address, user, referer, agent or cookie (privacy test exists, BL-800). Site names come from `applicationHost.config`. They are not customer content, but prototype snapshots from UK-01 keep site ids only (rule: no customer data in the repo) |
| Footprint | Reading side only for W0 packets: no recorder CPU, memory or disk change. The one optional recorder change (P-14, decision D-1) adds a few bytes per sample and states its budget |

## Open human decisions

See `decisions.md`: D-1 where the "why is there no line" reasons come from (Choice), D-2 the check-picker row (Choice), D-3 real data for the prototype and the proof on UK-01 (Choice, you may need to type one update message), D-4 counts per reading or per minute (Confirm), D-5 whether the chart says exactly when the reading was switched off, which it cannot today (Confirm). Layout choices wait for the prototype.
