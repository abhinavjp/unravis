# Design gate: Blackbox Recorder, "Record every program" (prototype)

Prototype: `web/prototype/blackbox-record-processes-PROTOTYPE.html`
Research note reused: `docs/prototypes/research/capture-settings.md` (capture settings per card, 3 Dec 2026, under 30 days old).
Visual style: the Open status pop-up as it is (same tokens, fonts, checkbox rows, sticky Save bar, result banner); the new setting is one short row under Process list with one accent line only on the confirmation message, no card around it and no icon tile.
Screen type: capture settings (same type as the Open status "What to record" picker). Goal line: switch on "record every program" under Process list, off by default, found on the first screen, with a plain cost line and a confirmation.

## Known confusions read at step 0 (every line checked)

| Line | Applies? | How it is met |
|---|---|---|
| 27 Nov, wall of text; fixes must be one in, one out | yes | Row = label + one line + "More about this" fold. Long facts behind the fold. First screen 99 words. |
| 27 Nov, monotone wall of text | yes | One accent line on the confirmation, numbers in a 4-row table inside the fold, checkbox rows as in the real screen. |
| 27 Nov, every variant or state set needs its own gate | yes | This file covers all six states in dark and light at 1440 and 390 (below). |
| 28 Nov, jargon (slot, shard, drain ...) | yes | No jargon. "Process scope", PDH, ring buffer never appear. Words: program, disk, history, processor. "Process list" is the existing label. |
| 29 Nov, label floating far from its icon; state label from the cause | yes | Disabled states give the cause in words ("Turn on Process list first." / "This recorder is too old for this. Update the recorder first."). No far icons (precheck). |
| 2 Dec, mixed relative and absolute times | n/a | No times; one measured date, "9 Dec 2026". |
| 3 Dec, one huge scrollable form, too much text | yes | One picker, 3 rows plus the new one. |
| 4 Dec, after save the next step must be visible (flow continuity) | yes | After Save the banner says what happened, the switch and the cost line show the new state, 0 extra clicks. |
| 7 Dec, nothing the old screen did is lost | partly | Only the Recorder part is drawn. Not drawn, unchanged: starting points, How often, Server facts, Extra counters, Log and config paths, the Log folders box, the n of m counts. Written in the PROTOTYPE note so the builder keeps them. |

## Run 1 (after the build)

### Auto gate
`node tools/prototypes/precheck.mjs web/prototype/blackbox-record-processes-PROTOTYPE.html`
- first-screen-words PASS, 99 words at 1440x900 (budget 120). Product pop-up alone 81.
- label-length PASS, sentence-length PASS, overflow-390 PASS, overflow-1440 PASS, click-dead PASS (12 clicked, 12 changed, 0 inert), layout-collisions PASS, console-errors PASS.
- WARN empty-gap x4: first screen 390 (a full-height phone pop-up with short content, empty space under the rows is the pop-up body), first screen 1440 (the dimmed area around a centred pop-up), "More about this" expanded (short lines left-aligned beside a full-width table). Judged not defects; rejected, same layout as the Open status pop-up.
- WARN contrast: skipped, axe-core is not installed. Replaced by my own check (below).

My own checks (scripts kept in `D:\Scratch\hub-jobs\rc84\plan\`: `verify.cjs`, `func.cjs`, `words.cjs`, `shots.cjs`):
- Contrast: every visible text node in the pop-up, 6 states x dark and light x fold closed and open x 1440 and 390, computed against the effective background: all at least 4.5:1 (nothing under). Disabled checkboxes are exempt; their label text is the muted text colour and still passes.
- Targets at 390: every button, summary and checkbox label in the pop-up is at least 44 px high. The checkbox itself is 22 px inside a 44 px label.
- Behaviour run in Chromium: off by default; Tab from Process list lands on the new switch; Space turns it on; role=status message appears; Save/Discard bar with "Changed: ..." line; Save gives the banner and moves focus to it; Escape with a draft asks "Save your changes?"; Esc again keeps editing; Discard gives "Changes dropped."; unticking Process list disables the new switch with the reason; Old recorder disables it with the reason and the inert button flashes a note in the prototype bar. Console errors: none.
- Reduced motion: the pop-up slide and the banner flash are inside `prefers-reduced-motion: no-preference`.

### Impeccable (critique and audit read-through)
DEGRADED: single context. The installed Impeccable has no launcher (`scripts/impeccable`), so `detect` could not run, and I did not start isolated A and B sub-agents; this is my own read of the rendered page at 1440 and 390 against the critique and audit references, as PIPELINE step 3 allows.

| # | Finding | Sev | Action |
|---|---|---|---|
| I1 | The cost line (the key fact) was 12 px muted, easy to skim past | P1 | Fixed: 13 px. Reason lines in the disabled states use the full text colour. |
| I2 | A gap between the cost line and "More about this" even when no message is shown (empty message region still had margin) | P2 | Fixed: margin only while the message shows. |
| I3 | Confirmation message repeated the number in the cost line right above it | P2 | Kept on purpose: the owner asked for the number in the confirmation. Message cut from 12 to 9 words ("Every program is chosen. About 490 MB a day."). |
| I4 | State buttons and "?" in the PROTOTYPE bar add words to the first screen | P3 | Kept (needed); labels shortened ("Off", "Off again"). |
| I5 | Draft states were 125 and 123 words on the whole page (over 120) | P1 | Fixed: now 120 and 118 on the whole page (102 and 100 in the pop-up alone). Default first screen 99. |
| I6 | Hierarchy: one focal point | pass | The new row is the only row with an indent, a rule and a message. |
| I7 | Cognitive load: choices on first screen | pass | 4 checkboxes and one fold link. No decision has more than 2 options. |

Heuristics (own scoring, 0-4): visibility of status 4 (message beside the switch, bar, banner), match with real world 4 (plain words), user control 4 (Discard, Esc, Keep editing), consistency 4 (same rows, bar and banner as the status pop-up), error prevention 3 (draft before save, cost shown before the choice), recognition 4, flexibility n/a, minimalist design 3 (fold holds seven facts, all measured), error recovery 4 (reasons plus a way forward in disabled states; the way forward in "Old recorder" is a non-functional button, said in the note), help 4.

### AI-slop read-through (audit-ai-design-slop)
Checked scope: all six states, dark and light, 1440x900 and 390x844 (screenshots in `D:\Scratch\hub-jobs\rc84\plan\proto-shots\`). Source and copy read. Unknown: a real screen reader run.

| Priority | Class | Pattern | Evidence | Action |
|---|---|---|---|---|
| P1 | Quality defect | Key cost text too small and muted | 12 px muted cost line | Fixed (I1). |
| P2 | Slop pattern | Text that restates nearby text | Message repeats the number of the cost line | Kept: owner's requirement; message shortened. |
| P2 | Quality defect | Native disabled checkbox is very faint in light and dark | Needs and Old states | Rejected: native and exempt; the reason line is the signal and has full contrast. |
| none | | Card per block, gradient, glow, glass, icon tiles, fake proof | none present | Numbers are the five measured ones plus the days derived from the 2 GB limit, stated as such in the note. |

No P0 or P1 open.

## Self-check (UX-CHECKLIST, boxes not marked [auto])

Next step
- [x] Every state has one clear next action (Save, Discard, Turn on Process list, Update the recorder).
- [x] Blocked states: the next action is about the block ("Turn on Process list first.", "Update the recorder").
- [x] Finished state says it is finished: banner "Saved. Every program is now recorded." and the cost line "Recording every program."
- [x] Nothing important reachable only by guessing: the setting is on the first screen; only the long facts are behind "More about this".
- [x] Flow continuity: after Save, 0 extra clicks to see the result and to change it again; no return to a list.
- [x] Nothing the old screen did is lost: see the "Not drawn" list above; the three real switches are kept.
- [x] No dead ends: the only inert control (Update the recorder) says so in the prototype bar.

State shown in place
- [x] State shown with words and an icon shape (check circle plus text), not colour alone.
- [x] The change shows next to the switch (message), in the bar (what changed) and in the banner after Save.
- [x] Everything-fine answer in seconds: the switch state and the cost line.

Plain words
- [x] Words are plain (program, disk, history, processor). No internal names in primary text. The CLI tick id is only in the fold and in the PROTOTYPE note.
- [x] Button text says what happens (Save, Discard, Keep editing, Update the recorder).
- [x] Numbers carry units (490 MB of disk a day, 4 days of history, 0.2 ms).

Everything connects
- [x] Where I am: pop-up title "Recorder", "This PC", heading "What to record".
- [x] Same name everywhere: the setting is "Record every program" in the label, the bar and the banner.

Real data and look
- [x] The only numbers are the measured ones from 9 Dec 2026 (678 programs, 15 s readings); days kept derived from the default 2 GB limit.
- [x] Light and dark both read (contrast computed).
- [x] Nothing hides what the real screen shows: the prototype says in the note which rows of the picker are not drawn.

Layout and states
- [x] Every action clicked and looked at: six states, fold open and closed, theme, Save, Discard, close with a draft, Esc, at 1440 and 390 (screenshots).
- [x] Keyboard: Tab order reaches the switch after Process list; focus ring visible; Esc with a draft asks first and Esc again returns to the draft; focus after Save goes to the banner. Not applicable: focus trap and focus return to an opener, because the pop-up is a stand-in that never closes and the PROTOTYPE bar must stay reachable.
- [x] State label from the cause: disabled reasons name the cause.

Section review
- [x] Relevant here, shown always (first screen), inline checkbox row (same as its siblings). The long facts are a fold, not a dialog.

Text budget
- [x] First screen 99 words (default). Draft states 120 and 118 on the whole page including the PROTOTYPE bar.
- [x] Main point from headings and numbers alone: yes (label, 490 MB vs 12 MB, 4 vs 7 days).
- [x] No label over 8 words (longest "Record every program, not just the busiest", 7); no sentence over 20.
- [x] Jargon help behind a fold, not inline. Detail collapsed by default.
- [x] No repeated text, except the number in the confirmation (see I3).

Visual style
- [x] One focal point (the new row); at most 3 attention items at once (switch, message, Save bar).
- [x] Icon plus colour on state; numbers in a table; progressive disclosure; same pattern as sibling rows; squint test: the indented row with its rule reads as "belongs to Process list".

## Words on first screen
Run 1: 99 (default-off, 1440x900, whole page). Pop-up alone 81. Draft on 120, draft off again 118 (whole page).

## Parity (PIPELINE step 12)
CLI: `unravis blackbox record get --area recorder` and `unravis blackbox record set --area recorder --tick <id>` (the BL-1018 branch adds `--process-scope all|top` to `record set`; `record set` only prints a plan, owner rule BBM-1). MCP: `blackbox_get_record` and `blackbox_set_record` (plan only), taken from the CLI help text, not run. Code mode: `blackbox.record.get` and `blackbox.record.plan`, taken from the op names, not run.

## Not verified
- Not run on a real recorder or real data; the numbers are the owner's measured ones.
- No screen reader run; announcements are by design (role=status, aria-live polite) only.
- Impeccable `detect` and isolated A and B assessments not run (no launcher, no sub-agents); axe-core not installed.
- No goldfish review (the owner's coordinator runs it).

## Run 2 (after the advisor read-through of the rendered states; two behaviour fixes)

| # | Finding | Sev | Action |
|---|---|---|---|
| R2-1 | Unticking Process list left "Record every program" ticked but greyed out under "Turn on Process list first." Saving it would keep every-program on with Process list off, and ticking Process list later would bring 490 MB a day back without a confirmation | P1 | Fixed: unticking Process list also unticks the new switch and says "Also unticked Record every program, which needs Process list." in the status message; the Changed line lists both rows; ticking Process list again does not re-tick it. The plain Needs Process list start state is unchanged. |
| R2-2 | In Draft off again an unticked box sat directly above "Recording every program." (true until Save, but it reads as a contradiction) | P1 | Fixed: "Recording every program..." shows only when saved and draft are both on; otherwise the cost line is the offer line ("Uses about 490 MB of disk a day instead of 12 MB. ..."). |
| R2-3 | R2-2 adds words; draft states would pass 120 | P1 | One in, one out: dropped "only" from the off message ("Back to the busiest programs. About 12 MB a day.") and removed the "This PC" pill from the pop-up title (not in the brief). |

Auto gate again: precheck PASS (first screen 97 words, 0 FAIL, same 7 WARN as run 1, same reasons). My scripts re-run on the final file: contrast ALL OK (6 states, both themes, fold open and closed, 1440 and 390, 4.5:1 or better), targets at 390 all 44 px or more, behaviour run `func.cjs` and `func2.cjs` all PASS, no console errors.

Words on first screen, whole page at 1440x900 (pop-up alone in brackets):
default-off 97 (79) | draft-on 118 (100) | saved-on 99 (81) | draft-off-again 119 (101) | needs-process-list 81 (63) | old-recorder 90 (72). With "More about this" open the pop-up has 200 words (expected, it is the fold).

Screenshots of the final file: `D:\Scratch\hub-jobs\rc84\plan\proto-shots\` (`1440-` and `390-` x `dark` and `light` x the six state names, plus `-more-open` (dark) and `-cascade-untick-process-list` (dark)).

AI-slop and Impeccable read-through repeated on the changed rows: no new P0 or P1.
Open findings: none at P0 or P1.

## Round 1 triage (goldfish r1, 9 Dec 2026)
Fixed: 1 (a line "Now: ..." shows the saved state), 2 (the draft message says "Not saved yet. Press Save to ...", neutral, no green check; the green check stays for the saved result), 3 (saved line ends "To go back, untick this and press Save."), 4 (More: "Recordings you already have are kept ... oldest first"), 5 (the 600 note is first in More and says beyond 600 are counted, not listed), 6 (prototype note cut to two short paragraphs), 7 (Close really closes, with a Reopen button), 8 (the Update note is beside the button), 9 (re-ticking Process list says the setting is still off), 10 (six sentences cut to two plus the table, caption rewritten), 11 (the link reads "Less about this" when open).
Rejected: 12, 13, 15 (existing product rows and title, not part of this change), 14 (the Save bar at the bottom is the existing picker pattern; the confirmation sits beside the checkbox), 16 (prototype bar is labelled "PROTOTYPE, not Unravis").

## Levels redraw (9 Dec 2026, owner answers 18:27 UTC: levels, ALL with its consequence, confirm as drawn; desktop only from 18:57)
Run 1: precheck first screen 161 words (FAIL), trimmed to 118; AI-slop and Impeccable read-through of the rendered picker: no P0 or P1 (colour never alone: ALL cost is amber plus bold plus its words).
## Round 1 triage (goldfish, levels)
Fixed: F1 (saved strip carries cost and "To go back, pick Top 10 and press Save"), F2 ("Turn on Process list first. Until then this stays at Top 10."; the cascade message stays), F3 (footer names the row title and shows each level's cost), F4 (formula removed; "Each Top level keeps that many of the busiest by processor, plus about half as many of the biggest by memory"), F6 ("Saved now: ..." moved above the options), F7 (fold renamed "Cost and history details"; its facts are also in the saved and confirm messages), F11 (legend "..., and disk used a day").
Rejected: F5, F12, F14 (prototype scaffolding), F9 and part of F4 "plus any you watch" (existing product rows, not this change), F8, F13 (existing picker pattern), F10 (a dimmed selected default is the honest state).
Words on first screen after fixes: 119 (budget 120).

## Round 2 triage (goldfish, levels; fresh Sonnet, 18 findings, 8 major; no third round)
Fixed: history sentence (existing recordings stay until the 2 GB limit, then the oldest go first; 7 days at Top levels, about 4 with every program), process list off ("Nothing is recorded while Process list is off. Turn it on to choose."; no radio shows selected while it is off; cascade message "Process list is off, so your pick went back to Top 10."; saved message "Process list is now off. No programs are recorded."), undo hint names the previous level, server speed line (about 0.5 ms each time it records) and "A small quiet program can be missed below every program" in the fold, table column "Rows each time".
Rejected: old-recorder button and closed pop-up (prototype scaffolding), IIS and snapshot rows, "Process list" and "any you watch" (existing product text), orange (colour is never the only signal: the words carry it), terminal command line (kept in the fold; owner asked for CLI parity), fold collapsing on click (checked: it only resets when a state is loaded).
Final precheck: 119 words, FAIL 0. Desktop only (owner rule 9 Dec 18:57).

## APPROVED by nachi: 9 Dec 2026 19:46 UTC (cmsg_0154i2a1DFEjyop1DCimMhQM65xyMd4A6JcDC3SjAhZJAA)
Wizard round R2: RC87-LEVELS-DRAWN = LEVELS-AS-DRAWN, RC87-LEVELS-DEFAULT = DEFAULT-TOP10. Gate closed: precheck PASS (119 words), AI-slop and Impeccable read-through no P0/P1, two goldfish rounds triaged, desktop only (owner rule 9 Dec 18:57 UTC). Next: build to `docs/prototypes/contracts/blackbox-record-processes.md`, then the build-fidelity gate.
