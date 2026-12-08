# D-coverage-table: primary-source evidence

Access date: 2026-12-08. Replaces the hub note `D-coverage-table.md` as the evidence base (the hub note itself is left untouched).

## Method and limits

- Fetched vendor documentation and vendor source code with WebFetch. WebFetch returns a small model's extraction of each page, not the raw page. Every quote below is "as returned by the fetch tool" and was not diffed against the live page. Treat quotes as close, not letter-exact.
- Some pages were read through a WebSearch answer only. Those are marked [search-only] and count as [unverified].
- Prometheus UI labels come from the `main` branch of the Prometheus repo, not a dated release. The Prometheus docs show no version or date, only "(c) 2014-2026" and release 3.16 asset links.
- Splunk "earliest/latest event" on an Events panel comes from the Splunk Cloud 10.6 page (ja-jp locale, English text). The Splunk Enterprise Settings > Indexes columns are supported only by community threads, so they stay [unverified].
- No customer data used. No emojis.

## The one idea to look for

A collector heartbeat answers "is the recorder alive?". The newest record per data type answers "is this data type fresh?". Every vendor below has a heartbeat-style signal and a per-series or per-table signal, and keeps them separate. Thresholds cluster at a few times the expected interval (Datadog 2 min, Elastic 5 min, Splunk 15 min). Azure says it outright: "account for typical ingestion latency in your evaluation window and threshold."

---

## 1. Prometheus (Targets page, TSDB status page)

URLs:
- https://prometheus.io/docs/concepts/jobs_instances/ (up series; no date)
- https://prometheus.io/docs/prometheus/latest/querying/basics/ (staleness; no date)
- https://prometheus.io/docs/prometheus/latest/storage/ (retention; no date)
- https://prometheus.io/docs/prometheus/latest/querying/api/ (/api/v1/status/tsdb, /api/v1/targets; no date)
- https://prometheus.io/docs/prometheus/latest/getting_started/ (Targets page wording)
- https://raw.githubusercontent.com/prometheus/prometheus/main/web/ui/mantine-ui/src/pages/targets/ScrapePoolsList.tsx (main branch)
- https://raw.githubusercontent.com/prometheus/prometheus/main/web/ui/mantine-ui/src/pages/TSDBStatusPage.tsx (main branch)

What is shown:
- Targets page: a table grouped by scrape pool. Columns "Endpoint", "Labels", "Last scrape", "State". Each pool header reads "{upCount} / {count} up". Scrape duration is drawn by a separate component (label not read).
- Health value: the badge shows the raw value "up", "down" or "unknown". The getting-started guide writes `UP` and `DOWN` in capitals and names the menu "Status > Target health". Case in the live UI is [unverified] (source shows lowercase data values; CSS may change it).
- A failing target shows a red alert: "Error scraping target:" plus the error text.
- TSDB status page: no time chart. Cards titled "TSDB Head Status", "Top 10 label names with value count", "Top 10 series count by metric names", and similar. Head stat labels: "Number of Series", "Number of Chunks", "Number of Label Pairs", "Current Min Time", "Current Max Time".
- API: `/api/v1/status/tsdb` returns head block `numSeries`, `chunkCount`, `minTime`, `maxTime` (milliseconds). `/api/v1/targets` example JSON has `health`, `lastError`, `lastScrape`, `lastScrapeDuration`, `scrapePool`. The docs do not define these fields in prose.

First screen in plain words: a list of scrape pools, each with "3 / 3 up" and a table of endpoints with state and last scrape time.

Gaps and no data:
- `up` is "1 if the instance is healthy, i.e. reachable, or 0 if the scrape failed." Prometheus stores `up` and `scrape_duration_seconds` for each scrape.
- Staleness: "If a target scrape or rule evaluation no longer returns a sample for a time series that was previously present, this time series will be marked as stale." Lookback is "5 minutes by default" (`--query.lookback-delta`). After a series is marked stale, "no value is returned for that time series." Graphs end at the last collected sample.
- Empty pools: "No scrape pools found"; "No targets" with "No active targets in this scrape pool."; "No matching targets" with "(omitted N filtered targets)". TSDB page shows "No datapoints yet" when time is invalid and there are no series.

How staleness is judged: two layers. `up` is per target (heartbeat-like). Staleness is per series (per-type-like). Inference from the two sourced facts, not a quote: a target can be `up` while one series from it has gone stale.

Retention and permission:
- `--storage.tsdb.retention.time`: "How long to retain samples in storage." Default `15d` if neither time nor size flag is set. `--storage.tsdb.retention.size` default `0` (off). If both are set, "whichever triggers first is applied."
- "Expired block cleanup runs in the background and may take up to two hours. Blocks must be fully expired before they are removed."
- Permission: the Delete Series and Clean Tombstones buttons show a tooltip "Requires --web.enable-admin-api flag" when disabled. This is a named-reason pattern.

Confuses new users (doc-stated pitfall): cleanup lag. Data past the retention limit can still be present for up to two hours, because whole blocks are removed. The docs example for `lastScrapeDuration` shows `0.050688943` in one place and `50688943` in another, so units look inconsistent (observation only).

---

## 2. Grafana (data source health, panels, alert No Data)

URLs:
- https://grafana.com/docs/grafana/latest/datasources/prometheus/configure/ (no date)
- https://grafana.com/docs/grafana/latest/administration/data-source-management/ (no date)
- https://grafana.com/docs/grafana/latest/panels-visualizations/visualizations/time-series/ (no date; screenshots name v12.0 and v13.1)
- https://grafana.com/docs/grafana/latest/alerting/fundamentals/alert-rule-evaluation/nodata-and-error-states/ (no date)
- https://pkg.go.dev/github.com/grafana/grafana-plugin-sdk-go/backend (v0.303.1; the status constants were past the fetch cut-off, [unverified])

What is shown:
- Save & test: "click Save & test at the bottom to test your data source connection." Success text for Prometheus: "Successfully queried the Prometheus API." A provisioned (read-only) data source shows only a "Test" button.
- Error messages for Save & test are not listed on the Prometheus configure page.
- Time series panel: "Connect null values" has three options. Never: "Time series data points with gaps in the data are never connected." Always: "...are always connected." Threshold: "Specify a threshold above which gaps in the data are no longer connected." "Disconnect values" has Never and Threshold. Standard option "No value": "Enter what Grafana should display if the field value is empty or null. The default value is a hyphen (-)."
- Alert rules separate two states. No Data: "occurs when the alert rule query runs successfully but returns no data points at all." Error: "triggered when the alert rule fails to evaluate its query or queries successfully." Handling options: "Set No Data state" (default), "Set Alerting state", "Set Normal state", "Keep last state". By default these create `DatasourceNoData` and `DatasourceError` alert instances.

First screen in plain words (Save & test): a green banner with one sentence, or a red banner with an error. It proves the connection, not that your chosen time range has data. The docs do not say this in so many words, so the second half is [unverified].

How staleness is judged: Grafana does not judge it. Freshness comes from the data source and the alert rule's No Data setting.

Retention and permission: not covered on the pages read. Panel-level "No data" text and the red-corner error icon: [unverified] (the query-transform page did not describe them).

Confuses new users (doc-stated): No Data and Error alert instances "are independent from the original alert instance", so existing silences, mute timings and notification policies may not apply to them.

---

## 3. Datadog (Agent status, Metrics Summary/Catalog, Host List, monitors)

URLs:
- https://docs.datadoghq.com/agent/configuration/agent-commands/ (no date)
- https://docs.datadoghq.com/graphing/metrics/summary/ and https://docs.datadoghq.com/metrics/summary/ (the page now describes the "Metrics Catalog")
- https://docs.datadoghq.com/infrastructure/list/
- https://docs.datadoghq.com/monitors/types/host/
- https://docs.datadoghq.com/monitors/configuration/
- https://docs.datadoghq.com/developers/guide/data-collection-resolution-retention/
- https://docs.datadoghq.com/integrations/agent_metrics/
- https://docs.datadoghq.com/monitors/guide/why-did-my-monitor-settings-change-not-take-effect/

What is shown:
- `agent status`: "List of commands to display the status of your Datadog Agent and enabled integrations." Text output. The page names one section, "Running Checks". A healthy check is "displayed under Running Checks with no warnings or errors". Sample fields: Total Runs, Metric Samples, Events, Service Checks, Average Execution Time. Other sections (Collector, Forwarder, and so on) were not described on the pages read, [unverified].
- Metrics Summary is now "Metrics Catalog": "lists all of your metrics reported to Datadog, both custom and standard, for a specified time frame." "The default time frame is the past 4 hours." Filters: metric or tag search; "Metrics not queried in Datadog or by the API in the past 30, 60, or 90 days." Details side panel: "Hosts" ("The total number of hosts reporting a metric."), "Tag values", unit, type, integration name, "Interval". "Tag values are retained in the Tag search field for 28 hours."
- Host List: "a live inventory of all hosts reporting to Datadog through the Agent or cloud integrations." By default "shows hosts with activity in the last 15 minutes."
- Host heartbeat: "Every Datadog Agent reports a service check called `datadog.agent.up` with the status `OK`." A host monitor alerts "If `datadog.agent.up` stops reporting an `OK` status for more than the minutes specified"; "The default value is 2 minutes." The metric `datadog.agent.running` is "1 if the Agent is running and reporting to Datadog" (on a page marked deprecated). Legacy AIX Unix agents do not report `datadog.agent.up`.

Gaps and no data (monitors):
- "The selected behavior is applied when a monitor's query does not return any data." Options include "Show NO DATA", "Show NO DATA and notify", "Show OK", "Evaluate as zero", last known status. "Contrary to the Do not notify option, the missing data window is not configurable."
- "Notifications for missing data are useful if you expect a metric to always be reporting data under normal circumstances."

How staleness is judged: host heartbeat (`datadog.agent.up`, 2 min) is separate from per-metric no-data in each monitor. The Host List hides hosts with no activity in 15 minutes by default.

Retention: https://docs.datadoghq.com/developers/guide/data-collection-resolution-retention/ lists "Tags and values: 15 months" for metrics. It gives no separate figure for data points, so do not read it as "points kept 15 months" (the common claim is [unverified] on this page).

Permission: not covered.

Confuses new users (doc-stated): a renamed or decommissioned host "may continue to appear in monitor alert groups even after the host stops reporting data."

Not found: any "last reported" column, and any "metric not reported in last N hours" filter. The Metrics Catalog page says nothing about a stopped-reporting filter.

---

## 4. Splunk (indexes, Monitoring Console, forwarders)

URLs:
- https://help.splunk.com/en/data-management/manage-splunk-enterprise-indexers/10.0/back-up-and-archive-your-indexes/set-a-retirement-and-archiving-policy (Enterprise 10.0, updated 2025-07-18)
- https://help.splunk.com/en/splunk-enterprise/administer/monitor/10.0/monitoring-console-dashboard-reference/forwarders (Enterprise 10.0, updated 2025-07-18)
- https://help.splunk.com/en/data-management/manage-splunk-enterprise-indexers/10.4/manage-index-storage/use-the-monitoring-console-to-view-index-and-volume-status (updated 2026-05-14)
- https://help.splunk.com/ja-jp/data-management/splunk-cloud-platform-admin-manual/10.6/monitor-your-splunk-cloud-platform-deployment/use-the-indexing-dashboards/check-index-detail (Splunk Cloud 10.6, updated 2026-09-16)

What is shown:
- Monitoring Console index dashboards (Enterprise): "Indexes and Volumes: Instance/Deployment", "Index Detail: Instance/Deployment", "Volume Detail: Instance/Deployment". Items include "Data age". The Enterprise page did not mention earliest or latest event fields.
- Splunk Cloud Index Detail, Events panel: "Shows the total number of events in the specified index, and the timestamps of the earliest and latest events." Requires the `indexes_edit` capability.
- Settings > Indexes columns (Event Count, Earliest Event, Latest Event): community threads only [unverified]. One thread says Earliest Event may reflect the earliest event ever seen, not what remains [unverified, community].
- Forwarders: Deployment: "The Status panel can show the value "active" or "missing"." The scheduled search "looks back 15 minutes". The "Status and configuration" time is "the last time that the scheduled search completed". The page names no last-connected field.
- Forwarder management (deployment server) clients: a `lastPhoneHomeTime` REST field and a "last contact" column [search-only, unverified]. Interval is `phoneHomeIntervalInSecs` [search-only, unverified].

How staleness is judged: forwarder = heartbeat style (connected to indexers in the last 15 minutes, else "missing"). Index = per-type newest event ("latest event" per index).

Retention: `frozenTimePeriodInSecs`: "The default value is 188697600 seconds, or approximately 6 years." "When the most recent data in a particular bucket reaches the configured age, the entire bucket is rolled." "The indexer deletes frozen data by default, but you can also archive it."

Permission: `indexes_edit` capability needed for the Index Detail dashboard (Cloud page).

Confuses new users (doc-stated): "If `maxTotalDataSizeMB` is reached before `frozenTimePeriodInSecs`, data will be rolled to frozen before the configured time period has elapsed." Also "Undefined Host" in the throughput chart means an index or host-name configuration problem.

---

## 5. Azure Monitor (Log Analytics)

URLs:
- https://learn.microsoft.com/en-us/azure/azure-monitor/reference/tables/heartbeat (updated 2026-07-28)
- https://learn.microsoft.com/en-us/azure/azure-monitor/reference/tables/usage (updated 2026-07-28)
- https://learn.microsoft.com/en-us/azure/azure-monitor/logs/data-ingestion-time (updated 2026-08-25)
- https://learn.microsoft.com/en-us/azure/azure-monitor/logs/data-retention-configure (updated 2026-09-29)
- https://learn.microsoft.com/en-us/azure/azure-monitor/logs/log-analytics-workspace-health (updated 2026-03-17)
- https://learn.microsoft.com/en-us/azure/azure-monitor/vm/monitor-virtual-machine-alerts (updated 2026-08-25)

What is shown:
- Heartbeat table: "Records logged by Log Analytics agents once per minute to report on agent health." Columns include Computer, Category, OSType, Version, TimeGenerated.
- Usage table: "Hourly usage data for each table in the workspace." Columns DataType, Quantity (MB), StartTime, EndTime, IsBillable, Plan. Several latency columns are marked "Deprecated".
- Workspace Resource health: "Health history" and "Azure service issues". Statuses: Available ("Average latency and no query execution issues detected"), Unavailable ("Higher than average latency detected"), Degraded ("Query failures detected"), Unknown ("Currently unable to determine ... because you haven't run queries or ingested data to this workspace recently").
- Metrics: "Ingestion Time" and "Ingestion Volume" per workspace or table.
- Tables screen in the portal shows analytics retention and total retention per table.

Ingestion latency: "The average latency to ingest log data is less than 10 seconds." Agent upload "varies between 30 seconds and 2 minutes". Measure with `ingestion_time() - TimeGenerated`. `TimeGenerated` is replaced with the received time if it is more than two days before or a day after receipt.

Staleness (primary wording): "In some cases, a resource stops sending data. To understand if a resource is sending data, check its most recent record, which the standard `TimeGenerated` field identifies." Then: "Use the `Heartbeat` table to check the availability of a VM because the agent sends a heartbeat once a minute." Both signals are named.

Agent heartbeat alerts: metric alerts "are recommended when you need to detect the absence of a heartbeat". Log alerts "are less effective for detecting missing data". "Transient agent-side or ingestion latency can cause heartbeat records to arrive after the evaluation window, leading the alert to fire even though the virtual machine is healthy." Use the heartbeat alert "to validate that workload telemetry is flowing".

Retention: "By default, all tables in a Log Analytics workspace retain data for 30 days" (some tables 90). Analytics retention up to two years (730 days); total retention up to 12 years (4,383 days). "The `Usage` and `AzureActivity` tables keep data for at least 90 days at no charge."

Permission: reading retention needs `Microsoft.OperationalInsights/workspaces/tables/read` (Log Analytics Reader). Viewing workspace health needs `*/read`. Setting alerts needs `Microsoft.Insights/ActivityLogAlerts/Write`. The docs list roles per action.

Confuses new users (doc-stated): "Workspaces with 30-day retention might keep data for 31 days." Heartbeat alerts can fire while the VM is healthy (latency).

---

## 6. Elastic Fleet (agent status)

URLs:
- https://www.elastic.co/docs/reference/fleet/monitor-elastic-agent (no version; applies to Serverless and Stack 9.1 to 9.6)
- https://www.elastic.co/docs/reference/fleet/agent-health-status
- https://www.elastic.co/docs/reference/fleet/set-inactivity-timeout

Statuses and exact descriptions (as returned):
- Healthy: "Elastic Agents are enrolled and checked in."
- Unhealthy: "Elastic Agents have errors or are running in a degraded state."
- Updating: "...updating the agent policy, updating the binary, or enrolling or unenrolling from Fleet."
- Offline: "Elastic Agents have stopped checking in with Fleet Server for at least 5 minutes." The 5 minutes cannot be configured; the API keys stay valid. You can still see offline agents in the Fleet UI.
- Inactive: "Elastic Agents have been offline for longer than the time set in your inactivity timeout." Inactive agents "are still valid Elastic Agents, but are removed from the main Fleet UI."
- Unenrolled: "...manually unenrolled and their API keys have been removed from the system."
- Uninstalled: "...successfully uninstalled and removed from the host system."
- Orphaned: Elastic Defend only; "the Elastic Defend integration is still running and protecting the host."
- Inactivity timeout default: "The default value is 1209600 seconds or two weeks." (set-inactivity-timeout page)

Thresholds: the agent supervises its processes over gRPC "once every 30 seconds". Agents check in by HTTP long-polling; "After 5 minutes, the agent will again send another check-in." The check-in frequency is configurable. "Some Elastic Agent states are reported immediately, such as when the agent has become Unhealthy. Other states are derived after a certain criteria is met."

How Fleet shows last activity: the Agents list sorts "by host, last activity time, or version". A Status filter takes one or more statuses. "Last activity" is not defined on the pages read.

Staleness: heartbeat style only (check-in with Fleet Server). The status says nothing about per-data-stream freshness on the pages read.

Retention and permission: no retention concept for status. Unenrollment timeout removes inactive agents and invalidates API keys; the "empty by default" claim came from a search answer [unverified].

Confuses new users: [unverified] that Offline versus Inactive wording confuses. What is sourced: Inactive agents vanish from the main list.

---

## 7. Windows Performance Monitor Data Collector Sets (optional)

URLs:
- https://learn.microsoft.com/en-us/windows/win32/api/pla/ne-pla-datacollectorsetstatus (updated 2024-02-22)
- https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/logman-query (updated 2026-02-16)

Status values (API enum): plaStopped ("The data collector set is not running."), plaRunning ("is running"), plaCompiling ("performing data management"; a running set moves here if the data manager is enabled), plaPending (pre-Vista only), plaUndefined ("Cannot determine the status but no error has occurred. Typically, this status is set for autologgers.").
`logman query` lists all sets; `logman query <name>` lists its collectors. Console column names (Status, Last run) and wording are [unverified]. Running does not prove counters are being written [unverified]. Stop-condition advice for sets that will not start came from community Q&A only.

---

## Hub claims checked

| # | Hub claim | Verdict | URL |
|---|---|---|---|
| 1 | Prometheus Targets is a table with state, last scrape, duration and error | Verified (state, last scrape, error alert); duration label not read | ScrapePoolsList.tsx on main |
| 2 | TSDB status page has head stats and top-cardinality tables, no time chart | Verified | TSDBStatusPage.tsx on main; querying/api |
| 3 | Failed scrapes leave gaps; a stale marker ends a series | Verified in part: docs say "marked as stale", not "staleness marker"; failed scrape sets `up` to 0 | querying/basics; jobs_instances |
| 4 | "Up" means the last scrape worked, not that every metric is recent | Part verified: `up` is 1 if reachable. The per-series part is an inference from the staleness text | jobs_instances; querying/basics |
| 5 | Grafana "Save & test" gives a pass/fail banner | Success text verified; failure texts not listed [unverified] | datasources/prometheus/configure |
| 6 | Grafana: a passing test shows connectivity only, not data in range | Unverified (not stated by the docs) | |
| 7 | Grafana "No data" panel with configurable null handling | Null handling verified ("Connect null values"); panel "No data" text unverified | time-series visualization page |
| 8 | Datadog Metrics Summary is a metric list | Verified, now named Metrics Catalog | docs.datadoghq.com/graphing/metrics/summary/ |
| 9 | `agent status` is text per check | Verified in part ("Running Checks" with per-check counts) | agent-commands |
| 10 | Datadog metric retention 15 months | Wrong as stated: page says "Tags and values: 15 months", no data-point figure | data-collection-resolution-retention |
| 11 | Datadog "metric not reported in last N hours" filter | Not found on any page read | |
| 12 | Splunk shows earliest and latest event times | Verified for Cloud Index Detail; Enterprise Settings > Indexes only community threads | check-index-detail (Cloud 10.6) |
| 13 | Splunk retention silently removes old events | Verified: default deletes frozen data; size cap can freeze early | set-a-retirement-and-archiving-policy |
| 14 | Azure shows Usage by table and heartbeat-based agent status | Verified | tables/usage; tables/heartbeat |
| 15 | Azure: a healthy heartbeat does not mean every table is receiving data | Unverified. Docs instead suggest heartbeat alerts "validate that workload telemetry is flowing" and name `TimeGenerated` of the newest record as the check for a silent resource | monitor-virtual-machine-alerts; data-ingestion-time |
| 16 | Azure heartbeat is the usual heartbeat-style signal | Verified (once a minute) | tables/heartbeat |
| 17 | Elastic labels: Healthy, Offline, Unhealthy, Updating, Inactive and similar | Verified, plus Unenrolled, Uninstalled, Orphaned | monitor-elastic-agent |
| 18 | Elastic overlapping Offline vs Inactive words confuse | Unverified | |
| 19 | Perfmon sets list Running or Stopped | Part verified: API enum has five values (see section 7); console UI text unverified | ne-pla-datacollectorsetstatus |
| 20 | Perfmon counters drawn as line charts | Unverified | |
| 21 | Datadog Data Observability monitor is about warehouse tables (not Metrics Summary) | Not re-fetched [unverified] | |
| 22 | Hub sources [2], [3], [5] (blogs, Medium) and [4] (Netdata marketing) | Not re-fetched; not primary [unverified] | |
| 23 | Netdata keeps gaps as gaps with an info ribbon | Unverified (competitor marketing snippet) | |

---

## Copy (tailored to Unravis)

1. Show two separate signals per host: a recorder heartbeat ("recorder last reported") and a newest-record time per data type. Prometheus (`up` plus per-series staleness), Azure (Heartbeat plus `TimeGenerated`), Datadog (`datadog.agent.up` plus per-query no-data) and Splunk (forwarder status plus latest event) all do this.
2. Judge a type stale against the type's own expected interval times a few, plus a latency buffer, read next to the host heartbeat. Vendors use 2 min (Datadog), 5 min (Elastic), 15 min (Splunk), and Azure tells you to add latency to the window.
3. Put the number in the label sentence, as Elastic does ("at least 5 minutes").
4. Keep "no data" and "error" as different states. Grafana: No Data means the query worked and was empty; Error means it failed. Map this to "nothing recorded" versus "could not read".
5. Name the missing right, not just "denied". Splunk names `indexes_edit`, Azure lists the role per action, Prometheus says "Requires --web.enable-admin-api flag".
6. Give "cannot tell" its own state with a reason. Azure has "Unknown" with a stated cause. Perfmon has `plaUndefined`.
7. Keep a row for an empty pool with a sentence (Prometheus: "No active targets in this scrape pool.").
8. Group by scope with a count header ("3 / 3 up").
9. Explain retention with the actual number and the rule. Splunk: whole bucket rolls when its newest event reaches the age. Azure: show analytics and total retention per table.
10. Show the first and last record per type. Splunk (Cloud) and Prometheus (head min and max time) both do.

## Avoid

1. Letting a green heartbeat stand for fresh data. A live recorder with a dead data type is the case an investigator must not miss.
2. Hiding long-silent hosts or types, as Elastic does when it removes Inactive agents from the main list. Show them, greyed.
3. Implying a precise retention cut from "first record". Prometheus removes whole blocks and may lag up to two hours; Splunk freezes whole buckets; Azure may keep 31 days for a 30-day setting. Say "about".
4. Alerting on heartbeat with a window shorter than ingestion latency. Azure warns this fires on healthy VMs.
5. Using one blank area for both "no data" and "not allowed". Grafana's separate No Data and Error states show why.
6. Hiding a size cap. Splunk can drop data before the age limit; say which limit applied.
7. Using a hidden default window without saying it (Datadog Metrics Catalog 4 hours, Host List 15 minutes). Print the window next to the table.
8. Case and wording drift for the same state. The Prometheus guide writes `UP`, the source holds `up`.

## Proposed plain-word status vocabulary for Unravis

Grounded in Healthy/Up/Active/Available, Offline/Down/Missing, No data, Error, Unknown. SQL login wording is Unravis design: no vendor covers a collector-side login failure.

| Label | One-sentence why |
|---|---|
| Recording | Newest record is within the expected interval for this type (Prometheus up, Azure Available, Splunk active). |
| Behind | The recorder is alive but this type's newest record is older than its interval times k plus a latency buffer; shows lag. |
| Stopped | The recorder heartbeat is also missing for at least N minutes (Elastic "Offline", Splunk "missing", Datadog agent.up missing). Say N. |
| Gaps | Records exist but the range has holes; show count and total missing time. |
| Nothing recorded | The reader worked and found no records in this range (Grafana "No Data"). |
| Could not read | The reader failed (Grafana "Error"); show the reason on the next line. |
| Not allowed | Windows or SQL refused the login or counter; name the exact right (Splunk `indexes_edit` style). Unravis design. |
| Too many rights | CORRECTED 2026-12-08 against the code (`internal/mcp/blackbox_coverage.go`, `bbSQLSay`): the SQL login holds more rights than the recorder accepts, so SQL recording STOPPED. It is a verdict under Not allowed, not a recording state. "Login failed" and "permission" are codes under the `needs-grant` verdict, not verdicts. Unravis design. |
| Past retention | The older part was removed by the retention limit; show the limit and the rule. |
| Cannot tell | The range or state is unknown and no error occurred (Azure "Unknown", Perfmon `plaUndefined`); say why. |

## [unverified] list

- Datadog: "last reported" field and "not reported in last N hours" filter (not found). `agent status` sections beyond "Running Checks". Whether 15 months applies to data points.
- Grafana: Save & test failure texts. Panel "No data" and error-icon text. `HealthStatus` constants (fetch cut off). Whether a passing test says anything about the time range.
- Splunk Enterprise Settings > Indexes earliest/latest columns (community only). Forwarder management last phone-home field and interval (search-answer only).
- Elastic: "Last activity" definition. Unenrollment timeout default empty. That Offline versus Inactive confuses users. Last-activity colouring or counts at the top of the list.
- Perfmon: console column names and wording, whether Running implies counters are written, chart type.
- Prometheus: case of state labels in the live UI. Scrape duration column label.
- Azure: that a healthy heartbeat can hide a dead table (not stated; docs point the other way).
- Hub sources [1] to [5] (not re-fetched), Netdata gap ribbon claim.
- All quotes are as returned by WebFetch's extraction, not diffed against the raw page.
