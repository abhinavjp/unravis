# How others show SQL Server deadlocks, and what Unravis should draw (BL-1004 retry)

Research date: 28 Dec 2026. Independent pass, no prior design context. Sources at the end. Each claim names its source by number [n].

## 1. What is confusing in the current prototype

Screenshots of `bl-1004-sql-top-PROTOTYPE.html` in Chromium (last hour and last 24 hours, SQL Server card):

1. **Two symbol kinds on one unlabelled row.** The "Deadlocks" strip has no axis and no unit. Filled diamonds (exact) and hollow rings (counted) sit side by side, so the reader has to learn a legend before the row means anything.
2. **"+2 more" has no visible anchor.** The ring at about 14:35 says "+2 more", meaning more than the exact deadlock at 14:31:40, which is 3 to 4 minutes to its left. Nothing on screen connects the two.
3. **A ring looks like a point, but it stands for a stretch of time.** It is drawn at the end of its counting interval ("counted from 14:05 to 14:10"), yet looks like a single moment.
4. **The header total has to be worked out.** "About 7 deadlocks" = 3 diamonds + "about 2" + "+2 more". A reader can only check the total by adding up labels.
5. **The vertical lines tell a different story from the strip.** Dotted red lines go only through the exact deadlocks, so the charts below show 3 events, not 7. The recorder-restart line is a dashed yellow line of the same weight and is easy to mistake for a deadlock.
6. **The chart changes kind with the range.** Over 24 hours the strip switches to small bars, all the same height, with a number beside each, and hollow bars marked "≈" for approximate counts. The reader has to learn a second way of reading, and bar height means nothing.

The note that opens on a click ("SQL Server counted about 2 deadlocks from 14:05 to 14:10. The time is approximate. The recording does not say which sessions or statements were in it.") is clear. The confusion comes from the strip itself.

## 2. What established tools do

| Tool | Deadlocks over time | Per deadlock | Counted vs detailed | What a first-time user sees |
|---|---|---|---|---|
| **SolarWinds DPA** | Trends charts are bars: one per day over 30 days, one per hour over 1 day, 10-minute slices for one hour [3]. The Deadlocks tab under any Trends chart lists "the latest deadlocks for that time period" [1]. The Correlation tab has a **Deadlock Chart** that counts deadlocks in the time slice being viewed, plus a Deadlock List for that slice [4]. | Detail page: Summary (Total Victim Impact), Victims (queries rolled back), Survivor, Deadlocked Resources (lock type and mode) [1][2]. | Event-based only. A DPA blog builds the count chart by counting system_health events every 60 s [5]. | Bars of wait time, and below them a tab with a list of times that open details. |
| **SQL Sentry** (SolarWinds) | Deadlocks view: a grid with Real Time (last 10 minutes) and History (pick a range) modes, plus "Jump to Last Deadlock" [6]. Deadlocks show at the bottom of the Trends tab with time, sessions, objects, machine and user (marketing page) [8]. The dashboard can overlay a selected event on its charts: a green start circle, a pink duration line and a pink end dot on the x-axis [9]. | Grid columns: Time, Victim SPID, Host, Application, Database, Victim Text Data. The graph shows the victim on a red background, with numbered arrows for the order of events [6][7]. | Event-based. | A table, then a graph. |
| **SolarWinds Observability SaaS** | A "Deadlock Victims grid" of all captured events in the selected time range. To check how often deadlocks recur, "Expand the time range" [10]. No chart is described. | Time, SPID, instance, victim host, application, database, user, query text. A side sheet holds the diagram, XML, metadata and victim query [10]. | Event-based. | A table. |
| **Redgate SQL Monitor** | The server overview timeline marks alerts as **small circles along the bottom of the graph**, coloured by severity. Similar alerts at the same time are grouped, with a number in the circle. Clicking moves a focus window, and every graph below follows it [13]. A deadlock is a built-in alert, "Deadlock (Extended Events)" [11][12]. | Alert Details show a deadlock graph with the victim in a red border. Clicking a process shows its batch and last statement. Below are snapshots from the alert time, including Top queries and a lock-wait spike [11][12]. | Event-based (Extended Events). The articles mention no deadlock counter chart [11]. | An alert inbox entry, then a graph, with performance at that moment beneath. |
| **Datadog** | The integration metric `sqlserver.locks.deadlocks` is a gauge read from the "Number of Deadlocks/sec" counter [15], charted as "the number of deadlocks per second" [16]. DBM has a separate Deadlocks tab [14]. | The Deadlocks tab shows victim and survivor processes and a diagram link [14]. | **Separate places:** the counter is a per-second line on dashboards, and events are in the DBM tab. | A rate line, or a list. |
| **New Relic** | `stats.deadlocksPerSecond` from the counter [17]. The default dashboard is shown only as a screenshot, not described in text. | None from the counter. | Counter only. | A rate. |
| **Grafana** (official MSSQL mixin) | A time-series panel titled "Deadlocks", described as "Rate of deadlocks occurring over time", from `mssql_deadlocks_total` as a counter with unit "/ sec" [18]. The alert is `increase(mssql_deadlocks_total[5m]) > N`, "N deadlocks have occurred over the last 5 minutes" [18][19]. Point annotations draw "vertical lines and icons" [20]. | None. | Counter only. | A thin line of tiny fractional rates. |
| **Azure SQL / Azure Monitor** | A **Deadlocks** metric ("the number of deadlocks in a database"). The recommended alert uses Aggregation **Total** [21]. Microsoft points to Extended Events and the SSMS graph for detail: processes are ovals, "The deadlock victim process has an "X" drawn over the oval", and resources are rectangles [22]. Database watcher dashboards don't mention deadlocks [23]. | From XEvents only. | The metric (count) and the events (detail) are separate [22]. | A metric chart with a Total per time grain. |
| **Quest Foglight / Spotlight** | Foglight states the split outright: the performance counter is used "to detect new deadlocks and to find deviations" (alarms when the average deadlocks per second exceed 0.01). Trace events are used to show deadlock incidents on screen [24]. Spotlight shows deadlocks in a playback/drilldown with Data and Victim SPID columns, and its graph opens in SSMS [25][26]. | Victim SPID and XML. | **Counter for the trend and alarm, events for the incident list.** | A drilldown table. |
| **Idera SQL Diagnostic Manager** | Only marketing text was found ("view deadlocks for session and query performance", "detect deadlocks with prescriptive analysis") [27]. | Not documented in what I could read. | Unknown. | Unknown. |
| **Dynatrace** | The concept page explains victims but doesn't describe a deadlock view [28]. | Not documented. | Not documented. | Not documented. |
| **sp_BlitzLock** (Brent Ozar) | No time chart, just @StartDate and @EndDate filters [29]. Output is one row per process per deadlock, ordered by event date. `deadlock_group` reads "Deadlock #n … - VICTIM", and `deadlock_type` is "Regular Deadlock" or "Parallel Deadlock". A findings set ranks totals by database, object, procedure, app, login and host, plus "Top Deadlock Query" [30]. | Victim, query, objects, lock modes, wait time. | Event-based. | A wide table and a ranked findings list. |
| **Erik Darling's free Performance Monitor** | The Lock Trends tab shows "the count of blocking and deadlocking events", with lock-wait duration graphs below it ("this thing spikes up when we had a bunch of deadlocks") [31]. In the desktop code, the deadlock trend is a **spike chart**: each count is drawn from zero to its value and straight back to zero, on a whole-number "count" axis, with the empty state "No deadlocks in the selected time window." [33]. A chart menu offers "Show Deadlocks at This Time", which opens the deadlock grid at that moment [34]. The repo's web screenshot draws deadlocks as a plain line, with a stat tile "Deadlocks 276, 276.0/hr, last 1m ago" above [32]. The Overview tab has "X-axis-synced timeline lanes" for CPU, waits and "blocking + deadlocking", sharing one crosshair "so a spike in one lane lines up against the others" [32]. | Grid: one row per process, with "View Deadlock Graph" [32]. | Event-based. | Count chart, lock-wait charts, then a grid. |
| **SSMS deadlock graph** | No time axis. | Ovals for processes, X over the victim, rectangles for resources, input buffer on hover [22]. | Event only. | A graph. |
| **Practitioners (Thwack)** | A DPA user found "The most useful way to view the deadlocks was a heat map, instead of a bar or line chart": day of month by hour of day. It exposed jobs that clashed at 15:00 and a release defect [35]. | None. | Event-based. | Heat map. |

**About the counter itself.** Microsoft defines "Number of Deadlocks/sec" as "Number of lock requests per second that resulted in a deadlock" [36]. In the DMV it is a running total since restart [37]. So the change between two 15-second readings is a count of lock requests, not a guaranteed count of deadlocks. Separately, Microsoft documents a SQL Server 2016/2017 bug in which one intra-query deadlock produced many `xml_deadlock_report` events [38]. Both sources can be off, which supports the owner's rule that a counted deadlock shows a rough count ("about").

## 3. Patterns

1. **The list of events is the unit of truth.** Every tool with details (SQL Sentry, DPA, SolarWinds Observability, Datadog DBM, Redgate, sp_BlitzLock, Darling) shows one row per deadlock, time first, and opens details from there.
2. **Over time, deadlocks are a count per interval, on the same time axis as the other charts.** DPA counts per time slice, Darling draws a spike or count chart beside lock-wait charts, and Azure Monitor uses Total per time grain.
3. **The counter and the events are never drawn as two kinds of mark in one row.** Quest says so outright (counter for trends and alarms, events for incidents). Datadog, Grafana, New Relic and Azure chart the counter as a metric, and keep events in a separate tab or nowhere. **No tool found mixes the two in one strip with different symbols, as the prototype does.**
4. **Per-second rate lines are common but weak for rare events.** Grafana, Datadog and New Relic chart deadlocks per second. One deadlock in 15 s is 0.067/s, a number nobody thinks in. Darling's web screenshot joins sparse points with a sloping line, which draws deadlocks where none happened. Darling's desktop avoids this with zero-based spikes and a whole-number axis.
5. **Event markers on a shared axis work for a few events of one kind.** Redgate puts circles on the axis with a grouped count, SQL Sentry uses start/end overlays, and Grafana draws vertical lines. All of these mark one kind of event, not a mix of exact and counted.
6. **A heat map suits weeks of data.** It answers "when do deadlocks usually happen", not "what happened in this incident".

## 4. Four ways to show deadlocks with our data

Our data: exact-time events (from `xml_deadlock_report`), a counter read every 15 s, lock waits per second, processor, and top statements by CPU with procedure names. Owner rules: say when; a counted deadlock shows a rough count, never a fake exact time; no SQL text yet.

### Option A: "Deadlocks per minute" bar lane, solid for exact and light for counted, plus a short list (RECOMMENDED)

- **Chart type:** a column chart in its own lane, sharing the x-axis and the hover crosshair with "Processor used by SQL Server" and "Lock waits per second", directly above the lock-waits chart. The y-axis uses whole numbers only, labelled 0 and the maximum. The title names the bin, e.g. "Deadlocks per minute".
- **Bins:** last hour, 1 minute (60 bars); 24 hours, 15 minutes (96 bars); 7 days, 2 hours (84 bars). Every range is read the same way: **height = how many**.
- **Stacked fill:** each bar has two parts.
  - **Solid** part: deadlocks with an exact time whose time falls in the bin.
  - **Light, hatched** part on top: *counted only* = the counter's rise in the bin minus the exact deadlocks in the bin, never below 0. If exact deadlocks outnumber the counter rise, show only the solid part. The counter counts lock requests, so it can be lower or higher than the event count.
- **Honest time for counted deadlocks:** with readings 15 s apart, a counted deadlock is known to within its 15-second reading. It goes in the bin that holds the end of its reading. If readings were missing (a gap after a restart), the counter's rise covers the whole gap. Draw that light part as a low hatched band across the bins of the gap, labelled "about N, sometime from 14:03 to 14:10". It is never a single bar or a point. Nothing gets a made-up second.
- **No data vs zero:** bins with no recording get a grey "Not recorded" band across all three charts, so they don't read as "no deadlocks". A recorder restart is a small tick on the time axis, not a full-height line like a deadlock.
- **Hover a bar:** a tooltip in plain words: "14:31 to 14:32: about 3 deadlocks. 1 at 14:31:40 (exact time). About 2 more counted by SQL Server, with no exact time or details." The crosshair shows the lock-wait value at that minute.
- **Click a bar:** that minute (or 15-minute or 2-hour bin) is shaded through all three charts (a band, not dotted lines). The Top statements card re-scopes to "Top statements from 14:31 to 14:32" with a "Whole range" chip to go back. Under the list: "Statements using the most processor time then. The recording does not say which ones were in the deadlock."
- **List under the chart:** "Deadlocks in this range", newest first, up to 10 rows, then "Show all N".
  - `14:31:40` · Deadlock · exact time
  - `14:31:30–14:31:45` · About 2 more · counted by SQL Server, no details
  - Each row has "Show on chart", which selects its bin. The list is where the exact second lives, so the owner's "say when" rule holds even when a bar covers a minute.
- **Summary line:** "About 7 deadlocks in this hour: 3 with exact time, about 4 counted only." The bars add up to the same figure, because the summary is the sum of the bars.
- **Legend (two items):** "■ Deadlock, exact time recorded" and "▨ Counted by SQL Server only (no exact time or details)".
- **Shows well:** how many and when, at every range, with one reading rule. It lines up with lock waits by eye and adds up to the summary. It matches DPA (count per time slice plus list [1][4]), Darling (count chart over lock-wait graphs, "Show Deadlocks at This Time" [31][33][34]) and Azure (Total per grain [21]).
- **Drawback:** on the chart, an exact deadlock is shown only to its bin (1 minute in the last hour). The exact second sits in the tooltip and the list. A single deadlock in a 60-bar hour is a thin bar, so set a minimum bar width of about 3 px.

### Option B: Event strip, but one symbol kind, with counted deadlocks as shaded spans

- Exact deadlocks: one short tick or dot per deadlock on a strip above the charts, like Redgate's axis circles [13] and Grafana's point annotations [20]. Ticks less than about 6 px apart merge into one circle with a number, as Redgate does.
- Counted-only: a pale **band** covering its 15-second reading (or a longer gap), with "about 2" above it. There is no "+N more": the band is drawn only for the counter's excess over the exact deadlocks in the same reading, so it always stands alone.
- **Shows well:** exact times stay visibly exact, and it looks like the incident timelines people know.
- **Drawback:** it is still two kinds of mark. At 24 hours or 7 days it has to turn into bins anyway, so the change of chart kind that confused the owner comes back. A 15-second band is under 1 px wide at 24 hours. Redgate's and SQL Sentry's markers are alerts or events of one kind, not a mix.

### Option C: List first, with a small count chart

- The main element is the deadlock list (as in Option A), opened from the card's summary. A small column chart of counts sits above it, like the SolarWinds Observability grid [10], SQL Sentry [6], DPA's list [1] and sp_BlitzLock [30].
- **Shows well:** the plainest wording, accessible, exact seconds in text, and it grows naturally when victim, objects and statements are allowed later.
- **Drawback:** it loses the side-by-side line-up with lock waits and processor, which is the point of the Blackbox charts in an incident.

### Option D: Day × hour heat map (7 days only)

- Rows are days and columns are hours. The cell shade is the count of deadlocks. A cell with only counted deadlocks gets a hatch. As the Thwack user built for DPA data [35].
- **Shows well:** repeating patterns, such as a job that collides every day at 15:00.
- **Drawback:** useless for the last hour or a single incident. It is a second chart kind to learn. Better as a later add-on for the 7-day range than as the deadlock view.

## 5. Recommendation

**Option A: a "Deadlocks per minute" bar lane (solid = exact time, light hatched = counted only) on the same time axis as the lock-waits chart, with a short list below that gives the exact seconds.**

The one reason: it is what the established tools do (a count per time interval beside the other trends, with events listed separately), and it reads the same way at every range. Height means how many, the bars add up to the summary, and exact versus counted is just a darker or lighter part of the same bar. That removes the diamond/ring legend, the unanchored "+2 more" and the change of chart kind at 24 hours.

Strongest alternative: **Option B** if the owner wants each exact deadlock visible as its own mark in the last hour. Use it only for the last hour with at most about 12 exact deadlocks, and fall back to Option A's bars otherwise. Accept that this keeps two chart kinds.

Do not use: a per-second rate line (0.067/s is meaningless to readers, and lines invent deadlocks between points), or dotted vertical lines through the charts for some deadlocks but not others.

### Sketch of Option A (last hour)

```
About 7 deadlocks in this hour: 3 with exact time, about 4 counted only

Deadlocks per minute
 3 |                                   ▨
   |         ▨▨                        ▨
 0 |_■_______▨▨___■____________________■___________________   ■ exact time  ▨ counted only
Processor used by SQL Server (%)          [shaded band on click]
Lock waits per second
   14:00          14:15          14:30          14:45     15:00

Deadlocks in this range
  14:31:40              Deadlock, exact time                 Show on chart
  14:31:30-14:31:45     About 2 more, counted by SQL Server  Show on chart
  14:14:03              Deadlock, exact time                 Show on chart
  14:09:00-14:09:15     About 2, counted by SQL Server       Show on chart
  14:01:12              Deadlock, exact time                 Show on chart
```

## Sources

1. SolarWinds DPA, Identify blocking sessions and deadlocks: https://documentation.solarwinds.com/en/success_center/dpa/content/dpa-identify-locks-blocks.htm (the list columns other than Time are only in a screenshot)
2. Same, DPA 12.1 version: https://documentation.solarwinds.com/en_vers/success_center/dpa/12-1/content/dpa-identify-locks-blocks.htm
3. DPA Trends charts: https://documentation.solarwinds.com/en_vers/success_center/dpa/2025-4/content/dpa-view-data-trends-chart.htm
4. DPA 10.2 release post (Deadlock Chart and Deadlock List on the Correlation tab): https://thwack.solarwinds.com/discussion/145105/dpa-10-2-now-available-root-blockers-idle-blockers-and-deadlocks (images not described in text)
5. SolarWinds blog, collecting and alerting on deadlocks: https://www.solarwinds.com/blog/collecting-and-alerting-on-deadlocks-for-sql-server
6. SQL Sentry, Deadlocks (client): https://documentation.solarwinds.com/en/success_center/sqlsentry/content/performance-analysis/sql-server/deadlocks.htm
7. SQL Sentry Portal, Deadlocks: https://documentation.solarwinds.com/en/success_center/sqlsentry/content/sqlsentry-portal/deadlocks.htm
8. SQL Sentry deadlock use-case page (mostly marketing): https://www.solarwinds.com/sql-sentry/use-cases/sql-server-deadlock
9. SQL Sentry Performance Analysis Dashboard (event overlays): https://documentation.solarwinds.com/en/success_center/sqlsentry/content/performance-analysis/dashboard.htm
10. SolarWinds Observability SaaS, Deadlocks: https://documentation.solarwinds.com/en/success_center/observability/content/intro/database/deadlocks.htm
11. Redgate, Monitoring and troubleshooting deadlocks: https://www.red-gate.com/hub/product-learning/redgate-monitor/monitoring-troubleshooting-deadlocks-sql-monitor
12. Redgate SQL Monitor 13, Diagnosing deadlocks: https://documentation.red-gate.com/sm13/diagnosing-deadlocks-195788880.html
13. Redgate SQL Monitor 13, Using the server overview (alert circles on the timeline): https://documentation.red-gate.com/sm13/using-the-server-overview-195789586.html
14. Datadog DBM, SQL Server deadlocks: https://docs.datadoghq.com/database_monitoring/guide/sql_deadlock/
15. Datadog SQL Server integration metrics: https://docs.datadoghq.com/integrations/sqlserver/?tab=host
16. Datadog blog, optimize SQL Server performance (screenshot caption only): https://datadoghq.com/blog/optimize-sql-server-performance-with-datadog
17. New Relic Microsoft SQL Server integration: https://docs.newrelic.com/docs/infrastructure/host-integrations/host-integrations-list/microsoft-sql/microsoft-sql-server-integration
18. Grafana MSSQL mixin, panels and signals: https://github.com/grafana/jsonnet-libs/blob/master/mssql-mixin/panels.libsonnet and https://github.com/grafana/jsonnet-libs/blob/master/mssql-mixin/signals/connections.libsonnet
19. Grafana MSSQL mixin alerts: https://github.com/grafana/jsonnet-libs/blob/master/mssql-mixin/alerts.libsonnet ; Grafana Cloud blog: https://grafana.com/blog/2023/04/11/how-to-monitor-microsoft-sql-server-performance-with-grafana-cloud
20. Grafana, Annotate visualizations: https://grafana.com/docs/grafana/latest/visualizations/dashboards/build-dashboards/annotate-visualizations.md
21. Azure SQL Database metrics and alerts: https://learn.microsoft.com/azure/azure-sql/database/monitoring-metrics-alerts
22. Analyze and prevent deadlocks in Azure SQL Database: https://learn.microsoft.com/en-us/azure/azure-sql/database/analyze-prevent-deadlocks
23. Database watcher overview: https://learn.microsoft.com/en-us/azure/azure-sql/database-watcher-overview
24. Quest KB, how the SQL Server deadlocks collection gathers deadlock information: https://support.quest.com/kb/4307773/how-the-sql-server-deadlocks-collection-gathers-deadlock-information
25. Quest KB, how to see deadlocks in Spotlight 8.1: https://support.quest.com/spotlight-on-sql-server-enterprise/kb/4323663/how-to-see-deadlocks-in-sql-sever-for-spotlight-8-1
26. Quest KB, the deadlock drilldown table doesn't show enough information: https://support.quest.com/kb/4279644/the-dead-lock-drill-down-table-doesn-t-show-enough-information
27. Idera SQL Diagnostic Manager solution brief (marketing only; the Foglight user-guide pages failed to load): https://chwiki.yellowfin.co.jp/resource-center/solutionbriefs/find-and-fix-sql-server-deadlocks
28. Dynatrace, Blocking queries and deadlocks: https://docs.dynatrace.com/latest/observe/databases/concepts/blocking-queries-and-deadlocks
29. First Responder Kit README, sp_BlitzLock: https://github.com/BrentOzarULTD/SQL-Server-First-Responder-Kit/blob/main/README.md ; intro post: https://www.brentozar.com/?p=102567 (output only in screenshots)
30. sp_BlitzLock source (column and finding names): https://github.com/BrentOzarULTD/SQL-Server-First-Responder-Kit/blob/main/sp_BlitzLock.sql
31. Erik Darling, Free SQL Server Performance Monitoring: Blocking and Deadlocking: https://erikdarling.com/free-sql-server-performance-monitoring-blocking-and-deadlocking/
32. Performance Monitor docs, tabs and features (with screenshot blocking-and-deadlocks.jpg, viewed): https://github.com/erikdarlingdata/PerformanceMonitor/blob/main/docs/tabs.md , https://github.com/erikdarlingdata/PerformanceMonitor/blob/main/docs/features.md
33. Performance Monitor desktop deadlock trend chart code: https://github.com/erikdarlingdata/PerformanceMonitor/blob/main/Lite/Controls/ServerTab.Charts.cs (around lines 979 to 1050)
34. Performance Monitor web charts ("Show Deadlocks at This Time"): https://github.com/erikdarlingdata/PerformanceMonitor/blob/main/Darling/PerformanceMonitor.Darling.Service/wwwroot/js/charts.js
35. Thwack, deadlock and blocking heatmap chart: https://thwack.solarwinds.com/discussion/126541/deadlock-and-blocking-heatmap-chart
36. Microsoft, SQL Server Locks object: https://learn.microsoft.com/en-us/sql/relational-databases/performance-monitor/sql-server-locks-object
37. Microsoft (archived blog), how to monitor deadlocks in SQL Server: https://learn.microsoft.com/en-us/archive/blogs/technet/mspfe/how-to-monitor-deadlocks-in-sql-server
38. Microsoft KB 4338715, many xml_deadlock_report events for one intra-query deadlock: https://support.microsoft.com/en-us/help/4338715/many-xml-deadlock-report-events-are-reported-for-one-intra-query
