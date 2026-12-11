# Factory board v4: independent usability review, round 1

Reviewer: fresh agent, no prior knowledge, judged only the single HTML file as a person sees it (headless Chromium, 1920/1440/1024/390 wide, three fresh contexts per persona). Build seen on screen: 7cdefc6f8d27.

Screenshot folder (all files named below live here): `C:\Users\Abhinav\AppData\Local\Temp\claude\s\660158681616\scratchpad\gf1\`

## Verdict: PASS WITH CHANGES

0 blockers, 15 majors, 20 minors.

The page is honest about its own limits more often than not (frozen copy, "saved in this browser only", sample banners, "Verified 0 of 13"). Approving works, survives a reload, and a double click records once. The weaknesses are (a) counts and labels that disagree with each other, mostly inside the preview states, (b) no clear "do this first", (c) internal codes a non-technical owner cannot read, and (d) a few places that state something is done, queued or passed when the same screen says otherwise.

## The six first-glance questions (Overview, Real now, 1440x900, under 30 seconds)

| # | Question | Result | Note |
|---|---|---|---|
| 1 | What needs me? | Answered | "2" plus the desk cards. The strip names only one of the two; the desk names both. |
| 2 | What is the factory doing? | Partly | "1 running, 3 waiting on GitHub" is CI, not the factory. "1" with no noun. "Conductor not built" is the real answer but sits at the bottom of the desk card. |
| 3 | What was delivered? | Answered | "13 merged items tracked", but no names at first glance and "delivered" sits next to "Verified 0 of 13". |
| 4 | Is anything blocked and why? | Partly | "1: Blackbox wizard pop-up, waiting for you". That is the same item as "Needs you", so the reason is circular and the item is counted twice. |
| 5 | Is the delivered work genuinely checked? | Answered | "Verified 0 of 13: head revision not captured." Clear and honest. |
| 6 | Faster or cheaper? | Answered | "no trend yet", "One snapshot only". Honest. |

## Task results, persona A (newbie)

1. Six-question glance: see table above.
2. First thing to do: two orange cards on "Your desk" (live test, approve spec). Nothing says which is first. The strip's "Next: your approval" points to the approval; the first card on the desk is the live test. I pressed "Review and approve" and got the approval page. See finding 1.
3. Exact version and evidence: found on the approval page (hash, commit, build time, path, 4 documents, 8 review reports with verdicts, a checks table). Works. It is long and written for a developer (see findings 12, 17).
4. Why "merged" items are marked as they are, and what next: found in the item detail ("head revision not recorded", unmet gates, "What happens next: nothing records or re-checks these by itself yet"). Clear once opened, but the Overview row only says "Merged, 2 of 4 gates unmet". Next step is "nothing happens", not who does what.
5. Where my earlier decision is recorded: Decisions page (R1, five answers) and Activity. Found in two clicks. Good.
6. Which helper job belongs to which work: not answerable. Every job says "not linked" and the page says so honestly (spec W4). The sample design preview helps.
7. What happens if the factory stops and who restarts it: not answerable from the Real screen. See finding 15.

## Findings

Severity: blocker / major / minor. Persona: A newbie, B clumsy, C operator.

### Majors

**1. No order or priority on "Your desk" (A).**
Steps: open Overview, look at Your desk.
Saw: two equal orange cards (live test, approve spec). The strip says "Next: your approval", the approval card says "Nothing in the roadmap starts before this", yet the live-test card is listed first and its time estimate reads "est. your own time" (no figure).
Expected: one clearly marked "start here" item, a real time estimate on both.
Screenshot: `a-01-first.png`

**2. The BLOCKED tile means three different things and double counts (A, C).**
Steps: Real now: Blocked 1 is the same Blackbox item as Needs you 2, text "Recovery: waiting for you". Preview "Optional check red": Blocked 2, text says the check "blocks nothing". Preview "Cloud blind": Blocked 2 for something "not counted", not blocked.
Expected: Blocked means stopped and cannot proceed; waiting-on-you and blind spots counted elsewhere; no item counted twice.
Screenshots: `a-01-first.png`, `c-ov-advisory.png`, `c-ov-cloud.png`

**3. Header strip counts disagree with the Work board on the same screen in preview states (C).**
Steps: Preview "Needs you": strip NEEDS YOU 4, desk 4, board chip "Needs you 2". Preview "Claude asks": strip 3, board 2. Preview "Several problems": strip BLOCKED 5, board "Blocked 1", Health badge 4, Needs you 3 vs board 2. Preview "Merged with open gates": strip Blocked 2, board Blocked 1.
Expected: one number per label per screen, or the extra rows also appear on the board.
Screenshots: `c-ov-several.png`, `c-ov-needs.png`

**4. Decisions page says "0 pending" while a row says pending (A).**
Steps: Real now, open Decisions.
Saw: heading "0 pending"; table row "Spec review and prototype approval: pending: on your desk".
Expected: "1 pending".
Screenshot: `a-p-Decisions.png`

**5. Counts in navigation badges, page headings and filter chips are three different numbers for "jobs" and "evidence" (A, C).**
Steps: Jobs badge 17; heading "29 in the ledger"; "9 accepted / 17 not accepted / 3 redone"; filter chips All 12, Not accepted 12, Accepted 0, Redone 0. Pressing "Accepted 0" shows "No job matches", while the heading says 9 accepted. Only the latest 12 of 29 are viewable, so 17 jobs, including all 9 accepted, cannot be opened. Evidence badge 4 (failed count) vs heading 38. Badge meaning is never explained.
Expected: chips count the same thing as the headline, all rows reachable, badge says what it counts.
Screenshots: `a-p-Jobs.png`, `d-jobs-accepted.png`

**6. Green "Passed" on gates the page says cannot be trusted (A, C).**
Steps: Evidence page. 38 records show "Passed" pills, yet the filter says "Not current 38" and the item detail says backfilled "from prose; not re-verified", and 22 records have "No evidence to open".
Expected: an "unproven" style for attested, not re-verified or label-only records; reserve green for gates that are verified and openable.
Screenshots: `a-p-Evidence.png`, `l-1920-evidence.png`

**7. Failed-source preview states still show live-looking numbers from the failed source (C).**
Steps: Preview "Source unreadable": strip still says "3 waiting on GitHub", "81 PRs merged since 6 Dec", DOING NOW still lists GitHub CI "running" while the tile says GitHub could not be read (the Proof panel does show "unknown"). Preview "Hub down" and "Usage limited"/"Several problems": header chip still reads "Hub lanes 84% / 96%" (or an invented 100% / 100%) while the hub does not answer; Health load bars unchanged; Jobs badge disappears but the Jobs heading still says 17.
Expected: every number from the failed source shows unknown or last known with its age.
Screenshots: `c-ov-source.png`, `c-ov-hub.png`, `c-ov-several.png`

**8. "Gate failed" preview does not tell the owner what failed or what to do (C).**
Steps: Preview "Gate failed".
Saw: strip BLOCKED 2 but the text names only Blackbox; the failing item (Charts engine hardening) appears only as a board row; nothing on the desk; Proof says "Failed gates with a reason: 0 of 4" while the state is "one failing gate with a recorded reason"; Evidence badge stays 4.
Expected: failing item named in the strip, a desk card with a next action ("Ask Claude to look into it"), counts that include the sample.
Screenshot: `c-gate-ov2.png`

**9. "Queued." is displayed before anything is queued (A, B).**
Steps: Overview, "Get steps", or header "Ask Claude", look at the grey notice before pressing any button. Also press "Queue it" with an empty box.
Saw: "Queued. The dispatcher (not built, spec W8) decides when it runs; it holds requests..." already shown, even when the button is disabled or the text is empty (only the placeholder changes to "Write something first." with a red outline, easy to miss). The Get steps dialog also opens with "Ask Claude: handed to a Claude session" before it is sent, and the Usage limited preview still says "Queued" with 100% load.
Expected: the notice appears only after submit, and says "will wait because the dispatcher is not built".
Screenshots: `a-05-getsteps.png`, `b-06-empty-submit.png`

**10. Disconnected state: a dead end with no next step (B, C).**
Steps: Preview "Disconnected", press header "Ask Claude", type text.
Saw: dialog opens and accepts text, "Queue it" is disabled with no reason given, notice still says "Queued."; header Ask Claude is not switched off although the banner says "actions are switched off". The strip says "Recovery: no recovery exists" and nobody is named.
Expected: the dialog says why it cannot send, the button is switched off at the header, and the page names who restarts the local server and how.
Screenshot: `c-disc-ask.png`

**11. Internal codes everywhere in the primary copy (A).**
Steps: read the Overview. "W1, W2", "W6", "spec S1", "spec S3, W1", "spec W3", "goldfish", "gate", "conductor", "pre-push", "SDDL RID 500", "goroutine", "FAC-Q3", "TSK-22" inside the Get steps text. The help popover explains only a few words and none of the W/S codes.
Expected: plain words first, code in a tooltip.
Screenshots: `a-01-first.png`, `a-05-getsteps.png`, `a-06-help.png`

**12. In-progress rows read as if the work is checked (A, C).**
Steps: Work board, In progress group. Every row says "In progress, open: build steps verified, tests before push".
Saw: "open:" is easy to miss; the phrase reads as "build steps verified". Same text on all five rows (even those with no progress dots).
Expected: "Still open: build steps check, tests before push".
Screenshot: `a-p-Work.png`

**13. Rows are hard to tell apart (A).**
Steps: Overview or Work at 1440 and 1920. 13 "Merged" rows differ only by a truncated title ("ops audit log: accept the folder…") and the identical sentence "Merged, 2 of 4 gates unmet". Titles are truncated even at 1920 where there is room; no date, PR number or age in the row.
Expected: full or two-line titles, a date or PR number, group by what to do next.
Screenshots: `a-p-Work.png`, `l-1920-work.png`

**14. "Healthy" preview overclaims (C).**
Steps: Preview "Healthy". Banner: "every item handled and verified". Board still shows In progress 7; Proof panel shows PR check 12 min against a 5 min limit and Full CI 19 against 15 in red; Evidence says "16 gate records across 21 items" although 13 items are "Verified: all 4 gates passed".
Expected: a healthy state whose numbers agree with each other.
Screenshot: `c-ov-healthy.png`

**15. "What happens if the factory stops, and who restarts it?" is not answered (A).**
Steps: Health page. The watchdog line says it may restart "the housekeeping task and start the hub", then "Nothing needed one". In the Real state nothing says what the factory is, what "stopped" looks like, or what the owner does. Stopped states appear only as invented previews.
Expected: a short "If it stops" panel naming who restarts what and what the owner should do.
Screenshot: `a-p-Health-full.png`

### Minors

16. (B) "Reset prototype state" sits in every footer as bold text, one click, no confirmation, and wipes saved approvals and requests (observed: gone at once). Expected a confirm or smaller placement.
17. (A) Approval page is a very long scroll for a decision (about 3200 px). Verdicts such as "PASS WITH CHANGES (4 blockers, 16 majors...)" are listed with no statement that the blockers were fixed; "Reviewer: (model id left out)" reads like a gap; checks table says it ran on an earlier build. "Saved in this browser only" appears twice at the bottom.
18. (B) Back with a dialog open: URL moves to the previous page, the dialog stays open on top of a different page. Expected the dialog closes.
19. (B) Pasting about 1 MB into Ask Claude five times fills browser storage; the sixth is silently dropped (dialog closes as if saved, gone after reload). Approve would likely behave the same. Expected a visible "could not save" message and a length limit.
20. (B) Bad hashes: `#/nowhere` shows Overview and keeps the bad address; `#/work/zzz`, `#/jobs/xxx`, `#/decisions/R9` show the list with no "not found" note. Only `#/approve/zzz` says so.
21. (A) Work page right pane is an empty box ("Select an item on the left") at 1440 and 1920; first item could be preselected.
22. (A) At 1440x900 the Overview has a page scroll (113 px) plus a second scroll inside the Work board (724 of 550 px), cutting the In progress group. At 1920 the Your desk card has about 400 px of blank space under it.
23. (A) Same thing named differently: "Needs you / Your desk / Blocked / stuck items"; "Complete the autonomous software factory" vs "Approve the factory spec and prototype" vs "Factory board"; "gates / checks / evidence"; "pre-push / tests before push"; "work item / thread / session / job".
24. (C) "(sample)" appears on real numbers in non-real states (for example "Verified: 0 of 13 (sample)" in Hub down), so the owner cannot tell real from invented. Where real and sample mix, mark only the invented part.
25. (C) First run: "no work items" but Doing now still shows CI running, "81 PRs merged since 6 Dec", Jobs 17 and "Checked 4 min before capture".
26. (A) Work filter "Blocked 1" shows the item under a group titled "Needs you 1".
27. (A) Header chip "Hub lanes 84% / 96%" shows two unlabeled numbers (5 hours and 7 days only in the tooltip).
28. (A) Raw internal text leaks: Decisions shows "Note: nachi 2026-12-07 18:22 UTC answered READ-ONLY, HUB-AND-PC, L3, MINIMAL, RESERVE-10"; answer file paths; item URLs use internal ids (`#/work/ci-fix-ops-acl-1796600000`).
29. (A) Strip "which import sources first?. Only you..." has a stray ". " after the question mark in preview states.
30. (A) Times are relative to capture ("19 h before capture", "Checked 4 min before capture"), not to now, so the owner cannot judge how stale the picture is. The date is only in the banner.
31. (A) Body text is 13 px, secondary 12 px (contrast is fine, 5.8:1 or better); small hit areas: "Open Health" and "Open Evidence" are 19 px tall, chips 26 px.
32. (C) Conductor preview: Jobs show "Accepted" while the Work item column still says "not linked", although acceptance needs the link.
33. (A) The "1" under DOING NOW has no noun ("1 running" what?).
34. (B) Typed text in an open dialog or Request changes box is lost on reload (acceptable for a prototype, worth a note).
35. (A) Evidence page is one 38-row table (2500 px) with no grouping by item; evidence links are repository paths (.md files), not something a non-technical person can read in place.

## What worked well

- Honest top-level framing: "A frozen copy", "nothing is sent or run", "Saved in this browser only" on every page.
- "Verified 0 of 13" and "no trend yet" instead of invented comfort.
- Approve flow: one press records once (double click safe), the approval survives reload, shows in Activity, Decisions and the board, and the approval page names the exact hash, commit, time and documents.
- Sample states carry a clear banner with a "Back to real data" link; the preview state lives in the address so reload keeps it.
- Keyboard: skip link, visible 2 px focus, dialogs open with focus in the field, Escape closes and returns focus, no focus trap, Tab order follows reading order.
- No horizontal overflow at 1920, 1440, 1024, 390; phone layout is a clean single column and opens item detail in view.
- Contrast is good everywhere I measured; no decorative gradients, emoji or stock card grids. Failure reason panel ("Why it failed: not recorded") is blunt and useful.
- Item detail answers "why is this marked so" and "what happens next" in one panel.

## Screenshot index for blockers and majors

No blockers. Majors:

| # | File |
|---|---|
| 1 | `a-01-first.png` |
| 2 | `a-01-first.png`, `c-ov-advisory.png`, `c-ov-cloud.png` |
| 3 | `c-ov-several.png`, `c-ov-needs.png` |
| 4 | `a-p-Decisions.png` |
| 5 | `a-p-Jobs.png`, `d-jobs-accepted.png` |
| 6 | `a-p-Evidence.png`, `l-1920-evidence.png` |
| 7 | `c-ov-source.png`, `c-ov-hub.png`, `c-ov-several.png` |
| 8 | `c-gate-ov2.png` |
| 9 | `a-05-getsteps.png`, `b-06-empty-submit.png` |
| 10 | `c-disc-ask.png` |
| 11 | `a-01-first.png`, `a-05-getsteps.png`, `a-06-help.png` |
| 12 | `a-p-Work.png` |
| 13 | `a-p-Work.png`, `l-1920-work.png` |
| 14 | `c-ov-healthy.png` |
| 15 | `a-p-Health-full.png` |

All screenshots are in `C:\Users\Abhinav\AppData\Local\Temp\claude\s\660158681616\scratchpad\gf1\`.

## Not covered

Preview states were stepped on the Overview (all 18) and on Work, Decisions, Jobs, Evidence, Health, Efficiency and Activity (text compared against Real now). Visual inspection of the states was done for Healthy, Needs you, Gate failed, Several problems, First run, Disconnected, Hub down and Source unreadable. Loading and Recovery were checked by text only. The open links to repository .md files were checked for target existence only, not for how a browser displays them.
