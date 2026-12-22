# Research: look back over a past time range (screen type: historical investigation)

Date: 2026-12-22. Short web pass plus the two earlier notes `blackbox-coverage.md` and `blackbox-timeline-notes.md`. Real data: a read-only `unravis ops history` read of the recorder on the author's PC, host name removed.

## What similar screens do
- [Grafana time range controls](https://docs.aws.amazon.com/grafana/latest/userguide/dashboard-time-range-controls.html): one picker shows the range and its time zone; exact timestamps on hover. Fits: show the zone and the UTC range next to the inputs, not on hover.
- [Grafana state timeline](https://grafana.com/docs/grafana/latest/panels-visualizations/visualizations/state-timeline/): coloured stretches per row, gaps left blank. Avoid blank: our gaps have six different causes and each needs its own mark.
- [W3C time zone note](https://www.w3.org/TR/timezone/) and [Microsoft on ambiguous times](https://msdn.microsoft.com/en-us/library/bb397782): clock changes make some local times not exist or happen twice. Say which was used.
- Empty-state writing ([ServiceNow](https://www.servicenow.com/docs/r/zurich/now-intelligence/exec-db-troubleshoot-empty-state-msgs.html)): an empty panel must say why it is empty.
- No source found for how a tool words data deleted by retention, or for a multi-server investigation timeline; not claimed.

## Low load and ADHD-friendly (see the two earlier notes)
One focal point, at most three things asking for attention, icon plus shape plus colour plus word, detail closed by default.

## Patterns to copy
1. Range, zone and UTC line in one top row; one button.
2. One strip per group, all on one hour axis; open a group for its parts.
3. Pick an hour on the axis to read it.
4. Each problem status carries its own next step on the same row.

## Patterns to avoid
- Blank gaps; one "no data" word for every cause.
- Summaries or findings the recording does not hold.

## Visual style
ADHD-friendly default: focal point is the strip block; problem groups first; numbers over prose; help behind "?".
