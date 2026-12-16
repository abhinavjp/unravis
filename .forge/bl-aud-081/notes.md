# BL-AUD-081 scheduled-cadence prototype strings

## Goal
web/prototype/scheduled-cadence.html (approved) showed 21 strings the build lacked after BL-AUD-080 (98/119, 82%).
Build what it shows on real data; raise screens.json minPct only to what is measured.

## Method
Same as BL-AUD-080: for each missing string find the built place, check for a newer approved prototype for that place
(blackbox-status-charts-PROTOTYPE.html governs the status pop-up and the drawer row), and check the words are true of the build.
The What happened strings appear in recorder-connect.html too, so both screens gain.

## Built here (the charts' What happened view and series names; no newer prototype for these words)
- Held back: <reading> (title of a held-back note whose reading is known); Reading held back + "This copy of Unravis cannot show
  which reading was held back, or why." (when the reading or its reason is not known to this copy).
- Clean stop and restart: title of a restart note whose detail is after-stop; its detail now ends "Nothing for you to do." (true:
  the earlier run stopped cleanly, no action exists).
- Restart at <time>: the restart lane mark's title and aria-label now start "Restart at <time>. <title>. <detail>".
- Look up event IDs in Event Viewer.: end of the Windows events hint.
- Recording health: heading of the table under the timeline.
- Network data in / Network data out: series names, Perfmon counter kept in brackets.

## Not built, with the reason (listed for nachi)
- Example or preview-only content: Tutorial memory:, "Start the tutorial shows all 8 steps...", Time zone: UTC, Open status: BG-SRV-DB-02,
  Normal day, Odd note from the recorder, Last reading: 12:04, 30 Nov, "Readings every 15 seconds. Recordings drive free: 62%",
  Example day, for this step only, Back to your own data., First visit, After reset.
- Superseded by a newer approved prototype for the same place: Time between readings (status facts, blackbox-status-charts-PROTOTYPE.html).

## Reuse map
- web/src/lib/blackboxHappened.ts heldNote / noteItem / RESTART_DETAIL: reused; titles changed, one known title for restart after-stop.
- web/src/lib/copy/blackboxChartsCopy.ts BBC_TEXT: reused; restartAt / restartMark added beside the existing copy.
- web/src/lib/blackboxSeries.ts FIELD_NAMES: reused; two names changed.
- web/src/components/BlackboxCharts.svelte restart lane mark: reused; title and aria-label built by BBC_TEXT.restartMark.

## Contracts
No route, CLI verb, MCP tool, state format or secretscrub change. Words only, on existing data. Parity: no (wording only).

## Tests
- web/tests/blackbox.happened.prototype081.test.cjs (red without the change: 0 pass 6 fail; green: 6 pass).
- Updated to the new words: web/tests/blackbox.happened.held.test.cjs, web/tests/blackbox.charts.happened.test.cjs, tools/e2e/specs/bb-charts.spec.ts.
- tools/e2e/specs/bl-aud-081-scheduled-cadence.spec.ts (written, not run: no browser here).

## Windows safety
No file, path, process or service code touched.
