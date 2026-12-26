Approved: not yet (draft, waits for the owner's BL-1011 round)

# Design gate: blackbox-charts-services prototype (Windows services lane, BL-1008 P-11)

Prototype: `web/prototype/blackbox-charts-services-PROTOTYPE.html`. Spec: `.forge/bl-1008-service-state-recorder/spec.md` REQ-019, REQ-020, REQ-021 (and REQ-007, REQ-011, REQ-012, REQ-022, REQ-023, REQ-026 for what the lane shows). Packet: `packets/P-11-service-state-lane.md`. Only the coordinator replaces the first line with `Approved: <date> by nachi`.

Goal (step 0): one look at the Windows services lane answers "did a watched service stop or restart, when, and was it an error", without mistaking a missing reading for a stop.

Owner decisions followed: lane look A (25 Dec 2026, "the Windows services chart draws one coloured bar per service with the state written in it"); BL-1008 D-1 A (default list), D-2 A (exact added names, at most 8, 16-row cap), D-3 A (every reading; a missing reading is a gap), D-4 A (stop code only while stopped, a number), D-5 A (safe names only). A pause and resume is not a restart.

Data: example data, not a reading of a real server (no recorder with the `services` group has run on a Live server yet; P-12 does that). The `SNAPSHOT` comment separates REAL (state numbers and words from `internal/blackbox/services_model.go`, plain names from `internal/server/blackbox_series_services.go` on `external3/bl-1008-p04`, the answer shape: `services.<name>.state` unit `state`, `services.<name>.restarts` unit `count`, `serviceChanges` with `t`, `service`, `state`, `from`, `restart`, `exitCode`, `serviceNotes` with `notFound` and `leftOut`, the group cover's `unread` names, the 15 s reading, the 16-row cap) from MODELLED (which services exist, every time, every change, the stop codes, the gap, the added names). The yellow bar says "Example data only." (round 2; earlier "Example data, not a real server.")

Research (step 1): `docs/prototypes/research/blackbox-chart-groups.md` is the note for this screen type and is 17 days old, so it was reused; a dated addendum covers the only new part (a lane of state words: Grafana state timeline, the windows_exporter one-series-per-state trap, New Relic's state list).

Earlier mock-up reused: `docs/prototypes/proposals/ws3-r3/q5-services-lane.html` on `external3/proto-r3` (variant A: bands with the state word, hatched gap, restart mark, the stop-code tooltip). Kept its idea and tokens; rebuilt as a working page with every state, keyboard and the notes.

## What the lane shows (states in the State menu)

| State | What it shows |
|---|---|
| Stopped and back (opens here) | IIS web sites stopped 13:02 UTC with stop code 1067, starting, running again 13:41 (counted as came up again) |
| All running | nine services, green status "All 9 services kept running." |
| Stopped now | SQL Server Agent stopping then stopped, stop code 0 ("a normal stop"), red status, row first |
| Paused | IIS web sites pausing, paused 42 min, resuming, running; "A pause is not a restart." No restart mark |
| Many restarts | Memurai: 3 stops (code 1) and 5 times came up again, two with no stop seen ("came back between two readings"); marks merge into one with a count at 6 hours, separate at Last hour |
| Gap and unreadable | a 22 min gap for every service (hatched, "No reading ... never as stopped" note); one service "Could not be read at times" (chip plus gaps); one service never read (cross-hatched row "could not be read in this range") |
| Not installed | MongoDB running, then "not installed" (dotted outline) from 12:00; note "Added to the watch list, but not on this server: OrdersWorker." (round 2) |
| 16 services | 16 rows without an inner scroll; note "Left out because more than 16 matched: ..." |
| Long names | `MSSQL$LONGINSTANCENAMEFORREPORTING2019` cut in the middle, full name in the title and the details; an owner-added name with `.`, `-` and `#` |
| None installed / Not recorded / Loading / Error | REQ-020 empty words and "How to add a service" (the server command); older or turned-off recorder with "Open Blackbox status"; skeleton; Try again |
| Views | All changes table, command line doors, Timeline lanes (stand-in of the Investigation timeline's Blackbox lanes, its Choose lanes picker with the Windows services group), Keyboard hint, 390 px |

## Run 1 (25 Dec 2026, after the build)

### 3.1 Precheck

Command (cloud container; Chromium from `@sparticuz/chromium` in `/tmp/chromium`, playwright-core and axe-core installed outside the repo; the tool's own `PW_CHROMIUM` and `PRECHECK_NODE_MODULES` options, no tool change):
`PW_CHROMIUM=/tmp/chromium PRECHECK_NODE_MODULES=/home/claude/pwtools/node_modules node tools/prototypes/precheck.mjs web/prototype/blackbox-charts-services-PROTOTYPE.html --out docs/prototypes/reviews/blackbox-charts-services-precheck`

First build: FAIL 2, WARN 1.
- FAIL first-screen-words 137 (budget 120). Fixed: the count sentence became three chips (9 watched, 1 changed, 0 stopped now; the full sentence is their aria-label), the status heading lost its second clause, the yellow bar went to six words, the quick button to "Only changed services".
- FAIL label-length: the status heading had 12 words. Fixed: heading "IIS web sites stopped at 13:02 UTC." and the sub-line "Running again since 13:41. Stop code 1067: an error." Every other status heading was cut the same way.

Final run:

```
PASS first-screen-words - 119 words at 1440x900 (budget 120)
PASS label-length - all labels within 8 words
PASS sentence-length - no sentence over 20 words
PASS overflow-390 - scrollWidth 390 vs innerWidth 390
WARN empty-gap - [first screen 390] 97px band with nothing in it inside <section class="card">
PASS overflow-1440 - scrollWidth 1440 vs innerWidth 1440
PASS contrast - no color-contrast violations
PASS click-dead - 7 clicked, 7 changed, 0 inert (data-proto-inert)
PASS layout-collisions - no text collisions or far icons
PASS state-shots - 7 screenshots of changed states
PASS console-errors - none during load and clicks
SUMMARY first-screen words: 119 (budget 120) | clicked 7 | FAIL 0 | WARN 1
```

PASS 10, WARN 1, FAIL 0. The WARN is rejected: the 97 px band is the part of the card below the fold of the scrolling charts body at 390 (the rows go on there); the same warning was accepted on the approved iisqueue prototype.

Words on first screen: 119 (budget 120; tight, so any later fix must take words out).

Why only 7 clicks: the precheck reloads after the State menu. A scratch Playwright sweep (not committed) did the rest: every visible button and summary in 16 states at 1440 and 390, 680 clicks, 0 page errors, no sideways scroll in any state in dark and light. 24 "no change" clicks, all on the "6 hours" chip that is already selected (it re-renders, as on the approved family). One bug found and fixed: "Not installed" at Last hour threw an error (the status read a change outside the range). Keyboard and layers, scripted: Esc closes the details box, then the "?" help, then the charts, each time focus goes back to the opener; Up and Down move between services, Left and Right between marks, Enter opens a mark's details. axe-core (WCAG 2 A and AA) on 10 states in dark and light: 0 violations; 1 or 2 "needs review" contrast nodes per state are state words on striped fills, which sit on their own darker backing.

Screenshots: `docs/prototypes/reviews/blackbox-charts-services-precheck/first-screen-1440.png`, `first-screen-390.png`, `states/` (7, from the precheck), `extra/` (10 key states: stopped and back with the restart details, stopped now, paused, many restarts at Last hour, gap and unreadable, not installed in light, 16 services, long names at 390, none installed, lane picker).

### 3.2 Impeccable and 3.3 AI Slop Detector

Pending for the PC. Both are skills installed only on the owner's PC (`~/.claude/skills/impeccable`, `~/.claude/skills/audit-ai-design-slop`); they were not run or fetched in the cloud container. The goldfish review (step 5) must not start until they have run on the PC and their findings are in a Run 2 section here.

Author notes for that run (not a substitute): no gradient, glow, emoji or decorative icon; the left-accent status card is the family pattern; patterns on the bars are there for colour-blind reading, check that they do not read as noise in the 16-row state.

## Run 2 (25 Dec 2026, after the round 1 triage, step 6)

Round 1 (`blackbox-charts-services-r1.md`: 0 blockers, 8 majors, 13 minors) was triaged there: 20 fixed, 1 fixed in part with the rest rejected (finding 16: the three command line door labels stay as on the approved iisqueue and iislog cards; `unravis` and `unravis-blackbox` are two real programs). Author for step 6: a new author continuing the prototype.

What changed on the screen: details open as a popover under the mark, row, legend item or stop code "?"; times follow the app header's time-zone choice (stand-in of `TimeZoneToggle`, London by default) with UTC in the details; the time axis is above the bars and sticky; a grouped mark's details offer a zoom ("Back to the wider range" in the tools); the headline of a stop has "Windows events near hh:mm" and a "?" on the stop code; restart counts add up; gap and unreadable headline with times and scope, the unreadable bar opens its reason and "Open Blackbox status"; the short Windows names left the rows (still in the details and titles); Choose lanes is reached from a stand-in of the Investigation timeline's "Blackbox lanes" ("Choose lanes", "Done"); Esc closes the prototype panels first.

### 3.1 Precheck

Same command and tools as Run 1 (`/tmp/chromium`, `/home/claude/pwtools/node_modules`, no tool change). First run after the fixes: FAIL 1 (first-screen-words 124: the zone, the axis now above the fold, the events button). Fixed by one in, one out (see the r1 triage "Words on first screen"). Final run:

```
PASS first-screen-words - 120 words at 1440x900 (budget 120)
PASS label-length - all labels within 8 words
PASS sentence-length - no sentence over 20 words
PASS overflow-390 - scrollWidth 390 vs innerWidth 390
PASS overflow-1440 - scrollWidth 1440 vs innerWidth 1440
PASS contrast - no color-contrast violations
PASS click-dead - 5 clicked, 5 changed, 0 inert (data-proto-inert)
PASS layout - no text collisions, far icons, spread rows or empty gaps (first screens and after every click)
PASS state-shots - 5 screenshots of changed states
PASS console-errors - none during load and clicks
SUMMARY first-screen words: 120 (budget 120) | clicked 5 | FAIL 0 | WARN 0
```

PASS 10, WARN 0, FAIL 0. The Run 1 empty-gap WARN at 390 no longer shows. Words on first screen: 120 (Run 1: 119).

Scratch sweeps (not committed): every visible button and summary in 16 states, at 1440 and 390, dark and light, London and India time: 2768 clicks, 0 page errors, no sideways scroll; the 40 "no change" clicks are the time range chip that is already selected. Keyboard, scripted: Enter on a mark opens its popover, Esc closes it and focus returns to the mark; Esc order is prototype panel, help, details, lane picker (back to the timeline), charts. axe-core (WCAG 2 A and AA) on 12 states with their popovers open, dark and light: 0 violations.

Screenshots: `blackbox-charts-services-precheck/first-screen-1440.png`, `first-screen-390.png`, `states/` (5), `extra/` (01 to 10 retaken; new: 11 paused zoomed, 12 India time, 13 timeline lanes, 14 stopped and back at 390).

### 3.2 Impeccable and 3.3 AI Slop Detector

Still pending for the PC (not installed in the cloud container; not run or fetched here). Run both on this version before round 2.

### Self-check boxes this round touched

- [x] A click shows its result next to what was clicked (popover under the mark or row, scrolled into view). Run 1's tick said "details box under the rows, in view"; round 1 showed it was not in view.
- [x] Every stop has a next action about the failure (Windows events near the stop, the stop code's meaning behind "?").
- [x] Flow continuity: "Done" in Choose lanes lands on the timeline with the lanes shown (0 extra clicks).
- [x] Times: one zone everywhere, the header's choice, UTC in the details.
- [x] Round 2 goldfish: done (`blackbox-charts-services-r2.md`), triaged there; see Run 3. It ran before 3.2 and 3.3, which are still pending for the PC.

## Run 3 (25 Dec 2026, after the round 2 triage: final auto gate, step 8)

Round 2 (`blackbox-charts-services-r2.md`: 0 blockers, 2 majors, 7 minors) was triaged there: 8 fixed, 1 fixed in part with the rest rejected (m4: left-out services are never recorded, so no screen can show them). Stop rule: no third review round.

What changed on the screen: a stop that is over reads "<service> was stopped for 39 minutes." with "13:02:15 to 13:41:00, running again now." in every range and zoom; the gap banner is one sentence; stop codes get plain words in the banner (1067 a crash, 1 a failure, 3 a missing file or folder); a restart after a long stop says how long it was down; the 24-hour axis carries Yesterday and Today; the notes say "Added to the watch list, but not on this server" and list left-out services by their plain names; the "could not be read at times" details give the likely cause; the Many restarts banner is one short line. One in, one out on the first screen: chip "1 changed", legend "grouped", yellow bar "Example data only."

### 3.1 Precheck (final run)

Same command and tools as Runs 1 and 2 (`/tmp/chromium`, `/home/claude/pwtools/node_modules`, no tool change). First run after the fixes: FAIL 1 (first-screen-words 125, the M1 banner); a second run at 122 after the chip and legend cuts; then the final run:

```
PASS first-screen-words - 120 words at 1440x900 (budget 120); densest block: "13:02:15 to 13:41:00, running again now. Stop code 1067: a crash.?"
PASS label-length - all labels within 8 words
PASS sentence-length - no sentence over 20 words
PASS overflow-390 - scrollWidth 390 vs innerWidth 390
PASS overflow-1440 - scrollWidth 1440 vs innerWidth 1440
PASS contrast - no color-contrast violations
PASS click-dead - 5 clicked, 5 changed, 0 inert (data-proto-inert)
PASS layout - no text collisions, far icons, spread rows or empty gaps (first screens and after every click)
PASS state-shots - 5 screenshots of changed states
PASS console-errors - none during load and clicks
SUMMARY first-screen words: 120 (budget 120) | clicked 5 | FAIL 0 | WARN 0
```

PASS 10, WARN 0, FAIL 0. Words on first screen: 120 (Run 2: 120).

Scratch checks (not committed): the status line, axis and notes read in 8 data states at Last hour, 6 hours and 24 hours, with every mark and every changed row opened (0 page errors); a button sweep of 13 states x 3 ranges at 1440 and 390 (0 page errors, no sideways scroll); the 24-hour ticks do not overlap at 1440 or 390.

Screenshots: `blackbox-charts-services-precheck/first-screen-1440.png`, `first-screen-390.png` and `states/` retaken in this run. `extra/` is from Run 2 and shows the old banner words.

### 3.2 Impeccable and 3.3 AI Slop Detector

Still pending for the PC (not installed in the cloud container; not run or fetched here). Run both on this version before it is shown (step 8). Step 8's other parts (open on nachi's screen, Desktop copy, `/mnt/project-files/prototypes/` copy) are also PC work and not done here.

## Step 4: self-check (UX-CHECKLIST, boxes not marked [auto])

### Next step
- [x] Every state has one clear next action: a stop names the service, time and stop code in the status line, and the row's marks open the details; Error has Try again; None installed has "How to add a service"; Not recorded has "Open Blackbox status"; all-green says so. Close charts is always there.
- [x] Failed or blocked states name the failure: "could not be read", "No reading", "Not recorded on this server", "The recording could not be read".
- [x] All-green: "All 9 services kept running." and "No change in the last 6 hours."
- [x] Nothing important is reachable only by guessing: the "?" help, the row button, the marks, the legend buttons and "All changes" hold the same facts as the hover read-out; nothing is hover-only (REQ-020).
- [x] Flow continuity: no save or connect on this screen. "Add chosen lanes" confirms in place; "Back to charts" returns.
- [x] Nothing the old screen did is lost. Today the built charts list `services` under "Windows services" in the generic line picker (`web/src/lib/blackboxSeries.ts` GROUP_TITLES); once P-04 lands, its state lines would draw as numbers there. The lane replaces that view for this group: the state line becomes the bars, the restarts line is the teal marks and the row details, Numbers becomes "All changes", the doors stay in "Use it from the command line". Builder note: the generic strip must not also draw `services.*.state` as a number line (REQ-021). The time range, zoom and other lanes are the existing chart shell and are not redrawn here.
- [x] No dead ends (connection sense): no connection form here; "Not recorded" points at Blackbox status.

### State shown in place
- [x] State is a word in the bar plus a fill and a pattern; status line has an icon shape and words.
- [x] A click shows its result next to the lane (details box under the rows, in view); the selected mark is filled.
- [x] The stopped service is the first row and the status line names it, its time and its stop code without opening anything.
- [x] "Is everything fine?" answers from the three chips and the status line in a few seconds.

### Plain words
- [x] States are words (stopped, running, paused...). The Windows number shows only next to its word in the details ("running (Windows state 4)"). No SCM, PID or "service manager" anywhere.
- [x] Short Windows names (W3SVC) are secondary, small, under the plain name; the plain names are the backend's fixed table.
- [x] Buttons say what happens: "How to add a service", "Only changed services: off", "Show all services", "Add chosen lanes", "Try again".
- [x] Numbers carry meaning: "9 watched", "0 stopped now", "Stop code 0: a normal stop", "Came up again 5 times".

### Everything connects
- [x] Where I am: "Charts: BG-SRV-UK-01", card "Windows services"; Close charts goes back to the Blackbox row.
- [x] Story in order: counts, status (what happened), rows (where), notes, details, legend, all changes, command line.
- [x] One name everywhere: "Windows services" in the card, the lane picker group and lane; never "Service state" (P-11 Eval 7).
- [x] Every row and every mark leads to its details.

### Real data and look
- [ ] Real snapshot: not possible yet (no Live recording with the group; P-12 will make one). Shaped on the real answer and labelled as example data.
- [ ] Impeccable and AI Slop Detector: run on the owner's PC, see Run 4 (Impeccable has open findings; detect not run).
- [x] Light and dark both read (screenshots `extra/06-not-installed-light-1440.png`; axe in both themes).
- [x] The demo bar does not hide anything the real screen would show.

### Layout and states
- [x] Every action was clicked and its result looked at, at 390 and 1440 (680-click sweep plus screenshots).
- [x] Keyboard: Esc closes the top layer, focus returns to the opener; arrows move between rows and marks; Enter opens details. The charts panel is a page panel in this prototype, not a modal, so there is no Tab trap to test.
- [x] State labels come from the cause: "stopped" only from a stopped reading; a gap is "no reading"; "could not be read" comes from the unread list; pause is not counted as a restart.

### Section review
- [x] Status line, rows, notes, details: always relevant. "All changes" and the command line are collapsed. The notes show only when the answer has them.
- [x] The details box is inline under the lane (a small read-out, not a dialog), closes with × and Esc.

### Text budget
- [x] A stranger gets the point from the chips, the red or amber status and the word in the bar.
- [x] Explainable things are chips, marks or patterns, not sentences.
- [x] Jargon (stop code, came up again, why a fast restart can be missed, how to add a service) is behind the "?".
- [x] Detail collapsed (All changes, command line, the per-mark details).
- [x] The count is said once (chips); the status line does not repeat it.

### Visual style
- [x] One focal point: the status line. At most 3 things compete: chips, status, the first (changed) row.
- [x] State never by colour alone: word plus pattern (solid, upright bars for paused, slants for starting and stopping, dotted outline for not installed, hatch for no reading, cross-hatch for could not be read).
- [x] Same pattern as the iisqueue and iislog cards (card head with "?", status line, legend, collapsed detail).
- [x] Squint test: the red block and the marks stand out from the green rows.

### Responsiveness and evidence (Step 14)
- [ ] `viewport-run.mjs`, keyboard.json, SPEC.md, BASELINE.md and the three review files are Step 8 and 14 work, not part of steps 0 to 4; not done in this run.

## Open for the owner

1. Lane questions the brief left to the prototype (BL-1008 decisions "Waits for prototype" 2 to 8) were answered by the author as shown in "About this prototype"; each is easy to change. Row order cannot use "automatic start first": start type is not recorded (REQ-004).
2. The count sentence of REQ-019 ("N services watched, M changed state in this window, K stopped") is shown as three chips to meet the 120-word budget; the sentence is kept for screen readers.
3. Note words say "on this server", not the packet's "on this host" (P-11 change 5), to match the other chart cards.
4. The series answer gives "could not be read" per window (the cover's `unread` names), not per reading, so the lane can only say "Could not be read at times" next to gaps. Drawing exactly which gaps were refused needs a per-reading field (backend change, not in P-04).
5. Adding a service stays the server command (no screen form in BL-1008); the help and the empty state show it.

## Run 4: steps 3.2 and 3.3 (26 Dec 2026, owner's PC)

How it was run:
- Impeccable critique. Method: dual-agent (A: a8be88c265c5a01de · B: afcad46e2c52cb87a). A reviewed the design, B collected browser evidence and ran the audit. `impeccable detect` did NOT run (the launcher `scripts/impeccable` is not installed; nothing was installed or fetched).
- AI Slop Detector: `audit-ai-design-slop` from its SKILL.md; its `../no-ai-design-slop/ARTICLE.md` catalogue is not installed.
- After the fixes, one confirmation pass (a single reviewer context, not dual-agent) repeated both checks in Chromium at 1440 and 390, dark and light.
- axe-core is not installed, so precheck skipped contrast. A computed-colour script checked HTML text and targets on the default state instead (0 failures). Chart (SVG) text contrast, a real screen reader and a real Windows high-contrast theme were not checked.

### 3.2 Impeccable: NOT PASSED, one P1 is partly open (owner's call)

Heuristics 28/40 (status 3, match 3, control 3, consistency 3, error prevention 3, recognition 2, flexibility 2, minimalist 3, error recovery 3, help 3). Specificity: grounded in this product. Cognitive load: 2 of 8 fail (chunking, working memory). Audit 16/20 before the fixes, 18/20 in the confirmation pass.

| Sev | Finding | Result |
|---|---|---|
| P1 | Banner could mislead: stop code 0 wording, unread services, a stop that began before the view, only the first stopped service named | Fixed (the "and N more are stopped now" wording was checked with injected data; no state button produces it) |
| P1 | Marks cover the states they mark | Partly: marks closer than 24 px now merge. Open for the owner: a separate mark lane, a minimum segment width, a distinct restart shape |
| P2 | All changes table split words at 320; focus did not enter a mark tip; changes were not announced | Fixed |
| P2 | Chrome (footer, card wrapper, header) pushes the chart down | Open for the owner |
| P2 | Long keyboard path; segments not focusable | Open: only tip focus fixed |
| P2 | No gridlines or crosshair across services | Open for the owner |
| P2 | State word hidden in narrow segments; forced colours not handled | Open |
| P2 (read-through) | Name buttons and marks under 24 px; 9 to 10 px badges | Fixed (commit 85093b628; dots recentred in a043a48be) |
| P3 | Hard-coded shadows; targets under 44 px; no h1; 6 px side stripe; loading not announced; error headings skip H2 to H4; "could not be read" sits on the hatch | Open (no h1: the screen is a dialog in the app) |

Personas: Alex (no shortcuts or custom range); Sam (long tab order, durations on pointer only); Jordan ("grouped" bubbles unexplained until the legend; stop code). Minor: zoomed ticks drop seconds; "13:41 to 13:55, 15 minutes" may read as downtime; one hatch for both gap kinds; long names truncate; copy says "Copied" even on failure.

### 3.3 AI Slop Detector: PASS

No P0, P1 or P2. No gradient, glow, decorative icon, filler copy or fake proof; the page says its data is example data. One P3 slop pattern: the thick left stripe on status boxes (app style is 3 px).

### Precheck after the fixes

FAIL 0, WARN 1 (contrast skipped). 120 words. First screens and state shots refreshed; `extra/` shots are from an earlier run and predate these changes. No real snapshot.

## Run 5 (26 Dec 2026, cloud container): the Run 4 P1 on marks, within lane look A

Scope: a technical fix of the one open P1 inside the approved look (round 5, lane look A: one coloured bar per service with the state written in it, restart marks at the bar). Impeccable and the AI Slop Detector were NOT re-run here: both are installed only on the owner's PC. The P1 result below is the author's own check, not Impeccable's verdict.

### What changed per finding

| Run 4 finding | Run 5 |
|---|---|
| P1 Marks cover the states they mark | Fixed in the prototype, waits for Impeccable on the PC. Each bar now has a 14 px mark gutter on top and an 18 px state bar under it (32 px a row, 2 px between rows). Every mark (change, stop, restart, grouped) is drawn in the gutter and joined to its bar by a short tick that ends at the bar's top edge; nothing is drawn over a state's fill or word. The 24 px click target stays (transparent, so it hides nothing); the focus ring is drawn on the mark itself. A scripted check over 14 states x 3 ranges at 1440 and 390, dark and light, found no mark shape overlapping a state bar. 16 services: the rows take 556 px at 1440 (Run 4: 618 px; 14 px of it is the "stopped" word under one bar). |
| P1, "a minimum segment width" | Done. A state shorter than 3 px is drawn 3 px wide from its real start (moved left only at the right edge) and sits above its neighbours, a stop above all. Its word is hidden in the bar (a stop, pause or "not installed" still gets its word under the bar, as before). Nothing claims a length: the hover read-out over such a piece gives its real times and "drawn wider to stay visible", and the mark details, All changes and the help ("A very short state is drawn 3 px wide ...") keep the real times. The bars' inner padding moved onto the word, so a piece narrower than 8 px is no longer drawn 8 px wide either. Example: Many restarts at 24 hours shows Memurai's three 15-second stops as three red 3 px pieces (they were under one pixel). |
| P1, "a distinct restart shape" | Done. A change is a small diamond; a restart is a teal turn arrow; grouped is a small pill with the count (teal when one of them is a restart). The legend shows all three shapes; its "restart" and "grouped" details say what the shape and the teal mean. |
| P3 thick left stripe (Slop P3, Impeccable P3 "6 px side stripe") | Fixed: status line, notes and the "Only changed" answer use the app's 3 px. |
| P3 hard-coded shadows | Fixed: one `--shadow` token per theme (softer in light). |
| P3 loading not announced | Fixed: "Reading the recording…" is written to the page's live region. |
| P3 error headings skip H2 to H4 | Fixed: the error heading is an h3 (same look). |
| P3 "could not be read" sits on the hatch | Fixed: the words on the two hatched fills sit on a solid backing. |
| Minor: zoomed ticks drop seconds | Fixed: a range of 30 minutes or less shows seconds on the ticks and in "Zoomed to". |
| Minor: "Copied" even on failure | Fixed: "Copied" only when the clipboard took it; otherwise "Not copied: text selected" (announced) and the command is selected to copy by hand. |

### Still open

- Open for the owner (unchanged): chrome pushing the chart down; no gridlines or crosshair across services; targets under 44 px; the many-restarts line "13:41 to 13:55, 15 minutes" may read as downtime; one hatch for both gap kinds.
- Open (not cheap or not checkable here): long keyboard path and segments not focusable; state word hidden in narrow segments (only stop, pause and not installed get it under the bar); forced colours (no Windows high-contrast check possible here); a real screen reader; no h1 (the screen is a dialog in the app).
- Impeccable has to confirm the P1 on the PC. The about-this-prototype note now describes the gutter, the shapes and the 3 px rule.

### 3.1 Precheck

Same command and tools as Runs 1 to 3 (`/tmp/chromium`, `/home/claude/pwtools/node_modules`, no tool change); axe-core is installed here, so contrast ran:

```
PASS first-screen-words - 120 words at 1440x900 (budget 120); densest block: "13:02:15 to 13:41:00, running again now. Stop code 1067: a crash.?"
PASS label-length - all labels within 8 words
PASS sentence-length - no sentence over 20 words
PASS overflow-390 - scrollWidth 390 vs innerWidth 390
PASS overflow-1440 - scrollWidth 1440 vs innerWidth 1440
PASS contrast - no color-contrast violations
PASS click-dead - 5 clicked, 5 changed, 0 inert (data-proto-inert)
PASS layout - no text collisions, far icons, spread rows or empty gaps (first screens and after every click)
PASS state-shots - 5 screenshots of changed states
PASS console-errors - none during load and clicks
SUMMARY first-screen words: 120 (budget 120) | clicked 5 | FAIL 0 | WARN 0
```

PASS 10, WARN 0, FAIL 0. Words on first screen: 120 (unchanged; nothing was added above the fold).

Scratch checks (not committed): every mark, legend item and row label clicked in 14 states x 3 ranges at 1440 and 390, dark and light (2360 clicks, 0 page errors, 0 marks over a bar); a mark opens with Enter and Esc returns focus to it; the copy failure and success paths; axe-core (WCAG 2 A and AA) on 8 states with a mark's details open, dark and light: 0 violations.

Screenshots: `blackbox-charts-services-precheck/first-screen-1440.png`, `first-screen-390.png` and `states/` from this run; `extra/` 01 to 14 all retaken in this run (same names and states as Run 2; 01 now opens the grouped restart mark).
