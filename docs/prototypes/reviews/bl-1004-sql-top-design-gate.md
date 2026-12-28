Approved: not yet (BL-1011 round; decisions.md "Prototype approval" is open)

# Design gate: bl-1004-sql-top prototype (BL-1004 P-05, P-06, P-07)

Prototype: `web/prototype/bl-1004-sql-top-PROTOTYPE.html` (one standalone file, inline CSS and JS, tokens and card styles of the approved charts pop-up, `blackbox-status-charts-PROTOTYPE.html` and `blackbox-charts-sqlchecks-PROTOTYPE.html`). Research: `docs/prototypes/research/sql-top-statements.md`. Plan brief: `.forge/bl-1004-sql-deadlocks-top-statements/plan.md` "Prototype brief for BL-1011". Screens: `docs/prototypes/bl-1004-sql-top/screens/`. Goldfish round 1: `bl-1004-sql-top-r1.md` (0 blockers, 8 majors, 15 minors), round 2: `bl-1004-sql-top-r2.md` (0 blockers, 4 majors, 10 minors), both triaged in their files. No round 3 (PIPELINE stop rule).

Step 0 goal: on the Blackbox charts for one host and range, a first-time investigator sees the deadlocks on the time axis (exact or counted) and, in one more card after the five SQL Server cards, the statements that used the most SQL Server CPU in that range, with an honest sentence for every "no data" case.

## Real data status (read this first)
Example data only, in the shape of the server's answer on origin/develop 66a818baa (`internal/server/blackbox_sqltop.go`, `blackbox_sqldeadlocks.go`, golden `internal/server/testdata/bl1004-series.golden.json`): rows with rank, hash, CPU, total time, reads, runs, plans with first seen, new plan seen and its time; states rows, none, not-recorded, cut; deadlock states rows, none, counter-only, not-recorded; deadlocksCut and deadlocksTotal. No live Deep recording exists (UK-01 is not on Deep, D-3 A). The first row's hash `0x1A2B3C4D5E6F7081` is the golden's; every number is made up. Two fields are drawn that the answer on develop does not carry yet, both from owner decisions: the procedure name or id per row (D-1 B) and the rough count on a counted mark (D-2 as answered). The packets that build them add the fields first.

## Run 1 (25 Dec 2026, cloud container, author)

Browser: `@sparticuz/chromium` at /tmp/chromium with playwright and axe-core from `/home/claude/work/pw` (README "A real browser in the cloud container"). Command: `PRECHECK_NODE_MODULES=/home/claude/work/pw/node_modules PW_CHROMIUM=/tmp/chromium node tools/prototypes/precheck.mjs web/prototype/bl-1004-sql-top-PROTOTYPE.html --out <dir>`.

First pass: FAIL 4, WARN 4. Fixed:
- FAIL first-screen words 129 (budget 120): the toolbar's second sentence removed, "Not recorded because" shortened to "Why", "in this hour" dropped from the summary (the range is in the tools row).
- FAIL label length: summary heading 10 words, now at most 7 ("About 7 deadlocks and 1 new plan").
- FAIL icon-far on the phone deadlock chip: the chip spanned the lane and its arrow sat far from the words. Chip now starts at the left and has no arrow (aria-expanded carries the state).
- FAIL icon-far "Phone width": the 390 view only switched when the toolbar button was pressed, not when the window was narrow. The view now follows the window width too.

Final pass (same command; output in `bl-1004-sql-top-precheck/precheck-output.txt`): exit 0, FAIL 0, WARN 4. Words on first screen: 119.
- PASS labels, sentences, overflow 390 and 1440, contrast (axe-core installed), 80 clicked and 80 changed, no text collisions or far icons, no console errors.
- WARN empty-gap in the SQL Server card (390 first screen, Totals low): the band is the chart's plot area between grid lines. Accepted, it is the drawing (the sqlchecks prototype has the same warning).
- WARN empty-gap Loading (335 px) and Error (503 px): the existing chart skeleton and the existing series error, which this item does not change. Accepted.
- The precheck stops at 80 clicks in DOM order. My own Playwright sweeps covered the rest: every Statements state times every Deadlocks state at 390 and 1440 with three rows opened and the phone chip open (no sideways overflow, nothing outside the panel, no page error); keyboard (Tab to a mark, Enter opens its note with focus on "See top statements", Esc closes and focus returns to the mark, the jump focuses the card heading and "Back to the deadlock" reopens the note, Enter on a row opens its detail, Esc closes it and focus returns to the row).

Impeccable (step 3.2): PENDING. The skill is on the owner's PC only; not run or fetched here.
AI Slop Detector (step 3.3, `audit-ai-design-slop`): PENDING, same reason. Both run on the PC before the goldfish round; the goldfish does not start while they are open.

## Self-check (step 4, UX-CHECKLIST boxes not marked auto)

KNOWN-CONFUSIONS walk: text budget and one in, one out (119 words, help behind "?"); no monotone wall (summary line, chart card, short cards, one table); every state of the state set has its own toolbar button and was looked at; no jargon on the first screen (no hash, qhash, delta, DMV, plan handle, fingerprint); a panel a button opens closes on Esc and has a visible Close (the deadlock note), focus returns; nothing the old screen did is dropped (below).

Fixed during the self-check: counted marks read "~2", which renders like "-2" (now "about 2"); the mark note covered the marks (moved below the lane); the restart's dotted line had no key entry (added "Recorder restart"); the not-recorded deadlock line said SQL Server's counters were not read while the SQL charts drew SQL counters (now "The deadlock counter was not in these readings."); the "Who lost?" help was a bare "?" (now labelled); Esc did not close an open row detail (it does now); the collapsed What happened card had a large empty band (details no longer a grid card).

Next step
- [x] Every state has one next action: rows: "See top statements" and the row detail; none: "SQL Server was read" (nothing to do); not recorded: "Open What to record" (Deep off), "Open status" (reader stopped), "Nothing to do here" (too old); cut: the sentence says totals are low; error: "Try again".
- [x] Flow continuity: nothing is saved or connected here. Not applicable.
- [x] Nothing the old screen did is lost: the charts pop-up's picker, the other groups, range chips and Close are unchanged and out of frame (the range chips and Close are inert stand-ins); the five SQL Server cards of 24 Dec are shown shortened and unchanged; What happened keeps the recorder notes (the restart row is shown).
- [x] No dead ends: every mark has a note with "See top statements" and Close; every jump has a Back.

State shown in place
- [x] Exact deadlock: filled diamond plus dotted line through each chart; counted: hollow ring, no line, with "about N". Shape plus colour, never colour alone.
- [x] "Is everything fine?" from the top: the summary line with tone bar and icon.
- [x] A state change shows where it happened (the mark's note opens under the lane; a row opens in place).

Plain words
- [x] "Statement 1A2B3C" (lengthened when two share 6 digits: 7F00A1C and 7F00A1D); the code and "it is not the text" behind "?". Column names as REQ-042; the sort is named in the header ("CPU time in this range", arrow down).
- [x] Procedure line per row (D-1 B): "In dbo.usp_SaveBasket", "Procedure 1977058079, name not visible", or "Not part of a procedure".
- [x] D-6 A: "A new plan was seen at 10:31: plan 0x5D02... after plan 0x9A11..." with both codes; never "plan changed".
- [x] Numbers carry units (s, m, h); counts are counts.

Everything connects
- [x] Same names in summary, lane, note, What happened and table ("deadlock", "counted", "New plan seen").
- [x] Story order: summary, SQL Server charts with marks, What happened, the five cards, Top statements.

Real data and look
- [ ] Real snapshot: NOT ticked. Example data in the server's shape (see the top of this file); a real Deep read waits for D-3.
- [ ] Impeccable and AI Slop Detector: run on the owner's PC, see Run 4 (Impeccable has an open finding; detect not run).
- [x] Light and dark both readable (screen 06 is light).
- [x] The yellow bar says "Example data, not read from a server." and nothing in the app frame pretends otherwise.

Layout and states
- [x] Every action clicked and its result looked at, at 390 and 1440 (sweeps above).
- [x] Keyboard: Esc closes the note, the phone chip list, a row detail and the last help; focus returns. The note is not modal, so Tab is not trapped (it is a popover, like the chart help).
- [x] State labels come from the cause: "counted" only from the counter, "exact" only from the log; a counted mark is shown only when exact times do not account for all it counted (10:30 to 10:35: about 3 counted, 1 exact).

Section review
- [x] Top statements: relevant only on the SQL Server charts; always shown there, with a no-data sentence when empty; one more card after the five (the ledger's placement note).
- [x] What happened: collapsed with a count.
- [x] Query text (D-4 B): not shown at all. It is not built and waits for an independent review and BL-1211 H10; a placeholder would promise a feature that may change or fail review and would add words to every row. The "?" says the code is not the text.

Text budget and visual style
- [x] 119 words on the first screen; one focal point (the summary line and its one primary button); at most three things compete (summary, marks, charts).
- [x] Detail collapsed: row detail, all plans seen, the watched-list "?" (the D-5 sentence in full behind it), "Which session lost?".
- [x] Squint test: the summary bar, the red marks and the table stand out.

## Open, for the goldfish and the owner
1. Two "plan" ideas on one screen (Query Store card vs plan cache, D-6 A): round 1 finding 2 confirmed it. Answered in run 2 below: the new-plan box says the Query Store card looks only at the slowest plans; the approved card is unchanged.
2. Top statements sits after the five SQL Server cards (ledger "BL-1004.top-place"), about 1,200 px down at 1440. The summary's "See top statements" is the way there. The goldfish should judge whether that is enough.
3. A new plan is listed in What happened and on its row, not drawn on the time axis, to keep the axis to deadlocks only. REQ-041's "open the New plan seen marker's statement and back" is met by What happened, "Show statement" and "Back to What happened".
4. Registry: the slug `bl-1004-sql-top` is not in `docs/prototypes/registry.json`; P-06 Changes 7 leaves joining the `blackbox-status` gate or a gate of its own to the BL-1011 round.
5. In "Long numbers" the CPU time (1 h 12 m) is longer than the hour: possible on a many-core server, but it may surprise.

## Run 2 (25 Dec 2026, cloud container, author, after goldfish round 1)

What changed (triage in `bl-1004-sql-top-r1.md`): times local first and UTC second; working range chips (Last hour, Last 24 hours, Last 7 days); a per-bin deadlock lane (5 minutes, hour, 6 hours) above 12 exact marks and on every range longer than an hour, with no lines through the charts then; counted marks that share a reading with an exact one say "about N more"; the deadlock note opens in the flow under the lane; Error keeps the charts and shows the failure in the Top statements card with Try again and Open status; the new-plan box names the statement and says what the Query Store card covers; the opened row drops the repeated number tiles and says what a new plan means; restart line long-dashed.

Precheck (same browser and command as run 1; output in `bl-1004-sql-top-precheck/precheck-output.txt`):
- First pass: FAIL 1 (first-screen words 121, the longer time line). Fixed: the middle axis label "50" dropped from both charts (the grid line stays), "·" replaced by a comma.
- Final pass: exit 0, FAIL 0, WARN 3. Words on first screen: 119. PASS labels, sentences, overflow 390 and 1440, contrast, 80 clicked and 80 changed, no collisions or far icons, no console errors.
- WARN empty-gap, first screen 390 and Totals low: the chart plot area between grid lines, as in run 1. Accepted.
- WARN empty-gap Loading (335 px): the existing chart skeleton. Accepted. The run 1 Error warning is gone (Error no longer empties the window).
- Own Playwright sweep (the precheck stops at 80 clicks): every Statements state times every Deadlocks state times the three ranges, at 1440 and 390; the first four marks or bins of each opened and closed, three rows opened, the phone chip list opened and a mark in it, What happened "Show" opens the right mark or bin. No page error, no sideways overflow, every note opened. Screenshots looked at: default, exact and counted notes, Over 50 and a bin note, 24 hours and a bin note, 7 days, Error, Top statements, an opened row, Long numbers, Not recorded with the Deep "?", What happened, phone Long numbers and the 24-hour chip list.

Spec words to update at approval (REQ-043): "No statement was heavy in this range. SQL Server was read." is now "No heavy statement in this range" / "Nothing to do here."; the Error state shows "Top statements could not be read" in the card instead of the series error over the whole window; "(the Deep setting)" moved behind a "?".

Impeccable (step 3.2): PENDING, on the owner's PC only; not run or fetched here.
AI Slop Detector (step 3.3, `audit-ai-design-slop`): PENDING, same reason.

## Run 3: final auto gate (step 8; 25 Dec 2026, cloud container, author, after goldfish round 2)

What changed (triage in `bl-1004-sql-top-r2.md`: 13 fixed, 1 rejected): CPU time and Total time sort the returned rows (header buttons with aria-sort; phone "Sort by" chips; the # column only under the CPU order); an opened row shows the average per run over the range and a "?" beside Copy code (query hash, Query Store, sys.dm_exec_query_stats); the new-plan banner says "Query Store can show whether it got slower" and the Query Store card reads "No slow query changed plan"; all-clear banner without a primary button; "about +2" and "≈4" on the lane; the Over 50 lane hatches the stretch before the oldest drawn deadlock; one time-line format with UTC for every range; "?" on "name not visible"; "It needs SQL Server 2016 or later"; phone status buttons under the text.

Precheck (same browser and command as run 1; output in `bl-1004-sql-top-precheck/precheck-output.txt`, first screens and visible text beside it):
- First pass after the fixes: exit 0, FAIL 0, WARN 2. Final pass (no edit between): exit 0, FAIL 0, WARN 2. Words on first screen: 118. PASS labels, sentences, overflow 390 and 1440, contrast, 80 clicked and 80 changed, no collisions or far icons, no console errors.
- WARN empty-gap, first screen 390: the chart plot area between grid lines, as in runs 1 and 2. Accepted.
- WARN empty-gap Loading (335 px): the existing chart skeleton. Accepted. The run 2 "Totals low" warning is gone.
- Own Playwright sweep (the precheck stops at 80 clicks): every Statements state times every Deadlocks state times the three ranges times both sorts, at 1440 and 390 (420 states), with the new-plan row, two more rows, the code, name and plan "?" and Show all opened and the first mark clicked: no page error, no sideways overflow, the 1440 table never scrolls sideways. axe-core (WCAG 2 A and AA) on an opened row sorted by Total time with Over 50, dark and light, 1440 and 390: no violation. Screenshots looked at: the Over 50 lane, the Top statements card with an opened row and its "?", the phone banner and sort chips.

Spec words to update at approval (besides those under run 2):
- REQ-041: the header names the sort ("CPU time in this range", the default) and Total time sorts too; the client reorders the returned rows, the rank and sums stay the server's (REQ-021 holds: nothing recomputes them). REQ-041's "one sentence says object names are not recorded yet" is already overtaken by D-1 B.
- REQ-042: the "New plan seen" help is now the plan "?" ("A plan is how SQL Server runs a statement. ... Query Store keeps timings per plan."), and the banner says "Often normal. Query Store can show whether it got slower." instead of "worth a look when the statement also got slower"; the opened row adds "Average per run in this range" and the code "?" names the query hash (behind a click, never on the first screen).
- REQ-043: the too-old reason adds "It needs SQL Server 2016 or later." and drops "Nothing to do here."; when nothing needs attention the summary reads "No deadlock, no heavy statement" with no button.
- Approved sqlchecks Query Store card: its all-clear status "No query changed plan" reads "No slow query changed plan" here; the owner confirms or keeps the approved words.

Still open: whether the server should also return the statements with the most total time (a statement that mostly waited can miss the 20 by CPU; spec and server, not this prototype).

Impeccable (step 3.2): PENDING, on the owner's PC only; not run or fetched here.
AI Slop Detector (step 3.3, `audit-ai-design-slop`): PENDING, same reason.

## Run 4: steps 3.2 and 3.3 (26 Dec 2026, owner's PC)

How it was run:
- Impeccable critique. Method: dual-agent (A: aa862cf1e7a997866 · B: afcad46e2c52cb87a). A reviewed the design, B collected browser evidence and ran the audit. `impeccable detect` did NOT run (the launcher `scripts/impeccable` is not installed; nothing was installed or fetched).
- AI Slop Detector: `audit-ai-design-slop` from its SKILL.md; its `../no-ai-design-slop/ARTICLE.md` catalogue is not installed.
- After the fixes, one confirmation pass (a single reviewer context, not dual-agent) repeated both checks in Chromium at 1440 and 390, dark and light.
- axe-core is not installed, so precheck skipped contrast. A computed-colour script checked HTML text and targets on the default state instead (0 failures). Chart (SVG) text contrast, a real screen reader and a real Windows high-contrast theme were not checked.

### 3.2 Impeccable: NOT PASSED, one P1 is open (owner's call)

Heuristics 27/40 (status 3, match 3, control 3, consistency 3, error prevention 3, recognition 2, flexibility 2, minimalist 2, error recovery 3, help 3). Specificity: not generic AI output, though the page structure is. Cognitive load: 3 of 8 fail (chunking, visual hierarchy, working memory). Audit 15/20 before the fixes, 17/20 in the confirmation pass (taken before the last two fixes below).

| Sev | Finding | Result |
|---|---|---|
| P1 | Top statements sits below five approved cards (about 965 px at 1440, 1090 px at 390) | Open for the owner: the prototype places it after the approved cards |
| P1 | Summary button led to an empty or error card | Fixed |
| P1 | Silent loading, lost focus; chart had no text alternative | Fixed |
| P2 | Deadlock note pushes the charts away | Open for the owner (placement) |
| P2 | "What happened" had no expand cue | Fixed (chevron); event count in the heading not added |
| P2 | Focus after Try again and resize; hidden table caption; forced colours on SVG text | Fixed |
| P2 (confirmation pass) | At 390, closing a deadlock note opened from the list sent focus to the chip, not the list item | Fixed |
| P2 (confirmation pass) | Forced colours left chart lines and legend symbols in theme colours | Fixed (Chromium emulation only) |
| P2 (read-through) | "?" buttons 22 px; 10 px text | Fixed (commit 732045967) |
| P3 | Coloured left stripes; shadow; targets under 44 px; sideways table scroll at 500 to 690 px; long names break mid-word; 24h change not re-announced | Open |

Personas: Alex (no chart hover values, no unit on the lock-wait scale, deadlock cannot narrow the list, two sortable columns); Sam (every timeline button is named "Show", tiny "about 2", 7-day bins hard to tell apart); Casey (long list, deadlock times one tap away). Minor: faint loading skeleton; "Nothing heavy" banner beside an amber summary.

States viewed by the design reviewer at 1440 and 390, dark and light: all statement states including Loading, three Why states, all deadlock states, watched list, 24h and 7d, mark note; row open, help, back, narrow list, "What happened" expanded, Total sort, Show all 20 (dark only). Not checked: touch, the real app, copy code.

### 3.3 AI Slop Detector: PASS

No P0 or P1. No decorative layers, filler copy or fake proof; the page says its data is example data. Open P2: the same new plan is announced in the summary, card banner, row chip and opened row (not changed: each has a job; the owner may drop the card banner).

### Precheck after the fixes

FAIL 0, WARN 3 (contrast skipped; two empty-gap warnings). 118 words. Output in `bl-1004-sql-top-precheck/precheck-output-run4.txt`; first screens refreshed. No real snapshot.

## Run 5: technical fixes after the Impeccable critique (26 Dec 2026, cloud container, author)

Impeccable and the AI Slop Detector were NOT re-run here: both run only on the owner's PC. Everything below is the author's own fix and check, not a new critique verdict.

What changed, per Run 4 finding:

| Run 4 finding | Run 5 |
|---|---|
| P1 Top statements below the five approved cards | Order kept (ledger "BL-1004.top-place": one more card after the five). New: a "Top statements ↓" link at the right of the time row, which stays in view while the panel body scrolls. It moves focus to the card heading, and the card then offers "Back to the top". It shows in every state except Loading, also with Nothing heavy, where the summary has no button. The summary's "See top statements" and the deadlock note's "See top statements for this hour" are unchanged. The five cards are not reordered or restyled. The placement itself stays the owner's call. |
| (for that call) | URL switch `?order=first` draws Top statements before the five cards, everything else the same, for the approval pictures only. Nothing on the page shows it. With no parameter the order is after the five. Card heading at 1440 x 900, from the top of the panel body: 965 px after the five (page y 1175), 718 px with `?order=first` (page y 928). The first screen ends at page y 900 in both. |
| P3 coloured left stripes | The summary bar goes from 6 px to 3 px, the app's usual width. The status lines in the Top statements card keep 6 px, because the approved SQL Server cards use 6 px (`BlackboxSqlCheckCards.svelte` `.status`), and so do the help notes at 4 px. The five cards are untouched. |
| P3 shadow | The deadlock note's drop shadow is removed. The note opens in the flow, so its border is enough. |
| P3 sideways table scroll at 500 to 690 px | When the panel body is under 680 px wide, the rows show as the phone list (with the sort chips), at any window width. Measured: the table needs 604 px, so it never scrolls sideways now. |
| P3 long names break mid-word | Procedure names break after a dot or an underscore (`<wbr>`), and mid-word only as a last resort. |
| P3 24h change not re-announced | A range chip now announces the range and the summary, for example "Last 24 hours: About 13 deadlocks and 1 new plan". |
| Persona: every timeline button named "Show" | The What happened buttons read "Show on chart" and are named "Show on chart, deadlock 14:31:40" or "Show on chart, counted deadlocks 14:35". "Show statement" is named after its statement. |
| Persona: no unit on the lock-wait scale | The top tick reads "100/s". |
| Persona: tiny "about 2" | The lane's count labels go from 11 px to 12 px. |
| Minor: faint loading skeleton | Skeleton bars use the line colour, a step brighter. |

Still open:
- P1 placement: the owner's call between after the five (default, with the link) and first among the SQL Server cards (`?order=first`).
- P2 Deadlock note placement (it pushes the charts down): left as it is, the owner's call.
- P2 (AI Slop) the same new plan is announced four times (summary, card banner, row chip, opened row): left as it is, the owner may drop the card banner.
- P2 "What happened" has no event count in its heading.
- P3 targets under 44 px at desktop width (32 px small buttons, 28 px marks, 24 to 28 px "?"). The phone layout uses 44 px.
- Personas: no hover values on the charts; a deadlock cannot narrow the statement list; 7-day bins are hard to tell apart; the "Nothing heavy" banner next to an amber summary.
- At 390 the link takes a line of its own under the time text, in the part that does not scroll. See 06-390.png.

Precheck (`node tools/prototypes/precheck.mjs web/prototype/bl-1004-sql-top-PROTOTYPE.html`, Chromium from npm `@sparticuz/chromium`, with axe-core, so contrast ran this time): exit 0, FAIL 0, WARN 2 (the same two empty-gap warnings as Run 3: the chart plot area at 390 and the Loading skeleton). First-screen words: 120 (budget 120; the link adds 2). Labels, sentences, overflow at 390 and 1440, contrast, 80 clicked and 80 changed, collisions, console: PASS. Output in `bl-1004-sql-top-precheck/precheck-output-run5.txt`, first screens and visible text refreshed.

Own Playwright checks: the link moves focus to the card heading by click and by Enter, Back to the top returns focus to the link with the body at the top, it works with Nothing heavy and is hidden while Loading, `?order=first` draws summary, SQL Server, What happened, Top statements, then the five, and "order=" is nowhere in the visible text. At 620 px the list shows, a row opens and Escape closes it. No page error.

Approval pictures (real Chromium screenshots of this file, example data): 01-first (1440 dark, default, the link at the right of the time row), 02-after-five and 03-first-among (the whole panel at 1440 in a tall window, with a dashed mark in the left margin where the 1440 x 900 first screen ends; the mark is added to the picture only), 04-table (the card with the new-plan row open), 05-deadlock (an exact mark and its note), 06-390. No real snapshot: UK-01 is not on Deep.

## Run 6: deadlocks redrawn after the owner's note (28 Dec 2026, cloud container, author)

Why: the owner did not approve the prototype (26-27 Dec): "SQL Server Deadlock chart is not understandable a lot. Do research and see how others on internet show it and check based on that and retry". A research pass over 15 tools (SolarWinds DPA, SQL Sentry, SolarWinds Observability, Redgate SQL Monitor, Datadog, New Relic, Grafana, Azure Monitor, Quest Foglight and Spotlight, Idera, Dynatrace, sp_BlitzLock, Erik Darling's Performance Monitor, the SSMS graph, a Thwack heat map) recommended option A: a count per interval on the same time axis as the other charts, plus a list of deadlocks. No tool mixes counter marks and event marks in one strip, which the old strip did.

What changed (deadlock part only; Top statements, the five cards, the link at the top and `?order=first` are kept):
- The diamond and ring strip is gone, and so are the dotted lines through the charts. In its place: "Deadlocks per minute" (per 15 minutes over 24 hours, per 2 hours over 7 days), a bar lane on the charts' time axis, with a y-axis of whole numbers.
- Each bar: solid part = deadlocks with an exact time; hatched part = counted only (the counter's rise in its 15-second reading minus the exact times inside that reading, never below 0). D-2 holds: nothing is counted twice, a counted deadlock has a rough count ("about") and its 15-second window, never an exact time. The lane head is the legend and the breakdown ("3 exact", "about 4 counted only"), so the parts add up to the summary ("About 7 deadlocks").
- A reading across a gap in the recording longer than one bar is a low hatched band over the gap with "about N", never one bar. A gap at least one bar long is shaded "Not recorded" on every chart. A recorder restart is a small triangle on the time axis, not a full-height line.
- Hover or keyboard focus on a bar shows its sentence ("14:31 to 14:32: about 3 deadlocks. 1 with exact time, about 2 counted only."). Click, Enter or Space selects it: its time is shaded on all three charts, the lane head says "Showing 14:31 to 14:32" with "Top statements then" and "Show the whole hour", the list narrows, and Top statements narrows to the 5-minute statement readings around it ("From 14:30 to 14:35", with the same undo button and one line: figures are read every 5 minutes and are not linked to a deadlock). Arrow keys, Home and End move between bars; Esc undoes the selection.
- "Deadlocks in this hour" under the charts: one row per deadlock, newest first, time first ("14:31:40, Deadlock, exact time"; "Between 14:31:30 and 14:31:45, About 2, counted only"), 5 rows then "Show N more", "Show on chart" per row. One line says what the data lacks: "The recording keeps only the time, not which sessions or statements were in a deadlock." No victim, process or statement text: the recorder reads only the timestamp (`internal/bbsql/extras_deadlocks.go`, spec Non-goals) and D-4 text is not built.
- Over 50: the answer keeps the newest 50 exact times; the counter still counts the 23 older ones, so they show as counted only and "Exact times kept for the newest 50 of 73" sits under the charts (REQ-045 words to be updated by the build packet).
- What happened uses the same words for deadlocks; its "Show on chart" selects the bar.

Precheck (same command, Chromium /tmp/chromium, playwright-core and axe-core from /home/claude/pwtools/node_modules): exit 0, FAIL 0, WARN 5. Words on first screen: 118 (run 5: 120). First pass had FAIL 136 words and a 14-word bar name; fixed by merging the legend into the lane head (one in, one out: the bottom legend lost "Exact time recorded" and "Counted only, no exact time"), by shading only gaps at least one bar long (a 10-second gap now shows only as the restart mark), by short bar names (the full sentence is the tooltip and `aria-describedby`) and by moving the list heading, which sat under the footer, 12 px down. Output in `bl-1004-sql-top-precheck/precheck-output-run6.txt`.
- WARN empty-gap at 390 (chart plot area) and Loading (skeleton): as in runs 1 to 5, accepted.
- WARN empty-gap 276 px in the list and 102 px in the SQL Server card, after a 7-day bar was selected in the precheck's cumulative state (phone width, light theme, Over 50): the wrapped time cells and the chart plot area. Accepted, it is the drawing.
- WARN empty-gap 107 px after "Show on chart": the lane's plot area above short bars. Accepted.

Self-check (step 4, the UX-CHECKLIST boxes not marked auto):
- [x] One focal point (the summary and its button); the lane head answers "how many, which kind" in numbers; three things compete at most (summary, lane, charts).
- [x] State shown by shape and colour: solid vs hatched fill, grey shading for not recorded, a triangle for a restart; never colour alone.
- [x] Every bar, band and list row leads somewhere (selection, list, Top statements); every selection has a visible undo ("Show the whole hour") and Esc; focus stays on the bar and returns to it from Top statements' Back.
- [x] Jargon behind "?": what a deadlock is and what counted only means sit behind the lane's "?".
- [x] Same words everywhere: "exact", "counted only", "about" in the lane head, the tooltip, the list and What happened.
- [x] Every state of the switcher looked at, at 1440 and 390, dark and light: exact and counted, counted only, none, not recorded, over 50, each in last hour, 24 hours and 7 days. No page error.
- [x] Nothing the old deadlock part did is lost, except one on purpose: the old note showed each exact time in UTC too. The list shows your time; the range line under the chips gives the UTC offset. Everything else maps: mark click -> bar selection; note's "See top statements for this hour" -> "Top statements then", now narrowed to that time; phone chip list -> the list under the charts; counted note -> tooltip and "?".
- [ ] Goldfish rounds 3 and 4: NOT RUN. Spawning a fresh reviewer from this session was blocked by the environment's permission check, and no other route was tried. `bl-1004-sql-top-r3.md` and `-r4.md` do not exist yet; the prototype must not reach the owner before they run.

Impeccable (3.2) and AI Slop Detector (3.3): PC-only, pending for this run.

## Run 7: round 3 review fixes to the deadlock lane (28 Dec 2026, cloud container, author)

Why: the first-time-user review of run 6 (`bl-1004-sql-top-r3.md`: 0 blockers, 6 majors, 8 minors). Triage is at the bottom of that file: 11 fixed, 3 rejected.

What changed (deadlock lane, banner button, deadlock list, What happened; Top statements and the five cards untouched):
- The time axis sits right under the deadlock bars instead of under the lock-waits chart. The lane labels 0 to 3.
- Banner button "Show deadlocks" (to the list) when the range has deadlocks; "Top statements ↓" in the time row still goes to the card.
- Selection bar names each exact second and counted 15-second window of the selected bar.
- Counted only and Not recorded offer "Open What to record" (and "Open status" for Not recorded), each with a "?".
- "Which statements?" in the lane head and "Where to find them" under the list: SQL Server's system_health session holds the deadlock reports; nothing new is recorded.
- An exact time inside a counted reading shares that reading's row; the list button reads "Show all N rows"; Over 50's cap is in the legend ("50 exact (newest only)") and behind the "?".
- A reading across a gap is a dashed bracket "about N, time unknown", with a legend item.
- Bar tap areas at least 24 px where neighbours allow; the selected bar shows no tooltip; the restart mark has a hover title with its not-recorded seconds.

Precheck (same command): exit 0, FAIL 0, WARN 6. Words on first screen: 120 (run 6: 118; +2 for the y labels and "Which statements?", see the triage). Output in `bl-1004-sql-top-precheck/precheck-output-run7.txt`.
- WARN empty-gap 97 px and 120 px at 390 (chart plot areas, the axis now under the lane), Loading (skeleton), 276/102 px after a 7-day bar in the cumulative Over 50 state, 107 px after "Show on chart": the drawing, accepted as in run 6.

Impeccable (3.2) and AI Slop Detector (3.3): PC-only, pending for this run.

## Run 8: round 4 review fixes to the deadlock lane (28 Dec 2026, cloud container, author)

Why: the second fresh review (`bl-1004-sql-top-r4.md`: 0 blockers, 3 majors, 7 minors). By the stop rule there is no further review round; triage is at the bottom of that file: 10 fixed, 0 rejected.

What changed (deadlock lane, banner, deadlock list, What happened; Top statements, the five cards, the "Top statements ↓" link and `?order=first` untouched):
- Counts: an exact number is firm, only a counted number says "about" (D-2), and the two are never added into one firm total. Banner "3 exact and about 4 counted deadlocks" with the plan count as a chip. The lane "?" says why a counted number is rough (a per-second counter read every 15 seconds: it can be 1 off, and low after SQL Server restarts).
- The key names the fills only ("Exact time", "Counted only"; Over 50: "Exact, newest 50", "Counted, older") and stays while a bar is selected.
- One fixed 40 px line under the deadlock axis: the restart and not-recorded key, or the selected bar with "Top statements then" and "Show the whole hour". Selecting a bar no longer moves the charts.
- Phone width (under 500 px): bars per 5 minutes, 2 hours or day; bars 13 to 14 px, tap areas 24 to 25 px at 390, Over 50 included. Counted part: lighter fill, 1.5 px outline.
- Over 50: the example holds the 14:31 incident; "Pick a bar to list only its time." beside the list title; "A row is one exact time or one 15-second reading." beside "Show all 61 rows".
- "Which statements?" left the lane head (one button, under the list). Gap bracket "about 2 in the gap, 17:09 to 17:50". 24-hour axis ends carry the day. Banner button "List deadlocks". Not recorded: one button and one link.

Precheck (same command, Chromium /tmp/chromium, playwright-core and axe-core from /home/claude/pwtools/node_modules): exit 0, FAIL 0, WARN 6. Words on first screen: 119 (run 7: 120). First pass had FAIL 1: a bar's name was 10 words ("14:31 to 14:32, 1 exact and about 2 counted deadlocks"); the name is now the bar's start and its counts ("14:31, 1 exact + about 2 counted"), the full sentence stays the tooltip and `aria-describedby`. Output in `bl-1004-sql-top-precheck/precheck-output-run8.txt`, first screens and visible text refreshed.
- WARN empty-gap 120 px at 390 (chart plot areas and the axis line), Loading (skeleton), 276/102 px after a 7-day bar in the cumulative Over 50 state, 97 px after Last 24 hours, 107 px after "Show on chart": the drawing, accepted as in runs 6 and 7.

Own Playwright checks: select, Esc from the selection buttons (focus back on the bar), arrow keys, Enter, "Top statements then" (From 14:10 to 14:15) and Back (focus on the bar), Over 50 bar 14:31 lists its 5 deadlocks, the range chip announces the heading and the chip. No page error.

Impeccable (3.2) and AI Slop Detector (3.3): PC-only, pending for this run.
