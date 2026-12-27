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

- Fixtures are the states of the prototype toolbar: 11 of Find the cause, 3 of What happened and 2 of Server details, and
  "Events with sources" once more with every row listed ("Show N more" pressed on both sides). The toolbar is hidden; it picks
  the fixture and the layout, it is not the screen. Layouts B and C are not built and are never opened. The toolbar's status
  window is not a fixture: the prototype draws it as a stub (see "Not compared").
- The built side opens Blackbox, "Open charts: web-a", the range the prototype state shows, the tab (on a phone: the bar's
  "Counters" button first, which opens the list with the three tabs), types the two times, and presses "Check this time" (`entry`
  in `index.mjs`).
- The answer of `POST /api/blackbox/{id}/suspects` is the prototype's own answer for the asked time (`D` in the prototype file,
  read at run time and written in the shape `internal/correlate` sends). A stopped recorder sets `state.state`.
- "Reading" and "Read failed" are staged states of the prototype. Only the read the state opens with hangs or answers 500
  (with words of the fixture's own, `STAGED_FAILURE`, not the sentence the page shows: a page that printed the server's words
  would differ); every later read is answered in full, and a reading that still hangs is answered when the range changes, as the prototype
  does. The prototype also leaves "Read failed" by itself when the range changes; the app keeps saying the read failed until
  "Try again", so those paths are reported as unreproducible.
- "Part could not be read" stays partly unreadable for every check until "Try again", which the prototype answers in full
  (its `retry`); the built fixture does the same.
- A read the fixture cannot answer from the prototype (no time in it, or a time the prototype has no answer for) is refused
  with 422 and counted as a failed request. The demo's own answer never stands in for the prototype's.
- The list of Blackboxes says the first reading was written at the prototype's minute 0 (24 Dec 03:00): the prototype's
  recording is 36 hours long, the demo's 4, and the app starts a range at the first reading. "Last 6 hours" and "Last 24 hours"
  are then the same times on both sides. A stopped recorder also gets the prototype's last reading. The readings stay the demo's.
- The prototype names IBM Plex Sans and carries no font file. Its page gets the app's own font faces
  (`web/src/brand/tokens.css`), so both sides draw text in the font the prototype names.
- The Windows events of every read (`POST /api/blackbox/{id}/series`, `eventProviders` and `eventIds`) are the prototype's own
  for the asked time (`E` in its data block, `OLD` for the older recording), with the source codes, plain source words and the
  website worker meaning of `internal/blackbox/events_providers.go`. The readings stay the demo's, except that "no events" also
  empties the demo's event counts per reading, or the app lists times of events under the sentence that says there were none.
- Server details (`POST /api/blackbox/{id}/facts`) gets the prototype's three setup rows, no change, and its files list (`PATHS`
  and `SIZE` in its script), in the shape the route sends; "Files and folders not recorded" has no `paths`: the fixture takes the
  demo's own list out, whatever the demo records. A facts read the app itself fails is passed on as it failed.
- The built side opens What happened from Charts (Last hour, the view button, then the fold "Windows events in this range",
  which the app keeps closed at first), and Server details from the Blackbox's status window, as a person does.
- The screen is the side column with the three tabs (`.bbc-side` on both sides). The picture check covers the tabs and every part
  under them.
- What happened and Server details are screens of their own that the prototype draws only "to place" its additions (SPEC.md). The
  screen compared there is the addition itself, the same element on both sides: the Windows events table (or the sentence "No
  events were recorded in this time range."), and the files fold of Server details (or its "Not read" line). The two one-line
  screens have no part inside them, so there is no picture check. They are compared by their text and by their own look (`own`
  on the container: font, colour, padding, border and height of the sentence itself). Where the sentence stands among its
  neighbours (its margins, the width of its column) is not compared, like the surroundings of every other screen here.
- Both sides are pictured in a window 2,600 px high, from the top of the column, so the whole column is in the picture. The Charts
  header above the column is today's header in the app and is taller than the prototype's sketch of it; in a short window the two
  columns would be cut at different places.
- The column starts on a whole pixel on both sides (`wholePixel`): the header and bar above it are not compared, are taller in the
  app and end on a fraction of a pixel (154.17 px in the prototype, 436.91 px in the app at 390 px), so the same one-pixel lines
  were drawn over different pixel rows. Nothing inside the column is moved or hidden.
- Two deviations are accepted by the owner (26 Dec 2026, Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcSYYSGWvrGHYzCB9yTJPg7H) and are recorded in
  `docs/prototypes/contracts/blackbox-investigate.md`: DEV-1, the sentence that says what was checked when the chosen range starts
  before the first reading (`[data-cause-coverage]`), and DEV-2, the crash file's name in Details (`[data-cause-file]`). Each is a
  masked region in `deviations.mjs`: its one element is hidden on both sides for the structural snapshot and the picture, nothing
  outside the masks is accepted, and no picture check is skipped. `tools/e2e/specs/bl1178-find-the-cause.spec.ts` checks both
  elements. The same message confirms two behaviours with nothing to mask: a drag on a chart picks the time only while Find the cause
  is open (D3a), and the chart area stays today's (D3b).

## Not compared

Say these with every result.

- The chart area: which charts are drawn, the "Marked: N of M" line and the marks. The prototype draws its own made-up
  recording as SVG and "just enough of each screen to place" the new part (SPEC.md); the app draws the demo recording with
  today's help strip, scale, zoom and coverage, which SPEC.md says stay as they are. A container that holds both the column and
  the chart area can therefore never be equal. `tools/e2e/specs/bl1178-find-the-cause.spec.ts` checks the charts drawn, the
  marks line on the finding's own chart and the marks.
- Dragging across a chart to pick a time (a pointer gesture, not a click path).
- Around the events table: the sentence about the recorder, the heading, the hint and the list of times under the table (SPEC.md,
  "Drawn shorter than today, the build keeps today's words"), the line "Some events have no source. An older recorder did not
  save it." and the button "Show N more" itself (both stand beside the table, not in it; the fixture with every row listed
  presses the button, and `tools/e2e/specs/bl1141-events.spec.ts` checks the line and the button).
- Around the files fold: the header of Server details, Current setup, What changed, Refresh and the footer. The prototype draws
  three setup rows and one sentence there; the app has the whole Server details screen, which SPEC.md says stays as today.
  "Back to Charts" is in that footer: `tools/e2e/specs/bl1178-find-the-cause.spec.ts` presses it and checks the finding it
  returns to. Under "Not read" the hint line is not compared (it is the prototype's own one line since 27 Dec 2026).
- The Blackbox status window: a stub in the prototype ("this window is not redrawn", SPEC.md "Simulated") of a screen of the
  blackbox-status prototype. It is not a fixture, and the button that leads to it from a finding, "Open Blackbox status", is not
  pressed (`skipControls`); `tools/e2e/specs/bl1178-find-the-cause.spec.ts` presses it.
- The Counters and Busiest programs tabs, and "Open Busiest programs" on a finding (`skipControls`): screens of the
  blackbox-status prototype, drawn here as a stub. The e2e spec presses the button and its way back.
- The range and view buttons above the column, and so "Last 7 days" (the prototype shows seven full days although its recording
  is 36 hours long; the app starts a range at the first reading).
- A hand-off to a screen with its own fixtures is compared but not walked again (`leaf`).
- Live recorder data, a real second server, motion and timing.
- A column that is scrolled: both sides are pictured from the top (see above).
