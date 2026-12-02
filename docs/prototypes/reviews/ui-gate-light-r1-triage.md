# UI gate, light theme (UIG-6), round 1 triage

Scope: the light shots the first UI-gate PR captured but did not review (lanes, Redis popup, Mongo popup, What happened tour; 1440 wide and 390 tiles). Four fresh read-only Sonnet reviewers, answers saved unchanged in `ui-gate-light-r1-{lane,redis,mongo,tour}.md`. No design change is made here: the approved prototypes stay as they are. Every finding is fixed, or rejected with a reason.

## Fixed

| Finding | Cause | Fix |
|---|---|---|
| Tour: near-white row labels in "Normal gaps, by design" (04, 14), major | Capture artefact. The shot was taken while the colour transitions of the theme flip were still running. The 390 shot of the same box was fine. | `ui-tour.spec.ts` now waits for the transitions to end after each theme flip, as the lanes and popup specs already do. Re-run and re-read: see "Re-check". |
| Tour: 02, 05, 07, 08, 11, 15-web-a `-light` files show the dark theme, major | Same cause. | Same fix. |

## Rejected, with the reason

| Finding | Reason |
|---|---|
| Disabled "Next" and "Checking…" are pale (Redis 1, Mongo 7) | The faded primary is the approved prototype state ("a primary that cannot be used yet is the faded primary"). A disabled control has no contrast rule, and the reason is on screen in the hint. |
| Input fill and border faint (Redis 2) | The border is `--control-line` `#74808f`, which already passes 3:1 against the dialog. Shared with every form in the app. |
| Small grey helper text, axis labels, scale notes (Redis 4, Lane 5) | `--text-2` `#4a525c` on white is above 7:1. The size is the approved one. |
| "Show password", "More options", "Manage", "Check again" are bare text (Mongo 1, 3, 4) | They are the app-wide quiet button, an approved pattern. A new look for them is a design change: backlog item UIG-8, prototype first. |
| User name looks disabled (Mongo 2) | It is the suggested name shown as a placeholder, with a hint line under it. It is not a value. Changing it is a design change (UIG-8). |
| Lane × is unlabelled (Lane 2) | It has an `aria-label` and a title ("Hide this lane"). Its size and colour are the approved design. |
| Hatch for "recorder not running" is pale (Lane 1) | The hatch is drawn in the approved lane palette and is read together with the gap note and the event row. A stronger stroke is a design change (UIG-8). |
| Tour "Back" looks disabled (Tour 3) | It is disabled on the first step on purpose. |
| Backdrop not covering the page below the dialog at 390 (Mongo 12, Tour 5) | A full-page capture artefact: the scrim is fixed to the viewport. |
| Wording asks (Lane 9, 10; Redis 11; Mongo 10) | Copy changes need a pass for the first-time reader. Logged as UIG-8. |
| Long host name runs out behind the dialog (Redis 7, Mongo 8) | A stress shot; the dialog itself is fine. Logged under UIG-8. |
| Redis 8, 10, 12; Mongo 6, 9, 11; Lane 3, 4, 6, 7, 8, 11, 12, 13; Tour 4, 6, 7, 8 | Minor, taste, or "none needed" in the reviewer's own words. The real ones are folded into UIG-8. |

## Not covered

Colour contrast was judged by eye only. Reviewers opened part of the 390 tiles (counts are in each answer). Shots are from the demo app with a generated recording, never from a real recorder.

## Re-check

After the fix the tour spec ran again on the demo app: 38 of 38 passed. UIT-TOUR-14 and UIT-TOUR-02 at 1440 in the light theme were opened: the "Normal gaps, by design" labels are dark and readable, and the 02 file is the light theme. The other `-light` tour shots come from the same code path and were not re-opened one by one.
