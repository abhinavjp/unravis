# BL-AUD-078 blackbox-check prototype strings

## Goal
The approved prototype web/prototype/blackbox-check.html showed five strings the built app lacked (rc.90: 23/28, 82%).
Build what it shows on real data; raise docs/requirements/screens.json minPct only to what is measured.

## Current behaviour (read in the code)
- Drawer close button: BB_TEXT.close "Close the Blackbox panel" (prototype: "Close Blackbox"). NOT changed: recorder-connect.html and
  scheduled-cadence.html (both approved) label the same button "Close the Blackbox panel"; changing it measured 078 +1 and 080, 081 -1 each.
  Left for nachi.
- No line saying what a recorder is over the recorder list (prototype: Recorders section note).
- No sentence when this PC was asked and has no recorder (prototype nutshell, case "none").
- Not set up answer: no "What was checked" list (prototype: ['No connection details are saved for this source.', 'Nothing was tried.']).
- Summary when all three pass: "All 3 set up databases passed. Nothing to fix." (prototype: "All three work. Nothing to fix.").

## Acceptance
- Each of the five strings is shown in the real drawer, driven by real state (summaryText over real check states,
  thisPc.scanned/installed from GET /api/blackbox, CHK_DONE_BY_REASON for the reason code not_set_up).
- "No recorder is installed here" only when this PC was really asked (scanned) and has none; never on an unasked PC.
- "All three work" only when exactly three are set up and all passed; fewer keep the counted sentence.

## Failure states
- This PC not asked (scanned false): no claim. Empty list: the existing empty state, no recorder lines.
- Load error: unchanged (lines are inside the list branch).

## Reuse map
- web/src/lib/blackboxCheck.ts summaryText: reused, one branch added for three of three.
- web/src/lib/copy/blackboxCheckCopy.ts CHK_DONE_BY_REASON: reused, not_set_up entry added (also used when the server answers not_set_up).
- web/src/components/blackboxCheck/CheckConnection.svelte: the existing help toggle state reused for the not-set-up answer.
- web/src/components/BlackboxPanel.svelte thisPc (GET /api/blackbox thisPc): reused for the no-recorder line.

## Contracts
No route, CLI verb, MCP tool, state format or secretscrub change. Words only, on existing data.

## Tests
- web/tests/blackbox.check.prototype078.test.cjs (red without the change: 0 pass 4 fail; green: 4 pass).
- tools/e2e/specs/bl-aud-078-blackbox-check.spec.ts (written, not run: no browser here).
