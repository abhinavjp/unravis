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
- The built side opens Blackbox, "Open charts: web-a", the range the prototype state shows, the tab, the two times, and
  "Check this time" (`entry` in `index.mjs`).
- The answer of `POST /api/blackbox/{id}/suspects` is the prototype's own answer for the asked time (`D` in the prototype file,
  read at run time and written in the shape `internal/correlate` sends). "Reading" never answers, "Read failed" answers 500, a
  stopped recorder sets `state.state` and the last reading in the list of Blackboxes. Nothing else is changed.
- The screen is the side column with the three tabs (`.bbc-side` on both sides). Server details and the status window, reached
  from a finding, are compared whole.
- No deviation is approved for this screen, so `deviations.mjs` is empty and nothing is masked.

## Not compared

Say these with every result.

- The chart area: which charts are drawn, the "Marked: N of M" line and the marks. The prototype draws its own made-up
  recording as SVG; the app draws the demo recording. `tools/e2e/specs/bl1178-find-the-cause.spec.ts` checks them.
- Dragging across a chart to pick a time (a pointer gesture, not a click path).
- The fixtures of What happened, Server details and the status window have no built entry yet. The gate reports every one of
  their states as unreproducible, which blocks readiness until they are built here or the owner decides otherwise.
- The Counters and Busiest programs tabs (`skipControls`): screens of the blackbox-status prototype.
- A hand-off to a screen with its own fixtures is compared but not walked again (`leaf`).
- Live recorder data, a real second server, motion and timing.
