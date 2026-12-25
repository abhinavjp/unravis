# BL-AUD-080 recorder-connect prototype strings

## Goal
web/prototype/recorder-connect.html (approved 2026-12-01) showed 30 strings the rc.90 binary lacked (152/182, 84%).
Build what it shows on real data; raise screens.json minPct only to what is measured.

## Method
For each missing string: find the built place; check whether a newer approved prototype covers the same place
(blackbox-status-charts-PROTOTYPE.html governs the status pop-up, its cards and the drawer row since BL-1040;
blackbox-status-PROTOTYPE.html governs the Mongo encryption list); check the statement is true of the build.

## Built here (real data, no newer prototype for the place)
- Start screen create card title: "Start with your logs" (scheduled-cadence.html, also approved, agrees; no prototype says "Create a new one").
- Tour Skip button title: "Press Esc to close and see the tour later" (true: Esc calls onLater, Skip saves seen).
- Mongo Connect wide result: "This MongoDB user can do more than read. The recorder should have its own read-only user." + the existing
  accept reason. The prototype's "This user can write." is NOT built: the recorder calls a user wide for any right beyond its read list
  (internal/bbmongo/privileges.go, internal/blackbox/mongo.go), not only for writing, so "can write" would be false for some users.
  Listed for nachi: the prototype (T_WIDE) and docs/prototypes/contracts/recorder-connect.md ("wide (Mongo account can write)") say
  "can write"; options: keep "can do more than read" (recommended, true for every wide user), or have the recorder report write rights
  separately so "can write" is shown only when true.

## Left to 081 (they are the What happened view of scheduled-cadence.html, shown in both prototypes)
Held back:, Clean stop and restart, Reading held back, This copy of Unravis cannot show which reading was held back, or why.,
Restart at, Look up event IDs in Event Viewer., Recording health, Network data in.

## Not built, with the reason (listed for nachi)
- Superseded by a newer approved prototype for the same place (status pop-up / drawer row / encryption list):
  Make it read-only; Recording now, with an earlier gap.; The recorder reads Mongo with an account that can write. Give it its own read-only user.;
  The recorder only reads from your server. The only change you make is the read-only user you add.; Time between readings (status facts);
  Off, with warnings (blackbox-status-PROTOTYPE.html says Off); card lines Last reading:/Readings every/Network share (also example data).
- Not true of the build: "Unravis only reads your servers. The one change you make is a read-only user for Redis or Mongo." and its
  "What else can change?" disclosure: SQL recording also needs a grant for the recorder's login; scheduled-cadence.html (older) has the built line.
- Only for another server, which the Connect pop-ups do not support yet (this PC only): "We suggested this from the server name...",
  "To open a command window: Start, type cmd, ...".
- Built order differs by design (the script prompts for the password, then the boxes take the same one): "The script asks for it. Type this same password when it does."
- Header control is a select labelled "Show and type times in" (TimeZoneToggle); "Time zone: UTC" is the example zone of a button.
- Preview-only: Redis and Mongo examples, per server; Odd note; Example day, for this step only; Back to your own data.

## Reuse map
- web/src/lib/copy/startCopy.ts START_TEXT.createTitle: reused (one word change, StartScreen.svelte and startScreen.ts read it).
- web/src/lib/copy/blackboxTourCopy.ts TOUR_TEXT.skipHint: reused by the shared Tour.svelte for every tour.
- web/src/lib/copy/blackboxMongoConnectCopy.ts MONGOX_TEXT.wide: reused by the popup and blackboxMongoFlow.resultText.

## Contracts
No route, CLI verb, MCP tool, state format or secretscrub change.

## Parity
no: wording only on existing screens (start card title, tour hint, Mongo wide sentence); the Mongo check and its wide answer are already reachable through the CLI, MCP and Code mode.

## Tests
- web/tests/blackbox.connect.prototype080.test.cjs: red 0 pass 3 fail, green 3 pass. Review fix: the Mongo test now asserts the true
  wording and no "can write" claim (red 2 pass 1 fail on the old wording, green 3 pass).
- Spec: the Escape test now checks Esc saves nothing as seen and the tour opens again from step 1.
- tools/e2e/specs/bl-aud-080-recorder-connect.spec.ts (written, not run: no browser). case-ui.spec.ts card text updated.
