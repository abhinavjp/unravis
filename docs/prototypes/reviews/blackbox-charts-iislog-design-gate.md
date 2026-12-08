Approved: 2026-12-08 (nachi, own message in wizard round 3, 17:50 UTC: approved as shown, build it)

# Design gate: blackbox-charts-iislog prototype (BL-1002 P-06)

Prototype: `web/prototype/blackbox-charts-iislog-PROTOTYPE.html` (one standalone file, inline CSS and JS, built on the visual family of `blackbox-status-charts-PROTOTYPE.html`). Research: `docs/prototypes/research/blackbox-chart-groups.md`. Packet: `.forge/bl-1002-iis-log-chart/packets/P-06-prototype.md`. Goldfish reviews (`blackbox-charts-iislog-r1.md`, r2 if needed) are written by the supervisor, not by this author. Only the coordinator replaces line 1 with `Approved: <date> by nachi` after the BL-1011 round.

KNOWN-CONFUSIONS.md was read at step 0; every line is walked through in the section "KNOWN-CONFUSIONS walk" below.

## Real data status (read this first)
The packet wants a scrubbed real snapshot of BG-SRV-UK-01 (P-05, D-3). It is NOT available: no real iisLog number exists in the repo (`LIVE-CHECK-2026-12-06.md` has no iisLog line, `docs/prototypes/research/bl1002-iislog-uk01-snapshot.json` does not exist) and a real read was not possible from this session. The prototype therefore uses the constant `SNAPSHOT` (same shape as the series answer, real keys `iisLog.W3SVC<id>.<field>`), generated from a seeded model, and shows an always-visible bar: "Example data: not your real numbers yet. Not a reading of a real server." (the packet's own banner words). Real from the repo: host name, 15 second reading, key names, flags, limits, slow thresholds. Modelled: every number, site id, flag moment and the made-up long site name. Swap: replace the `SNAPSHOT` literal with the scrubbed JSON of P-05 (`{host, from, to, lines}`; `readAnswer` derives the rest). The normal and many-sites states read `SNAPSHOT` as it is and then show real numbers; the other 16 states are modelled variants of the same shape (checked: a P-05 shaped object without `t0` or `n` reads correctly). Nothing on this page may be ticked as live-verified.

## Run 1 (8 Dec 2026, author's own precheck and self-check, before any goldfish)

Precheck (`PRECHECK_NODE_MODULES=D:/Scratch/rc82/tools/e2e/node_modules node tools/prototypes/precheck.mjs web/prototype/blackbox-charts-iislog-PROTOTYPE.html --out docs/prototypes/reviews/blackbox-charts-iislog-precheck`): exit 0, FAIL 0, WARN 6.

- First screen 117 words at 1440x900 (budget 120). Words on first screen: 117.
- Labels within 8 words, no sentence over 20 words, no overflow at 390 or 1440, no console errors, 25 clicks, 24 changed, 0 dead (the one that did not change is the shell "Open charts" behind the pop-up, which the scrim covers).
- WARN contrast skipped (axe-core is not installed here). Not checked by a tool; the tokens are the existing app tokens.
- WARN empty-gap on the pop-up scrim for the short states (Not readable, IIS not here, Check picker): the dimmed backdrop under a short pop-up. Accepted, it is the modal backdrop.
- WARN empty-gap in the app window after the pop-up is closed (only one button remains). Accepted, the window behind the pop-up is a stand-in shell.
- WARN click-failed on "Open charts": the pop-up is open and covers it, as in the real app.
- Two Playwright sweeps of my own, over all 18 states at 1440 and 390: every control in the product frame changed the page when clicked; no sentence over 20 words, no label over 8 words, no horizontal overflow, no page errors; a flow script checked Esc, Tab trap, focus return, arrow keys, range, scale, help, More lines, picker tick, quick question, search, copy, the five decisions (A and B), lanes, check picker switch, 390 frame. All passed.
- The precheck click sweep stops at 80 clicks in DOM order and presses Escape after each visible change. The state list is a collapsed "States" group at the top of the page, so it is swept first; the pop-up controls are swept by my own script above.

Impeccable: the skill was not loaded (the brief said not to load skills). I did a read-through of the rendered page at 1440 and 390, dark and light: one focal point (the site card), at most three competing things (quick question, "?" buttons, the legend), 44 px targets at 390, focus visible, no colour-only state (every status chip has a shape and words, every line has a dash pattern), hierarchy holds. No open finding.

AI-slop read (audit-ai-design-slop rules applied by hand to the rendered text and layout, 1440 and 390, states normal, many-sites, 5xx-stretch, behind, left-out, empty, lane-picker, check-picker, decisions panel):

| Priority | Class | Finding | Action |
|---|---|---|---|
| P1 | Quality defect | Legend swatch sat far from its name in the first build (swatch, text node, value), flagged by the precheck as icon-far | Fixed: name wrapped in its own span |
| P1 | Quality defect | "Recommended" pill unreadable (accent text on accent fill) in the decisions panel | Fixed: ink colour |
| P2 | Quality defect | Picker site name wrapped and the many-sites card overflowed 22 px at 390 | Fixed: ellipsis, grid columns `minmax(0, 1fr)` |
| P2 | Quality defect | In the switched-off state the same sentence showed twice (hover reason and note) | Fixed: hover reason only while a reading is picked |
| P3 | Slop pattern | None found: no gradient, glow, glass, emoji, icon tiles, uniform card grids or stat-tile rows. Hatch, shapes and chips each carry state | none |
| P3 | Repetition | A single-line strip repeats its title in the legend ("Requests", "Requests 563") | Rejected: the legend carries the latest number and the title groups the strip |

## Self-check (UX-CHECKLIST, boxes not marked auto)

Next step
- Ticked: every state has one clear next action or says nothing is needed (empty and switched-off: "Open What to record"; unreadable: "What to check"; behind and reset: the sentence says the numbers come in the next readings).
- NOT TICKED: left out. It names the reason and offers no button, because the fix is in IIS, outside Unravis. For the goldfish to judge.
- Ticked: flow continuity does not apply (nothing is saved or connected); the "What to record" tick shows its result in place.
- Ticked: nothing the old screen did is lost. Unchanged and out of frame (not drawn, not removed): What happened, Latest compared and Everything views, zoom buttons, the Programs tab, the other five quick questions, the other picker groups' lines, the "not read in this range" notes of other groups, figures table. They keep working as today; this prototype only adds the IIS request logs group, its lane entries and its check row.
- Ticked: no dead ends. Every state has a way forward (button, help, or a plain sentence).

State shown in place
- Ticked: state is shown next to the card (chip with shape and words), hatched band where a reading is missing, marker shapes under the strips.
- Ticked: "is everything read?" answers in seconds from the chip.

Plain words
- Ticked: log field names (`time-taken`, HTTPERR, W3C) only inside "?" help, never in a label. Percentile appears only in a tooltip.
- Ticked: the site shows as "Site 2" (the real name when there is one). No W3SVC key shows as a name except in the command line help, where it is the argument.
- Ticked: numbers carry units (ms, s, MB, "requests").

Everything connects
- Ticked: same name in picker, legend and lanes ("Requests", "Server errors (5xx)", "Slowest 1 in 20", "Slower than 5 seconds").
- Ticked: the story reads in order: group, window words, site, strips, notes.

Real data and look
- NOT TICKED: real snapshot. The data is modelled and labelled (see "Real data status").
- Ticked: Impeccable and slop read recorded above, none open.
- Ticked: light and dark both viewed at 1440 (reset, 5xx stretch) and 390 (5xx stretch). Other states in light were not viewed.
- Ticked: the demo bar says it is example data and does not hide what the real screen shows.

Layout and states
- Ticked: every action clicked and looked at (own sweeps), including each state at 1440 and 390, Esc, Tab trap, focus return to the opener.
- Ticked: a state label comes from the cause: the chip is chosen from the flag (not readable, counts only, catching up), never from a side effect.

Section review
- Ticked: the command line help is collapsed (relevant on every state, not always needed); decisions live outside the app frame; flags show as a note under the card, not a pop-up, because they explain one card.

Text budget and visual style
- Ticked: first screen 117 words; strips, chips and numbers instead of sentences; help behind "?"; detail collapsed (More lines, command line).
- Ticked: one sentence was split to fit the 20 word rule: REQ-016 "A 503 sent because the pool was full is logged somewhere else, so this number can be lower than what visitors saw." is two sentences here, with the same words.
- NOT TICKED: scan test and squint test by a stranger: that is the goldfish round.

## KNOWN-CONFUSIONS walk (every line, this screen)
1. Run page too much text: text budget kept (117 words), one in one out.
2. Monotone wall of text: strips, chips, shapes, numbers; sentences only for reasons.
3. Variants need their own run: this file holds 18 states in one prototype; the goldfish round must open each, not only the first.
4. Overview jargon (slot, shard, rc ...): none used; IIS, 5xx and HTTPERR are explained behind "?".
5. Machines v10 (word far from icon, names running together): precheck layout checks pass at 390 and 1440, the legend swatch sits next to its name.
6. Repeated cards and state labels from a side effect: one card per site; chip text comes from the flag.
7. Branch-runs lines (exit code cards, banners, Local vs GitHub): do not apply to this screen.
8. Open status too long and one big form (rc.79): no form here; collapsed groups, three strips first.
9. SQL setup flow continuity: no save step here; the check row shows its result in place.
10. rc.80 doorway lost: the pop-up still opens from "Open charts"; the old controls are listed above as unchanged.

## Parity (packet)
CLI `unravis blackbox series --group iisLog`, MCP `blackbox_get_series` (group `iisLog`), Code mode `unravis.blackbox_get_series` are shown in the "Use it from the command line" block, plus the one-site selector `iisLog.W3SVC2`.

## Choices made that the spec left open (for the owner round)
Which lines show first: requests, visitor errors (4xx), server errors (5xx), typical, slowest 1 in 20, slowest 1 in 100, slowest request. One tick away: 2xx and 3xx, exact 500/502/503/504, over 1, 5 and 30 s, reading health. Flag reasons: a marker lane under the strips plus a note list under the card. Quick question: kept, label "Is the website slow or failing?", picks requests, server errors, slowest 1 in 20, slower than 5 s of the busiest site. Many sites: busiest first, first card open, three shown, "Show N more sites". Colours: 2xx green, 3xx blue, 4xx amber, 5xx red; no line is told apart by colour alone (dash pattern). Lane picker: one site chosen with a drop-down, four lanes.

## Not done and unknown
- No real snapshot; no goldfish round (supervisor); no axe-core contrast run; keyboard tested in Chromium only; the 390 px state is also a real 390 viewport; the owner has not seen it.
- The prototype was not opened in Chrome for the owner and no copy was put on his Desktop (step 8): this run could not do that handover.
- The precheck output folder `docs/prototypes/reviews/blackbox-charts-iislog-precheck/` is outside the packet's write scope; it was written because the brief asked for it.

## Packet Evals (as run in the worktree)
1. precheck exit 0: yes (see Run 1).
2. `grep -c 'data-state='` is 18 (at least 15).
3. `grep -c -E '<script[^>]+src=|<link[^>]+href="https?:'` is 0.
4. `grep -c 'W3SVC'` is 27 (at least 3).
5. Open gate items in this file: 0.
6. `Cost:` in the r1 file: not applicable yet, the supervisor writes r1.
7. KNOWN-CONFUSIONS is named in this file.
8. `grep -c -i -E 'CLI|MCP|Code mode'` is 14 (at least 3).
9. First line is `Approved: pending`.
10. Changed paths: the three files of the write scope plus the precheck folder named above (the goldfish file is the supervisor's).

## Run 3 (final gate, 2026-12-08)

- Precheck: exit 0, FAIL 0, first screen 115 words (budget 120).
- Goldfish: r1 (8 major, 16 minor), r2 (8 major, 10 minor). Triage: all eight r1 and eight r2 majors fixed in two hub patches (toggle with pressed state, verdict sentence, hover read-out, 1 of N badge with missing-sites link, plain words, How to turn logging on, AI helper preface, details arrows); a third goldfish round needs nachi's go.
- Data: example data only (no real UK-01 snapshot available); the yellow bar says so.
- Approved: 2026-12-08, nachi, wizard round 3 answer A (approved as shown; build it).
