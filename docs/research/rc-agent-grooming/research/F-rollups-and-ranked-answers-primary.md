# F: roll-ups, "still running" handles and ranked answers, from primary pages

Written 8 Dec 2026 for BL-1009 and BL-1012. Every page below was fetched in full or read in the part named, on 8 Dec 2026. It replaces the hub note `F-rollups-and-ranked-answers.md` (confidence LOW, snippets only) wherever the two differ. `[verified]` means I read the sentence on the page. `[search-only]` means it came from a search summary and I did not read the page. `[unverified]` means I could not check it.

## 1. Corrections to the hub note

| Hub claim | Result | Evidence |
|---|---|---|
| Thanos 1 h tier "about 10 days" is unverified | Verified. Raw older than 40 h goes to 5 m; 5 m older than 10 days goes to 1 h | Thanos compact page |
| Datadog max points not given | Verified: "a series can have up to 1,500 points" (a Query Value widget aims for 150) | Datadog rollup page |
| Datadog shows the interval on hover | Not found on the rollup page. [unverified] | Datadog rollup page |
| Mimir has no native downsampling [unverified] | Verified: "Grafana Mimir does not support Thanos' downsampling feature", and mixing raw and downsampled blocks "may cause that incorrect results are returned" | Mimir migration page |
| MCP Tasks: experimental, `tasks/get` and `tasks/result`, late-2025 revision | Wrong in detail. Tasks is now an extension (`io.modelcontextprotocol/tasks`, repo `ext-tasks`). Methods on the page: `tasks/get`, `tasks/update`, `tasks/cancel`. Fields: `taskId`, `ttlMs`, `pollIntervalMs`. Statuses: working, input_required, completed, failed, cancelled. There is no `tasks/result` on the page | MCP Tasks page (draft) |
| Azure LRO: `Operation-Location` or `Azure-AsyncOperation` | Both exist, in two different guides. ARM uses `Azure-AsyncOperation` or `Location` plus `Retry-After`. The Azure REST API Guidelines use `operation-location` and statuses NotStarted, Running, Succeeded, Failed, Canceled | two Microsoft pages |
| Google Operation fields name, done, metadata, error or response | Only partly checked: AIP-151 page says metadata carries "progress, partial failures" on each `GetOperation` call and that `name` allows polling. It does not define `done` in the text I got. [unverified] for `done` | AIP-151 |
| Perfmon footer Last, Average, Minimum, Maximum, Duration | Not checked. [unverified]. The repo's own chart already has a Perfmon-style bar (`web/src/lib/blackboxSeries.ts:373`) | none |
| Grafana Sift ranks by deviation | Not stated on any Sift page I read. The pages say results are "interesting" when a rate rose against the period before, and give no ordering | Sift pages |

## 2. Roll-ups and "this is a summary, the exact data is one zoom away"

| Tool | What the page says | Copy or avoid for Unravis |
|---|---|---|
| Prometheus recording rules | The page is a naming guide: "level:metric:operations". It says "Do not take the average of a ratio or average of an average, as that is not statistically valid." [verified] | Copy: store sum and count, never an average of averages. Rates are computed before rolling up |
| Thanos compactor | Raw older than 40 h goes to 5 m, 5 m older than 10 days goes to 1 h. Chunks keep count, sum, min, max (and counter). "downsampling doesn't save you any space but instead, it adds 2 more blocks for each raw block". Raw is "the zoom in option": keep it as long as the coarser data if you may need full detail. Retention flags per resolution. [verified] | Copy: roll-up beside raw, raw stays the zoom-in level, count/sum/min/max stored. Copy: the roll-up costs disk, so it counts against `keep.maxGB`. Avoid: tiers by age that silently change what a peak looks like |
| Mimir | No Thanos-style downsampling; mixing downsampled and raw blocks can give wrong results. [verified, migration page] | Avoid: reading a roll-up and raw data together for the same minute |
| Datadog | `.rollup()` takes an aggregator (avg, sum, min, max, count) and an optional interval. "Datadog rolls up datapoints automatically, defaulting to the avg method." Default interval depends on the time frame, for example 20 s on a one-hour line graph and 1 m on a bar graph. Up to 1,500 points per series. [verified] | Copy: say which aggregator the chart used. Avoid: a default of avg alone, because it hides a short spike (Azure page below shows this) |
| Grafana | Max data points defaults to "the width (or number of pixels) of the graph". Min interval is a floor on the automatic interval. "As the user zooms out on a visualization, the interval grows." Query inspector shows the queries. [verified] | Copy: one point per pixel is what `width` already does (`internal/server/blackbox_series.go:452`). The page does not say how the user is told the data is coarser. [unverified] |
| RRDtool | Consolidation functions AVERAGE, MIN, MAX, LAST. The x-files factor says how much of an interval may be unknown while the consolidated value still counts as known. [verified] | Copy: keep the count of real samples per minute so a half-empty minute is visible, and the minimum share of samples a minute needs. Avoid: one function only |
| Azure Monitor metrics | Minimum granularity one minute. "The system preaggregates the data so that the requested charts can show quicker." Sum, Count, Min, Max are pre-aggregated. "Average is NOT preaggregated. It's recalculated using aggregated data" as Sum divided by Count. Higher granularity "smooth[s] out spikes"; "Min and Max indicate there are underlying anomalies while the Average and Sums lose that information". NULL is not zero and is not counted as a measurement. [verified] | Copy: store sum, count, min, max; derive the average. Copy: a missing value is absent, never zero. Copy: show Max next to Average |

How tools tell the reader "this is a summary": I found no page that does it in plain words. Azure explains it in an article, Grafana through the inspector, Datadog through the default tables. So the sentence "Each point is one minute: average, with the lowest and highest shown. Zoom in for every reading." is Unravis's own and needs a goldfish review [unverified as a pattern].

## 3. "Still running" answers

| Source | What it says [verified unless marked] | Use |
|---|---|---|
| RFC 9110 section 15.3.3 (June 2022) | 202 Accepted: "accepted for processing but the processing has not been completed". The body "ought to describe the request's current status" and point to or embed "a status monitor that can provide the user with an estimate of when the request will be fulfilled" | Copy: say "accepted, not done"; carry the current status and a way to ask again |
| Azure REST API Guidelines (vNext, history to 22 Oct 2026) | DO return 202 from an LRO start; DO include an `operation-location` header; status monitor with `status` of NotStarted, Running, Succeeded, Failed, Canceled; DO include `retry-after` while not complete; keep the status monitor at least 24 hours | Copy: a small closed set of statuses, a retry hint, a keep time stated in the answer |
| Azure Resource Manager async operations (updated 26 Mar 2026) | 201 or 202 does not by itself mean async; look at the headers; `Azure-AsyncOperation` first, else `Location`; status body can carry `percentComplete`, `startTime`, `error`; no `Retry-After` means the client picks its own retry | Copy: percent only when real. Avoid: judging by the status code alone |
| Google AIP-151 (2019) | metadata type gives "progress, partial failures, and similar information on each GetOperation call" | Copy: progress inside the status object |
| MCP Tasks (draft spec, extension) | A server "returns a durable handle instead of blocking". "Never return a task to a client that did not declare support." Opt-in by capability. `ttlMs`, `pollIntervalMs`, statuses as above. Cancellation is cooperative | Avoid for now: Unravis tools must work for clients that do not declare the extension. Use a status object inside the normal tool result, shaped like the Azure guideline, so it can move to MCP Tasks later |

The trigger: none of these pages says when to go async. The Azure pages leave it to the service. Unravis rule (`docs/blackbox/LOAD-NOT-DURATION.md`): never by elapsed time. Predict from the size of the read (file count times bytes from the manifest) before reading.

## 4. Ranked "what changed first" answers

| Product | What the page says [verified unless marked] | Use |
|---|---|---|
| Datadog Watchdog RCA | A root cause is "a state change that leads to application performance issues". Only four kinds are supported. "never classifies degraded application performance" as the root cause: latency is a symptom. The page gives no ranking rule, no accuracy figure and no limitations section | Copy: separate cause candidates from symptoms. Avoid: any claim of a cause |
| Dynatrace root cause analysis (updated 9 Nov 2026) | "time correlation alone is not sufficient". It "ranks all root cause contributors". Results are "the most probable root cause", problems opened more than 90 minutes stop merging new events, duplicates are accepted for speed | Copy: say outright that order in time is not proof. Avoid: Unravis has no topology, so it must not claim what Dynatrace claims with it |
| Azure smart detection (page updated 16 Jan 2026) | Failure anomalies: failure rate "outside the expected envelope". Performance anomalies: slowing "compared to the historical baseline". Migrating to alert rules. Search summary says some older modules are "No longer supported" [search-only] | Copy: always name the baseline |
| Grafana Sift | Error Pattern Logs: "If at least one pattern has a higher log rate during the investigation time range compared to before, it is considered interesting." Minimum count default 5. The analyses page gives no ordering and no caution text | Copy: a minimum count before a series can be ranked |
| New Relic applied intelligence | Not read. [unverified] | none |

Nothing I read gives an accuracy limit in numbers. The one plain statement on blame is Dynatrace's: time order alone is not enough. Unravis words: "changed first", "changed most", never "caused by".

## 5. Copy list

1. Store sum, count, min, max, first, last per minute. Derive the average (Azure, Prometheus).
2. Keep raw as the zoom-in level (Thanos). Count roll-up bytes against the disk cap.
3. A minute with no samples is absent. Keep the sample count so a thin minute is visible (RRDtool xff idea).
4. Say which aggregator a chart used; show min and max with the average (Datadog, Azure).
5. Handle: a status object with a closed status set, a retry hint and a keep time (Azure, RFC 9110). Percent only when real.
6. Ranked list: name the baseline, require a minimum number of samples, separate "changed first" from "changed most", never say cause.

## 6. Avoid list

1. Mixing roll-up and raw for the same minute (Mimir warning).
2. An average of averages (Prometheus).
3. A default average that hides a spike with no max beside it (Azure).
4. MCP Tasks as the only handle (needs client opt-in).
5. Judging "async" by the HTTP status code alone (ARM page).
6. A cause claim from time order (Dynatrace).
7. Timeouts as the trigger for the handle (project rule).

## 7. Pages read

| Page | URL | Read on |
|---|---|---|
| Prometheus recording rules | https://prometheus.io/docs/practices/rules/ | 2026-12-08 |
| Thanos compactor | https://thanos.io/tip/components/compact.md/ | 2026-12-08 |
| Datadog rollup | https://docs.datadoghq.com/dashboards/functions/rollup/ | 2026-12-08 |
| Grafana query options | https://grafana.com/docs/grafana/latest/panels-visualizations/query-transform-data/ | 2026-12-08 |
| RRDtool rrdcreate (dated 2019-02-04) | https://oss.oetiker.ch/rrdtool/doc/rrdcreate.en.html | 2026-12-08 |
| Mimir migration | https://grafana.com/docs/mimir/latest/set-up/migrate/migrate-from-thanos-or-prometheus/ | 2026-12-08 |
| Azure Monitor metrics aggregation (updated 2026-08-10) | https://learn.microsoft.com/en-us/azure/azure-monitor/essentials/metrics-aggregation-explained | 2026-12-08 |
| RFC 9110 | https://httpwg.org/specs/rfc9110.html (section 15.3.3) | 2026-12-08 |
| Azure REST API Guidelines | https://github.com/microsoft/api-guidelines/blob/vNext/azure/Guidelines.md | 2026-12-08 |
| Azure Resource Manager async operations (updated 2026-03-26) | https://learn.microsoft.com/en-us/azure/azure-resource-manager/management/async-operations | 2026-12-08 |
| Google AIP-151 (2019) | https://google.aip.dev/151 | 2026-12-08, partial |
| MCP Tasks (draft) | https://modelcontextprotocol.io/specification/draft/basic/utilities/tasks | 2026-12-08 |
| Datadog Watchdog RCA | https://docs.datadoghq.com/watchdog/rca/ | 2026-12-08 |
| Dynatrace RCA concepts (updated 2026-11-09) | https://docs.dynatrace.com/docs/dynatrace-intelligence/root-cause-analysis/concepts | 2026-12-08 |
| Azure smart detection (updated 2026-01-16) | https://learn.microsoft.com/en-us/azure/azure-monitor/alerts/proactive-diagnostics | 2026-12-08 |
| Grafana Sift analyses and error pattern logs | https://grafana.com/docs/grafana-cloud/ai-tools/machine-learning/sift/analyses/ | 2026-12-08 |

Two guessed URLs returned 404 (the Azure smart-detection performance-anomalies page and the Grafana Sift overview page); I used the pages above instead. The WebFetch tool summarises each page with a small model, so a quote is the model's quote of the page, not a byte copy; the rule list in section 5 relies only on statements that appear in two places or that the page makes plainly.
