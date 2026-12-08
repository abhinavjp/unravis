# A: IIS request log and HTTP.sys queue charts, primary-source check (8 Dec 2026)

Replaces the snippet-level note `A-iis-log-and-queue.md` (hub battle 22, confidence low) for decisions. Every page below was fetched in full on 8 Dec 2026 (WebFetch of the page, or `curl` of the raw GitHub file). "Date" is the page's own `updated_at` or post date where it shows one. Nothing here was run on a real IIS host. Anything not seen on a primary page is marked [unverified].

## 1. The hub claims, checked

| # | Hub claim | Verdict | Primary evidence (URL, date) |
|---|---|---|---|
| 1 | The pool queue limit is `queueLength`, default 1000 | Verified. Past the limit IIS answers 503; with `loadBalancerCapabilities` true it closes the connection instead | Microsoft Learn, "Adding Application Pools `<add>`", https://learn.microsoft.com/en-us/iis/configuration/system.applicationhost/applicationpools/add/ (2022-04-06) |
| 2 | "0 is normal in Integrated mode" for the queue per pool | **Wrong as the item text states it.** It is true only for `ASP.NET Applications\Requests in Application Queue` ("will always have a value of 0", breaking change 24). It is not said of HTTP.sys `CurrentQueueSize`, which queues in both pipeline modes | Microsoft Learn, "ASP.NET 2.0 Breaking Changes on IIS 7.0", https://learn.microsoft.com/en-us/iis/application-frameworks/building-and-running-aspnet-applications/aspnet-20-breaking-changes-on-iis (2020-05-09); LeanSentry (2013-07-24) says most Integrated-mode queueing is in the ASP.NET queues, not the per-application queue: https://blog.leansentry.com/all-about-iis-asp-net-request-queues/ |
| 3 | Counter names `CurrentQueueSize`, `MaxQueueItemAge`, `RejectedRequests`, `ArrivalRate` | Verified as perf-data field names in the windows_exporter source (`perfdata:"CurrentQueueSize"`, `"RejectedRequests"`, `"MaxQueueItemAge"`, `"ArrivalRate"`, object "HTTP Service Request Queues"). Microsoft's own page lists the set in words only (queue size, age of oldest, arrival rate, rejection rate, total rejected) | https://github.com/prometheus-community/windows_exporter/blob/master/internal/collector/iis/iis_http_service_request_queues.go (master, read 8 Dec 2026); Microsoft Learn, "Scenario 3 Performance Counters", https://learn.microsoft.com/en-us/windows/win32/http/scenario-3--performance-counters (2025-03-12) |
| 4 | Instance name is the app pool | Partly. Microsoft: the instance name is the Request Queue name, and "some server applications may have unnamed Request Queues". The exporter code also strips `#n` suffixes of recycled instances and skips instances starting with `---`, so such names do occur | same two pages |
| 5 | HTTPERR is a separate log from the site log | Verified that HTTP.sys has its own error log with reason phrases; `QueueFull` = 503 "because the application request queue is full", `Timer_AppPool` = waited too long in the pool queue (2 minutes default), `AppOffline`, `Disabled`, `ConnLimit`. That a QueueFull 503 never appears in the W3C site log is an inference (the request never reaches a worker), not a sentence on the page [unverified as a quote] | Microsoft Learn, "Types of Errors Logged by the HTTP Server API", https://learn.microsoft.com/en-us/windows/win32/http/types-of-errors-logged-by-the-http-server-api (2025-04-15) |
| 6 | `time-taken` is milliseconds and includes slow-client time | Verified, with exceptions. Clock starts at the first byte HTTP.sys receives, stops at the last response send completion; since IIS 7.0 it includes network time; it does not when the response is 2 KB or less from memory, or TCP buffering is on. Older IIS 6 pages say the opposite | Microsoft Learn, "Time-taken fields in IIS HTTP logging", https://learn.microsoft.com/en-us/troubleshoot/iis/time-taken-field-http-log (2025-08-13) |
| 7 | The only latency chart found is an average | Verified for the pages read. Datadog's blog shows averages ("GET requests to /create ... 2,109 milliseconds"); Microsoft's Log Parser article and Azure sample queries use MAX, AVG and COUNT. I found no tool page that charts p50, p95 or p99 from IIS logs [unverified that none exists] | Datadog, https://www.datadoghq.com/blog/iis-monitoring-tools/ (2018-08-01); Microsoft Learn LogParser article (2025-07-14); Azure sample queries (2026-05-06) |
| 8 | Datadog IIS integration shows queues | **Wrong for the integration page.** The integration lists 24 metrics (app pool state, recycles, uptime, HTTP methods, bytes, connections, CGI/ISAPI, 404 and locked errors, users) and no queue metric. `CurrentQueueSize` appears only in Datadog's guidance blog | Datadog docs, https://docs.datadoghq.com/integrations/iis/ (integration version 5.8.0, no date); Datadog guide, https://github.com/DataDog/the-monitor/blob/master/iis/iis-metrics.md |
| 9 | windows_exporter charts the HTTP.sys queue | Verified, and the hub had nothing. The `iis` collector (off by default) has four per-pool metrics, label `app`: `windows_iis_http_requests_current_queue_size`, `..._rejected_total`, `..._max_queue_item_age_seconds`, `..._arrived_total` | https://raw.githubusercontent.com/prometheus-community/windows_exporter/master/docs/collector.iis.md (file last changed 2026-10-16) |

## 2. New findings the hub did not have

1. **Unit of `MaxQueueItemAge`.** windows_exporter publishes it in seconds, and Netdata names it "Maximum age of an HTTP request in the queue", unit seconds (https://learn.netdata.cloud/docs/collecting-metrics/collectors/web-servers-and-proxies/http-service). Unravis labels `maxQueueItemAge` as `ms` (`internal/server/blackbox_series.go:376`). If the PDH value is seconds, every Unravis chart of it is 1000 times too small in its label. Needs a live read, see the plan.
2. **Empty queue.** The exporter source says the counter is `PERF_ELAPSED_TIME`; on an empty queue the raw value is `math.MaxInt64`, which gives a large negative number, so the exporter leaves the series out. Its doc line says "Not reported while the queue is empty". So "no age" is the normal state of a healthy pool, not a missing reading.
3. **`ArrivalRate` and `RejectedRequests`.** The exporter treats both as counters (`_total`); Unravis reads them as rates (`KindPDHRate`, `internal/blackbox/http.go:50-53`) and the series unit guess is `count`, not `perSec`. [unverified] which is right for the PDH formatted value; the live read decides.
4. **Datadog says requests enter the queue "when no worker process is available"; LeanSentry says requests are always queued here first.** The sources disagree. Unravis copy must not claim either.
5. **Log Analytics (Azure Monitor)** reads W3C IIS logs only (no NCSA, no IIS format, no custom fields), every 5 minutes, and its docs advise hourly rollover because daily rollover gives "spikes in your data". The agent is deprecated since 2024-08-31. Table `W3CIISLog` has `TimeTaken` (ms), `scStatus`, `scSubStatus`, `scWin32Status`, `sSiteName`. https://learn.microsoft.com/en-us/azure/azure-monitor/agents/data-sources-iis-logs (2025-10-31); https://learn.microsoft.com/en-us/azure/azure-monitor/reference/tables/w3ciislog (2026-07-28).

## 3. What each tool shows

Columns: shown, chart type, plain first line, gaps, one thing that confuses. A cell is [unverified] when the page does not say.

| Tool | Shown | Chart type | Plain first line | Gaps and "no data" | One confusing thing |
|---|---|---|---|---|---|
| Windows Performance Monitor | Any counter you add; HTTP Service Request Queues per instance (Microsoft: pick the instances, then Add) | Live time series, histogram bar or text report; y-axis, colours and sample rate are properties (Datadog's description) | None. It opens empty until you add counters [unverified for the first screen; Microsoft's perfmon page says only that `/sys` starts it] | [unverified] | Counters of very different size on one y-axis. Datadog itself says the text report helps "when counters differ greatly in magnitude" |
| Datadog IIS (integration 5.8.0) | Per-site rates (HTTP methods, bytes, connections), app pool state and uptime, up/down check per site | Time series [unverified, page names no dashboard] | None on the page | Page does not say how gaps look [unverified] | Rates per second next to counts; queue depth only in a separate guide, so a reader who trusts the integration sees no queue at all |
| Datadog guidance blog | Says to watch `CurrentQueueSize`, 4xx/5xx and `time-taken`; example graph of `CurrentQueueSize` against `% Processor Time` before and after throttling a pool's CPU to 2 percent | Time series, two lines | Prose: a full queue "usually points to" a CPU limit or a stuck worker | none | It names no threshold ("alert when a pool nears its maximum") |
| Grafana with windows_exporter | Four HTTP.sys queue metrics per pool (`app`), site and pool counters, per worker process counters | Time series by label [unverified, the Grafana learning path page lists prerequisites only, no panels] | [unverified] | [unverified] | Counters (`_total`) need `rate()` or they climb forever; the queue age series simply vanishes on an empty queue |
| Azure Monitor (Log Analytics) | `W3CIISLog` rows; sample queries: count by `scStatus`, max and average `TimeTaken`, 500 count by computer | Tables and KQL charts you write yourself [no ready dashboard on the pages read] | None | Data arrives every 5 minutes; daily rollover makes spikes | Logs are batched, so a "spike" can be the batch, not the traffic |
| Log Parser and Log Parser Studio | Count by `sc-status` and `sc-substatus`, 500s per hour, max and average `time-taken`, requests above a time | Pie (status), column (500s per hour) via the Office chart control, or CSV to Excel | None; results are tables first | Not applicable (offline files). Microsoft warns that `AVG`/`MIN`/`MAX` mislead when a field was only enabled part way through the file | The average looks fine while the maximum is 1,366,976 ms (Microsoft's own figure 7 example) |
| Netdata | Per queue: current size, request and reject rate, max queue item age (seconds) | Not stated | none | none stated | Queue age blank on an empty queue [unverified; page silent] |
| LeanSentry (blog, 2013) | Five queues in request order with the counter for each | Diagram, no chart | A list of where requests wait | n/a | Which queue is which; "Requests Queued" is machine-wide |

## 4. What Unravis should copy and avoid

Copy:
1. Per-site and per-pool lines named by the thing's own name, one place for status classes (Log Parser's status split) next to the request count.
2. Show the maximum next to the average or percentile (Microsoft's own Log Parser example proves the average hides the tail). Unravis already stores p95, p99 and max; chart them together.
3. Say what each queue is in one line each (LeanSentry's "five queues" idea, cut to two: waiting before IIS, waiting inside ASP.NET).
4. Keep the Perfmon name in brackets (Unravis already does this) so the line can be found in Perfmon.
5. State the sample window: IIS log counts are per sample window, not per second (`iisLog.coverSec`).

Avoid:
1. Putting counts and sizes of very different scale on one axis (Perfmon's trap). Unravis already draws one strip per unit.
2. A flat zero for "nothing logged" or "not read". The Done-when of R1 says gaps are never zero.
3. Any "normal range" number. No source gives one (Datadog: "no numeric alert thresholds"; Microsoft's own posts give none). The only numbers are limits: queueLength 1000 by default, and Microsoft's advice, quoted by Datadog, not to go above 10,000 [the 10,000 is Datadog's wording, not read on a Microsoft page: unverified].
4. Saying a 503 count is complete. QueueFull 503s are written to HTTPERR, which is a different log (claim 5).
5. Saying `time-taken` is "server time". It includes the client's network time for large responses (claim 6).
6. Putting the "0 is normal in Integrated mode" note on the HTTP.sys queue (claim 2).

## 5. Not verified

- Perfmon's first screen and gap drawing (no Microsoft page read describes it).
- That the PDH value of `MaxQueueItemAge` is seconds, and what `ArrivalRate` and `RejectedRequests` return through PDH on a real host.
- Any chart of p50, p95 or p99 from IIS logs in any tool.
- The full text of Microsoft's counter reference for the HTTP Service Request Queues set (the Learn page has no per-counter definition).
- Grafana's own IIS dashboards (the page fetched is a prerequisites page; the Grafana Cloud integration page returned 404).
