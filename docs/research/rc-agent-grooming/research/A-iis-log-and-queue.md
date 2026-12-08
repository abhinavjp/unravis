# Research A-iis-log-and-queue (hub battle 22)

> Source: Runner Hub research battle 22, 8 Dec 2026. Two Claude researchers and a Claude judge, hub web evidence (search snippets, not full pages). Hub confidence: **low**. Complete: true; grounded: true. Cost about $0.2163 (estimated). Treat every claim as a lead to check against the primary page; anything marked [unverified] stays unverified. Hub output is never trusted without checking (owner rule 2026-11-19).

## Question

How do comparable tools chart IIS request logs and HTTP.sys / ASP.NET request queues? Cover Windows Performance Monitor, Datadog IIS integration, Grafana with windows_exporter and Loki, Azure Monitor / App Insights, New Relic, AppDynamics, PRTG, Site24x7, SolarWinds, and IIS log analyzers (Log Parser Studio, GoAccess, Seq). Specifically: requests per site, 2xx to 5xx classes, exact 500/502/503/504 counts, slow-request buckets from time-taken (over 1, 5, 30 seconds), p50/p95/p99/max latency from logs, and the queue per application pool (current queue size, max queue item age, rejected, arrival rate; 0 is normal in Integrated mode). Which counters are named in the docs and what thresholds do they recommend? Primary sources only (vendor docs, product docs, specs, source code); cite each claim with a URL; mark anything you cannot verify as [unverified]; give product versions and dates. Today is 2026-12-08. Context: a Windows server flight recorder called Unravis draws Perfmon-style charts (Blackbox charts) for an investigator who is a first-time reader; answer for how comparable tools do it so we can copy what works and avoid what confuses. For each tool say: what is shown, which chart type, what the first screen says in plain words, how gaps and 'no data' are shown, and one thing that confuses new users.

## Judge synthesis

# Final merged document: how comparable tools chart IIS request logs and HTTP.sys / ASP.NET request queues

**Date:** 2026-12-08

**Basis:** Only the last validated stage was available to me. Earlier stages were trimmed (about 24k characters). Every "Stage" tag below refers to that validated document and its section numbers, so I could not credit researcher 1 separately. I did not fetch any new sources, and I added no claims that lack a source. Where I add design judgement, I label it **[judgement]**.

## 0. Bottom line

- **Sourced evidence is thin.** It covers the HTTP.sys → queue → worker model, the default queue limit of 1000, the fact that analyzers group W3C lines by URL and status, and one Datadog latency chart (an average).
- **None of these is sourced:**
  - per-tool UI behaviour (first screen, chart type, gap handling, confusion points) for Perfmon, Datadog's dashboard, Grafana, Azure Monitor, New Relic, AppDynamics, PRTG, Site24x7, SolarWinds, GoAccess and Seq;
  - exact Perfmon counter names;
  - vendor thresholds;
  - "0 is normal in Integrated mode";
  - p50/p95/p99 charted from IIS logs by any tool;
  - product versions and release dates.
  All of these are **[unverified]**.
- **Do not copy any alert threshold.** The only sourced number is the queue limit default of 1000, and that is a limit, not a "warn at" value [9].
- **Recommendation:** use the design in section 4. It rests on the few sourced facts, plus labelled judgement.

## 1. What the evidence establishes

| Claim | Source | Stage / section |
|---|---|---|
| Requests reach HTTP.sys first and may queue before going to the right worker process. Datadog uses this model to explain its IIS metrics. | [7] | Validated §1 |
| HTTP.sys is the kernel-mode listener. It accepts connections and checks the request is well formed before routing it. HTTPERR rejections are a separate log topic. | [8] | Validated §1 |
| The ASP.NET/IIS queue limit is the app pool `queueLength` attribute, default 1000. | [9] | Validated §1 |
| Some commercial IIS tools advertise continuous HTTP.sys queue-length monitoring, with alerts before the queue hits its maximum. This is marketing text and does not name a tool, counter or threshold. | [1] | Validated §1, §2 |
| Log Parser Studio queries IIS logs with SQL-like commands. | [2] | Validated §1 |
| Datadog's IIS blog example is request time by method and URL, shown as an average (GET to `/create` averaged 2,109 ms). | [4] | Validated §1 |
| IIS log analyzers read W3C logs, with one line per request. They group them into top URLs, slow URLs and errors by status. | [3] | Validated §1 |
| Azure Monitor with Application Insights covers requests, dependencies, exceptions and logs, stored in Log Analytics. | [5] | Validated §1 |
| Unravis already has Blackbox timeline groups for SQL, HTTP queue, IIS worker and TCP. They use "HTTP.sys request queues (per pool)" and "IIS worker active requests/threads" as Windows counter names. | [6] | Validated §1 |

**Contradiction, resolved.** The task asks for p50/p95/p99/max from logs, but the only sourced latency chart is an average [4]. No source shows any tool charting percentiles from IIS logs. I treat the tail view as unproven for every tool, and I treat the averages-hide-the-tail problem as a risk to design around **[judgement]**.

**Dropped.** Sources [10]–[14] were Datadog repo and blog index pages and EKS/Docker posts. They say nothing about IIS charting, so I excluded them (Validated, "Removed or ignored").

## 2. Per-tool findings

For each tool: what is shown, chart type, first screen in plain words, gaps and "no data", and one thing that confuses new users. Anything without a citation is **[unverified]**.

| Tool | Sourced | Unverified (needs primary docs) |
|---|---|---|
| **Windows Performance Monitor** | Unravis already treats per-pool HTTP.sys queues and worker active requests/threads as counters [6]. | Exact counter names. Likely candidates are `HTTP Service Request Queues\CurrentQueueSize`, `MaxQueueItemAge`, `RejectedRequests`, `ArrivalRate`, `ASP.NET\Requests Queued`, `ASP.NET Applications\Requests In Application Queue` and `W3SVC_W3WP\Active Requests`; confirm each against Microsoft docs. Also unverified: a multi-line time series with one line per instance, a blank first graph where you add counters by hand, a stopped pool looking like a healthy 0, and an auto-scaled Y axis making a flat 0 look like noise. |
| **Datadog IIS** | The HTTP.sys → queue → worker explanation [7], Log Parser Studio listed as an IIS log tool [2], and the average-latency example [4]. | Agent check metric names, dashboard layout, log facets, whether queue counters are collected, first screen, gap handling, confusion point. |
| **Grafana + windows_exporter + Loki** | Nothing. | The `iis` collector's metric names (possibly `windows_iis_*`), whether it exposes HTTP.sys queue counters, status classes and slow buckets derived in LogQL, "no value" handling, and a counter charted without `rate()` climbing forever. |
| **Azure Monitor / App Insights** | It stores requests, dependencies, exceptions and logs in Log Analytics [5]. | Failures and Performance blades, percentile charts, whether IIS HTTP.sys counters are collected, sampling effects on request counts. |
| **New Relic, AppDynamics, PRTG, Site24x7, SolarWinds** | The class of IIS monitor advertises HTTP.sys queue monitoring and alerting [1]. | Everything else: counters, chart type, first screen, gap rendering, confusion point. |
| **Log Parser Studio, GoAccess, Seq** | Analyzers group W3C lines into top URLs, slow URLs and errors by status [3]. Log Parser Studio uses SQL-like queries [2]. | GoAccess as a terminal and HTML top-N report, Seq needing logs shipped in first, and a log-only view not telling "no requests" from "logging stopped" or "server off". |

**Confusion hypotheses.** None of these is sourced. They are the ones most worth testing with a first-time reader:
- A bare green/yellow/red headline with no visible counter or rule (PRTG, Site24x7, SolarWinds).
- `time-taken` units, and whether it includes slow-client time. Check this in Microsoft's W3C field docs.
- A flat zero that could mean healthy, uncollected or down.

## 3. The requested charts: sourced status

| Chart | Status | Stage / section |
|---|---|---|
| Requests per site | Counting log lines per site is the analyzer model [3]. The Perfmon equivalent is unverified. | Validated §3 |
| 2xx–5xx classes | Errors grouped by status is standard in analyzers [3]. Chart type is unverified. | Validated §3 |
| Exact 500/502/503/504 | No tool example is sourced. HTTP.sys-level rejections (HTTPERR) are a separate topic from normal IIS logs [8]. Which codes land in which log is unverified. | Validated §3 |
| Slow buckets (over 1, 5, 30 s) | "Slow URLs" exists as a concept [3]. The specific buckets are not sourced. | Validated §3 |
| p50/p95/p99/max from logs | Not sourced. The only latency view found is an average [4]. | Validated §1, §3 |
| Queue per app pool | The HTTP.sys queue is a recognised monitoring target [1][7]. Unravis already uses per-pool queue counters [6]. The default limit is 1000 [9]. Counter names, "0 is normal in Integrated mode" and thresholds are unverified. | Validated §3 |

## 4. Recommended Unravis design

These are design judgements built on the sourced facts above. They are not copied from any tool's documented behaviour. Each point notes where it came from.

1. **First screen as a sentence plus a number**, with charts below. For example: "Site X served 12,400 requests. 0.3% failed with 5xx. The slowest 1 in 100 took 4.2 s. No requests were queued." *(Validated §5.2.)*
2. **Status classes:** stacked columns for 2xx/3xx/4xx/5xx per interval. Add a small table for exact 500/502/503/504 counts. *(Validated §5.3.)*
3. **Latency:**
   - Draw p50, p95, p99 and max as separate lines, labelled "typical", "slowest 1 in 20", "slowest 1 in 100" and "slowest ever".
   - Show the request count beside them, because percentiles over small windows are noisy.
   - Show counts of requests over 1 s, 5 s and 30 s separately.
   - The reason is that the sourced example is an average [4], which hides the tail. *(Validated §4.1, §5.3.)*
4. **Queue, one small chart per app pool** for current size, max item age, rejected and arrival rate.
   - Add a caption: "Queue is normally 0. It only rises when a pool cannot keep up." Do not colour 0 red.
   - Add a second caption for the two waiting places: request → HTTP.sys (may queue) → worker [7].
   - When you show a limit, cite its source, for example "pool limit 1000 (queueLength default)" [9], and say if the pool differs from the default.
   - Keep the "0 is normal in Integrated mode" wording out of the UI until it is verified against Microsoft docs.
   *(Validated §4.3, §4.5.)*
5. **Gaps:** use three visibly different states: "measured, zero", "not collected" and "server was down". Add a hover note naming the state. The gap behaviour of existing tools is unverified, so test it with real readers. *(Validated §4.2, §5.4.)*
6. **Show the number and the rule**, not a bare colour verdict. *(Validated §4.4.)*
7. **One time axis for logs and counters.** Logs record request completion and counters sample at intervals, so state the sample interval. *(Validated §4.6.)*
8. **Thresholds:** state that Unravis thresholds are its own choice, because no vendor threshold is sourced. *(Validated §5.1.)*

## 5. Open items before this is production-final

- **Microsoft docs.** Fetch the HTTP.sys and ASP.NET counter pages, the W3C `time-taken` field docs, and the HTTP.sys logging docs that separate HTTPERR from W3C status codes. Record the version and date of each.
- **Tool docs.** Fetch the windows_exporter `iis` collector page and the Datadog IIS integration page. Fill the unverified cells for the other tools from their own docs.
- **Which tool charts the HTTP.sys queue.** [1] says some do but names no product or counter.
- **Versions and dates.** None are known for any product, so all are **[unverified]**.
- **Threshold guidance.** If Microsoft and the vendors publish none, record that finding.

## Sources

- [1] SaaSPodium, "Best IIS Monitoring Tools for Microsoft Web Servers (2026)" (third-party roundup, snippet only): https://www.saaspodium.com/blogs/application-performance-management-software/best-iis-monitoring-tools
- [2] Datadog, `the-monitor/iis/iis-monitoring-tools.md`: https://github.com/DataDog/the-monitor/blob/master/iis/iis-monitoring-tools.md
- [3] "IIS Log Analyzer: 12 Tools Compared by Price (2026)" (third-party, snippet only): https://iisloganalyzer.dev/
- [4] Datadog, "Collecting metrics with IIS monitoring tools": https://www.datadoghq.com/blog/iis-monitoring-tools/
- [5] "ASP.NET Monitoring Tools in 2026: 10 Compared, With Prices" (third-party, snippet only): https://aspnetmonitoringtools.com/
- [6] Unravis PR #417, "Blackbox: timeline reads SQL, HTTP queue, IIS worker and TCP groups (B11 slice 2a)": https://github.com/abhinavjp/unravis/pull/417
- [7] Datadog, `the-monitor/iis/iis-metrics.md`: https://github.com/DataDog/the-monitor/blob/master/iis/iis-metrics.md?plain=1
- [8] Logit.io, "IIS logs: 5xx errors, sub-status and HTTPERR rejections" (vendor blog, snippet only): https://logit.io/blog/post/iis-log-dashboards-substatus-httperr/
- [9] LeanSentry Blog, "Everything you ever wanted to know about ASP.NET request queueing" (practitioner blog, snippet only): https://blog.leansentry.com/all-about-iis-asp-net-request-queues/

Most sources are third-party roundups or snippet-only. None is a Microsoft counter doc or a vendor chart doc, so treat this document as a design brief with a short list of verified facts, not as a survey.

## Sources the hub cited

- {"n":1,"title":"Best IIS Monitoring Tools for Microsoft Web Servers (2026) | SaaSPodium","url":"https://www.saaspodium.com/blogs/application-performance-management-software/best-iis-monitoring-tools","snippet":"Active Request Queue Oversight: <strong>Monitors the HTTP.sys request queue length continuously, alerting administrators before the queue reaches its maximum threshold and drops</strong>…"}
- {"n":2,"title":"the-monitor/iis/iis-monitoring-tools.md at master · DataDog/the-monitor · GitHub","url":"https://github.com/DataDog/the-monitor/blob/master/iis/iis-monitoring-tools.md","snippet":"<strong>Log Parser Studio is a Microsoft tool that lets you query IIS logs</strong> with commands that resemble SQL."}
- {"n":3,"title":"IIS Log Analyzer: 12 Tools Compared by Price (2026)","url":"https://iisloganalyzer.dev/","snippet":"Software that reads the W3C log files <strong>IIS</strong> writes, one line per <strong>request</strong>, and groups them into answers: top URLs, slow URLs, errors by…"}
- {"n":4,"title":"Collecting metrics with IIS monitoring tools | Datadog","url":"https://www.datadoghq.com/blog/iis-monitoring-tools/","snippet":"We find that, in fact, GET <strong>requests</strong> to /create have taken an average of 2,109 milliseconds, while POST requests have taken an average of…"}
- {"n":5,"title":"ASP.NET Monitoring Tools in 2026: 10 Compared, With Prices","url":"https://aspnetmonitoringtools.com/","snippet":"<strong>Azure Monitor, with</strong> Application <strong>Insights</strong> as its part for applications: requests, dependencies, exceptions and logs in a Log Analytics…"}
- {"n":6,"title":"Blackbox: timeline reads SQL, HTTP queue, IIS worker and TCP groups (B11 slice 2a) by shahnachiketdipak-coder · Pull Request #417 · abhinavjp/unravis · GitHub","url":"https://github.com/abhinavjp/unravis/pull/417","snippet":"<strong>HTTP.sys request queues (per pool)</strong> and IIS worker active requests/threads: Windows counter names."}
- {"n":7,"title":"the-monitor/iis/iis-metrics.md at master · DataDog/the-monitor · GitHub","url":"https://github.com/DataDog/the-monitor/blob/master/iis/iis-metrics.md?plain=1","snippet":"As we [explained](#<strong>http</strong>-sys-and-worker-processes), <strong>requests to IIS</strong> first reach HTTP.sys, and may enter a queue before shifting to the appropriate…"}
- {"n":8,"title":"IIS logs: 5xx errors, sub-status and HTTPERR rejections","url":"https://logit.io/blog/post/iis-log-dashboards-substatus-httperr/","snippet":"<strong>HTTP</strong>.sys, the kernel-mode HTTP listener in Windows, takes every connection first, checks that the <strong>request</strong> is well formed, works out which…"}
- {"n":9,"title":"Everything you ever wanted to know about ASP.NET request queueing - LeanSentry Blog","url":"https://blog.leansentry.com/all-about-iis-asp-net-request-queues/","snippet":"The limit is set by the application pool’s configured queueLength attribute, and defaults to 1000."}
- {"n":10,"title":"GitHub - DataDog/the-monitor: Markdown files for Datadog's longform blog posts: https://www.datadoghq.com/blog/ · GitHub","url":"https://github.com/DataDog/the-monitor","snippet":"<strong>Markdown files for Datadog&#x27;s longform blog posts</strong>: https://www.datadoghq.com/blog/ - DataDog/the-monitor"}
- {"n":11,"title":"The Monitor | Datadog Official Blog","url":"https://www.datadoghq.com/blog/","snippet":"<strong>Check out The Monitor, Datadog&#x27;s main blog</strong>, to learn more about new Datadog products and features, integrations, and more."}
- {"n":12,"title":"the-monitor/eks/eks-monitoring-datadog.md at master · DataDog/the-monitor · GitHub","url":"https://github.com/DataDog/the-monitor/blob/master/eks/eks-monitoring-datadog.md","snippet":"Markdown files for Datadog&#x27;s longform <strong>blog</strong> posts: https://www.datadoghq.com/blog/ - <strong>DataDog/the-monitor</strong>"}
- {"n":13,"title":"the-monitor/docker/4_how_iheartradio_monitors_docker_performance.md at master · DataDog/the-monitor · GitHub","url":"https://github.com/DataDog/the-monitor/blob/master/docker/4_how_iheartradio_monitors_docker_performance.md","snippet":"Datadog gives them the ability to <strong>aggregate and disaggregate metrics</strong> from across hosts and containers to understand the health and performance of all…"}
- {"n":14,"title":"Compare · DataDog/the-monitor · GitHub","url":"https://github.com/DataDog/the-monitor/compare","snippet":"Markdown files for Datadog&#x27;s longform <strong>blog</strong> posts: https://www.datadoghq.com/blog/ - Compare · <strong>DataDog/the-monitor</strong>"}
