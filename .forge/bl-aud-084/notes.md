# BL-AUD-084: servers wizard copy progress prototype coverage

## Goal
The approved prototype `web/prototype/servers-wizard-copy-progress-PROTOTYPE.html` (contract `docs/prototypes/contracts/servers-wizard.md`)
was 75% present in rc.90 (83/111). Build what it shows on real data, or list each omission for nachi. Done when screens.json minPct
(slug `servers-wizard`, now 73) is at least 95 or each remaining string is a cited deviation.

## Baseline
Measured on the BL-AUD-083 tip (a0988e48, scratch build of cmd/audit-explorer): 75% 83/111 (same as external2/integration).

## The 28 missing strings, by kind (read from the prototype's markup and script)
Buildable on real data (build them):
- "Salt master address": host label; the only route built is the Salt master (`routeDirect` is "later").
- "Compare this ID with the one your admin gives you.": the trust step's one-line purpose strip (contract: one line per step).
- "The fingerprint from your PC and the one from the server are the same. If they differ, stop and tell your admin.": "What good looks
  like" under the key commands.
- "Commands to run": accessible name of the commands text; "Copy a note for your IT admin": copy button of the admin note.
- "Current file progress": accessible name of the bar of a file that is copying now (kept with the file name).
- "The link is slow, not broken. Wait up to 3 minutes. If nothing arrives, press Resume the copy.": quiet note (the build still turns
  "quiet" into "stuck" at 3 minutes, so the sentence is true).
- "Case window only": range label for the incident window (with "Case window + reference" for the case range).

Preview controls or example data (not features; listed for nachi, not built):
- "Preview controls", "Salt on Linux", "Salt on Windows" (preview bar buttons), "Light theme", "Dark theme" (the prototype's own
  header toggle; the app has its theme toggle in the app header), "Connect to the server directly in this preview."
- Sample data: "Application, System, IIS-W3SVC-WP", "Ubuntu 22.04", "Month-end close, 18 Nov", "Login errors, 25 Nov".
- "Web requests the machine served.", "Read in place and saved as a file on your PC. Nothing is saved on the server.": `KIND[].tip`
  values in the prototype script that the prototype never renders (no reader of `.tip`).

Not buildable as drawn or superseded (listed for nachi; no drift record written in his name):
- Direct route only ("later" in the prototype too): "See what it has", "What this server has".
- Compression (needs a backend option; none in `internal/remote/pull`, BL-831 lists it): "Always squeeze", "Never squeeze",
  "Everything is squeezed, zips too. ...".
- Background fill (needs a new collector, deferred; BL-831): "Nothing more to fetch for the items chosen."
- 20-minute limit, removed by BL-734 (BL-831 says the wording is superseded): "Copy was cut at 20 minutes",
  "Continue to pick up where it stopped."

## Acceptance
- Step 1 host field is labelled "Salt master address"; step 2 purpose line is the short compare line; the key commands end with the
  prototype's "What good looks like" sentence; command text is named "Commands to run"; the admin note's button reads
  "Copy a note for your IT admin".
- Step 5 range choices read "Case window + reference" and "Case window only".
- Step 6 quiet note is the prototype sentence; a copying file's bar is named "Current file progress: <file>".

## Reuse map
- `web/src/components/servers/CommandBlock.svelte`: reused; gets `copyLabel` and `textLabel` props instead of a second component.
- `web/src/lib/servers.ts` `rangeLabel`: one place for the range words; HasCase and HasMachine already call it.
- `web/src/components/servers/StepHeading.svelte` purpose strip: reused for the trust line; the longer lead stays as a note.
- `tools/e2e/specs/servers-copy-progress.spec.ts` (BL-AUD-083): its fake transport is reused for the new checks.

## Surfaces
- CLI / MCP / Code mode: not applicable: words and accessible names on existing screens; no new capability.
- Help / What's New: no user-visible capability; wording only (covered by the BL-AUD-083 note). No fragment.
