# Research: Blackbox status overview pop-up

## 1. Goal and real data
In 5 seconds the screen answers three things: **Is the Blackbox recording?** **Which database is broken?** **What do I press?**

Real data behind it: recorder state (running/stopped, interval, version); one connection check per SQL Server, Redis and MongoDB, each with its fix button; disk space (free GB, % used); data gaps (count, last gap); time zone; files and dumps (count, size); actions (start, stop, open folder). Wizard excluded.

## 2. What similar screens do
- **Datadog Agent status page:** one long text report in sections (Collector, Forwarder, API key). Check-error sections show only when something fails. The status text is technically thorough but a wall of text for a newcomer, which is our current problem. https://docs.datadoghq.com/agent/configuration/agent-status-page/
- **Grafana stat panel:** one big number per tile. Thresholds set the colour, and value mappings turn raw numbers into plain words. https://grafana.com/docs/grafana/latest/visualizations/panels-visualizations/configure-value-mappings/
- **Windows Admin Center:** the Overview page leads with server details plus CPU, memory and network tiles. Restart and shutdown sit on that page. Critical alerts sit at the top of the cluster dashboard. https://learn.microsoft.com/windows-server/manage/windows-admin-center/use/manage-servers
- **UptimeRobot:** a floating bar totals Up, Down and Paused monitors. Each monitor shows 24h, 7d and 30d uptime. The counts are the headline. https://uptimerobot.com/blog/?p=698
- **Netdata Cloud:** the home view shows an alert donut with separate Critical and Warning counters. Node counts are split Live, Offline and Stale. Clicking an alert opens its details. https://learn.netdata.cloud/docs/dashboards-and-charts/alerts-tab
- **Sentry release health:** one crash-free percentage per release, with alerts below a threshold, and detail pages behind it. https://docs.sentry.io/product/releases/health/
- **Apple and Google settings:** Apple storage opens on recommendations, each with an Enable button or a review link, then a per-app list. Pixel battery drills from a summary to Battery usage to a per-app entry. https://support.apple.com/108429 and https://support.google.com/pixelphone/answer/6090599
- **GitHub Actions run summary:** a status line, a job list, annotations above the log view, and optional custom summary text. https://github.blog/changelog/2024-10-01-annotations-in-the-github-actions-log-view

## 3. Patterns to copy
- **Health headline plus drill-down.** One sentence at the top: "Recording. 1 problem: Redis can't connect." This is the single focal point; nothing else competes with it.
- **Cards for chunking.** One card per database, plus Disk, Gaps and Files. Each card has icon, name, one number or short state, and the fix button on the card itself (Apple recommendation style). Healthy cards stay small and quiet.
- **Show only 1-3 attention items.** Failing cards sort first and expand. Healthy ones collapse into a row ("2 of 3 databases OK"). Details such as paths, version, interval and time zone appear on click only (Datadog's errors-only-when-failing idea).
- **Never colour alone.** Every state gets icon, word and colour (tick OK, triangle warning, cross failed), which also meets WCAG 1.4.1: https://www.w3.org/WAI/WCAG22/Understanding/use-of-color.html
- **Numbers over words.** "42 GB free (18%)", "3 gaps, last 2h ago". Map raw values to plain words as Grafana does.
- **Jargon behind a "?"** (interval, gap, dump, time zone). A "?" gives a one-sentence explanation, not a glossary page.
- **Narrow window** (inferred, no source found): cards stack in one column; headline and failing cards stay on top; actions go full-width.

## 4. Patterns to avoid
- One long scrolling form or log-style report that mixes every topic (current screen, Datadog text).
- Equal visual weight for healthy and broken items; the problem must stand out.
- Colour-only status dots or red/green pairs.
- A fix button far from its failing card, or a generic "Fix all" with no explanation.
- Tabs or side nav for a single pop-up. They hide problems behind clicks and add navigation to learn.
- Raw error text or database jargon as the main message; keep it behind "Details".

## 5. Visual style
Calm light card grid, one accent for problems, big plain numbers, generous spacing, no dense tables.
