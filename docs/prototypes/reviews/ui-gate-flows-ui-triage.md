# UI gate flows: triage of the screenshot reviews

Round 1 (`ui-gate-flows-ui-r1.md`): 13 lane, 22 popup and 17 tour findings. Round 2 (`ui-gate-flows-ui-r2.md`): 16, 14 and 12, on the re-captured screens. Every finding below is **fixed** or **rejected with a reason**. A rejected design change is not an oversight: the screens are the already-approved prototype UI, and a new layout needs a prototype first (UI rule).

## Fixed (round 1 and 2)

| Finding | Fix |
|---|---|
| Lane error text said "Try again" twice; no cause | Error line names the cause, one Try again control |
| Lane names cut with an ellipsis | Names wrap |
| Gap drawn as a dash or a bridge across a real gap | Line breaks only at real gaps; a reading that starts inside a gap starts the second piece |
| Lane header count shown while the read failed | Hidden on error |
| Redis/Mongo popup: a password typed into the Address box | An address with a login in it is refused with a message and the password box is cleared |
| Popup result hidden below the fold or under the footer at 390 | The result is scrolled into view with room above the footer |
| Busy bar overlapped the old message | Old message hidden while busy |
| Script toggle was a bare text button; script box visible while the button said "Show" | Toggle is a bordered button and the box obeys `hidden` |
| Mongo button said "Saving…" during a check | "Checking…"; Redis keeps "Saving…" only while the password is really being sealed and sent |
| Replace screen gave no hint that you were replacing; Replace offered with nothing saved | A note "Replacing the saved password…" shows; Replace is offered only when a password is saved; status pill and line follow the real state |
| Empty password box said "Not shown again" (round 1 and 2) | Placeholder removed in Redis and Mongo |
| Tour card kept the focus on the wrong control | Focus goes to Next after the box is visible (bounded retry) |
| Notes tables wider than the pop-up at 390 | Tables stack at narrow widths, `white-space: normal` |
| Tour offered on a failed read, pointing at nothing (round 1 and 2) | Tutorial button is not shown on an error; Playwright flow 13 checks that |
| Lane time axis labels overlapped at 390 | Every other tick is hidden at 700 px and below |

## Rejected, with the reason

| Finding | Reason |
|---|---|
| Compact row for lanes with no figure; shorter repeated "no figure" text | Layout change to approved UI. Needs a prototype first. Added to the backlog |
| "Check" vs "Test" vs "Check again" verbs | Wording is shared across Redis, Mongo and SQL and was approved with the prototype. Added to the backlog |
| Backdrop darkening, double Close and Done | Part of the approved popup pattern, same as the other popups |
| Tap-target sizes (×, Skip tour, "?") | Shared controls; a sizing pass is its own change. Backlog |
| Three onboarding aids at once at 390 | The tour counter and aid stacking are a known open issue (BL tour counter). Backlog |
| Tour step counts differ (1 of 1, 2 of 3, 4 of 7) | Known counter issue, same item |
| Tour card covers the table | Placement was tested to stay inside the viewport and beside the target where there is room; moving the table is a layout change |
| Tour card cut at the right edge in the 390 shot of step 2 | Capture artifact: the full-page capture re-lays out the fixed card. The test asserts the card is inside the real viewport (`expectInside`) and passes |
| Picker shows counter names (jargon) | Needed to tell similar lanes apart; shown muted. Reveal-on-request is a design change. Backlog |
| Mongo denied: "Make the read-only user" button next to "no script" text | The button is disabled (`goes: none`) by design in the approved flow; the text says what to do instead |
| Mongo removed screen: "Replace sign-in" wording; Redis removed screen: "Make the read-only user below" when only Check again shows | Wording from the shared copy; the button appears after Check again. Backlog |
| Error ends "Check the Redis details" (vague) | Shared tail used by SQL too; a copy pass across all connectors is its own change. Backlog |
| Light theme tour overlay looks dark | The tour scrim is the same dark scrim on both themes (existing behaviour); the dialog itself is light |
| 390 under-dialog page showing through; sticky bottom bar in lane tiles | Capture artifacts of the full-page screenshot, not seen with real scrolling |
| Hover tooltip not visible in LANE-09 shot | The test asserts the tooltip text; the screenshot is taken before the pointer move. Not a UI defect |
| Light-theme shots not judged | The reviewers were given the dark shots only. Light shots are captured (`-light.png`) but not reviewed: a limit of this PR, listed in the PR body |

## What is mock and what is live

See the PR body. Nothing was run against a real Redis, Mongo or SQL server or a real recorder.
