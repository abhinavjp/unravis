# UI gate flows: round 2 reviewer answers (unchanged)

Cost: lanes $0.23, popups $0.49, tour $0.24 (fresh Sonnet, read-only, about 25-57 turns each).

## lanes

I've looked at the 1440 shots and most of the 390 tiles, so I'm writing up the findings now.

## Verdict
The lanes are readable on desktop. Dashed or hatched gaps, "not zero" wording and the plain loading, empty and error messages mostly work. At 390 the time axis labels overlap into an unreadable smear, and the chart column is only about 210 px wide. The events list sits far below the lanes with nothing joining marks to events. Several lane texts and the sticky bottom bar need small fixes. No blockers.

## Findings
| # | Severity | Where | What you see | Smallest fix |
|---|---|---|---|---|
| 1 | major | UIT-LANE-01-390-dark-p3, 02/05/06/07-empty/08/09/10 at 390 (all tiles with lanes) | The axis row at the top of the lanes reads "08:00 08:10 08:20 08:30 08:40 08:50 09:00" but the labels pile onto each other ("08:⊕10", "08:5⊕9:00"). | At 390, show every other tick or only the first, middle and last. Or drop the minute ticks below a minimum label spacing. |
| 2 | major | All 390 lane tiles (01, 05, 06, 08, 09, 10) | The label column takes about 150 of 390 px, so the chart is about 210 px wide. Wrapped text such as "Redis connections turned away per second" fills 5 to 8 lines per lane. Lanes become tall and the shapes are cramped. The "×" remove button is about 28 px, below a comfortable 44 px tap target. | At 390 shorten the description under each lane name, or put the description behind a tap. Make the "×" at least 40 px. |
| 3 | major | UIT-LANE-01-1440, 01b, 04, 08 at 1440; UIT-LANE-08-390-dark-p3 | Many lanes just say "The recording has no figure for this lane in this window." with an empty hatched chart (SQL deadlocks, Web requests queued, Website requests running, Redis connections turned away). Nothing says why (counter not recorded? server not installed?) or what to do. The text repeats on 4 to 8 lanes. | Use a short text, "No figures in this window", with one shared note: "Not recorded for this server. Remove the lane or pick a different time." |
| 4 | major | UIT-LANE-05-1440-dark ("Not drawn: its unit changed during this window, so the figures cannot share one scale. Choose a shorter window to see it.") and UIT-LANE-05-390-dark-p4 | The lane text is long and sits in a narrow column. It runs 7 lines at 390 and ends with a stray "it." line at 1440. It says to "choose a shorter window" but gives no button or place for it. | Shorten it to "Not drawn: the unit changed here. Choose a shorter window." Add a link to the window picker. |
| 5 | minor | UIT-LANE-01-1440-dark, 01b, 04 | The line "Every lane starts at zero and ends at its own highest value, so shapes compare by when they change, not by height. A lane where low is the worry shows its lowest value instead." is a 2-sentence wall at a small size under the legend. It also contradicts the lane notes "lowest 3.00 GB, scale 0 to 3.60 GB". | Split it into two short lines. Make "lowest 3.00 GB" and "scale 0 to 3.60 GB" consistent in wording. |
| 6 | minor | UIT-LANE-01-1440-dark (bottom) vs UIT-LANE-01-390-dark-p4, 06-390-p4 | The red marks in the lanes have no label of their own. The events list ("1. ▲ 08:00 The recorder started again (new run)") sits below the legend, far from the lanes and out of the 1440 viewport. Nothing links a red line to its list row. | Number or time-label the marks and the list rows. Or add "Events are listed below" next to the key. |
| 7 | minor | UIT-LANE-04-1440-dark, UIT-LANE-01-1440-dark | The hatched gap shows no text on the chart itself. The explanation "The recorder was not running here, so there are no figures. This is not zero." is only in the key under all lanes. | Put a small "no recorder" label inside the hatched block of the first lane. |
| 8 | minor | UIT-LANE-01b-1440-dark vs UIT-LANE-03-1440-dark | In 03 the line "Reset to the starting lanes Undo" appears as a plain text strip above the axis, pushing the whole lane block down by about 30 px. The same sentence is the button's own name, so it reads like a repeated button. In the empty state: `Hide the lane "Redis memory used". Undo`. | Make it a toast or a distinct "Done." line. Say what happened, e.g. "Lanes reset. Undo". |
| 9 | minor | UIT-LANE-07-empty-1440-dark | "0 lanes shown, 10 at most" and "Nothing to show. Choose lanes to add some." sit above a big blank gap before the Suspects box. The message is plain text with no button. | Make "Choose lanes" a link or button in that sentence. Remove the extra blank height. |
| 10 | minor | UIT-LANE-07-error-1440-dark, UIT-LANE-07-error-390-dark-p2 | "The Blackbox recording could not be read. Check that the recorder is reachable, then Try again" is red text on dark. "Check that the recorder is reachable" does not say where to check. The heading shows no lane count. | Name where to check (e.g. "the Servers page"). Keep it as is otherwise. |
| 11 | minor | UIT-LANE-07-loading-1440-dark | "Reading the Blackbox recording." is a bare line under the empty axis, with no spinner or movement. It claims "8 lanes shown" while nothing is shown. | Add a spinner or an `aria-busy` look. Show "Loading" in the count. |
| 12 | minor | UIT-LANE-02-1440-dark, UIT-LANE-02-390-dark-p3 | The picker lists "Counter: Processor\% Processor Time (_Total)" in mono under each lane. It is jargon for a new investigator. At 390 it wraps and the list is clipped at the bottom ("Counter: LogicalDisk\% Free S..."), which is normal scrolling but with no scroll hint. | Show the counter text only on request, or in a smaller muted size. Add a fade at the bottom edge. |
| 13 | minor | UIT-LANE-08-1440-dark, UIT-LANE-08-390-dark-p3 | "Free space (recordings drive)" and "Redis keys timed out per second" are the only lanes with a title on 2 lines, so the rows differ in height. "lowest 61 %, scale 0 to 61 %" reads oddly because the scale is a single number. | Accept the wrapping. Hide "scale 0 to 61 %" when it equals the lowest. |
| 14 | minor | UIT-LANE-09-1440-dark, UIT-LANE-09-390-dark | No tooltip is visible in either capture. The 09 shots look the same as the plain lanes. | Re-capture with the pointer actually over a chart. |
| 15 | minor | UIT-LANE-02-390-dark-p3, 08-390-p3, 09-390-p3, 05-390-p3 | The bottom navigation strip ("··· More", "UTC", contrast toggle) sits on top of the lanes and cuts through rows. This is probably a full-page capture artifact. | Check on a real phone. If real, add bottom padding to the page. |
| 16 | minor | UIT-LANE-10-1440-focus | The × on "Host CPU busy" has a clear white and teal ring. Good. At 390 the focus ring is visible in UIT-LANE-10-390-focus-p3. | None. |

## Clean
- UIT-LANE-02 at 1440: the picker has a clear title, a search box with a ring, "3 of 5 shown" counts and a "Done" button. Only the counter jargon in finding 12.
- UIT-LANE-04 at 1440: hatched gap versus the flat "always 0 in this window" line is distinct and the key explains it.
- UIT-LANE-06 at 390 and 1440: the event list ("The recorder could not reach Redis. The lanes may have a gap here.") is plain language.
- UIT-LANE-10 at 1440 and 390: the visible focus ring on the remove button.
- UIT-LANE-08 at 1440: ten lanes with long names stay inside their boxes. No overlap or sideways scroll seen.

## Not judged
- Hover tooltips (UIT-LANE-09 shows none), real touch target sizes, and keyboard order beyond the one focus shot.
- All light-theme shots and UIT-LANE-03, 04, 06 at 390 beyond the tiles I opened. Not every tile was opened, so the 390 results rest on a sample.
- Scrolling inside the picker, animation, whether the sticky bottom bar is a capture artifact, and contrast numbers.

## conn

## Verdict
The popups are readable and consistent between Redis and Mongo. Long names and errors wrap inside the box, with no sideways scroll in the popup itself. A tired first-timer could still get stuck on the first screen. After a failed Check, the dimmed Next button and a "below" button that is missing or contradicted by the text point in different directions. Several messages also contradict the screen they appear on, and one busy label is wrong.

## Findings
| # | Severity | Where (file names) | What you see | Smallest fix |
|---|---|---|---|---|
| 1 | major | UIT-CONN-07c-redis-removed-1440-dark.png; UIT-CONN-02b-redis-step2-1440-dark.png (clipped under the script area); UIT-CONN-12b-redis-long-error-1440-dark.png | The text says `Press "Make the read-only user" below.` In 07c the only buttons are "Check again", "Close" and "Done". In 02b the same sentence is cut off above the footer, where the real button is "I ran the script. Test it". In 03 and 10 it sits on step 1 under "Next". | Say which button to press for the screen it is on, or drop "below" and name the button. Hide the first-time hint on steps where that button is not shown. |
| 2 | major | UIT-CONN-07b-redis-replace-1440-dark.png; UIT-CONN-27b-mongo-replace-1440-dark.png | On the replace screen, "Replacing the saved password. Nothing changes until you press Check." sits next to "Redis is being recorded." / "Mongo is being recorded." The "Next" button is bright and active with nothing typed. The page says nothing has changed, then says recording is fine. | Replace the status line with "Current password still in use" (or hide it). Dim "Next" until the new Check passes, as on the other screens. |
| 3 | major | UIT-CONN-25b-mongo-denied-1440-dark.png; UIT-CONN-25b-mongo-denied-390-dark-p1.png | The text says "There is no script to offer for this server. Ask the owner of the Mongo server to give this user read rights". The footer still shows the green primary button "Make the read-only user", which leads to a script. | When no script exists, show "Test and list databases" as the primary button, or dim "Make the read-only user". |
| 4 | major | UIT-CONN-09-redis-busy-1440-dark.png; UIT-CONN-09-redis-busy-390-dark-p1.png (vs UIT-CONN-29-mongo-busy-1440-dark.png) | While Redis is checking, the button reads "Saving…". Mongo says "Checking…" for the same job. Nothing is saved at this step, and the errors elsewhere say "Nothing was saved". The line "Next unlocks after a successful check…" is cut off behind the "One moment. The recorder is still answering." bar in the 1440 shots. | Use "Checking…" for Redis. Reserve space for the hint so the busy bar does not cover it. |
| 5 | major | UIT-CONN-02a-redis-step1-1440-dark.png; UIT-CONN-03-redis-empty-1440-dark.png; UIT-CONN-23-mongo-empty-1440-dark.png (and the other step-1 shots) | The empty password box shows "Not shown again" although nothing has ever been typed or saved. The label also says "Password (optional)". A newcomer reads it as "a password is already stored". | When no secret is saved, use a placeholder like "Type the password". Keep "Not shown again" only when one is saved. |
| 6 | major | UIT-CONN-04-redis-wrong-password-1440-dark.png; UIT-CONN-06a-redis-unreachable-1440-dark.png; UIT-CONN-24-mongo-wrong-password-1440-dark.png; UIT-CONN-26-mongo-unreachable-1440-dark.png; UIT-CONN-05b-redis-cannot-read-1440-dark.png | Every error ends with "Check the Redis details, then try again." / "Check the Mongo details…". This is vague, and "details" is not a field on screen. The same tail is added even where the sentence already told you what to fix, for example "Check the port in the Blackbox settings and that Redis is running". | Drop the generic tail where a specific cause is given. Otherwise say "Re-type the user name and password" or "Check the address". |
| 7 | minor | UIT-CONN-02a-redis-step1-1440-dark.png (and every Connection-step shot) | The step bar reads "Connection / Read-only user / Recorder access / Recording". The brief and the 4-step story name step 3 "Test". The button on step 1 is "Check" (Redis) or "Test and list databases" (Mongo), and the footer says "Next" or "Make the read-only user". Terms used for the same job: "Check", "Test", "Test again", "Check again". | Pick one verb per product. Rename step 3 to "Test" if that is the job, or rename "Test it" to "Check". |
| 8 | minor | UIT-CONN-02a-redis-step1-390-dark-p1.png; UIT-CONN-22a-mongo-step1-390-dark-p1.png; UIT-CONN-02c-redis-step4-390-dark-p1.png | At 390 the step labels sit on different baselines: "Recorder access" wraps to two lines, and "Recorder access Already set" to three. "Show password" is a small grey text link, about 14 px tall. In Mongo it wraps to two lines, so the Redis and Mongo versions look different. Helper lines ("To use another port…", "Host and port, such as…") are about 11 px grey. | Shorten the label to "Access" or let the labels wrap evenly. Give "Show password" a padded button at least 44 px tall in both products. Raise the helper text to at least 12 px. |
| 9 | minor | UIT-CONN-23-mongo-empty-1440-dark.png; UIT-CONN-23-mongo-empty-390-dark-p1.png | The Address box shows "monitor-user-77:S3cret-Pw-Zq9!@localhost:27017". The secret is in clear text and the error is below the fold at 390. "More options" is a bare label with nothing under it and no arrow. | Move the error next to the Address box, mask or clear the field after the warning, and give "More options" a disclosure arrow or remove it. |
| 10 | minor | UIT-CONN-01-redis-390-dark-p1.png; UIT-CONN-02c-redis-step4-390-dark-p1.png | At 390 the summary and step 4 sheets are about 780 px tall with roughly 500 px of empty black between the content and the "Close / Done" footer. "Close" and "Done" both sit in the footer and do the same thing. | Size the sheet to its content. Drop one of "Close" and "Done" on the read-only screens. |
| 11 | minor | UIT-CONN-12a-redis-long-name-1440-dark.png; UIT-CONN-32a-mongo-long-name-1440-dark.png | The long name is wrapped inside the popup, but the page behind it runs off the right edge ("ith-no-spaces-… cdefghijabcdefghijab…"). It is dimmed, so it only matters once the popup closes. | Add `overflow-wrap:anywhere` to the page's host-name element. Probably not part of this popup's code. |
| 12 | minor | UIT-CONN-12b-redis-long-error-1440-dark.png; UIT-CONN-32b-mongo-long-error-390-dark-p1.png | A long error fills the whole popup, about 10 lines at 1440 and about 17 at 390. The hostname is repeated twice and, at 390, breaks in the middle of words. The error scrolls past the field label ("User name (optional)" is half cut at the top of 12b). | Cap the error at about 4 lines with a "show more" control. |
| 13 | minor | UIT-CONN-07c-redis-removed-1440-dark.png; UIT-CONN-27c-mongo-removed-1440-dark.png | After removing, the "Removed…" message is the same green box as the success state. It sits below "Needs access" and "Check again" instead of above them. The button "Replace sign-in" in Mongo offers a replacement for something that was just removed. | Put the "Removed" result first. Rename the Mongo button to "Add sign-in". |
| 14 | minor | All 1440 shots with focus possible (for example UIT-CONN-10-redis-masked-1440-dark.png) | "Show password" has a lighter box in 10 and 30, but I cannot tell hover from focus. No other focus ring is visible. The red and green result boxes have a teal outline in every error shot. | Unknown for focus. Also check that the teal outline on red error boxes is meant to be a focus ring. |

## Clean
- UIT-CONN-01-redis-1440-dark.png and UIT-CONN-21-mongo-saved-1440-dark.png: clear "Recording" state with three plain actions. "Replace password / Remove saved password" is also clear.
- UIT-CONN-02c-redis-step4 and UIT-CONN-22c-mongo-step4 (1440): good "Open charts" pointer and a plain "It only reads".
- UIT-CONN-07a-redis-remove-ask-1440-dark.png: "Remove the saved password? Recording will stop until you add a new one." with "Keep it" first.
- UIT-CONN-08a-redis-connected and UIT-CONN-28a-mongo-connected (1440): clear green result with time and a bright "Next".
- UIT-CONN-02b-redis-step2 and UIT-CONN-22b-mongo-step2 (1440 and 390): script box, "Copy script" and "Undo later" read well, and the script wraps without sideways scroll.
- UIT-CONN-10-redis-masked and UIT-CONN-30-mongo-masked: the password is masked, with no secret on screen.
- All 390 shots: no sideways scroll in the popup, and the footer buttons stay in place with comfortable tap size.

## Not judged
- Tiles for the 390 scenarios 03, 05a/b, 06a/b, 07a/b/c, 08a/b, 21, 24, 26, 27, 28, 29, 30 and 32a. The p1 tiles I opened were all in the same layout, and I did not open any p2 tile for them.
- Everything under 1440 light and 390 light.
- Whether the full-page 390 capture draws the scrim over the page below the sheet. The page below y≈780 looks undimmed, which is probably a capture artifact.
- The Blackbox drawer behind the popup (UIT-CONN-08b/28b), which I treated as backdrop, not a finding.
- Keyboard behaviour, focus order, the screen reader name for the step bar, and real server wording.

## tour

## Verdict
The "What happened" view reads well on the desktop captures: it states the recorder's health first, then the notes, then a timeline. The tour card has a few faults. At 390 px in step 05 it runs off the right edge, step counts disagree between captures, and the failed-read tour points at a screen with nothing to point at. Nothing else I could see blocks use.

## Findings
| # | Severity | Where (file names) | What you see | Smallest fix |
|---|---|---|---|---|
| 1 | major | UIT-TOUR-05-390.png (06-390 and 07-390 fit) | The "2 of 3 / Spot normal gaps" card starts at x≈225 and is cut off at the right edge. Visible text: "Some readings are taken l…", "gaps between them are no…". Back and Next are visible, but "Skip tour" is off-screen. | On narrow screens, clamp the card to the viewport (left 12 px, right 12 px), as the card already is in 06-390 and 07-390. |
| 2 | major | UIT-TOUR-13-tour-390.png, UIT-TOUR-13-tour-1440.png | The failed-read screen ("The recording share did not answer… Try again") shows a tour card "1 of 1 / See what happened: Start here to see where recording stopped or which readings were held back." At 390 the card sits over the "How to read these charts" text and no highlighted target is visible. | Don't open the tour while the load has failed, or open it after "Try again" succeeds. |
| 3 | minor | UIT-TOUR-01-390.png, 01-1440.png, 05-1440.png, 07-1440.png | At 390 the tour card covers most of the notes list under "Recorder notes". At 1440 it covers the date column and the start of the first rows, even though the tour says "Start here to see where recording stopped". The highlight is only the "Recorder notes" heading. | Place the card beside or below the target without covering the rows. At 1440, anchor it to the right of the heading. |
| 4 | minor | UIT-TOUR-01-390.png, 09-390.png, 08-1440.png, 05–07 | Step counts disagree. "1 of 1" and "4 of 7" are shown for the same "See what happened" text, then "2 of 3" and "6 of 6" elsewhere. Back is shown as a normal button on "1 of 1". | Use one tour per screen with a stable "n of N". Hide or dim Back on step 1. |
| 5 | minor | UIT-TOUR-08-1440.png | "That is it / That is it. We will close these panels. Press Start the tutorial any time to see this again." The title and first sentence repeat. The card also pokes past the dialog edge (x≈1428) and covers step 3 of "How to read these charts". | Change to "Tour finished. Press 'Start the tutorial: this screen' any time to see it again." Move the card inside the dialog. |
| 6 | minor | UIT-TOUR-05-1440.png, 05-390.png, 14-1440.png, 14-390.png | Jargon: "recorder at its limit: 1", "will retry: 1", "Watched programs' processor and memory", "Server details once an hour", "1 more normal gap is not shown here." The chips don't say what the investigator should do. | Reword the chips: "held back, skipped to protect the server: 1" and "will be read again: 1". Say which gap is not shown. |
| 7 | minor | UIT-TOUR-13-1440.png, 13-390.png | "The recording share did not answer. Check that the share is reachable, then press Try again." "Share" is internal. The screen below it is empty (large blank area at 1440). | Say "The recording folder (network share) did not answer…" and keep "Try again". |
| 8 | minor | UIT-TOUR-01-1440.png and the other 1440 shots | Several lines are small, grey text on near-black: "This is about the recorder only…", "Nothing is recorded before 05:00 UTC…", "Names come from the recorded PC and are shown as plain text.", and the dim "When / What" headers. The "How to read these charts" strip, the notes and the timeline make a lot of text at once. | Raise the secondary text colour and size a little. Keep the "Nothing is recorded before…" line, since it warns about missing history. |
| 9 | minor | UIT-TOUR-11-1440.png, 12-1440.png, 15-web-c-1440.png | The selected tab "What happened" shows green bars on its left and right sides only. They look like a clipped focus ring, and they appear in some shots and not others. | Check that the focus ring is not cut off by the tab strip's overflow. Add some padding or an inset ring. |
| 10 | minor | UIT-TOUR-01-390.png, 08-1440.png, 13-tour-390.png | "Skip tour" is plain small text with no button frame. Its tap area looks about 20 px high at 390. | Give it at least 44 px of tap height at 390. |
| 11 | minor | UIT-TOUR-11-1440.png | "70 more are not listed. Choose a shorter time range to see them." This was captured scrolled mid-list, so the notes table starts without its header or the "Recorder notes" heading. The message is clear. | No fix needed to the wording. Optionally keep the table header sticky. |
| 12 | minor | UIT-TOUR-12-390.png, 16-390.png | The content stops at y≈845 and the old page ("500 completed … 5.0x the earlier period") shows below it. Long-name rows are cut at that line, so wrapping of long names at 390 can't be judged. | Probably a capture artifact of the 844 px viewport. Check with a screenshot of the scrolled dialog. |

## Clean
- UIT-TOUR-02-1440.png: seen already, no tour. Clean and readable.
- UIT-TOUR-06-390.png and UIT-TOUR-07-390.png: the card fits at 390 and Back/Next have clear tap sizes.
- UIT-TOUR-07-1440.png: the card is placed next to the highlighted block and the focus ring on Back is visible.
- UIT-TOUR-08-1440.png: a focus ring is visible on "Start the tutorial: this screen".
- UIT-TOUR-12-1440.png: long names are cut with "…" inside the row, there is no sideways overflow, and the line "Names come from the recorded PC and are shown as plain text." explains why.
- UIT-TOUR-14-1440.png: the cadence block ("Log and settings file locations every 2 minutes", "once an hour", "every 24 hours") is aligned and readable, and the long header name fits.
- UIT-TOUR-15-web-c-1440.png and UIT-TOUR-10-1440.png: the disk-low message is clear. "No events were recorded in this time range." and the "Timeline lanes (all empty)" label match each other.
- UIT-TOUR-14-390.png: the cadence block wraps cleanly and the "?" buttons are about 44 px.

## Not judged
- Light-theme files, since the scope was the dark captures.
- UIT-TOUR-03, 04 and 15-web-a: I did not open them, so I make no claim about them.
- There are no 390 px tiles for TOUR. I only looked at the full 390 px captures in `ui-shots`.
- Whether Back is disabled on step 1, animation or position changes between steps, and keyboard order.
- Focus rings at 390, because none of the 390 captures I looked at shows one, so that is unknown.
- Contrast ratios, which can't be measured from the images.
- Real behaviour on live data for the MOCK scenarios (05, 06, 07, 11, 12, 14, 16).
