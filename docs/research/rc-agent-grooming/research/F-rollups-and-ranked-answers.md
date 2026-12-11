# Research F-rollups-and-ranked-answers (hub battle 27)

> Source: Runner Hub research battle 27, 8 Dec 2026. Two Claude researchers and a Claude judge, hub web evidence (search snippets, not full pages). Hub confidence: **low**. Complete: false; grounded: false. Cost about $0.1801 (estimated). Treat every claim as a lead to check against the primary page; anything marked [unverified] stays unverified. Hub output is never trusted without checking (owner rule 2026-11-19).

## Question

How do comparable tools do (1) per-minute roll-ups for long-window charts (Prometheus recording rules and downsampling in Thanos/Mimir, Datadog rollups and the 'rollup' function, Grafana min interval and max data points, RRDtool consolidation, Windows Performance Monitor log files, Azure Monitor aggregation), and how they tell the reader a chart is a summary and that the exact data is one zoom away; (2) a 'still running' answer with a handle to read later instead of making the caller wait (HTTP 202 Accepted with a status URL, long-running operations in Azure and Google APIs, MCP tasks); and (3) ranked answers that list the biggest deviations first, what changed first and by how much (Datadog Watchdog and Root Cause Analysis, Dynatrace Davis, Azure Monitor smart detection, Grafana Sift, New Relic applied intelligence)? What do the docs say about accuracy limits and about avoiding blame on the wrong cause? Primary sources only (vendor docs, product docs, specs, source code); cite each claim with a URL; mark anything you cannot verify as [unverified]; give product versions and dates. Today is 2026-12-08. Context: a Windows server flight recorder called Unravis draws Perfmon-style charts (Blackbox charts) for an investigator who is a first-time reader; answer for how comparable tools do it so we can copy what works and avoid what confuses. For each tool say: what is shown, which chart type, what the first screen says in plain words, how gaps and 'no data' are shown, and one thing that confuses new users.

## Judge synthesis

# Final merged research document: roll-ups, "still running" handles and ranked deviations

**Status.** Only one vendor-doc source supports any claim here ([3], the Datadog rollup page, and only its snippet). The other four sources are secondary or competitor blogs ([1], [2], [4], [5]). Nobody fetched primary pages: no product versions, release dates, first-screen wording, gap behaviour, accuracy limits or blame statements are verified. Every such item is marked [unverified] and the document lists the primary page to check.

Provenance tags: **S1** = researcher 1 (trimmed, not visible to me), **S2** = validated version (archer2). Only S2 was visible, so every item below comes from S2 unless noted. I could not check S1's text.

## Resolutions between stages
- **Thanos tiers (S2 §1).** I sided with S2's correction. Only "raw data older than 40 hours goes to 5-minute resolution" is supported [1]. The 1-hour tier is [unverified].
- **Grafana (S2 §1).** I sided with S2. [4] supports only min step and `$rate_interval`. The max-data-points interaction is [unverified].
- **Consolidation changes the visible peak (S2 §1).** This is an inference from [5] (downsampling discards points) plus selectable aggregators [2][3]. It is not stated by the sources. I kept it as labelled inference.
- **Perfmon footer.** The claim that Unravis copies it is an assumption. I dropped it.

## 1. Per-minute roll-ups for long-window charts (S2 §1)

### Sourced facts
| Tool | Claim | Source |
|---|---|---|
| Thanos | Compactor downsamples raw data older than 40 h to 5-minute resolution. Later tiers are cut off in the snippet. | [1] (secondary) |
| Downsampling generally | It reduces resolution by discarding data points. | [5] (competitor blog) |
| RRDtool | Fixed-size round-robin archives. Old samples are consolidated with AVERAGE, MIN, MAX or LAST. Dated to Tobias Oetiker, 1999. | [2] (secondary) |
| Datadog | `.rollup()` sets the time aggregation (avg, min, max, count or sum) and optionally something more (truncated, probably the interval). | [3] (vendor doc) |
| Grafana (Prometheus editor) | Exposes minimum step and supports `$rate_interval`. | [4] (secondary) |

**Inference:** the aggregator you pick (average or max) changes how a spike looks, so a chart must say which one it used.

### Background, all [unverified]
- Prometheus recording rules precompute an expression and store it as a new series, named `level:metric:operation`. Check the Prometheus "Defining recording rules" page.
- Thanos downsampled blocks keep count, sum, min, max and counter aggregates. The docs warn that downsampling is not a substitute for raw data. The 1-hour tier is believed to apply at about 10 days. Check the Thanos compactor docs.
- Mimir is believed to have no native downsampling and to rely on recording rules. Check the Mimir docs.
- Grafana `$__interval` derives from panel width and time range. The Query options UI shows Min interval and Max data points. Check the Grafana Query options docs.
- Datadog auto-rolls up points by time window and shows the interval on hover. Check the Datadog graphing docs.
- Perfmon logs hold raw samples. The Graph view footer shows Last, Average, Minimum, Maximum and Duration. Check the Microsoft Perfmon docs.
- Azure Monitor Metrics Explorer has a time-granularity selector and Avg, Min, Max, Sum and Count aggregations. Check the Azure Monitor Metrics Explorer docs.

### Per-tool answers (all [unverified])
| Tool | Shown / chart type | First screen | Gaps | One confusion | Check |
|---|---|---|---|---|---|
| Prometheus + recording rules | Line graph | No summary UI. The series name carries the meaning. | Line breaks where samples are missing. | Recorded series looks like the raw one but has a different name and interval. | Recording-rules docs |
| Thanos / Mimir | Line graph, with a downsampling option in Thanos Query | Little or none | Gaps where blocks are missing | A zoom can change resolution, so a 5-minute peak may vanish at a coarser tier (follows from [5]; UI behaviour unverified) | Thanos Query and compactor docs, Mimir docs |
| Datadog | Line, area or bar graph, with the rollup interval on hover | Not stated; `.rollup()` is documented [3] | Blank or interpolated, depending on settings | Avg and max rollups give different peaks | Datadog rollup and graphing docs |
| Grafana | Time series panel | Query inspector and options show interval and point count | "Connect null values" setting | Min interval, max data points and `$__interval` can all set the step, and it is unclear which one won | Grafana query-options and time-series docs |
| RRDtool | Line or area graph from an archive | Graph picks the best-fit archive | Unknown values (`U`) leave blank space | The graph does not say which consolidation function was used | `rrdcreate` and `rrdgraph` man pages |
| Perfmon logs | Line chart plus a stat footer | Footer: Last, Average, Min, Max, Duration | Gaps when collection stopped | A long log is thinned, so the footer Max may not match a visible peak | Microsoft Perfmon docs |
| Azure Monitor | Metrics Explorer line, area, bar or scatter | Granularity shown in a selector | Gaps in the line | Avg over a coarse grain hides short spikes | Azure Monitor Metrics Explorer docs |

**How tools say "this is a summary":** the mechanisms are verified (discarded points [5], chosen consolidation [2], chosen aggregator [3]). How each tool tells the reader is [unverified].

## 2. "Still running" with a handle (S2 §2)
No source supports any of this. All items are [unverified].
- **HTTP 202 Accepted:** accepted, not completed. It normally carries a `Location` or status URL, and `Retry-After` is optional. Check RFC 9110 §15.3.3.
- **Azure long-running operations:** 202 plus an `Operation-Location` or `Azure-AsyncOperation` header. The status document has a `status` field. Check the ARM async-operation docs and the Azure REST API guidelines.
- **Google long-running operations:** `google.longrunning.Operation` has `name`, `done`, `metadata`, and `error` or `response`. Callers poll `operations.get`. Check AIP-151.
- **MCP tasks:** recalled as experimental task-augmented requests added in a late-2025 spec revision, with `tasks/get` and `tasks/result`. Statuses are recalled as working, input_required, completed, failed and cancelled. The revision and exact values are uncertain. Check the current MCP spec.
- **Common pattern [unverified]:** a stable handle, a small closed set of statuses, and a separate fetch for the result.
- **Confusion to avoid [unverified]:** "accepted" read as "done".
- **Unravis wording (design judgement):** "Still working. 40% of the log read. Come back with this link." Show a percentage only if real progress is computable. Otherwise show "still working" and the elapsed time.

## 3. Ranked deviations (S2 §3)
No source covers Datadog Watchdog and Root Cause Analysis, Dynatrace Davis, Azure Monitor smart detection, Grafana Sift or New Relic applied intelligence. All of the following is [unverified]:
- These products learn baselines and flag departures.
- Which of them rank by deviation size or by onset time is unconfirmed, and so is each product's definition of "deviation".
- There are no verified quotes on accuracy limits or on avoiding blame on the wrong cause. Vendors commonly call such output suggestions or correlations. Quote each vendor's own wording from its own docs before copying it.

**Design principle (recommendation, not a finding):**
- Show "changed most" and "changed first" as two separate orderings.
- State the unit and the baseline window.
- Say "correlation, not cause" in plain words.

## 4. Recommendations for Unravis Blackbox charts (S2 §4)
The basis is [5], [2] and [3] only. The rest is design judgement.
1. Say the chart is a summary, for example "Each point is the average of one minute. Click to see every sample."
2. Show Max next to Average (inference).
3. Draw "no data collected", "collector off" and "value is zero" differently. No tool's practice is verified.
4. Make "zoom to exact data" a literal control.
5. Return a handle for long reads: status, progress and a link.
6. Rank by size with the unit, for example "Disk queue length 14× its normal level, starting 02:10."
7. Never name a cause. Say "changed first", not "caused by".

## 5. Next steps
- Fetch the primary pages in the "Check" column, plus RFC 9110, the Azure LRO docs, AIP-151, the MCP spec, and the docs for the five AI-ops products.
- Record the product version and page date for each.
- Capture first-screen screenshots, because plain-words claims cannot be verified from text alone.

## Sources
- [1] https://copilotinterview.com/blog/design-a-metrics-monitoring-system (secondary)
- [2] https://appcoding.com/a-telemetry-database-that-forgets-on-purpose-keeps-rollups-and-anomalies-instead-of-raw-rows/ (secondary)
- [3] https://docs.datadoghq.com/dashboards/functions/rollup/ (vendor doc)
- [4] https://oneuptime.com/blog/post/2026-09-23-roll-up-long-range-metrics-grafana-query-performance/view (secondary)
- [5] https://www.kloudfuse.com/blog/multi-resolution-rollups-10x-faster-dashboards (competitor blog)

## Sources the hub cited

- {"n":1,"title":"Design a Metrics Monitoring and Alerting System (2026)","url":"https://copilotinterview.com/blog/design-a-metrics-monitoring-system","snippet":"…retention flag is set, and the <strong>Thanos compactor downsamples raw data older than 40 hours to 5-minute resolution</strong>, then 5-minute data…"}
- {"n":2,"title":"A Telemetry Database That Forgets on Purpose Keeps Rollups and Anomalies Instead of Raw Rows | App Coding","url":"https://appcoding.com/a-telemetry-database-that-forgets-on-purpose-keeps-rollups-and-anomalies-instead-of-raw-rows/","snippet":"RRDtool (Tobias Oetiker, 1999) keeps fixed-size round-robin archives and <strong>consolidates old samples with AVERAGE, MIN, MAX or LAST</strong>."}
- {"n":3,"title":"Rollup","url":"https://docs.datadoghq.com/dashboards/functions/rollup/","snippet":"<strong>A custom .rollup() function can be used to specify the type of time aggregation applied (avg, min, max, count, or sum)</strong> and optionally the…"}
- {"n":4,"title":"How to Roll Up Long-Range Metrics Without Making Grafana Queries Slow","url":"https://oneuptime.com/blog/post/2026-09-23-roll-up-long-range-metrics-grafana-query-performance/view","snippet":"Grafana&#x27;s Prometheus editor exposes range-query controls such as <strong>minimum step and supports $rate_interval</strong>."}
- {"n":5,"title":"How We Built Multi-Resolution Rollups to Make Dashboard Queries 10x Faster","url":"https://www.kloudfuse.com/blog/multi-resolution-rollups-10x-faster-dashboards","snippet":"<strong>Downsampling, the approach used by Thanos and some Prometheus long-term storage backends</strong>, reduces resolution by discarding data points."}
- {"n":6,"title":"Same Runs, Different Winner: Step-Limit Leaderboards Can Pick the Wrong Coding Agent","url":"https://arxiv.org/pdf/2612.06816","snippet":"Replay versus live snapshots. | <strong>Rollouts that ended before</strong> a · The early-progress analysis restricts to the 860 rollouts not resolved by step 10."}
- {"n":7,"title":"1Introduction","url":"https://arxiv.org/html/2609.03611v1","snippet":"Failure origin describes how the negative outcome arose; <strong>rollout generation describes how the robot motion was produced</strong>."}
- {"n":8,"title":"1Argus runtime and breadth evidence. The central diagram shows Manager authority over tasks, research verticals, and Stage transitions; Planner, Engineer, and R","url":"https://arxiv.org/html/2608.05144","snippet":"The central diagram shows Manager authority over tasks, <strong>research</strong> verticals, and Stage transitions; Planner, Engineer, and Reviewer operate over a shared workspace whose knowledge, event…"}
- {"n":9,"title":"What questions can your data answer? Evidence-Grounded Question-Answer Datasets from Process Records","url":"https://arxiv.org/pdf/2612.10029","snippet":"Table 1: Comparison with existing <strong>tools</strong>. Labels by: people (P), a model (M), code (C). Series and logs: <strong>handles</strong> time series and event logs, not only text."}
- {"n":10,"title":"Agentic process evidence | Read Paper on Bytez","url":"https://bytez.com/docs/arxiv/2610.40071/paper","snippet":"What teams deploy today tries to make the agent comply while the session is <strong>still running</strong>. A rule file or a system prompt states the policy."}
- {"n":11,"title":"Authoritative Website Citations for Health Blogs | Momentic","url":"https://momenticmarketing.com/blog/authoritative-citations","snippet":"Ideally use a research study that’s highly relevant to your topic and relatively recent."}
- {"n":12,"title":"The Complete Guide to All Blogger Page Types (2019) | MY STADY","url":"https://mystady.com/blog/complete-guide-blogger-page-types-2019","snippet":"This is the actual globally available layout data tag. The <strong>pageType</strong> tag returns a value of item, static_page, archive, index, or…"}
- {"n":13,"title":"Snippets and Speculations","url":"http://thepenofawdur.blogspot.com/","snippet":"A bit of this and a bit of that · We visited Ithaca for a weekend last fall for a physics workshop at Cornell."}
- {"n":14,"title":"A Complete List of Google's Featured Snippets Types","url":"https://www.searchenginejournal.com/featured-snippets-types/219907/","snippet":"FAQ pages are perfect for answering multiple short questions at once, while dedicated <strong>blog pages</strong> are better for more complicated questions."}
- {"n":15,"title":"How Google’s featured snippets work - Google Search Help","url":"https://support.google.com/websearch/answer/9351707?hl=en","snippet":"This box shows a little piece of a website that helps answer your question. <strong>It is called a &quot;featured snippet</strong>.&quot;"}
