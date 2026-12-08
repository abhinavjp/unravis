# Research C-service-state (hub battle 24)

> Source: Runner Hub research battle 24, 8 Dec 2026. Two Claude researchers and a Claude judge, hub web evidence (search snippets, not full pages). Hub confidence: **low**. Complete: true; grounded: true. Cost about $0.1701 (estimated). Treat every claim as a lead to check against the primary page; anything marked [unverified] stays unverified. Hub output is never trusted without checking (owner rule 2026-11-19).

## Question

How do comparable tools show Windows service state over time (running, stopped, paused, pending, restart count, time of each change)? Cover Datadog windows_service, Grafana State timeline and Status history panels with windows_exporter service collector, Zabbix, Nagios, PRTG, SCOM, Azure Monitor, Windows Event Log service control manager events 7036 and 7034. Specifically: step-line or state-timeline charts, restart markers, how many services are sensible by default, what a service-state collector costs per sample, and what they avoid recording (paths, command lines, accounts). Primary sources only (vendor docs, product docs, specs, source code); cite each claim with a URL; mark anything you cannot verify as [unverified]; give product versions and dates. Today is 2026-12-08. Context: a Windows server flight recorder called Unravis draws Perfmon-style charts (Blackbox charts) for an investigator who is a first-time reader; answer for how comparable tools do it so we can copy what works and avoid what confuses. For each tool say: what is shown, which chart type, what the first screen says in plain words, how gaps and 'no data' are shown, and one thing that confuses new users.

## Judge synthesis

# Windows service state over time: how comparable tools show it (final merged document)

**Date:** 2026-12-08. **Basis:** merge of Stage 1 and Stage 2, with Stage 2 as the validated version.

## Read this first

- **The task asked for primary sources only. The evidence does not meet that.** Only Datadog's integration page [1] and a Grafana dashboard listing [2] are vendor sources. Only a GitHub issue title [4] is product-adjacent.
- **Most of the grid is [unverified].** Cells for Zabbix, Nagios, PRTG, SCOM, Azure Monitor, Grafana panel behaviour and Microsoft event IDs are not sourced, and I have not filled them from memory. Do not treat this as a finished survey.
- **No product version or release date could be sourced for any tool.** All are [unverified].
- **Sources [3] and [5] are secondary blogs.** I use them only for narrow claims. Stage 2 section 1.
- **Sources [6]–[8] and [10] are Unravis's own pull requests.** They are internal context, not comparable-tool evidence. Stage 2 section "Added".

## 1. What the sources establish

### Datadog `windows_service` (Stage 1 and 2, section 1; confirmed in Stage 2 validation)
- It emits one gauge, `windows_service.status`. Values: 0 = running, 1 = pending or paused, 2 = stopped, 3 = unknown or not found [1].
- Pending and paused share one value, so "starting up" and "deliberately paused" look the same [1].
- "Not found" shares a value with "unknown", so an uninstalled service looks like an unreadable one [1].
- Healthy is 0 and worse is higher. This is my inference from the value ordering, not a Datadog statement. Stage 2 labelled it this way, and I sided with Stage 2.
- A numeric enum per service suits a step line or state band. This is an inference.
- The default widget, gap rendering, and any restart count are [unverified].

### Grafana with windows_exporter (Stage 2, section 1)
- The community dashboard "Windows Services & Processes" uses Prometheus as its data source, fed by windows_exporter [2].
- Stage 1 said it was "published as a ready-made services view". I sided with Stage 2: [2] supports only the data-source line.
- Panel types, value mappings, and State timeline versus Status history usage are [unverified].
- Issue #938 is titled "Current implementation of the `*_state` metric might be suboptimal from a dashboard / storage perspective" [4]. The body says the author hit "a few issues" with the current metrics and Grafana [4]. The specifics are [unverified].
- A likely cause is one 0/1 series per state, which multiplies series count. This is [unverified]. Stage 1 stated it as a recollection and Stage 2 kept it [unverified]; I agree.

### Zabbix, Nagios, PRTG, SCOM, Azure Monitor (Stage 2, section 1)
- Maple [3] names Zabbix, Prometheus with windows_exporter, and the OpenTelemetry Collector as open source. It is secondary and says nothing about how they draw service state.
- For Nagios, PRTG, SCOM and Azure Monitor the evidence has nothing. Everything is [unverified].

### Windows Event Log (Stage 2, section 1)
- The System log holds events from the "Service Control Manager" source, which records service starts and more [5]. [5] is a how-to blog, not Microsoft documentation.
- The following is from background knowledge and all [unverified]:
  - 7036: "The X service entered the running/stopped state". It gives the time of each change and no count.
  - 7034: "terminated unexpectedly. It has done this N time(s)". It is the nearest thing to a crash marker with a count.
  - 7031/7032: recovery actions.
  - 7040: start-type change.
  - 7045: service installed. It includes the image path and account. This is why Unravis should avoid copying it.

### Built-in Windows (Stage 2, section 1)
- The Services console shows current state only. It has no change history and no compare-over-time [9]. [9] is a secondary source. This explains why a flight recorder is needed.

## 2. Per-tool grid

Only cells with citations are verified. Everything else is [unverified]. (Stage 2, section 2.)

| Tool | What is shown | Chart type | First screen, plain words | Gaps / no data | New-user confusion |
|---|---|---|---|---|---|
| Datadog windows_service | Status code 0/1/2/3 per service [1] | [unverified] | [unverified] | [unverified] | Pending and paused merged; unknown and not found merged; 0 means healthy [1] |
| Grafana + windows_exporter | Services and processes dashboard on Prometheus data [2] | [unverified] | [unverified] | [unverified] | `*_state` metric shape is a known pain point [4] |
| Zabbix | [unverified] | [unverified] | [unverified] | [unverified] | [unverified] |
| Nagios | [unverified] | [unverified] | [unverified] | [unverified] | [unverified] |
| PRTG | [unverified] | [unverified] | [unverified] | [unverified] | [unverified] |
| SCOM | [unverified] | [unverified] | [unverified] | [unverified] | [unverified] |
| Azure Monitor | [unverified] | [unverified] | [unverified] | [unverified] | [unverified] |
| Event Log (SCM) | Service control events [5]; per-event IDs [unverified] | Event list | [unverified] | No event means no change, not "no data" (inference) | Events show transitions only, so "current state" means the latest event per service (inference) |
| Services console | Current state only [9] | None | Current state | No history [9] | Cannot see what changed or when [9] |

## 3. Cross-cutting questions

**Step line or state timeline?**
- The only sourced shape is a numeric enum per service [1]. That fits either.
- Design judgement, not a sourced finding: use one row per service, a colour per state, and a word legend.
- Blackbox already has "Latest compared" and "Everything" views and scale-word tooltips [6]. [6] gave only a snippet, so reusing them is a design choice. (Stage 2, section 3.)

**Restart markers.**
- The sourced restart signal is the Event Log [5]. The 7034 count is [unverified].
- Datadog's gauge has no restart count [1].
- Restarts can be derived from stopped → running, or from 7034 followed by 7036 [unverified].
- Proposal: a thin vertical tick on the service row, with a tooltip such as "stopped unexpectedly, then started".

**How many services by default.**
- No sourced default exists. A Windows server commonly has a hundred or more services [unverified].
- Proposal: show automatic-start services and any that changed in the window. Collapse the rest.

**Cost per sample.**
- Nothing in the evidence quantifies it. Any figure is [unverified].
- Issue #938 raises a storage concern about state emission [4].
- Unravis should benchmark its own collector. Store changes plus a periodic heartbeat, and record the measured cost.

**What tools avoid recording.**
- The evidence does not say. Datadog's documented gauge is only a status code [1].
- Paths, command lines and accounts are service configuration, not status. Event 7045 carries them [unverified].
- Recommendation for Unravis, not a finding about these tools: record name, display name, state and timestamp only.

## 4. Recommendation for Unravis

These are design choices, not findings about other tools. (Stage 2, section 4, with Stage 1's wording where noted.)

1. **Data shape.** One series per service with a small enum: running, stopped, paused, start pending, stop pending, continue pending, pause pending, unknown, not found. Keep pending and paused separate, and "not found" separate from "unknown" [1]. Avoid one 0/1 series per state, the suspected problem in [4] [unverified].
2. **Orientation.** Do not plot healthy as 0 on a numeric axis [1]. Use colour bands with word labels.
3. **First-screen sentence.** For example: "42 services monitored. 3 changed state in this window. 1 stopped unexpectedly." The phrasing is mine, not copied from any tool.
4. **Gaps.** Draw "no data" as hatched grey, never as "stopped". Event-only tools cannot tell the two apart [unverified].
5. **Restarts.** Show derived ticks with the time of each change in the tooltip. Use 7034 and 7036 as a cross-check once confirmed against Microsoft documentation [unverified].
6. **Defaults.** Show changed and automatic-start services first. Fold the rest.
7. **Privacy.** Record names, states and times only.

## 5. What is still needed

- **Datadog:** Windows service monitor and widget docs.
- **Grafana:** State timeline and Status history panel docs. windows_exporter `service` collector docs and source.
- **Zabbix:** Windows service templates and the `service.info` key.
- **Nagios:** `check_nt` and NSClient++ service checks.
- **PRTG:** Windows service sensor and its status colours.
- **SCOM:** Windows Service monitor and health states.
- **Azure Monitor:** Windows event collection through a data collection rule, and the Event table.
- **Microsoft:** Service Control Manager event reference for 7034, 7036, 7031, 7032, 7040 and 7045.
- Product versions and release dates for every tool.
- Measured collector cost per sample.
- Full text of windows_exporter issue #938.

## Sources

[1] https://docs.datadoghq.com/integrations/windows-service/
[2] https://grafana.com/grafana/dashboards/13262-services-processes/
[3] https://maple.dev/guides/windows-server-monitoring/
[4] https://github.com/prometheus-community/windows_exporter/issues/938
[5] https://getquicktechsupport.com/blog/how-to-see-which-windows-services-are-starting-or-stopping
[6] https://github.com/abhinavjp/unravis/pull/25
[7] https://github.com/abhinavjp/unravis/pull/417
[8] https://github.com/abhinavjp/unravis/pull/230
[9] https://www.makeuseof.com/track-windows-service-changes-with-this-free-tool/
[10] https://github.com/abhinavjp/unravis/pull/355

(Sources [7], [8] and [10] are listed as Stage 2 gave them. The sections above cite only [6] from the Unravis set.)

## Sources the hub cited

- {"n":1,"title":"Windows Services","url":"https://docs.datadoghq.com/integrations/windows-service/","snippet":"windows_service.status&lt;br&gt;(gauge); The status of the Windows service: <strong>0 = running, 1 = pending or paused, 2 = stopped</strong>, 3 = unknown or not found."}
- {"n":2,"title":"Windows Services & Processes | Grafana Labs","url":"https://grafana.com/grafana/dashboards/13262-services-processes/","snippet":"Prometheus is used as the data source, which stores data <strong>collected</strong> from &quot;<strong>windows</strong>_exporter&quot;."}
- {"n":3,"title":"Windows server monitoring tools and what to watch | Maple","url":"https://maple.dev/guides/windows-server-monitoring/","snippet":"<strong>Zabbix</strong>, Prometheus <strong>with windows</strong>_exporter and the OpenTelemetry Collector are open source."}
- {"n":4,"title":"Current implementation of the \"*_state\" metric might be suboptimal from a dashboard / storage perspective · Issue #938 · prometheus-community/windows_exporter ·","url":"https://github.com/prometheus-community/windows_exporter/issues/938","snippet":"I have been playing <strong>with the windows</strong>_<strong>exporter</strong> metrics and Grafana for a while now and I have come across a few issues with the current…"}
- {"n":5,"title":"Windows Service Start and Stop History | GetQuickTechSupport","url":"https://getquicktechsupport.com/blog/how-to-see-which-windows-services-are-starting-or-stopping","snippet":"Navigate to: Windows Logs → System Step 3 Look for events generated by: <strong>Service Control</strong> Manager This component records: Service starts…"}
- {"n":6,"title":"Blackbox charts: close the gaps against the prototype by shahnachiketdipak-coder · Pull Request #25 · abhinavjp/unravis · GitHub","url":"https://github.com/abhinavjp/unravis/pull/25","snippet":"What: Scale words: Even steps / Times-10 steps, each with a tooltip. · <strong>Latest compared and Everything views</strong>."}
- {"n":7,"title":"Blackbox: timeline reads SQL, HTTP queue, IIS worker and TCP groups (B11 slice 2a) by shahnachiketdipak-coder · Pull Request #417 · abhinavjp/unravis · GitHub","url":"https://github.com/abhinavjp/unravis/pull/417","snippet":"What and why: <strong>HTTP.sys request queues (per pool) and IIS worker active requests/threads: Windows counter names</strong>."}
- {"n":8,"title":"Blackbox charts: show the SQL service's samples (BL-546) by shahnachiketdipak-coder · Pull Request #230 · abhinavjp/unravis · GitHub","url":"https://github.com/abhinavjp/unravis/pull/230","snippet":"Nothing ran against a real SQL <strong>Server</strong> or a real <strong>Windows</strong> recorder. Demo data and fakes only."}
- {"n":9,"title":"Windows keeps changing its services behind your back, and this free tool catches it in the act","url":"https://www.makeuseof.com/track-windows-service-changes-with-this-free-tool/","snippet":"Tool: <strong>Services</strong> console; Built in: Yes; Change history: No; <strong>Compare over time</strong>: No"}
- {"n":10,"title":"Unravis Lite: Blackbox-only charts viewer by abhinavjp · Pull Request #355 · abhinavjp/unravis · GitHub","url":"https://github.com/abhinavjp/unravis/pull/355","snippet":"<strong>Unravis Lite: a Blackbox-only viewer for servers</strong> that run only the Blackbox service."}
- {"n":11,"title":"feat(telemetry): inventory Windows sources with explicit missing evidence by jR4dh3y · Pull Request #181 · i-got-this-faa/device-audit · GitHub","url":"https://github.com/i-got-this-faa/device-audit/pull/181","snippet":"The existing 19 October HP Victus <strong>Windows</strong> 11 Home Single Language 25H2 x64 <strong>evidence</strong> is preserved unchanged."}
- {"n":12,"title":"Research T1 provider evidence for `datadog:application-key` (#575) · Issue #645 · redact-secret/redact-secret · GitHub","url":"https://github.com/redact-secret/redact-secret/issues/645","snippet":"<strong>Source</strong> found. A provider-domain (or RFC) source meeting the bar above is recorded with: URL, a short exact quote, observedAt, the…"}
- {"n":13,"title":"Research T1 provider evidence for `datadog:api-key` (#575) · Issue #644 · redact-secret/redact-secret · GitHub","url":"https://github.com/redact-secret/redact-secret/issues/644","snippet":"The comment records the caveats (v1-<strong>only</strong> schema constraint; the rendered docs do not print the constraint) and one <strong>source</strong> that could not…"}
- {"n":14,"title":"Document bounded Datadog notebook investigations for recurring faults · Issue #3896 · quadseven/loom · GitHub","url":"https://github.com/quadseven/loom/issues/3896","snippet":"The record distinguishes observed facts from hypotheses and links the <strong>issue</strong>, relevant pull requests, and exact <strong>evidence windows or source</strong>…"}
- {"n":15,"title":"Changelog - Evidence Docs","url":"https://docs.evidence.dev/changelog","snippet":"Track the latest updates and improvements to <strong>Evidence</strong> · Connect your <strong>Datadog</strong> monitoring and analytics data to Evidence."}
