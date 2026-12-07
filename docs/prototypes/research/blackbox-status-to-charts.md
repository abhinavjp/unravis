# Research: from a status summary to its charts (screen type: status summary with a way into charts)

Date: 2026-12-07. One pass, standard search. Goal: the Blackbox "Open status" pop-up (a headline plus eight area cards) has no way to open the Blackbox charts. Where should the link sit, and what should it do?

Real data: the charts need a recording. They open only when the recorder has a first reading (`item.facts.lastSample`); the charts pop-up already exists and is not part of this change.

## What similar screens do
- [Dynatrace host page](https://docs.dynatrace.com/docs/observe/infrastructure-observability/hosts/monitoring/host-monitoring): a status strip at the top of the host; picking Availability in it opens a chart of availability over time. The summary itself is the doorway to the chart.
- [Elastic Observability hosts](https://www.elastic.co/docs/current/serverless/observability/analyze-hosts): the list opens a details overlay, with "Open as page" in its corner; the full page has a Metrics tab. Detail opens over the list and closing returns to it.
- [Zabbix host card widget](https://www.zabbix.com/documentation/current/ca/manual/web_interface/frontend_sections/dashboards/widgets/host_card): a card for quick status; the charts live one step further in, on the host's own screens.
- [Veeam ONE host summary](https://helpcenter.veeam.com/docs/one/userguide/vsphere_host_summary.html): a status chart whose segments drill into the matching alarms. Status first, evidence one click away.
- [Anaplan page design guidance](https://support.anaplan.com/99bb2ce7-110d-4956-8111-708480e28aa6): keep the top page light, link out to detail, expose complexity only when needed.
- Not found: no source for how Datadog or Grafana word this; not claimed.

## Low load and ADHD-friendly
Progressive disclosure, one focal point, consistent placement ([St Andrews](https://digitalcommunications.wp.st-andrews.ac.uk/2025/02/12/designing-for-users-with-adhd/), [COGA summary](https://accessibilitychecker.org/blog/neurodivergent-ux-design)). Applied: one visible button, in the same place every time, not a sixth button in a list of ten.

## Patterns to copy
1. The doorway sits on the summary, next to the headline, not inside a "more tools" list (Dynatrace strip, Elastic overlay corner).
2. Detail opens over the summary and closing returns to the same place (Elastic overlay). Charts open over the status pop-up; Esc or Close returns to the same status screen.
3. One label, the same everywhere the doorway shows: "Open charts" (the label the pop-up and the Redis and MongoDB screens already use).
4. A doorway that cannot work yet stays visible and says why ("Charts appear after the first reading"). A hidden button reads as "missing", which is the owner's complaint.

## Patterns to avoid
- Burying the link in an expander with a dozen other tools (what the app has today).
- A chart link on every one of the eight cards (eight doorways to one place, a wall of repeated buttons).
- Closing the status pop-up when charts open, so the person loses their place.

## Visual style
ADHD-friendly default: one focal point (the headline), one quiet outlined button with a chart icon plus the words "Open charts" (never colour or icon alone), same place at 1440 and 390, nothing else added to the cards.
