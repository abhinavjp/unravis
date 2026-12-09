# Factory board prototype v4, round 2: first-time-user review

Reviewer: independent usability reviewer, no product knowledge, no repo reading. Judged only the single HTML file (build 3e02c7566d67) in headless Playwright.
Viewports: 1440x900 (main), 1920x1080, 1024x768, 390x844. Fresh browser context per persona.
Screenshots are in `C:\Users\Abhinav\AppData\Local\Temp\claude\s\660158681616\scratchpad\gf2\` (filenames below are relative to that folder).

## Verdict: PASS WITH CHANGES

0 blockers, 12 majors, 18 minors.

The page is honest and well built: it states what it does not know, handles bad addresses, empty and over-long input, Back, Escape, reload, double clicks and resize without breaking, and the numbers agree in all 18 preview states on the Overview. What stops it being a clean pass: the first-glance screen is full of the factory's own words, several "merged" and "checked" claims contradict the detail underneath, a few preview states say "Nothing is stopped" when nothing could know that, and the two things the owner is asked to do are weaker than they look ("Get steps" gives no steps; the approval page cites reviews of older builds only).

## Six first-glance answers (Overview, 1440x900, about 30 s)

1. **What needs the owner?** Answered. Strip: "2 things", then two amber cards: "Approve the factory spec and prototype" (marked Start here, about 10 min) and "Blackbox wizard pop-up: your live test" (about 20 min). The strip sentence is cut off ("your live…."), the cards are clear.
2. **What is the factory doing?** Partly. "1 running, 3 waiting on GitHub" plus "Conductor not built: nothing plans or moves work by itself". A newbie learns that something runs on GitHub but not what, for which work, or what "conductor" is.
3. **What was delivered?** Answered in count, weakly in substance. "13 merged items", but 10 of the 13 rows say "No pull request linked, merge date not recorded", so a newbie cannot tell what was actually delivered (see finding 2).
4. **Is anything blocked and why?** Answered. "0 stopped. Nothing is stopped." Clear in the real state, but unsafe in two preview states (finding 4).
5. **Is delivered work genuinely checked?** Answered, and honestly: "Verified 0 of 13: head revision not captured", "Failed checks with a reason 0 of 4". The reason is jargon ("head revision").
6. **Faster or cheaper?** Partly. "Faster / Cheaper / More autonomous: no trend yet, one snapshot only" is a truthful non-answer. The "Speed against targets" panel (12 min vs 5 min limit, 19 vs 15) answers "is it slow" but a newbie must work out for themselves that red means over target.

Newbie tasks:
- First thing asked: "Review and approve" opens an approval page where Approve can be pressed. Works. Second thing: "Get steps" does not give steps (finding 1).
- Exact version being approved: found at once (file, SHA-256 build hash, git commit, built time, links). Review evidence is listed but belongs to older builds (finding 6).
- Why items are marked "merged, not verified" and what happens next: found in the Work detail panel ("Why it failed: not recorded", "What happens next: Nothing does it by itself yet"). The panel is good; the row-level wording is not (findings 2, 3).
- Where an earlier decision is recorded: Decisions page, "Decision rounds" R1 with the five answers. Easy.
- Which helper job belongs to which work: not answerable. Every job says "not linked" (finding 10).
- What happens if the factory stops and who restarts it: Health page, "If it stops" and "Who restarts what". Clear and honest, but nothing on Overview points there except "Open Health", and the page is jargon-heavy.

## Findings

### Majors

**1. "Get steps" does not give steps, and the dialog says something was handed over (Newbie, major)**
Steps: Overview, card "Blackbox wizard pop-up: your live test", press "Get steps".
Saw: a dialog titled "Prepare the live test", a link-styled line "Ask Claude: handed to a Claude session", an editable prompt addressed to Claude, buttons "Save this request / Copy prompt". Below it: "Nothing is sent or run from this prototype."
Expected: the steps of the live test, or at least a button named for what it does ("Ask Claude to write the steps"). "Handed to a Claude session" contradicts "Nothing is sent" on the same screen.
Screenshot: n-getsteps.png

**2. "Merged" is claimed for items that have no merge (Newbie, Operator, major)**
Steps: Overview or Work, section "Merged, not verified 13"; open any row with "No pull request linked, merge date not recorded" (10 of 13).
Saw: headline "13 merged items", row text "No pull request linked, merge date not recorded", stage dots with Merge not reached (detail: "Merge: CI green, Not reached"), and still a "Merged" label. Only the detail panel says "Merged, according to the evidence report".
Expected: an item that has no pull request and no merge date to be called "Marked merged in a report", or not counted under Delivered. A person sees "merged" and "no merge" together.
Screenshots: a-overview-1440-full.png, n-work-merged.png

**3. "3 of 4 checks not passed" counts an unproven check as passed (Newbie, Operator, major)**
Steps: Work, "ops audit log: accept the folder..." detail.
Saw: four checks: build steps "Recorded, unproven", tests before push "Failed", code review "Not recorded", CI green "Not recorded". Header says "3 of 4 checks not passed, 1 failed" and "Checks not passed: tests before push, code review, CI green". The page's own legend says a hollow dot "means something was written down but cannot be shown to be true".
Expected: 4 of 4 not passed, or the wording "3 not passed, 1 unproven". As written, the unproven check is silently treated as passed in every row's count.
Screenshot: n-work-merged.png

**4. "Nothing is stopped" is shown when the page cannot know (Operator, major)**
Steps: preview "Watchdog silent", then "Source unreadable" (also "Cloud blind"); read the BLOCKED strip.
Saw: Watchdog silent (42 min): BLOCKED 0 "Nothing is stopped. 1 other problem is on Health, not counted here." Source unreadable: DOING NOW correctly shows "?", but BLOCKED says "Nothing is stopped". Health itself says in the watchdog case "Stuck sessions go unseen".
Expected: when the thing that detects stops is silent or blind, BLOCKED shows unknown, like DOING NOW and Jobs do. A confident "Nothing is stopped" is the most dangerous line on the page to get wrong.
Screenshots: c-Watchdog_silent-Overview.png, c-Source_unreadable-Overview.png

**5. The real state understates what a sample state shows from the same facts (Operator, major)**
Steps: "Real now" vs "Merged with open checks" on Overview and Health.
Saw: the preview says it "highlights what is already true in the real data": 4 merged items have a failed check and 13 are not verified. In that state the Health badge shows 1 and Health lists a Note. In Real now, with the same facts, there is no Health badge, no Note, and the strip says "Nothing is stopped".
Expected: the same facts give the same signals. Either Real now shows the badge, or the preview state is not described as "already true".
Screenshots: c-Merged_with_open_checks-Overview.png, a-overview-1440.png

**6. The approval page cites reviews of older builds, none of this build (Newbie, major)**
Steps: Overview, "Review and approve", read "Review evidence".
Saw: reports r1, r2, v2-r1, v3-r1, v3-r2 and design gates, evaluator reports headed "PASS WITH CHANGES (4 blockers, 16 majors, 9 minors)" and "(1 blocker, 6 majors...)" with no statement of whether those were fixed. Descriptions say "Pre-merge build of v3" and "Build after round 1 fixes". The build being approved is v4 (hash 3e02c756...). Fidelity: "not run". The built-from commit is a93bdc1f with "uncommitted changes", the iteration brief's last commit reads "uncommitt" (cut off). The embedded 390 px screenshot says "about 4 h ago" while the page says 5 h, so screenshots are not of this build. The "Deterministic checks" table (453 of 453 passed) is the page grading itself.
Expected: for the approved hash, one line: reviewed by whom, verdict, open findings. Unresolved blockers and majors from older reports should be marked resolved or open. A "pass" count the page computed about itself should not be offered as review evidence.
Screenshot: n-approve.png

**7. Approve is one click with no confirmation and no next step; Reset has a confirmation (Clumsy, major)**
Steps: approval page, press Approve (or double-click it).
Saw: immediate green banner "Approved by you at 7 Dec 21:42 UTC, revision 3e02c7566d6774b6", button becomes disabled "Approved". No confirm, no undo (only "Reset prototype state", which asks first and says "Reset, clear 1"). Nothing says what starts now; Overview still says nothing is running and the conductor is not built. Reload keeps it (good), double-click records once (good).
Expected: the one decision that "unblocks the first build wave" asks "Approve revision 3e02c7566d67 for everyone?" once, and afterwards says who starts the build wave (here: you, by hand) and when.
Screenshot: b-approve-click.png

**8. Sample numbers in the navigation and strip are not marked sample (Operator, major)**
Steps: preview "Conductor on (preview)", then "Check failed", then "Several problems"; read nav badges and strip.
Saw: Conductor on: nav "Jobs 12" and "Evidence 2", board chip "Merged, not verified 2", Truth of done "Failed checks with a reason 0 of 2" and "Checks with evidence you can open 60 of 64" carry no sample mark (only "Verified 11 of 13 (sample)" does). Check failed: the BLOCKED strip text "Charts engine hardening. Recovery: nobody is on it" and nav "Evidence 5" and "Health 1" are unmarked while the card below is labelled sample. Several problems: "Work 24", "Health 4" unmarked. The banner says "numbers not named as sample are real", which is then untrue for these.
Expected: any figure that is invented carries "sample" where it is shown, or the nav badges are hidden in sample states.
Screenshots: c-Conductor_on_preview_-Overview.png, c-Check_failed-Overview.png, c-Several_problems-Overview.png

**9. Internal jargon in the first screen (Newbie, major)**
Seen without scrolling at 1440: "conductor", "Hub lanes 5 h 84% / 7 d 96% (not your quota)", "head revision not captured", "SDDL writes RID 500 as LA", "go-race, hub job 105100", "Keeper refuses SYSTEM and session 0", "watchdog", "Recorded, unproven". Health adds "L0 to L5", "shadow mode", "Opus review of the guard", "merge API". Help (?) defines some of these but a person has to open it and many are not in it.
Expected: plain names in the headline line of each row and card ("the planner that moves work on by itself" instead of "conductor"; "no record ties these checks to what was merged" instead of "head revision"). Work item titles are copied commit subjects and read as code.
Screenshot: a-overview-1440.png

**10. Cannot find which helper job belongs to which work, and "accepted" is never explained (Newbie, major)**
Steps: Jobs, open #105236, then Work, "Disk path check" item.
Saw: all 12 listed jobs show "not linked"; chip "No work item 29". "Not accepted yet" is never defined (accepted by whom, and what happens when it is). The work item title includes "(data race in go-race, hub job 105100)" while the Jobs page says job #105100 is not linked to anything and the item detail says "No recorded hub job can be tied to this item".
Expected: the honest limitation is shown, but with "a person has to link these by hand" and one sentence on what accepted means. The title mention of job 105100 should be reconciled.
Screenshot: n-jobs-vp.png

**11. Clocks contradict each other; "0 by you" contradicts a You row (Newbie, Operator, major)**
Steps: Overview header line, then Activity.
Saw: "Real data captured 16:53 UTC, about 5 h ago", "Repo files read 21:22 UTC", footer "evidence.json 17:06 UTC", Activity rows newer than the capture (18:22 UTC), an approval stamped 21:42 UTC, and "about 5 h ago" is computed from page-open time. Activity heading says "0 by you here" while the list shows a row "You: Answered round R1 of factory-complete" and a "You" filter.
Expected: one "as of" time per figure, and no events dated after the stated capture without saying so. "By you here" is not understandable; say "0 done in this browser".
Screenshot: n-act-vp.png

**12. The eight stage dots on every row have no visible key (Newbie, major)**
Steps: look at any row on Overview or Work.
Saw: a row of eight dots, dashes and rings at the right edge with no legend, no tooltip text visible on the page and no column heading. Names exist only as screen-reader labels ("Stages: Discover passed, Prototype active...") and in the detail panel. For merged items the dots show Implement active and Merge not reached, which reads as "not finished" next to a "merged" label.
Expected: a visible key (Discover, Prototype, Clarify, Spec, Plan, Implement, Review, Merge) or hover text, and a merged item should not show Merge as pending.
Screenshot: a-overview-1440-full.png

### Minors

13. **Bad-address messages contradict the page (Clumsy).** `#/work/zzz`: banner "Showing the page without a selection" but the first work item is selected and shown. `#/evidence/xyz` and `#/work/` say nothing at all. `#/nowhere`, `#/approve/zzz`, `#/jobs/999`, `#/decisions/R9`, `?pv=bogus` are handled properly with a message and a link.
14. **Grammar and label slips.** Nav tooltip "1 problems on Health"; Evidence "(1 are sample)"; button "Reset, clear 1"; strip text ends "your live…." and, in Several problems, "Recovery: no…" cut mid-word.
15. **Decisions count and Needs-you count use different words.** "Needs you: 2 things" vs nav "Decisions 1"; 4 vs 3 in the Needs-you state; 3 vs 2 in Claude asks. The difference is the live test, which is not a decision. A person sees two numbers for the same box.
16. **Several states change almost nothing visible on the Overview.** "Cloud blind", "Optional check red" and "Merged with open checks" only add a Health badge and an unreadable-at-a-glance line "1 other problem is on Health". The owner cannot see from Overview that cloud work is not counted.
17. **"Usage limited" counts as BLOCKED but its text says "would be held"** and "Nothing to do here". If nothing is stopped it should not be in the stopped count; if it is, it should say so. Health's blind-spot line "A source cannot be read" is shown for the silent watchdog, which is not a source.
18. **First run state shows live-looking facts.** "Nothing is running yet" next to "Hub lanes 5 h 84% / 7 d 96%" and "Threads: 13 sessions and tasks seen by the watchdog".
19. **Loading state is not applied everywhere.** Overview and Work show "Loading…", but Evidence shows all 38 records and figures during Loading.
20. **Body text is small.** Mostly 13 px and 12 px; strip captions (things, running, merged items, stopped) 11 px; info icons 10 px. Row detail lines (grey 12 px) carry the key facts ("3 of 4 checks not passed").
21. **Evidence page carries build-process material.** "Screens and states" (a coverage grid, "100 of 324 combinations covered") and "Generated at build time with a headless browser" mean nothing to an owner. Work item names are cut to the same first words ("Local runner: fail-fast for...", "OPS-R4b: unravis..." three times), so rows cannot be told apart.
22. **Activity is repetitive.** The same "skipped, started at implement (light work item)" line appears up to five times in a row with the same time; it hides the lines that matter.
23. **Health shows sample material on the real page.** A "Conductor on (preview) SAMPLE" table sits in the middle of the real Health page, making it long and mixing sample and real.
24. **1024 width.** The five summary cells wrap 3+2 with stray borders and an orphan cell; reads as a bug.
25. **390 width.** The navigation bar scrolls sideways with no visual cue; Evidence, Health, Efficiency and Activity are off screen. (Owner rule: desktop wins, so minor.)
26. **Unused space.** At 1440 and 1920 the Needs-you and Proof columns end halfway down while the board continues; about 40 percent of the first screen below the strip is empty on the sides at 1920.
27. **Keyboard.** A non-interactive container (the Needs-you desk DIV) is a tab stop; the "i" help marks are tab stops with no visible name. Focus rings are visible on every stop (good). Escape closes dialogs and returns focus to the button (good).
28. **Approval and ask dialogs use planning words** ("dispatcher (not built)", "reserve line", "hub lanes above 90%") a first-time owner cannot weigh.
29. **Stale evidence copy.** Approval page's embedded 390 px screenshot reads "about 4 h ago" while the live page reads "5 h".
30. **Efficiency "Hub accept rate per lane"** shows "no reviewed row" for the busiest lane (claude-sonnet, 9 rows) and 100% for a lane with one reviewed job; the percentages invite a false conclusion.

(Counts: 12 majors, 18 minors as numbered 13 to 30.)

## Clumsy-user results (what held)

- Keyboard only: a skip link, 45 consecutive tab stops all with a visible 2 px outline, none lost off screen except one row scrolled into view. Dialogs open with focus in the text field and close with Escape; focus returns to the opener.
- Double clicks: Approve (one record), Save request (one request), Blocked chip (no toggle glitch).
- Back/Forward with a dialog open: Back closes the dialog without leaving the page. Back/Forward through pages and preview states restores both page and state.
- Reload mid-approval and after approval: the approved state persists. Reload with a dialog open closes it. Preview state persists through the URL `?pv=`.
- Empty and spaces-only submit: "Write something first." Over-long text is cut at 2000 characters (4000 in the live-test dialog). Markup typed into the text is shown as text, not run. No script errors in any pass.
- Resize 1440 to 390 to 1920 with a dialog open: dialog reflows, typed text is kept, no horizontal overflow at 390, 1024, 1440, 1920 on Overview or Evidence.
- Disconnected state: buttons that act are disabled (Get steps, Tell the factory, Approve, Request changes) but "Review and approve" still opens a page whose buttons are all disabled; a one-line reason on that page would help.
- Reset: asks first, says how many things it clears, keeps the real data.

## Operator pass: numbers across all 18 preview states (Overview; Work, Evidence, Jobs, Health also stepped)

Checked per state: summary strip, desk heading, board chips, group headings, nav badges, page headings, filter chips.
- All agree in every state, with the exceptions listed as findings 5, 8, 15, 17, 19.
- Failed sources show unknown rather than live-looking numbers for Hub down (Jobs "?", hub lanes "unknown, last known 84%/96% 5 h ago", Jobs page "last known") and GitHub unreadable (DOING NOW "?", PR checks "unknown", merged-PR count "unknown"). Not for the merged counts and "Verified 0 of 13" under GitHub unreadable, which still read as live (they depend on pull-request facts), and not for BLOCKED (finding 4).
- Sample parts are marked in the cards and rows ("sample" chips, "(sample)" after figures). Gaps in finding 8. Real parts are not marked sample anywhere I found.
- No screen said "passed", "verified", "done" or "started" over a contradiction except as listed in findings 2, 3, 12.
- The next action is obvious in every state: a coloured card with a button.

## What worked well

- Honest by construction: "no trend yet", "unknown", "not recorded", "nothing does it by itself yet" appear where a lazier page would show a number. "Verified 0 of 13" is the right headline.
- Strong, specific work-item detail panel: each check, its source, its age, "Why it failed: not recorded", pull request, related items, activity, "What happens next".
- The approval page: exact revision, hash with copy, absolute path, linked documents and what approving records and unblocks, all on one screen.
- Decisions page: the earlier round with questions and answers, and a roadmap table of what still waits on the owner.
- Health "Who restarts what" table answers the stop/restart question directly, including "Nobody" rows.
- Robust handling of bad addresses, empty and long input, Back, reload and resize; clear, specific error messages.
- Reset is guarded and says what it will delete.
- Desktop layout is fluid at 1920 and three-column at 1440 with no horizontal overflow at any width; focus rings are visible and consistent.
- Preview-state control is hidden by default, labelled "Prototype only", and each state has a banner that says it is invented.
