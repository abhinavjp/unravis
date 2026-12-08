Approved: 2026-12-08 (nachi, own message in wizard round 3, 17:50 UTC: approved as shown, build it)

# Design gate: blackbox-charts-iisqueue prototype (Waiting requests per pool, BL-1003 P-05)

Prototype: `web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html`. Packet: `.forge/bl-1003-iis-queue-chart/packets/P-05-prototype.md`. Only the coordinator replaces the first line with `Approved: <date> by nachi` after the BL-1011 round.

Data: example data, not a reading of a real server. The live-check files hold no web-queue rows and the P-01 read of BG-SRV-UK-01 is not done, so there is no snapshot to scrub. The constant is `SNAPSHOT`; its comment separates what is real (counter names, series keys, labels, 15 s interval, queue limit 1000, 2 minute Timer_AppPool wait, 40 line cut) from what is modelled (pool names except the IIS defaults, every number, every episode, the recycle). A yellow always-visible note says so. Units are unproven: oldest age is drawn as "seconds, expected"; rejected and arriving say "unit not confirmed"; nothing in the screen, the lane copy or the doors text says "per second" or "running total" (REQ-003, REQ-016). The live read of P-01 decides.

Research: the chart-groups note `docs/prototypes/research/blackbox-chart-groups.md` (BL-1002 P-06) does not exist yet and is not in this packet's write scope, so no research file was written. The one-pass research used here is section 4 of `docs/research/rc-agent-grooming/research/A-iis-log-and-queue-primary.md`. Copied: lines named by the pool, the Perfmon name in brackets, one strip per unit (no mixed axes), the two-queue split (waiting before IIS, waiting inside ASP.NET). Avoided: any "normal range" number, "0 is normal" on the pool queue, a flat zero for "no value", a claim that the 503 count is complete (HTTPERR help line).

Recommended answers shown: D-1 A (two cards), D-2 confirm (note on the ASP.NET line only), D-3 A (gap with words), D-4 A (busiest pool lane named in its tooltip). The page opens on these; the Decisions button (5 steps, instant Next and Back) lets nachi switch to B and see the change at once. The "waits for the prototype" list is its last step.

## Run 1 (8 Dec 2026, after the build, before any reviewer)

Precheck: `PRECHECK_NODE_MODULES=D:/Scratch/rc82/tools/e2e/node_modules node tools/prototypes/precheck.mjs web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html --out docs/prototypes/reviews/blackbox-charts-iisqueue-precheck`

```
PASS first-screen-words - 117 words at 1440x900 (budget 120)
PASS label-length - all labels within 8 words
PASS sentence-length - no sentence over 20 words
PASS overflow-390 - scrollWidth 390 vs innerWidth 390
PASS overflow-1440 - scrollWidth 1440 vs innerWidth 1440
PASS click-dead - 8 clicked, 8 changed, 0 inert (data-proto-inert)
PASS layout-collisions - no text collisions or far icons
PASS console-errors - none during load and clicks
SUMMARY first-screen words: 117 (budget 120) | clicked 8 | FAIL 0 | WARN 7 | out: .../blackbox-charts-iisqueue-precheck
```

FAIL 0. WARN 7: axe-core not installed (contrast skipped); six empty-gap warnings that all point at a chart whose lines are a true flat zero (a plot area with nothing drawn above the line is the correct picture of "nothing waited"; the flat charts were already cut to 84 px high). Why the precheck clicks only 8 controls: it reloads the page after the Decisions dialog, so the closed state panel is never reopened. The rest was clicked by a separate Playwright script (scratchpad, not committed): every visible button and summary in 14 states at 1440 and 390, 0 dead controls except the already-selected "Normal" scale chip (it re-renders, nothing to change). Also scripted and passing: Esc closes only the top layer (help popover, then dialogs, then the charts) and focus returns to the opener; Tab reaches the tools and Close charts; Decisions Next and Back; D-1 B, D-3 B and D-4 B change the page; chooser caps at 6 pools; thin lines; log scale says how many zeros are hidden; quick question yes and no; ranges; copy; retry from Error; lane add; no page errors; no horizontal scroll in any of 17 states at 1440 and 390.

First screen words at 1440: 117 (the yellow bar counts). Tool run: Playwright with `D:/Scratch/rc82/tools/e2e/node_modules`, no network.

Eval greps (packet): data-state lines 17 (need 12); external script or link 0; "Integrated" lines 2, lines without "ASP.NET" 0; CLI/MCP/Code mode lines 7 (need 3). Eval 9 (git diff of the Write scope) cannot run: nothing is committed by this run.

### Impeccable read-through (rendered 1440 and 390, dark and light)
Hierarchy holds: one status line with icon and words per card, then the busiest pool first, then one strip per field. One filled button per place (Add chosen lanes, Next, Try again); everything else outlined, as in the approved prototype. Focus ring visible; 44 px targets at 390; chips and buttons keep their words. Tools move into the scrolling body at 390 so the card is not pushed off the first screen. No open finding.

### AI-slop read (audit-ai-design-slop method, text and rendered, 1440 and 390, states normal, one queueing, rejected burst, many pools, long names, recycled, not readable)

| Priority | Class | Finding | Action |
|---|---|---|---|
| P1 | Quality defect | First build had 123 words on the first screen and an end-ring on every blip of the age line, which read as noise | Fixed: legend shows peak only when it differs from now; rings only on the size, turned-away and arriving strips; one x tick fewer; status sub-line dropped when nothing waited |
| P2 | Quality defect | At 390 the fixed tools block took 40 percent of the screen | Fixed: tools scroll with the body at 390 |
| P2 | Quality defect | Lane panel had a large empty area under its list | Fixed: the lane panel is only as tall as its content |
| P3 | Slop pattern | Left-accent status card | Kept on purpose: it is the approved family pattern, carries an icon and words (never colour alone), and is the one focal point per card |
| P3 | Slop pattern | None else: no gradient, glow, emoji, decorative icon, stat-tile row or extra card; the yellow bar is the prototype bar of the family | none |

Unknowns: the light theme was read for rejected burst only, the others share its tokens; contrast was not machine-checked (axe-core missing).

## Self-check (UX-CHECKLIST, boxes not marked [auto])

### Next step
- [x] Every state has one clear next action: Normal and the data states read the cards; Loading has none by design (it ends); Error has Try again; Not readable has Try again and Open Blackbox status; No IIS says "Nothing to do" and Close charts is always there.
- [x] Failed or blocked states name the failure (could not be read; not read; no pools).
- [x] The all-green state says "Nothing waited in this range." and that is the whole answer.
- [x] Nothing important is reachable only by guessing: the "?" opens the help, Numbers opens the table, the command line is a visible summary row.
- [x] Flow continuity: Decisions answers apply to the page at once (0 extra clicks); lane add confirms in place.
- [x] Nothing the old screen did is lost. Today's `http` group and where each part lives here:
  - four per-pool fields: four strips (size, oldest, turned away, arriving), plain title plus Perfmon name in brackets;
  - three machine totals: second card (D-1 A), the ASP.NET line keeps its note, the other two do not;
  - Normal and Log scale and the "points at 0 are not drawn" note: Scale chips, the note under the strip;
  - Last, Average, Lowest, Highest: "Numbers" under every strip;
  - "not read" note: the Not readable state;
  - truncated note: the command-line block ("These doors show 40 of 123 lines");
  - quick question "Are web requests waiting?": now "Is a website queueing?" (decision list);
  - lanes `hq` and `rej`: the Lane picker state, both D-4 options;
  - Highest-at, the "What does this mean?" panel, Latest compared, What happened, Everything, the shaded "No recording" bands: these belong to the existing chart shell and are not redrawn here; the strip sub-lines carry each field's meaning. Dropped on purpose from the prototype only; the build keeps the shell.
- [x] No dead ends in the connection sense: this screen has no connection form; Not readable points at the recorder status.

### State shown in place
- [x] State is shown with words and an icon shape (check, triangle, circle), and lines differ by dash as well as colour.
- [x] A change shows next to what changed (answer line under the card title, "Copied" on the button, lane message under the buttons).
- [x] The failing part and its first words are visible without opening anything.
- [x] "Is anything waiting?" is answered in the status line at the top of the card.

### Plain words
- [x] Every label is a plain word; Perfmon names sit in brackets; pool, queue, 503 and HTTPERR are explained behind one "?".
- [x] No internal names in primary text (no HTTP.sys, kernel, key names; the key `http` appears only in the command-line block).
- [x] Buttons say what happens (Add chosen lanes, Show all as thin lines, Choose pools).
- [x] Numbers carry units where known ("seconds, expected"); where unproven the strip says "unit not confirmed".

### Everything connects
- [x] The shell shows where you are: Unravis, Blackbox, then Charts: BG-SRV-UK-01, with Close charts and Esc to go back.
- [x] The story reads in order: what the card is, is anything waiting, which pool, the four strips, the second card, the command line.
- [x] Same name everywhere: Waiting requests per pool is the card title, the decision text and the quick answer.
- [x] Every legend row leads to its line (click marks it on the strips).

### Real data and look
- Not ticked: "uses a real snapshot". Not possible from this session (no real queue data exists in the repo; the P-01 read is not done). The prototype says so in an always-visible note and in its constant. Project rule (live data): the live proof is P-01 and P-10.
- [x] Impeccable and the slop read were run after the build and after the fixes; none open.
- [x] Light and dark both read (dark for all states, light for rejected burst and the controls).
- [x] The prototype bar says it is an example, and the screen itself shows what the real one would show.

### Layout and states
- [x] Every action was clicked and its result looked at, in each state, at 390 and 1440 (script above).
- [x] Esc closes the top layer only; Tab stays inside the dialogs (native modal); focus returns to the opener.
- [x] State labels come from the cause (Not readable is its own state, not an empty card).

### Section review
- [x] Each section is relevant: the second card is a different measurement and stays separate (D-1 A); the command line sits collapsed at the end.
- [x] Detail is collapsed: Numbers, the help, the command-line block, the Decisions dialog.

### Text budget and visual style
- [x] 117 words on the first screen at 1440; no label over 8 words; no sentence over 20 words.
- [x] Headings, the status line and the legend give the point in five seconds; help is behind "?".
- [x] One focal point (the status line), at most three things compete, state is icon plus words, chips and numbers over sentences, same pattern for every strip.
- Not ticked: the squint test and the first-time-reader test. They need a person; the goldfish round (supervisor) does them.

## Run 3 (final gate, 2026-12-08)

- Precheck: exit 0, FAIL 0, first screen 106 words (budget 120).
- Goldfish: r1 (7 major, 13 minor), r2 (9 major, 15 minor). Triage: r1 majors fixed (sites in a pool, clock times, turned-away explanation, toggle, plain titles, hint, compact zero rows); r2 majors fixed (tense, next step, shared-queue note, turned-away wording, per-row nouns, ASP.NET card, not-read amber, direct line labels); a third goldfish round needs nachi's go.
- Data: example data only (no real UK-01 snapshot available); the yellow bar says so.
- Approved: 2026-12-08, nachi, wizard round 3 answer A (approved as shown; build it).
