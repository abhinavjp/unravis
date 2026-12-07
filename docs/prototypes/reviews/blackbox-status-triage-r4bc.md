# Triage: clumsy-user (r4b) and newbie (r4c) reviews, flow-continuity build, 4 Dec 2026

Sources: `blackbox-status-r4b-clumsy.md` (13 findings), `blackbox-status-r4c-newbie.md` (8 majors, 20 findings). Both ran on the build where Save lands on the detail screen with the collector choice open and a Done button. Rule: one in, one out; findings on screens that did not change were triaged in R1 to R3d and stay as ruled.

## Fixed

| Source | Finding | Fix |
|---|---|---|
| r4b 1 | While "Save your changes?" is open the bar shows Save/Discard twice | The bar shows only "Not saved yet. Answer the question at the bottom." while the question is open |
| r4b 2 | Changing the starting point silently throws away hand ticks | The ticks are kept as a snapshot. The note says "Your own ticks were replaced." with an Undo button. Start over does the same |
| r4b 5 | Case save does not say the connection was not tested | "Saved X. Not tested yet. Next you can use it for recording." |
| r4b 6, r4a 13, r4c 6 | Inert Case tiles look clickable | Muted, dashed, "Not in this proposal." |
| r4b 7 | A port edit clears the saved pick but the password hint still said the saved one is used | "The saved password is not used. Type one if it is needed." |
| r4b 8 | Picking a saved connection overwrites typed values silently | "Replaced what you typed with <name>." under the pick |
| r4c 1, 3 | The "Also ticked" note sits under the sticky bar | Note scrolls into view above the bar |
| r4c 3 (Load) | Light / Medium / Heavier never explained | Gloss: "Light is hardly noticed, Heavier can be felt on a busy server." Numbers stay out: nothing in the recorder gives a verified figure |
| r4c 5 | Case saved message names a place the user cannot find | Message now points to the next step and the "Use it for recording" button |
| r4c 13 | Saved line does not say query text is now recorded | "Query text is now recorded." appended when that tick is saved |

## Rejected (one line each)

- r4b 4, 9, 10, 11, 13: strip controls, wording and wizard items already settled (label says "not this PC"; 0 of 13 is shown; the wizard is not in this prototype).
- r4b 3, 12: no leave-prompt on the db forms and no "checked the saved setup" line: low value, a form edit is lost only by a deliberate Back.
- r4c 2: the radio flips to Custom and back by design; the line "Custom, based on Standard: n changes" states it and Start over is one click.
- r4c 4: the Place Blackbox wizard is outside this prototype (stated in the "?" help); the shared component is specified in `blackbox-sql-check-picker-design.md`.
- r4c 7, 8, 9, 10, 11, 14, 15, 16, 17: row titles and permission words are the product's real names with a "What is recorded" fold; triaged in R1 to R3d, unchanged by this work. A plain-words glossary stays a real-build item.
- r4c 12: the disabled "not this PC" option is by design, the Server field explains why.
- r4c 18, 19, 20: placeholder, Redis version and prototype strip are prototype artefacts or already ruled.

## Round 2

Round 2 was run at the coordinator's instruction (nachi: "Don't skip review"). The 22 goldfish rejects from r4a were looked at again on the changed screens; the real ones (#13 Case tiles, the double Save/Discard, the hidden tie note) are the ones fixed above. The rest stay rejected: they sit on screens that did not change. No third round without asking.
