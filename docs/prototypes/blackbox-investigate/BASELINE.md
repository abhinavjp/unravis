# Baseline: Blackbox Charts and Server details
Baseline commit: c229d7222f1226c004c7f8eddad46a61bb4e9998
Scope: enhancement

## Baseline verified
Inspected on 2026-12-26 in a demo build of the commit above (web files built from its source in a scratch folder, Linux, recorder "web-a").
Render set: screens/current-charts-1440.png, screens/current-what-happened-1440.png, screens/current-server-details-1440.png
The demo records no server facts, so the filled Server details screen was read from the source, not rendered. It opens from the status window (`web/src/components/BlackboxStatusOverview.svelte:31`), not from Charts.

- Charts pop-up (`web/src/components/BlackboxCharts.svelte:640`): time range, four views, side column with Counters and Busiest programs, charts by unit, values table. It opens on Last 6 hours. No screen calls the suspects route.
- What happened (`web/src/components/BlackboxCharts.svelte:900`): a folded Windows events table with Log, Level, Event ID, Times, Meaning. Rows come from `web/src/lib/blackboxHappened.ts:320` and are keyed on channel, event ID and level.
- Server details (`web/src/components/ServerDetails.svelte:1`): current setup, then what changed. It reads the facts route and does not use `paths`.

## Delta
| Change | Today | Reason |
|---|---|---|
| "Find the cause" in Charts, one of three layouts | no screen; CLI, MCP and Code mode only | BL-1178: a person should get the same answer on the screen |
| Marks and a picked time on the chart | not there | A finding must lead to its line |
| "Where the logs and settings files are" in Current setup, folded | not on the screen | The facts read already returns it; it saves a search on the server |
| Source column and per-source meaning in Windows events | sources merged in one row | BL-1141: event 129 from storage and from the time service are different problems |
| Column "When": first and last time of each event row | times per level are listed under the table | Someone asks when it happened, not how often |
| "Where are the logs?" on website findings opens Server details | Server details opens only from Blackbox status | The second reader could not find the way |
| Column "Times" is called "Count" | "Times" | The first reader took it for clock times |
| Note above the events table is shorter and names the source | "The recorder keeps the number, not the message." | The source is now shown |

Backend: yes

## Backend trace
- `internal/server/blackbox_suspects.go:13` limits one window to 24 hours; line 50 answers 400 for a longer, empty or overlapping one.
- `internal/correlate/correlate.go:168` runs the 15 suspects; line 46 keeps at most 8 readings each; line 131 pairs findings seen in the same minute.
- `internal/correlate/apps.go:345` Redis and MongoDB can never be ruled out.
- `internal/correlate/host.go:171` judges the disks on transfer times only, not on Windows disk events.
- `internal/server/blackbox_facts.go:72` adds the newest files reading and its time to the facts answer.
- `internal/blackbox/factsview.go:416` is one file or folder: name, exists, folder, bytes, modified, problem ("unreadable" or "link").
- `internal/server/blackbox_series.go:216` is one event row: a count, no time. Line 269 keeps `eventIds` merged for today's table and adds `eventProviders` with the source split.
- `internal/blackbox/events_providers.go:383` gives the one-line meaning.

## Unverified
- A real Windows server: no answer in this prototype comes from one.
- Speed of the suspects read for a 24-hour window on a remote share.
