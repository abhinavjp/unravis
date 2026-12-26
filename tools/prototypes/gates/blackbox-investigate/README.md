# Find the cause fidelity gate

Prototype `docs/prototypes/blackbox-investigate/index.html`, layout A (the approved one), against the "Find the cause" tab of the
built Charts pop-up. The gate loads by slug.

```
node tools/prototypes/gates/blackbox-investigate/start-demo.mjs <demo exe>     # prints the URL, runs until stopped
node tools/prototypes/fidelity-gate.mjs --gate blackbox-investigate --enumerate-only --out <directory>
node tools/prototypes/fidelity-gate.mjs --gate blackbox-investigate --built <that URL> --out <directory>
```

Use `--built` with `start-demo.mjs`, not `--built-exe`: the prototype's recording ends on 25 Dec 2026 15:00 UTC, and
`start-demo.mjs` starts the demo with that clock, so both sides show the same times. `--built-exe` uses the e2e clock
(20 Oct 2026) and every time would differ.

## How the two sides are made equal

- Fixtures are the states of the prototype toolbar: 11 of Find the cause, 3 of What happened, 2 of Server details and the
  status window. The toolbar is hidden; it picks the fixture and the layout, it is not the screen. Layouts B and C are not built
  and are never opened.
- The built side opens Blackbox, "Open charts: web-a", the range the prototype state shows, the tab (on a phone: the bar's
  "Counters" button first, which opens the list with the three tabs), types the two times, and presses "Check this time" (`entry`
  in `index.mjs`).
- The answer of `POST /api/blackbox/{id}/suspects` is the prototype's own answer for the asked time (`D` in the prototype file,
  read at run time and written in the shape `internal/correlate` sends). A stopped recorder sets `state.state`.
- "Reading" and "Read failed" are staged states of the prototype. Only the read the state opens with hangs or answers 500;
  every later read is answered in full, and a reading that still hangs is answered when the range changes, as the prototype
  does. The prototype also leaves "Read failed" by itself when the range changes; the app keeps saying the read failed until
  "Try again", so those paths are reported as unreproducible.
- "Part could not be read" stays partly unreadable for every check until "Try again", which the prototype answers in full
  (its `retry`); the built fixture does the same.
- The list of Blackboxes says the first reading was written at the prototype's minute 0 (24 Dec 03:00): the prototype's
  recording is 36 hours long, the demo's 4, and the app starts a range at the first reading. "Last 6 hours" and "Last 24 hours"
  are then the same times on both sides. A stopped recorder also gets the prototype's last reading. The readings stay the demo's.
- The prototype names IBM Plex Sans and carries no font file. Its page gets the app's own font faces
  (`web/src/brand/tokens.css`), so both sides draw text in the font the prototype names.
- The screen is the side column with the three tabs (`.bbc-side` on both sides). The picture check covers the tabs and every part
  under them. Server details and the status window, reached from a finding, are compared whole.
- Both sides are pictured in a window 2,600 px high, from the top of the column, so the whole column is in the picture. The Charts
  header above the column is today's header in the app and is taller than the prototype's sketch of it; in a short window the two
  columns would be cut at different places.
- No deviation is approved for this screen, so `deviations.mjs` is empty and nothing is masked.

## Not compared

Say these with every result.

- The chart area: which charts are drawn, the "Marked: N of M" line and the marks. The prototype draws its own made-up
  recording as SVG and "just enough of each screen to place" the new part (SPEC.md); the app draws the demo recording with
  today's help strip, scale, zoom and coverage, which SPEC.md says stay as they are. A container that holds both the column and
  the chart area can therefore never be equal. `tools/e2e/specs/bl1178-find-the-cause.spec.ts` checks the charts drawn, the
  marks line on the finding's own chart and the marks.
- Dragging across a chart to pick a time (a pointer gesture, not a click path).
- The fixtures of What happened, Server details and the status window have no built entry. The gate reports every one of their
  states as unreproducible, which blocks readiness. A built entry would not make them equal: the prototype draws three rows of
  Server details and a stub of the status window, and SPEC.md says the rest of those screens stays as today.
- "Last 7 days": the prototype shows seven full days although its recording is 36 hours long; the app starts a range at the
  first reading. Reported as unreproducible.
- The Counters and Busiest programs tabs (`skipControls`): screens of the blackbox-status prototype.
- A hand-off to a screen with its own fixtures is compared but not walked again (`leaf`).
- Live recorder data, a real second server, motion and timing.
- A column that is scrolled: both sides are pictured from the top (see above).
