# Research D-coverage-table (hub battle 25)

> Source: Runner Hub research battle 25, 8 Dec 2026. Two Claude researchers and a Claude judge, hub web evidence (search snippets, not full pages). Hub confidence: **low**. Complete: false; grounded: false. Cost about $0.179 (estimated). Treat every claim as a lead to check against the primary page; anything marked [unverified] stays unverified. Hub output is never trusted without checking (owner rule 2026-11-19).

## Question

How do comparable tools show data coverage and freshness: what is recorded, first and last record, lag, gaps, stale, retention limits and permission verdicts? Cover Prometheus targets and TSDB status pages, Grafana data source health and Explore, Datadog Metrics Summary and Agent status, Splunk data inputs and index health, Azure Monitor workspace usage and data collection health, Elastic Fleet agent status, Windows Performance Monitor Data Collector Sets status. Specifically: one table per host and data type, how stale is decided (heartbeat versus per-type), plain-word status labels, and how a retention limit or a missing permission is explained to a first-time reader. Primary sources only (vendor docs, product docs, specs, source code); cite each claim with a URL; mark anything you cannot verify as [unverified]; give product versions and dates. Today is 2026-12-08. Context: a Windows server flight recorder called Unravis draws Perfmon-style charts (Blackbox charts) for an investigator who is a first-time reader; answer for how comparable tools do it so we can copy what works and avoid what confuses. For each tool say: what is shown, which chart type, what the first screen says in plain words, how gaps and 'no data' are shown, and one thing that confuses new users.

## Judge synthesis

# Data coverage and freshness in comparable tools: guidance for Unravis Blackbox charts

Date: 2026-12-08. This is the merged final of the research pipeline.

## 0. Read first: what is and isn't established

- **Per-tool facts for the seven named tools are not sourced.** The tools are Prometheus, Grafana, Datadog Agent and Metrics Summary, Splunk, Azure Monitor, Elastic Fleet and Perfmon Data Collector Sets. No evidence in the pipeline covers them, and there are no versions or dates for any of them. Every claim about them below is **[unverified]** recall. Treat it as a checklist of pages to confirm, not as findings. (Stage 2 §0, §3)
- **Stage 1 is only partly visible.** The earlier document was trimmed. Only its source list [1]–[5] and its gap-handling fragment survive. I sided with Stage 2's validated reading of those sources. (Stage 2 "Validation notes")
- **Stage 2 correction kept.** The Datadog Data Observability monitor [1][11] covers warehouse tables, not Metrics Summary or Agent status. It stays out of the Datadog Agent row. (Stage 2 "Validation notes")
- **Source quality.** [2], [3] and [5] are vendor blogs or a Medium post. [4] is a competitor's marketing page with a truncated snippet. Only [1][11][12][13][15] are vendor documentation. [14] is a Datadog product page. [6]–[10] are Unravis's own pull requests and release page.

## 1. What the sources support

1. **Freshness can be derived from metadata.** Datadog reads row count and freshness from warehouse system metadata (for example INFORMATION_SCHEMA) "when available" [1]. Lesson for Unravis: say when the range cannot be determined. (Stage 2 §1.1)
2. **One monitor can cover several signals.** The Datadog monitor handles freshness, row count, column-level metrics, custom SQL and failed or long-running jobs [11]. (Stage 2 §1.2)
3. **Freshness is a standard quality dimension.** It is tracked next to volume, schema and column statistics, against static or historical baselines [2][3]. These are secondary sources. (Stage 2 §1.3)
4. **Freshness can be a per-type number.** `freshness_seconds = current_timestamp - max(event_time)` [5]. This is the age of the newest record, not a collector heartbeat. It is a blog formula, not a product spec. (Stage 2 §1.4)
5. **Netdata says it keeps gaps as gaps.** It also says an info ribbon reports the gaps found when data is aggregated into charts [4]. This is vendor-reported and the snippet is truncated. It says nothing about how Grafana, Datadog or others draw gaps. (Stage 2 §1.5)

## 2. What Unravis already has

These come from the project's own pull requests, so they are not independent verification. (Stage 2 §2)
- **Coverage matrix.** A docs-only matrix says what the Blackbox records for SQL Server, Redis, Mongo, IIS/HTTP.sys and .NET/API [6]. It shows no per-host freshness.
- **"What happened" view.** It has a timeline, a list, Windows events by log, level and ID, and recording health. Dumps and restarts are drawn on the charts [7].
- **Chart notes.** Series cover and units, an audit-diamond hint, a "range-unknown lane note" and a "partial note" [9]. These already look like the states the table in §4 needs.
- **SQL samples.** They are read from files and drawn in a group called "SQL Server: deeper checks" [10].
- **Release.** The latest release in the evidence is v0.1.0-rc.64 [8]. Its date is not shown.

The open work is to make recording health, "range unknown" and "partial" into one consistent per-host, per-data-type table.

## 3. Per-tool checklist (all **[unverified]** unless cited)

Each row covers what is shown and the chart type, the first screen in plain words, how gaps and "no data" appear, and one point that confuses new users. "Not retrieved" means no source exists, so I did not guess. (Stage 2 §3, with gaps filled from recall, flagged)

| Tool | Shown / chart type | First screen in plain words | Gaps / no data | Confuses new users |
|---|---|---|---|---|
| Prometheus Targets and TSDB status | Targets: table with state, last scrape, duration and error. TSDB status: head stats and top-cardinality tables, with no time chart **[unverified]** | Not retrieved | Failed scrapes leave gaps. A stale marker ends a series **[unverified]** | "Up" means the last scrape worked, not that every metric is recent **[unverified]** |
| Grafana data source health and Explore | "Save & test" gives a pass/fail banner. Explore draws time series and tables **[unverified]** | Not retrieved | "No data" panel, with configurable null handling **[unverified]** | A passing test shows connectivity only, not that the chosen range has data **[unverified]** |
| Datadog Metrics Summary and Agent status | Metrics Summary is a metric list. `agent status` is text per check **[unverified]** | Not retrieved | Not retrieved | Not retrieved |
| Splunk data inputs and index health | Inputs list, index sizes, earliest and latest event times, retention settings **[unverified]** | Not retrieved | Not retrieved | Retention silently removing old events **[unverified]** |
| Azure Monitor workspace usage and data collection health | Usage by table, and heartbeat-based agent status **[unverified]** | Not retrieved | Not retrieved | A healthy heartbeat doesn't mean every table is receiving data **[unverified]** |
| Elastic Fleet agent status | Agent list with Healthy, Offline, Unhealthy, Updating, Inactive and similar labels **[unverified]** | Not retrieved | Not retrieved | Overlapping words, such as Offline versus Inactive **[unverified]** |
| Windows Perfmon Data Collector Sets | Set list with Running or Stopped. Counters drawn as line charts **[unverified]** | Not retrieved | Not retrieved | "Running" may not mean counters are being written **[unverified]** |
| Netdata (reference only) | Time-series charts with an info ribbon about gaps [4] | Not retrieved | Gaps kept as gaps, with a ribbon [4] | Not retrieved |

## 4. How stale is decided: heartbeat versus per-type

- **Heartbeat-style** asks whether the collector reported recently. Azure Monitor's heartbeat and Prometheus `up` are the usual examples **[unverified]**. The sources contain no evidence on this. (Stage 2 §4)
- **Per-type** asks how old the newest record of each type is [5]. [1] gives a metadata-derived variant with a "when available" caveat.
- **Recommendation (design judgment, not sourced):** decide stale per data type, and show the collector heartbeat separately as context. A live collector with a dead counter group is the case an investigator must not miss. [1] and [5] do not test this on host telemetry. (Stage 2 §4)

## 5. Proposed Unravis table: one per host and data type

The columns are derived from the definitions above, not copied from any tool. (Stage 2 §5)

| Column | Meaning | Basis |
|---|---|---|
| Host / data type | One row each | Design choice |
| First record, last record | Oldest and newest timestamps | `max(event_time)` idea [5] |
| Lag | Report time minus last record | [5] |
| Gaps | Count and total missing time in the window | Gap reporting as in Netdata [4] |
| Status | One plain word from the list below | Design choice |
| Why | One sentence, covering retention and permission cases | Design choice |

**Status words (my proposal, not taken from any tool):**
- **Current**
- **Behind**: lag is over the expected interval.
- **Stopped**: no new records while the collector still reports.
- **Gaps**: data is present but has holes.
- **Not collected**
- **Not allowed**: a permission verdict.
- **Expired**: past the retention limit.
- **Range unknown**: matches the lane note in [9] and the "when available" caveat in [1].

**Retention and permission verdicts** should be a label plus a sentence, never a missing line. The wording below is my own and is not sourced.
- Retention: "Older than 7 days, removed by the retention setting."
- Permission: "Windows denied access to this counter, so nothing was recorded."

**Avoid:**
- Treating "connected" or "running" as "has data".
- Showing blank space for both "no data" and "not allowed".
- Using overlapping words such as Offline and Inactive.

These three points come from the unverified confusion column in §3, so confirm them against the primary docs before relying on them.

## 6. Risks and open questions

- **Recall risk.** §3 rests on recall. Confirm each cell against the primary docs for the exact product version before copying any behavior. (Stage 2 §6)
- **Gaps versus no data.** [4] shows one way to keep them distinct. I have not confirmed how Grafana, Prometheus or Perfmon draw the two.
- **Metadata dependence.** Unravis must define what it shows when the first and last record can't be determined. [9] is a start.
- **Single-source reliance.** The gap claim [4] comes from a competitor's marketing page.

## 7. Next step: close the evidence gap

Fetch the primary vendor pages, with product version and date, and replace every "Not retrieved" and **[unverified]** cell. Priority order (Stage 2 §7):
1. Elastic Fleet status definitions.
2. Azure Monitor heartbeat and usage docs.
3. Prometheus targets and stale markers.
4. Splunk index earliest/latest and retention.
5. Datadog Agent status and Metrics Summary.
6. Perfmon Data Collector Set status.
7. Grafana "No data" handling.

## Sources

- [1] https://docs.datadoghq.com/monitors/types/data_observability/?tab=freshness
- [2] https://fluxtail.io/blog/data-observability-platforms
- [3] https://kestra.io/resources/data/data-pipeline-monitoring-tools
- [4] https://www.netdata.cloud/blog/netdata-vs-datadog-dynatrace-instana-grafana/
- [5] https://medium.com/@manik.ruet08/monitoring-data-freshness-across-large-analytics-platforms-5632fd0e5722
- [6] https://github.com/abhinavjp/unravis/pull/499
- [7] https://github.com/abhinavjp/unravis/pull/25
- [8] https://github.com/abhinavjp/unravis/releases/tag/v0.1.0-rc.64
- [9] https://github.com/abhinavjp/unravis/pull/24
- [10] https://github.com/abhinavjp/unravis/pull/230
- [11] https://docs.datadoghq.com/monitors/types/data_observability/
- [12] https://docs.datadoghq.com/data_observability/
- [13] https://docs.datadoghq.com/api/latest/data-observability/
- [14] https://www.datadoghq.com/products/observability/data-observability/
- [15] https://docs.datadoghq.com/data_observability/jobs_monitoring/

## Sources the hub cited

- {"n":1,"title":"Data Observability Monitor","url":"https://docs.datadoghq.com/monitors/types/data_observability/?tab=freshness","snippet":"<strong>Datadog collects metrics such as row count and freshness from warehouse system metadata</strong> (for example, INFORMATION_SCHEMA) when available."}
- {"n":2,"title":"Data Observability Platforms: Capabilities and Selection Guide","url":"https://fluxtail.io/blog/data-observability-platforms","snippet":"<strong>Quality Monitoring covers freshness, row count, and column statistics</strong> with static or historical baselines."}
- {"n":3,"title":"Data Pipeline Monitoring Tools: Guide to Data Health | Kestra","url":"https://kestra.io/resources/data/data-pipeline-monitoring-tools","snippet":"<strong>Data</strong> observability, on the other hand, extends this to the <strong>health</strong> of the data within the pipeline, tracking freshness, volume, schema…"}
- {"n":4,"title":"Dynatrace vs Datadog vs Instana vs Grafana vs Netdata!","url":"https://www.netdata.cloud/blog/netdata-vs-datadog-dynatrace-instana-grafana/","snippet":"They are maintained as gaps and when data are aggregated into charts, the <strong>info ribbon provides information about the gaps encountered on</strong>…"}
- {"n":5,"title":"Monitoring Data Freshness Across Large Analytics Platforms | by Manik Hossain | Medium","url":"https://medium.com/@manik.ruet08/monitoring-data-freshness-across-large-analytics-platforms-5632fd0e5722","snippet":"Instead of ad hoc SQL checks, treat <strong>freshness</strong> as a time-series <strong>metric</strong>: Example: freshness_seconds = current_timestamp - max(event_time)…"}
- {"n":6,"title":"Blackbox coverage matrix and gaps (docs only) by abhinavjp · Pull Request #499 · abhinavjp/unravis · GitHub","url":"https://github.com/abhinavjp/unravis/pull/499","snippet":"Adds docs/<strong>blackbox/COVERAGE</strong>-MATRIX.md: what the Blackbox records for SQL Server (against Brent Ozar-style areas), Redis, Mongo, IIS/HTTP.sys, .NET/API…"}
- {"n":7,"title":"Blackbox charts: close the gaps against the prototype by shahnachiketdipak-coder · Pull Request #25 · abhinavjp/unravis · GitHub","url":"https://github.com/abhinavjp/unravis/pull/25","snippet":"What: <strong>What happened view: timeline, list, Windows events by log/level/ID, recording health</strong>. Dumps and restarts also drawn on the charts."}
- {"n":8,"title":"Release v0.1.0-rc.64 · abhinavjp/unravis · GitHub","url":"https://github.com/abhinavjp/unravis/releases/tag/v0.1.0-rc.64","snippet":"Contribute to abhinavjp/<strong>unravis</strong> development by creating an account on GitHub. This commit was created on GitHub.com and signed with GitHub’s…"}
- {"n":9,"title":"Charts series cover and units, audit diamond hint, range-unknown lane note (BL-146, BL-041, BL-048) by shahnachiketdipak-coder · Pull Request #24 · abhinavjp/un","url":"https://github.com/abhinavjp/unravis/pull/24","snippet":"Live checks: BL-146, open <strong>charts</strong> on a real <strong>Blackbox</strong> and look for the partial note; BL-041, hover the API audit lane head on a live case; BL-048, a…"}
- {"n":10,"title":"Blackbox charts: show the SQL service's samples (BL-546) by shahnachiketdipak-coder · Pull Request #230 · abhinavjp/unravis · GitHub","url":"https://github.com/abhinavjp/unravis/pull/230","snippet":"This reads those files and draws them in the <strong>Blackbox Charts</strong> view, group SQL Server: deeper checks: requests and blocking, wait deltas, schedulers…"}
- {"n":11,"title":"Data Observability Monitor","url":"https://docs.datadoghq.com/monitors/types/data_observability/","snippet":"<strong>Monitor</strong> freshness, row count, column-level metrics, and custom SQL queries across your <strong>data</strong> warehouses, as well as failed or long-running…"}
- {"n":12,"title":"Data Observability Overview","url":"https://docs.datadoghq.com/data_observability/","snippet":"<strong>Data Observability Monitor DOCUMENTATION</strong> more more Datadog Brings Observability to Data teams by Acquiring Metaplane BLOG more more…"}
- {"n":13,"title":"Data Observability","url":"https://docs.datadoghq.com/api/latest/data-observability/","snippet":"<strong>Datadog</strong>, the leading service for cloud-scale <strong>monitoring</strong>. For AI agents: A markdown version of this page is available at…"}
- {"n":14,"title":"Data Observability | Datadog","url":"https://www.datadoghq.com/products/observability/data-observability/","snippet":"<strong>Data Observability</strong> is available in all AP, EU, and US data centers. Detect, resolve, and optimize data quality and pipeline issues before they…"}
- {"n":15,"title":"Data Observability: Jobs Monitoring","url":"https://docs.datadoghq.com/data_observability/jobs_monitoring/","snippet":"…CI/CD DOCUMENTATION more more <strong>Data Observability Monitor DOCUMENTATION</strong> more more Ensure trust across the entire data life cycle with…"}
