# Baseline: Blackbox "Open charts"
Baseline commit: 585884fd0
Scope: enhancement

## Baseline verified
Inspected the running demo build of the commit above (recorder "web-a") on 2026-12-22.
Render set: screens/current-charts-1440.png, screens/current-charts-1280.png
Source: `web/src/components/BlackboxCharts.svelte`, `web/src/lib/blackboxSeries.ts`.
Today: five presets, Charts / What happened / Latest compared / Everything, Normal or Log scale, Earlier / Later / Zoom in / Zoom out, Counters / Busiest programs, quick questions, markers. No custom range; 7 days is the most.

## Delta
| Change | Today | Reason |
|---|---|---|
| "Custom" button after "Last 7 days", with From and To date-time boxes of any length | not there | Owner asked for any from/to |
| Warning when the range starts before the oldest saved reading; never blocks | not there | Owner asked for a warning, not a limit |
| Coverage strip and hatching for stretches with nothing saved | not there | Say why a part of the chart is empty |
| Long ranges load day by day with progress, Stop, Load the rest | not there | A long read takes longer than one request |
| Partly loaded figures labelled as such | not there | Averages must not claim the whole range |

Backend: yes

## Backend trace
- `internal/server/blackbox.go:205` caps one window at 7 days.
- `internal/server/blackbox.go:2077` refuses a longer window.
- `web/src/lib/blackboxSeries.ts:461` caps the client at the same 7 days.
- `internal/blackbox/reader.go:88` caps one read at 128 MB; a full 7-day week already exceeds it and drops the oldest days.

## Unverified
- A real 15-day or 30-day read (only 7 days are saved on this computer).
