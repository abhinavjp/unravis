# BL-AUD-076 notes (external-2, package 1)

## Goal
Build what the approved prototype `web/prototype/blackbox-charts-iislog-PROTOTYPE.html` shows, on real recorder data: the
"IIS request logs" group inside Open charts (one card per website, three small strips drawn at first, the rest one tick away,
flag notes, left-out note, cut-at-cap note, switched-off note, empty state, the "Ask an AI helper" doors), plus its entry in
Timeline lanes and in What to record. This is the UI of BL-1002 (packets P-04, P-07..P-10, P-12 in
`.forge/bl-1002-iis-log-chart/packets/`). Owner decisions D-1..D-5 were never answered; per
`docs/research/rc-agent-grooming/DECISIONS.md` the "if you do not answer" path is A for each, and that is what is built.

## Current behaviour (read in code, 16 Dec 2026)
- Backend: `iisLog` group, 19 keys per site, 6 flag lines, `coverSec`, `omitted` (P-01, P-03 merged). Recorder writes
  `LeftOut{NotDaily,Off,Central}` (P-14 merged) but the series answer did not carry it (P-04 not built).
- Web: no IIS request log screen. iisLog lines only appear as raw rows in the generic picker (group title "iisLog").
- Coverage on the integration build: 45% (33/73) iislog, 43% (26/61) iisqueue (proto-coverage on a built binary).

## Acceptance (from the prototype and spec.md)
- Series: `iisLog.leftOutNotDaily|leftOutOff|leftOutCentral` group lines, a point only for a count above zero, none from an
  older recorder. Doors return them with a site selector (the whole group is cut at 40 lines by design).
- Charts: group card list, busiest site first, 3 shown then "Show N more sites"; chip per site (Log read OK / Counts only /
  Catching up / Not readable / No reading, Spike at); verdict sentence; strips Requests, Failed requests, Response time by
  default; More lines toggles; flag notes "Noted in this log"; left-out note with reason (D-1 A, fallback B sentence);
  cut-at-cap note; log-scale note; switched-off note; empty state; doors block; keyboard cursor on a strip.
- Failure states: no samples, group absent, group present but no sites, all sites left out, recorder without LeftOut,
  truncated answer, gaps (never zero), log scale with zeros, 390 px.

## Reuse map
- `internal/server/blackbox_series_iislog.go` bbIISLogGroupLines: reused, three group lines added (no new route).
- `web/src/lib/blackboxSeries.ts` readSeriesAnswer/SeriesAnswer/formatValue: reused for the data; the IIS model is a new pure
  module `blackboxIisLog.ts` (one implementation, the cards and the picker read it).
- `BlackboxCharts.svelte` read/answer/window: reused; the IIS cards take the same answer (no second read).
- `blackboxChecks`/items catalog: one new recorder row mapped to the existing `web.iislog` collector.
