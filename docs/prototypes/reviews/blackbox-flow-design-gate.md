# blackbox-flow design gate

Prototype: `web/prototype/blackbox-flow-real.html` (the real app's Svelte code in one file, fixture answers). Sources: `web/prototype/blackbox-flow-real/`. Research: `docs/prototypes/research/blackbox-flow-map.md` (new, 2026-12-02; the Check box part reuses `connection-check.md`, under 30 days). Visual style: the real app's own look (repo tokens) with one plain table style for the map; nothing decorative added.

## Run 1 (after build, before goldfish round 1)

Auto gate (`node tools/prototypes/precheck.mjs`, Node 22, Playwright):

| Finding | Action |
|---|---|
| PASS first screen 85 words (budget 120), no label over 8 words, no sentence over 20 words | none |
| PASS no overflow at 390 or 1440, no console errors, no text collisions, 0 dead clicks (62 clicked, 27 changed) | none |
| WARN 41 click-failed (button covered by an open dialog or the real app's own overlay when the sweep reaches it; the same buttons were clicked by my own flow script in the right state) | Kept. Own sweep (`flow.mjs`) clicked: Set it up, Change, Check connection, Stop waiting, Turn on, Check all, each scenario, create-pc and create-remote steps, case creation, case add, add existing. |
| WARN empty-gap on the first screen (about 380 px under the last group) and under two tables | Kept. The start page is short on purpose; the band is the unused bottom of the page, not a hole between items. |
| WARN contrast skipped (axe-core not installed) | Colours are the real app's tokens; dark and light were looked at in screenshots at 1440 and 390 (home, map, pop-up, SQL step). |

Own fixes found while testing, before the gate: SQL step options were cut off ("Standard: usual health figur...") and now stack and wrap; the 13 figures are behind a toggle; a Change click on a row not yet checked showed no note (the note was left out of the idle result) and is fixed; "Planned, not built" notes no longer start with "In the real app".

Impeccable read-through (by reading the page and screenshots at 1440 and 390, dark and light; the `detect` launcher is not installed):

| Finding | Action |
|---|---|
| Mobile prototype bar covered the wizard Next button | Fixed: the dialog height leaves room for the bar; the bar starts collapsed with a one-line summary. |
| The app's first-visit tour popover blocked clicks | Fixed in the fixture (the tour is marked as seen for the recording start). |
| Map rows: "Real." and the Open button sat on one line and wrapped as an orphan ("server." beside the button) | Fixed: text above, button below. |
| One focal point per screen: start page = the filled "For this PC, with SQL" button; map = the Open buttons; pop-up = the state sticker then the "Why you see this" box | OK. |

audit-ai-design-slop (text only, rendered page at 1440 and 390, start, map, rules, SQL step, both pop-ups, dark and light):

- P0: none. P1: none.
- No gradients, glow, glass, icon tiles or invented numbers. The only new containers are the "Why you see this" box (one left rule, no shell) and the map and rule tables (one outline, hairline rows). Ports and names are the repo's own (BG-SRV-UK-01, 1655, 6379, 27017).
- P2 noted, kept: "Real." plus an Open button on every map row repeats. The word is the answer to "is this built", the button is the way in; removing either loses a role.

## Run 2 (after the round 1 fixes, before goldfish round 2)

Changed: another-server rows (no Change button, "How to set it up" and "How to turn it on", a Fix line that names the admin), the summary line, the idle-row line, the SQL step prototype note, the shorter "Why you see this", the folded "What is not built yet", a fake install answer (a placed row appears), a fake answer for the theories list (Create case now opens the case), the wizard bar lifted above the prototype strip.

Auto gate (`node tools/prototypes/precheck.mjs`, Node 22, Playwright):

| Finding | Action |
|---|---|
| PASS first screen 85 words (budget 120), labels within 8 words, no sentence over 20 words | none |
| PASS no overflow at 390 or 1440, no collisions, no console errors, 0 dead clicks (61 clicked, 27 changed) | none |
| WARN 41 click-failed (same cause as run 1: a dialog covers the button when the sweep reaches it) | Kept. flow.mjs clicked the changed controls in the right state: How to set it up, no Change on a server row, Check, Stop waiting, Place on this PC (row appears, "Blackbox placed" done), case creation to the case home. |
| WARN empty-gap, contrast skipped | Kept, same reasons as run 1. |

Impeccable read-through (screenshots h-uk01-1440, h-case-1440, h-case-390 dark, h-sql-1440): the case wizard Back and Next are visible above the strip at both widths; the "What is not built yet" fold reads as one quiet line; no new containers. audit-ai-design-slop on the changed parts: P0 none, P1 none.

Open findings: none.

## UX-CHECKLIST self-check (boxes not marked [auto])

- Next step: every state has one visible next step. Not checked: Check connection. Passed: nothing more to do (said in words). Failed: the Fix line plus the named button. Not set up: Set it up. Turned off: Turn on. Another server with no way to set up: the note says what an admin does and that Unravis cannot yet.
- State in place: each database row shows shape plus word (tick Passed, cross Failed, open circle Not checked yet, dash Not set up, dotted circle Turned off); the answer opens under the same row; the legend names every mark.
- Plain words: "Pack", "read key" and "recorder" are explained in "Words used here" (collapsed). Codes and what-was-checked sit behind "What was checked".
- Everything connects: the start page buttons open the real screens, each pop-up says "Why you see this" and links to the rule table; the same names (SQL Server, Redis, MongoDB; Blackbox; this PC, another server) are used on the map, rule table and pop-ups. Case creation uses the real "Blackbox recorder" tile and the audit names the naming gap (BBFLOW-3).
- Real data: the app is the real bundle; names, ports and versions are the repo's own fixture; answer text comes from `internal/dbcheck/result.go`. Not live data: no real server was contacted. Said in the bar and in the report.
- Layout and states: clicked at 1440 and 390: create this PC (SQL step in each "The check finds" scenario), create another server, add existing, both pop-ups in each "Databases are" mode, Check, Stop waiting, Check all, case creation, case add. Keyboard: the real dialogs keep their own Esc, Tab and focus return; the added controls are native buttons. Not separately scripted for the added parts.
- Section review: the rule table is a read-first page, not repeated on every pop-up (the pop-up has one line and a link). The figure list is behind a toggle because it repeats what the Collect SQL section says.
- Text budget: first screen 85 words, detail collapsed.
- Visual: one focal point per screen; one filled button per screen.

## Open findings

None from the gate after runs 1 to 3. Goldfish rounds 1 and 2 are in `blackbox-flow-r1.md` and `blackbox-flow-r2.md`, triage in `.forge/bb-flow-prototype/goldfish.md`.

## Run 3 (after goldfish round 2)

Changed: the "Start a case with a database" job now opens the SQL Server tile (not the recorder tile); the fake answers the SQL "Test and list databases" call with the real answer shape; the note under "How to set it up" and "Copy the fix" is scrolled into view when pressed.

| Check | Result |
|---|---|
| precheck | PASS 0 FAIL, first screen 85 words (budget 120), 62 clicked, 27 changed, 0 inert, no console errors. 42 WARN: click-failed (a dialog covers the button when the sweep reaches it), empty-gap, contrast skipped; same causes as runs 1 and 2. |
| flow.mjs | Same results as run 2: no Change on another server, "How to set it up", Check passes, Stop waiting, Place on this PC (row appears), case creation to the case home. New: case wizard SQL form lists "Orders" and "Payments" after "Test and list databases" and says "Connected. SQL Server 16.0.4135.4 Standard."; the wizard step "Where" goes back when clicked. |
| audit-ai-design-slop | Only copy and scroll changes since run 2; no new containers or decoration. P0 none, P1 none. |

Open findings: none. Goldfish round 2 is in `blackbox-flow-r2.md`, triage in `.forge/bb-flow-prototype/goldfish.md`. No third round.
