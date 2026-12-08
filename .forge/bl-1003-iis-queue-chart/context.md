# BL-1003: IIS request queue per app pool chart group (R1e)

Groomed 8 Dec 2026 on branch `claude/rc-agent-grooming` (develop e17e9178). Read-only on product code. Research: `docs/research/rc-agent-grooming/research/A-iis-log-and-queue-primary.md`. Sister item: BL-1002 (`.forge/bl-1002-iis-log-chart/`); shared files and order are in its `plan.md`.

Words used here: **PDH** is the Windows performance counter interface the recorder reads (the same numbers Perfmon, the built-in Windows counter viewer, shows). **The doors** are the three ways to read the same numbers: the `unravis` command line (CLI), the MCP tool for AI tools, and Code mode. **UK-01** is BG-SRV-UK-01, the Live web server used for proof. **Recorder** is the small program on a server that writes the Blackbox recording. **Remote write** is a change made on a Live server; it needs the owner's own typed message in chat.

## Goal

**Problem.** The recorder already reads HTTP.sys's request queue for every app pool (HTTP.sys is the part of Windows that takes web requests in before IIS runs a website; an app pool is one group of websites that IIS runs together). It records current size, oldest waiting age, rejected and arrival rate for each pool, but a reader of Open charts finds raw lines under the title "HTTP.sys request queues", mixed with machine-wide numbers, with the pool name only in a small suffix, and a note about Integrated mode that the item text attaches to the wrong counter. Nobody has ever checked the counter names, units or values on a real host.

**Outcome.**
1. A chart group with two cards (D-1 A) in Open charts. The first card is named "Waiting requests per pool": one line per app pool, the pool as the line's name, with plain captions: "0 means nothing was waiting" and what oldest waiting and turned away mean. The second card holds the machine-wide numbers (see 2).
2. Machine-wide numbers that are not per pool (requests waiting inside ASP.NET, requests held by bandwidth limits) are not mislabelled as a pool queue. The Integrated-mode note stays on the ASP.NET application queue line, where Microsoft says it is true (research claim 2).
3. The pool lines carry plain labels, the right units and a stable order in the series answer itself (same code for the screen, the CLI, MCP and Code mode), not only on the page.
4. A lane picker entry for the queue per pool in the Investigation timeline.
5. A live read on a real host (BG-SRV-UK-01) proves the counter names, the instance names, the units and the empty-queue behaviour.

**Done when** (real data path): the card shows live UK-01 pool names and numbers; **Your task:** on UK-01, open Windows Performance Monitor (Perfmon, the built-in Windows counter viewer), find `HTTP Service Request Queues`, and tell me the numbers for one pool for one chosen minute (or run the one-line command I give you and paste what it prints). I compare them with the card and they must match; the CLI, MCP and Code mode return the same labelled lines; the prototype was approved (BL-1011) and the fidelity gate passed; the PR has its `## Parity` section; BL-1003 is ticked in `docs/BACKLOG.md` only after the live read.

**Not in scope.** HTTPERR rejections by reason (separate requirement, not built); thresholds or any "healthy" verdict (no source gives one); changing the queue sampler or its cadence; ASP.NET `Requests Queued` (machine wide, own group `aspnet`); a new collector or agent; remote writes.

## Evidence

| Fact | Locator |
|---|---|
| Sampler reads `\HTTP Service Request Queues(*)\CurrentQueueSize`, `MaxQueueItemAge`, `RejectedRequests`, `ArrivalRate` with a wildcard per counter plus three machine totals; the first two are gauges, the last two are read as PDH rates | `internal/blackbox/http.go:30-55` |
| Sample shape: `HTTPGroup{Queues[]{Pool, CurrentQueueSize, MaxQueueItemAge, RejectedRequests, ArrivalRate}, ApplicationQueueRequests, BlockedAsyncIORequests, BlockedAsyncIORequestsPerSec}` | `internal/blackbox/groups_types.go:5-18` |
| The pool is the raw instance name; `)\` ends it, so names with parentheses work (W4-05); dots are legal in keys (`http.api.example.com.currentQueueSize` splits by the last dot) | `internal/blackbox/http.go:130-146` |
| A missing counter stays absent, never 0; an empty wildcard no longer loses the fixed totals | `internal/blackbox/http.go` (`missing stays nil`), `docs/blackbox/IIS-QUEUE-COUNTERS-FOOTPRINT.md` |
| Series keys come from a generic walk: `http.<pool>.currentQueueSize` etc. The only labels are three machine totals; **every per-pool line has its key as its label** (`label = k`) | `internal/server/blackbox_series.go:35-39`, `:626-631` |
| Order: keys sorted alphabetically with the three totals first, so per-pool lines are pool-major (`arrivalRate, currentQueueSize, maxQueueItemAge, rejectedRequests` per pool); with the 40-line cap of the doors about 9 pools fit | `internal/server/blackbox_series.go:610-625`; `internal/mcp/blackbox.go:34` |
| Server unit guess: `maxQueueItemAge` is `ms`; `arrivalRate` and `rejectedRequests` are `count` (no `perSec`) | `internal/server/blackbox_series.go:369-379`; test `blackbox_series_test.go:245` |
| Web names: group title "HTTP.sys request queues"; fields "Requests waiting in queue (CurrentQueueSize)", "Oldest waiting request (MaxQueueItemAge)", "Requests turned away (RejectedRequests)", "Requests arriving (ArrivalRate)" | `web/src/lib/blackboxSeries.ts:160,174-175`; meanings `web/src/lib/blackboxCompare.ts:51-54` |
| The ASP.NET application-queue label already says "0 is normal in Integrated pipeline mode" (server and web) | `internal/server/blackbox_series.go:36`; `web/src/lib/blackboxSeries.ts:176`; test `blackbox_series_test.go:51` |
| Quick question "Are web requests waiting?" picks lines by field name, at most 6, so on a many-pool host it fills with one field of the first pools | `web/src/lib/blackboxCompare.ts:126`, `:131-141` |
| Lane picker: `hq` "Web requests queued ... Shows the busiest queue" and `rej` "Running total of requests refused ... highest total" read the case store with no instance filter; the importer emits one event per pool (instance = pool) | `web/src/lib/tracing/bbLanes.ts:71-72`; `web/src/lib/copy/bbLanesCopy.ts:122-123`; `internal/importer/bbsource/groups.go:165-192` |
| Door text for `http`: "HTTP.sys queues, total ASP.NET application queue depth and IIS requests blocked by bandwidth limits" | `internal/mcp/blackbox.go:784` |
| Existing tests: `TestIISQueueCounterSeries`, units, cap behaviour with per-pool rows | `internal/server/blackbox_series_test.go:16,245`; `docs/blackbox/IIS-QUEUE-COUNTERS-FOOTPRINT.md` (Tests section) |
| Demo Blackbox carries no http rows | `internal/server/blackbox_demo.go:145-200` (BL-1002 P-02 adds them) |

## What the research changed (primary sources, 8 Dec 2026)

1. **"0 is normal in Integrated mode" is true of `ASP.NET Applications\Requests in Application Queue` only** (Microsoft Learn, breaking change 24, 2020-05-09). HTTP.sys `CurrentQueueSize` queues in both pipeline modes. The item text and the lane copy should not put the note on the pool queue.
2. **`MaxQueueItemAge` is in seconds and is not reported while the queue is empty** (windows_exporter source and doc, Netdata). Unravis labels it `ms`. If the PDH value is seconds, every chart of it is mislabelled by 1000. UNVERIFIED on a real host.
3. **Empty queue gives no age.** The raw value is `MaxInt64` on an empty queue (windows_exporter source comment). How Unravis's PDH path treats it is UNVERIFIED on a real host. What the code does: a gauge with a good PDH status and any finite value, negative included, is emitted as is; only NaN, Inf or a bad status is dropped (`internal/blackbox/engine.go:143-148`). So if PDH returns a large negative number with a good status for an empty queue, the chart would draw it.
4. **Instance names can carry `#n` for recycled instances and `---` placeholders** (windows_exporter code). Whether UK-01 shows such names is UNVERIFIED.
5. **`RejectedRequests` and `ArrivalRate`:** Unravis reads both as already-per-second (`KindPDHRate`); windows_exporter reads both raw as running totals; the lane copy says "running total". The repo disagrees with itself. UNVERIFIED which is right; the live read compares two readings.
6. A pool queue that reaches `queueLength` (1000 by default, `<add>` element docs, 2022-04-06) makes IIS answer 503, and HTTP.sys logs it as `QueueFull` in HTTPERR, not in the site log. Pool limits are not recorded by Unravis, so the card may say "1000 unless changed", not "your pool limit".

## What is unavailable

No real queue data (nothing read on a real IIS host: `IIS-QUEUE-COUNTERS-FOOTPRINT.md` "Not measured"); counter availability under the recorder account; instance names on UK-01; the units of the four counters through PDH; the remote read tool's grammar bans quotes, so a `typeperf` probe on UK-01 is probably not allowed through it (UNVERIFIED: `docs/ops/REMOTE-SALT.md` line 122-126 lists the allowed commands; `typeperf` is not named), so the probe is one line the owner runs himself or the packet uses the recorder's own recording.

## Impact coverage

| Area | Notes |
|---|---|
| Actors | Investigator in Open charts and the timeline; RC Agent via the three doors; the owner for the live read |
| States | No IIS or no pools; counters not readable; all pools at zero for the range; queue growing; rejected burst; oldest age absent while empty; a pool that appears or goes away (recycle); many pools (30); long, dotted or parenthesised pool names; `#n` names; keyboard; 390 px |
| Permissions | Recorder account must read the counters (`Needs` is empty for `web.http`); a refusal shows as a missing group in the cover note |
| Integrations | Series route, MCP, CLI, Code mode, case-store importer (lane), demo recording, e2e |
| Regressions | Reordering `http` lines changes which lines the MCP cut keeps; the three machine totals stay first (existing test); the old key names stay |
| Footprint | None: reading side only. The sampler's own budget stays 3,352 B and 21 allocs (`TestPerGroupFootprintBudget`) |

## Open human decisions

See `decisions.md`: D-1 name and structure, D-2 confirm where the Integrated note sits, D-3 how an empty queue's age looks, D-4 lanes per pool or the busiest only. While a decision's status is `open`, packets build the recommendation and say so in the PR.
