# C-service-state-primary: primary-source check of the hub note (BL-1008)

Date read: 2026-12-08 (all pages fetched in full that day with WebFetch; page text was reduced by a small model, so each quote is marked and the page should be opened before a number is relied on in public text). This note checks `C-service-state.md` (hub battle 24, confidence low). It answers: how to read Windows service state cheaply, what the SCM events say, and how Datadog, windows_exporter, Grafana, Zabbix and PRTG show service state.

Legend: **V** = verified on a primary page read today. **[unverified]** = not seen on a primary page. **Wrong** = the hub note says something the primary page contradicts.

## 1. Microsoft: reading service state

| Claim | Status | Source and date |
|---|---|---|
| `QueryServiceStatusEx` with `SC_STATUS_PROCESS_INFO` returns a `SERVICE_STATUS_PROCESS`; buffer at most 8 KB; handle needs only `SERVICE_QUERY_STATUS`. | V | https://learn.microsoft.com/en-us/windows/win32/api/winsvc/nf-winsvc-queryservicestatusex (page updated 2025-07-01) |
| It returns "the most recent service status information reported to the service control manager". A service that just changed may not have updated the SCM yet. So a round can lag a change by a moment; it is not a live truth. | V (quote from page) | same |
| The process id is valid for running, pause-pending, paused and continue-pending; "may not be valid" for start-pending and stop-pending; "never valid" for stopped. | V | same |
| `SERVICE_STATUS_PROCESS` fields: type, current state, controls accepted, Win32 exit code, service-specific exit code, check point, wait hint, process id, service flags. **No timestamp and no restart counter.** State numbers: stopped 1, start-pending 2, stop-pending 3, running 4, continue-pending 5, pause-pending 6, paused 7. | V | https://learn.microsoft.com/en-us/windows/win32/api/winsvc/ns-winsvc-service_status_process (updated 2024-02-22) |
| `EnumServicesStatusEx` (SCM handle with `SC_MANAGER_ENUMERATE_SERVICE`) lists every service with the same status structure. Buffer at most 256 KB per call, resume handle for the rest. A service the caller has no `SERVICE_QUERY_STATUS` right to is "silently omitted". | V | https://learn.microsoft.com/en-us/windows/win32/api/winsvc/nf-winsvc-enumservicesstatusexw (updated 2025-07-01) |
| Default rights: local authenticated users (including LocalService and NetworkService) get `SC_MANAGER_CONNECT`, `SC_MANAGER_ENUMERATE_SERVICE` on the SCM and `SERVICE_QUERY_STATUS`, `SERVICE_QUERY_CONFIG`, `SERVICE_INTERROGATE` on a service. LocalSystem has them too. So the recorder (LocalSystem) needs no extra grant for a default service. A service whose security descriptor was changed can still deny it: then it is "unreadable", which must not be drawn as stopped. | V | https://learn.microsoft.com/en-us/windows/win32/services/service-security-and-access-rights (updated 2025-03-11) |
| `NotifyServiceStatusChange` exists (push when a service changes status; needs `SERVICE_QUERY_STATUS`, or `SC_MANAGER_ENUMERATE_SERVICE` for created or deleted services). | V that it exists and its rights; its cost and its fit with a 15 s round are [unverified] | access-rights page above |
| Cost of one call. **Microsoft publishes no cost figure for any of these calls.** | V (absence) | the three pages above state none |

Consequence: the "about 1 ms a round" target cannot be argued from documentation. It must be measured (see spec REQ and plan). Two read shapes exist: (a) open the SCM once, `OpenService` plus `QueryServiceStatusEx` per watched name (about 10 calls, no 64 KB list); (b) one `EnumServicesStatusEx` for all services (one call, but it returns every service, about 100 to 250 on a server, with strings). Which is cheaper is **[unverified]** until measured on Windows. The repo already does both: (a) in `internal/blackbox/facts_windows.go:176` (hourly, uses `mgr.Service.Query`), (b) in `internal/blackbox/resolve_map_windows.go` `enumServiceProcs` (names and PIDs of running services only, 64 KB buffer).

## 2. Service Control Manager events

Source read: https://geoffchappell.com/studies/windows/win32/services/scm/events/eventlog.htm (a reverse-engineering site, not Microsoft; used only for the table of IDs and insertion strings) and the Microsoft archive page for 7034 https://learn.microsoft.com/en-us/archive/technet-wiki/1363.windows-server-2008-event-id-7034-service-stop-operations (updated 2024-01-17; labelled Windows Server 2008).

| ID | Level | Text (shortened) | Insertion strings | Status |
|---|---|---|---|---|
| 7036 | Information | "The X service entered the Y state." | service, state | V on Chappell; Microsoft page not found [unverified as Microsoft text] |
| 7034 | Error | "The X service terminated unexpectedly. It has done this N time(s)." (symbolic name `EVENT_SERVICE_CRASH_NO_ACTION`) | service, times failed | V on Microsoft archive page (Server 2008) and Chappell |
| 7031 | Error | same, plus the corrective action and delay | service, times failed, delay, action | V on Chappell; Microsoft 7031 archive page was found by search but not read in full |
| 7032 | Error | the corrective action itself failed | action, service, error | V on Chappell |
| 7040 | Information | start type changed from A to B | service, old, new, plus a SID not shown in the text | V on Chappell |
| 7045 | n/a | "service installed" | **image path and account** | **[unverified]**: not on the Chappell page. The hub note's claim that 7045 carries path and account is plausible but was not seen. |

Findings:
- The "N time(s)" in 7034 and 7031 is a failure count kept by the SCM (a count, not a time). The hub note was right that it is "the nearest thing to a crash marker with a count". It only exists when the service crashed; a normal stop and start gives only 7036.
- None of the shown texts holds an image path. 7040 carries a SID as a hidden parameter.
- 7034 and 7031 carry the service name in the text. The repo's `events` group stores **numbers only, never message text** (`internal/blackbox/events.go:12`), so it cannot say which service crashed. The state recorder is therefore the only place a service name is tied to a crash. Reading the 7034 count through the events group is **not** possible without breaking the numbers-only rule (decision and non-goal in the spec).
- The hub note said events 7034/7036 give "time of each change". True for the event log, but those events are not in the repo's allow-list today (`eventsAllowlist`, `internal/blackbox/events.go:39`): no Service Control Manager provider is listed. [verified by reading the file]

## 3. Comparable tools

| Tool | What is shown (verified) | Chart type | Gaps and "no data" | Confusing for a new user | Source and date |
|---|---|---|---|---|---|
| Datadog `windows_service` | Service check `windows_service.state`: OK running, CRITICAL stopped, UNKNOWN unknown, WARNING any other state. Gauge `windows_service.status`: 0 running, 1 pending or paused, 2 stopped, 3 unknown or not found. **Also** `windows_service.state` (gauge, "sum by state"), `windows_service.uptime` (seconds) and `windows_service.restarts` (count of restarts of the host process), collected automatically from Agent 7.74. Service list by name or case-insensitive regex; `ALL` allowed; `startup_type` filter (Agent 7.41+); `trigger_start` filter (7.50+). Check does nothing until configured. A service missing from results may mean the agent lacks permission. | The page names no dashboard or widget. | not on the page | pending and paused share one number; unknown and not found share one number; 0 is healthy. | https://docs.datadoghq.com/integrations/windows-service/ (2026-12-08). **Wrong in hub note:** it said the default gauge has no restart count; the page lists `windows_service.restarts`. How Datadog computes restarts is **not stated** [unverified]. |
| windows_exporter `service` collector | Enabled by default. Metrics: `windows_service_info` (labels include service, display_name, **run_as, path_name**), `windows_service_start_mode`, `windows_service_state` (one 0/1 series per state: stopped, start pending, stop pending, running, continue pending, pause pending, paused), `windows_service_process` (process creation time). Include and exclude regex on the service name; default include is everything. State and process are queried on every scrape; configuration is cached and re-read when the Services registry key changes, and at least every 10 minutes. | Grafana dashboards on top (the hub note's dashboard 13262 was not re-fetched; only the data-source line is known). | not on the page | Per-state series: 7 series per service. | https://github.com/prometheus-community/windows_exporter/blob/master/docs/collector.service.md (2026-12-08). **Avoid:** it exposes account (`run_as`) and path (`path_name`). |
| windows_exporter issue 938 | Closed "not planned" on 2023-11-19. The author said one series per state multiplies storage and "makes Grafana's State timeline visualization hard to use", and proposed one series per service with an integer code and the mapping in the help text. Maintainers kept the per-state layout for Prometheus convention and alert ease, and said they would revisit if Prometheus gets an enum type. | n/a | n/a | n/a | https://github.com/prometheus-community/windows_exporter/issues/938 (2026-12-08). Confirms the hub note's guess, with the reason. |
| Grafana State timeline | Bars whose length is how long a state lasted; supports string, number and boolean states; value mappings (value, range, regex, special null) give text and colour; thresholds colour numbers; "Merge equal consecutive values"; "Show values" auto, always, never; legend shows mappings. A null or empty value is shown as a **gap**; "No value" text defaults to "-". | state bands, one row per series | gap for null | needs value mappings or the row shows raw numbers | https://grafana.com/docs/grafana/latest/panels-visualizations/visualizations/state-timeline/ (2026-12-08) |
| Grafana Status history | One row of boxes per series, each box a status for a period; "Unlike state timelines, status histories don't merge consecutive values." Null and empty values show as gaps. | periodic boxes | gap for null | the bucket size of the boxes is not explained on the page | https://grafana.com/docs/grafana/latest/panels-visualizations/visualizations/status-history/ (2026-12-08) |
| Zabbix agent (Windows) | `service.info[service,param]`: params state (default), displayname, path, user, startup, description. State codes: 0 running, 1 paused, 2 start pending, 3 pause pending, 4 continue pending, 5 stop pending, 6 stopped, 7 unknown, **255 no such service**. `path` and `user` are strings. `services[type,state,exclude]` lists names. A value map "Windows service state" turns the number into words in the frontend. Known quirk: a Zabbix issue says its codes do not match Microsoft's numbers (closed "won't fix"); a 2025 forum post says state always returned 0 on Agent 2 for one service [forum, not primary]. | numeric item, graph or latest data | not on the page | numbers differ from Microsoft's; "no such service" is its own code (good) | https://www.zabbix.com/documentation/current/en/manual/config/items/itemtypes/zabbix_agent/win_keys (2026-12-08) |
| PRTG WMI Service sensor | Down when the service is not running; no Warning state on the page; optional start or restart of the stopped service (default off); channels: execution time, downtime (graph and reports only), optional CPU, handles, page file, threads, working set. The page does not say how a missing service is shown or the default interval. | sensor with status colour | not on the page | the sensor can restart the service for you (a write; the recorder must never) | https://www.paessler.com/manuals/prtg/wmi_service_sensor (2026-12-08) |
| Nagios, SCOM, Azure Monitor | not researched; stay **[unverified]** as in the hub note | | | | |

Hub note claims that stay **[unverified]** after this pass: Datadog default widget and gap drawing; what a Grafana service dashboard (13262) draws; Zabbix template trigger text; PRTG colour list; Nagios, SCOM, Azure Monitor; any collector cost per sample.

## 4. Copy / avoid

Copy:
1. One series per service with a small whole-number code (windows_exporter issue 938 argument; Zabbix and Datadog both use a number per service). Use Microsoft's own numbers 1 to 7 so an administrator can check a line against `sc query` and the API page.
2. A separate word for "no such service" (Zabbix 255). Datadog merges it with unknown; that confuses.
3. Keep pending and paused apart (Datadog merges them).
4. Value mappings and coloured bands with words (Grafana state timeline); a gap for no data, never a state (Grafana).
5. A restart count and an uptime next to the state (Datadog 7.74), with the rule written down.
6. A name filter with an exact-match default (Datadog regex pitfall: a pattern matches any name that starts with it; windows_exporter default include is everything).
7. A recorder that cannot read a service says so (Datadog page note on missing results; Microsoft: unreadable services are omitted silently by the enumerate call, so the recorder must look them up by name to know).

Avoid:
1. Account and path labels (windows_exporter `run_as`, `path_name`; Zabbix `user`, `path` params). Owner rule: names only.
2. One 0/1 series per state (8 series per service; issue 938).
3. Healthy as 0 on a numeric axis with no words (Datadog).
4. Any write: PRTG's start or restart option.
5. Event 7045 and the message text of SCM events (service name, image path and account sit in event data); the events group stores numbers only.
6. Regex lists from the owner: exact names only.

## 5. What this changes in the BL-1008 plan

- Restart count source: the Microsoft structure has none. A restart is seen as a new process id for a service that is running, or running again after not running (both from the state round), and is counted by the recorder. [design; the spec says it must be tested on a fake]
- Time of a change: only the time of the round that saw it (within one sample interval). Exact change time would need the SCM event log; not in scope.
- "About 1 ms a round" is a target to measure live, not a figure to enforce in CI (repo rule: no wall-time limits, `docs/blackbox/LOAD-NOT-DURATION.md`). CI enforces bytes and allocations.
