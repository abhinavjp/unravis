# Research: a chart group inside Blackbox charts (screen type: per-source chart cards with plain reasons)

Date: 2026-12-08. One pass per screen type, reused by BL-1003 (the HTTP.sys queue group). Owner: BL-1002 (IIS request log group).

**What was looked up.** Nothing new on the network: this session had no network. This note is built from `docs/research/rc-agent-grooming/research/A-iis-log-and-queue-primary.md` (primary pages read on 8 Dec 2026 by the earlier research pass, section 3 and 4), the approved charts prototype `web/prototype/blackbox-status-charts-PROTOTYPE.html`, `docs/prototypes/research/blackbox-status-to-charts.md`, and the BL-1002 spec. Where a claim below comes from a page I did not re-read, it says "per the earlier note". Low-load and ADHD-friendly principles are taken from `blackbox-status-to-charts.md` (St Andrews, COGA summary), not searched again.

## 1. Goal and real data
Show, per website, how many requests there were, how they ended (2xx to 5xx, exact 500, 502, 503, 504), how many were slow (over 1, 5, 30 s) and how long the slowest few percent took, with a plain reason whenever a line is missing. Real data: the series answer for group `iisLog` (keys `iisLog.W3SVC<id>.<field>`, six flag lines, `coverSec`, `omitted`). A real UK-01 snapshot was not available here; the prototype carries modelled numbers in one constant and says so on screen.

## 2. What similar tools do (per the earlier note, not re-fetched)
- Windows Performance Monitor: any counter, one live time series, opens empty, counters of very different size share one y-axis.
- Datadog IIS integration and guidance blog: per-site rates, queue depth in a separate guide, averages for latency, no numeric thresholds.
- Grafana with windows_exporter: one series per label; counters need `rate()`; some series vanish when empty.
- Azure Monitor `W3CIISLog` and Log Parser: tables and count by status; Microsoft's own Log Parser example shows an average hiding a maximum of 1,366,976 ms.
- Netdata: queue size, rate and age per queue; age unit is seconds.
- Not found: any tool page that charts p50, p95 or p99 from IIS logs, or that explains why a site has no line.

## 3. Patterns to copy
1. One card per website, named by the site's own name (the id when none), with the status split next to the request count (Log Parser's status split).
2. Show the slowest time next to the typical time, so a tail is visible (the Log Parser example above).
3. State the counting window in words: "counted in each reading of about 15 seconds".
4. One strip per unit, so counts and times never share an axis (Perfmon's trap).
5. A gap is drawn as a gap with a hatched band and a sentence, never as a zero.
6. Progressive disclosure: three strips at first, other lines one tick away, command line help collapsed.

## 4. Patterns to avoid
- A flat zero for "not read" or "not logged".
- Any "normal range" or healthy verdict (no source gives one).
- Calling `time-taken` "server time" (it includes time sending to a slow client, per the earlier note, claim 6).
- Saying a 503 count is complete (HTTPERR logs the pool-full 503 elsewhere, claim 5 is an inference, not a quote).
- Plain jargon on the first screen: percentile, W3C, HTTP.sys, `time-taken` go in a bracket or behind "?".

## 5. Visual style
The approved Open charts family: same tokens, IBM Plex, square corners, outlined buttons, chips with a shape and words. One focal point (the site card), three strips, direct values in the legend (no tooltip needed), state shown with shape plus words, detail behind "?" or in collapsed sections, one marker lane for flags. No gradients, glow or decorative icons.

## Addendum 2026-12-25: state lanes (BL-1008 Windows services)
Reused this note (17 days old). Only the new part was looked up: a lane whose value is a state word, not a number. One standard web pass, 25 Dec 2026.
- [Grafana state timeline](https://grafana.com/docs/grafana/latest/panels-visualizations/visualizations/state-timeline/): one row of "state regions" per series, value text inside the region ("Show values"), value mappings give each state a word and a colour, nulls are gaps, equal neighbours merge. Copy: the row of regions with the word in it (owner's lane look A), gaps as gaps, merge equal neighbours.
- [Grafana community: colored bars for windows_service_state](https://community.grafana.com/t/panel-should-display-colored-bars-for-window-service-state-states/151353): windows_exporter gives one series per state, so people get several bars per service. Avoid: one row per service, never one per state.
- [New Relic Windows services](https://docs.newrelic.com/docs/infrastructure/host-integrations/host-integrations-list/windows-services-integration.md): the same seven Windows states plus "unknown", shown as tables and an alert when not running. Copy: our nine words; "could not be read" stays apart from every state.
- [Splunk: Windows service state history](https://www.splunk.com/en_us/blog/tips-and-tricks/monitoring-windows-service-state-history.html) (search result only, page not read): state history built from logged changes. Our recorder reads every 15 s, so a change time is "between two readings", said in the details.
- Not found: any product that draws "could not be read" apart from "stopped", or explains a restart that hid between two readings.
Visual style for the lane: the family above; each state has fill, pattern and word (colour is never alone); a change is a thin mark, a restart a teal mark with a turn arrow; marks closer than 12 px merge with a count.
