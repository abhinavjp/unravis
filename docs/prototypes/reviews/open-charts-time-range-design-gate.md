# Design gate: open-charts-time-range
## Run 1 (2026-12-22)
precheck: 0 FAIL, 1 WARN (axe-core missing). Slop audit, Impeccable read-through (inline, no detector), UX checklist: fresh Sonnet agent. 0 P0, 8 P1; no decorative slop.
Fixed: missing-data reason (one truthful wording), unread range clipped to recorded time, Stop keeps focus, start-at-oldest keeps the end date, Close/Back restore the preset, visible hatch, 390px chart sizing and scroll, strip colour/hidden when complete, "from now on", app scale names.
Deferred to SPEC: old-screen parity list (zoom, values table, busiest programs, quick questions, Close), mid-recording gaps (none in this data).

## Goldfish triage
Round 1 (2 blockers, 5 majors): fixed false "recorded" claim, settings button now responds, one reason for missing days, end date kept, partial figures labelled, placeholder tab text, hover readout, log ticks, strip key, preset restore, reversed-range note, loaded notice. Rejected: "Blackbox", "Counters", tab names (existing app names, out of scope).
Round 2 (0 blockers, 3 majors): fixed minimum zoom 30 min (prototype data is 10-minute steps), settings location named (the settings screen is existing, not drawn), averages labelled; also saved/loaded wording and tooltip units. Rejected: 390px scroll (desktop-only product). No round 3.

## Run 2 (final, after fixes)
precheck: 0 FAIL, 1 WARN (contrast, axe-core not installed).
