# Factory board prototype, independent usability review v5 round 2

Reviewer: first-time reviewer, judged only what is seen and can be done. Only the one HTML file was opened. Headless Chromium via Playwright, fresh context per persona, 1440x900 (main), 1920x1080, 1024x768, 390x844, light and dark.

Screenshots are in `C:\Users\Abhinav\AppData\Local\Temp\claude\s\660158681616\scratchpad\gf4\` (named per finding below).

## Verdict: PASS WITH CHANGES

No blocker. Six majors, all about honesty of labels or about the board not being the whole story. The top fix is major 1: cards in Planning and Building say "3 of 7 required checks passed" and draw green, while the item page says those same checks are "Recorded, unproven". This is a product whose main message is "delivered is not proven", so it must not contradict itself on the card.

Complexity of the first screen: **3 out of 5** (moderate). Banner, To do row, four lanes, three stat tiles, header chip and a state strip are each simple, but there are six zones and the board does not start until y=495 of 900.

Counts: blockers 0, majors 6, minors 16.

## Does it feel like a kanban board within 5 seconds?

Yes, mostly, at 1440 wide and above. A Trello, Jira or Linear user recognises it at once.

What makes it feel like one:
- Four equal-width lanes side by side, each with a coloured top edge (blue, amber, purple, green), a capitalised lane name, a count pill and a one-line subtitle.
- White cards with a rounded border and a small shadow on tinted lane backgrounds. Cards lift slightly on hover.
- A dashed "Nothing here" empty lane (Checking), which is the standard empty-column look.
- A left-edge colour on cards that need you (amber) and on delivered cards (green or grey), like a card label.
- Status pills and an owner chip on cards, like assignee and label chips.

What still does not feel like one:
- You cannot do the defining gesture. Dragging a card does nothing and nothing says so at that moment (major 5).
- Cards have no id or key, no avatar, no priority or label. A Jira user looks for a ticket key and finds only a title.
- The segmented bar on each card has no legend (see "bar" answers below).
- At 1440x900 only the top 400 px of the board is on the first screen. The banner and the To do cards take the top 60%, so a first glance reads as "a notice and two tasks", then "a board".
- Lane heights are stretched to the tallest lane, so Planning and Checking are tall beige slabs with one card or none. Reads as columns of a table, not a working board. On the phone it is worse.
- Flow reads Planning, Building, (empty), Delivered. Checking is empty in the real data, so the middle of the board is dead; Delivered is a long list sorted by recency, not by importance.
- Lane headers are not sticky and there is no "add card" or WIP number, which is fine for this product but is part of why it reads as a status board rather than a working one.

Compared with boards I know: closer to Linear's board view in calm and density than to Trello, and its card has more text per card than either. The status pill under the title is closer to a Jira "status lozenge" than to a Trello label.

## Passes

### A) Newbie who knows kanban

1. Feels like kanban: see above.
2. Reading three cards from the card alone:
   - "Build the Blackbox wizard pop-up" (Building): what it is, where it stands ("Waits for your live test", bar 3 of 7), who acts (You chip), how long (29 h in this stage). All four answered. Good card.
   - "Make the quick check run by hand only" (Building): what it is, yes. Where it stands: only an empty grey bar. Who acts: the chip says "Factory by hand", which is jargon and does not say who must do something now. How long: "21 h in this stage", with a "PR 289" tag that is unexplained. Three of four are weak (major 3).
   - "Add a command to mark readable sources" (Delivered): what it is, yes. Where it stands: "Not proven" pill. Who acts: nothing says. How long: "last change 1 h ago", which is a different measure from the Building cards' "in this stage". Noise: two different time phrasings on one board.
3. Bar segments: no legend. Hover (title) says "3 of 7 required checks passed" on in-flight cards and "0 of 4 required checks proven" on delivered. I could infer that segments are checks in order, green is good, red is a failure, grey-dark is "weak" and pale is "not yet". Bar length differs per card (4, 7, 11 segments) with no explanation. Left-edge colour: amber means needs you, green or grey on delivered; I could only infer. Owner chips: "You" is amber and clear; "Factory by hand" is neutral and unclear.
4. Drag: the card is a plain link; pressing and moving lifts the shadow a little, then nothing. No grab cursor, no message. The only explanation is "Cards move when their checks pass, not by dragging." in 12 px under the board, at y=1260 on a 900-high screen, so it is invisible when you try (major 5). Screenshot `a4-dragging.png`.
5. Clicking a card: it goes to a whole other page titled "Work, 21 on the board" with a list of every item on the left and the clicked one on the right. The detail is rich but the vocabulary changes (lane "Delivered" becomes "Marked merged, not verified"; lane "Building" becomes "In progress" or "Needs you"). Getting back: the browser Back button works; the "Factory control centre" title also works; there is no visible "Back to board" and Escape does nothing (major 6). Screenshot `a4-detail.png`.
6. What needs me: very clear. Amber banner "Needs you" plus two To do cards plus amber cards in lanes with a flag icon. What is stuck: the banner says "Nothing is stuck, but four delivered items have a failed check". On the board only one failed card is visible without clicking "Show all 13" (major 4).
7. Complexity: 3 of 5.

### B) Clumsy user

- Tab order is DOM order: header, strips, banner link, To do buttons, "See as a list", then lane by lane (Planning cards and its "Show 1 folded", Building cards, Delivered cards, "Why?", "Show all 13"), stat tiles, Reset. Logical.
- Focus ring on cards, lane controls, summaries and buttons: 2 to 3 px dark-blue, clearly visible in light and in dark (`b2-dark-focus.png`). Good.
- Issue: when tabbing down the page the sticky header covers the top of the focused card (`b1-tab20.png`). Minor 9.
- Enter on a focused card opens its page. Focus lands on the page heading. Escape does nothing on that page (fine, but no way out other than Back).
- Escape closes: Details menu, Preview menu, "Why?" dialog, Ask Claude dialog. Clicking outside closes the Preview menu. All good.
- Double click on a card: opens the page once; Back returns to the board with no error. Double click on "Show all 13" or "Show 1 folded": opens then closes (native toggle), harmless.
- Back/Forward/Reload: hash routes work; reload on the item page stays on it. Returning to the board always scrolls to top, losing the place in a long lane (minor 8).
- Show all and Show folded are not remembered after reload. Fine.
- Resize 1440 to 390 and back: board switches between four columns and sideways-scroll lanes; no stuck layout. At 1024 the board scrolls sideways with only two lanes visible and no visible cue (minor 11).
- Long titles (injected for the test): clamped to three lines with an ellipsis, long unbroken strings wrap, no overflow at 390. Good (`b5-long-1440.png`).
- Console errors: none in any state, light or dark.

### C) Operator, every preview state

All seventeen states switch cleanly, with no script errors, and every one keeps four lanes. A persistent beige "Sample preview, not happening now" strip appears in every non-real state and says what is invented. That is the strongest honesty feature of the page.

| State | Reads as board? | Counts consistent? | Notes |
|---|---|---|---|
| Real data | Yes | 2 + 6 + 0 + 13 = 21 = "21 on the board"; banner "two things" = To do 2; "four failed" = 4 failed in Delivered | Planning count 2 includes a dead folded item (minor 1) |
| Healthy | Yes but mostly empty | Planning "1 SAMPLE" with an empty lane | Delivered cards say "Proven" with real titles and no per-card sample mark (major 2) |
| Needs you | Yes | To do 4, banner "Four things" | OK; sample cards tagged "sample" |
| Check failed | Yes | OK | Stuck card tagged sample; good |
| Usage limited | Same as real data | Same | Only the strip tells you; no in-board sign (minor 14) |
| Hub down, Source unreadable, Watchdog silent, Cloud blind, Recovery underway | Yes | Same board as real data | Only banner and chip change; Source unreadable changes the speed tile to "unknown" (good) |
| Claude asks | Yes | To do 3 | OK |
| Optional check red | Yes | Same | Nothing visible differs on the board |
| Several problems | Yes | To do 3 | Banner shows only the worst; fine |
| First run | Four empty beige slabs ~500 px tall | 0, 0, 0, 0 | Says "Tell the factory what to build" with no button (minor 12) |
| Loading | Yes, skeleton cards in each lane | n/a | Good, not ugly; Ask Claude disabled |
| Disconnected | Yes | OK | Three stacked messages say the same thing (minor 13); Approve on the target page is correctly disabled |
| Automatic mover on | Yes | "13 delivered, 11 proven" matches tile "11 of 13" | Lane footer still says "Not running. Nothing moves these by itself yet" and cards still say "Factory by hand" while Hands-off says 70% (minor 7); Delivered "Proven" cards unmarked (major 2) |

Sample marking: To do cards, lane counts (Planning and Building in Healthy and First run) and stat tiles carry a "sample" tag. Delivered cards do not, even though they show the real titles "Proven".

Loading and first-run: loading is good. First-run is not ugly but is four tall empty boxes; the Building lane still shows the "Not running" footer on an empty lane.

## Findings

### Major

**1. Green bar and "passed" on cards where the item page says "Recorded, unproven"** (Persona A, C)
- Steps: open the page. Hover the first green bar of "Build the Blackbox wizard pop-up" (title says "3 of 7 required checks passed"). Click the card. Read the CHECKS list.
- Saw: Discover, Spec and Plan are listed as "Recorded, unproven" with hollow dots; "Unproven because the record names no commit". Yet the card draws them as solid green and says "passed". On "Complete the autonomous software factory" the green segments are 1, 2 and 5, which are exactly the three "Recorded, unproven" checks; the real passes: none. Delivered cards draw the same "unproven" state as grey and say "0 of 4 proven", so the same fact has two colours and two wordings.
- Expected: unproven checks look the same everywhere (grey "weak"), and the tooltip says "proven", not "passed". Green only when a reader can open the evidence.
- Screenshots: `a6-folded.png`, `a4-detail.png`, `a5-detail-full.png`.

**2. Sample Delivered cards claim "Proven" with real item titles and no per-card sample mark** (Persona C)
- Steps: Preview a state, Healthy (or Automatic mover on).
- Saw: "Complete the autonomous software factory: Proven", "Restore the first-visit Connect step: Proven" and full green bars. Only the strip above ("every item ... is invented"), the stat tile tag and, in Healthy, the "20 delivered, all proven. sample" line carry the sample label. In Automatic mover on, the line "13 delivered, 11 proven." has no sample tag at all. A zoomed crop or a quick glance at the lane reads as real success on items that in real data are failing or waiting for approval.
- Expected: each invented "Proven" card carries a "sample" tag like the To do cards do, or the lane carries a visible sample watermark.
- Screenshots: `c1-light-01-healthy.png`, `c1-light-16-automatic-mover-on-preview-.png`.

**3. "Who must act" is unclear on five of seven Building cards** (Persona A)
- Steps: read "Make the quick check run by hand only", "Reload the old tab after an update", "Build the import pop-up", "Harden the charts engine", "Build the investigation timeline".
- Saw: the chip "Factory by hand" in grey. It does not say who does what next. The lane footer says "Not running. Nothing moves these by itself yet; you start each step." which implies the owner does, but the chip does not say "You". Two cards also have an empty grey bar and "PR 289" or "PR 636" with no explanation.
- Expected: either "You start this" or "Nobody is working on this", plus the next step in words. "PR 289" should read "Pull request 289" or be a link.
- Screenshot: `a1-light-full.png`.

**4. The failed items the banner talks about are hidden in the Delivered lane** (Persona A, C)
- Steps: read the banner ("four delivered items have a failed check"), then look at the board without clicking. Click "See the failed checks".
- Saw: Delivered is sorted by last change, so only one of the four failing cards (Restore the first-visit Connect step) is among the five shown. The other three ("Speed up the local runner", "Rebuild Blackbox status...", "Accept the Administrator folder...") are behind "Show all 13", mixed among "Not proven". "See the failed checks" opens the Evidence page with "All 39" selected, not "Failed 4".
- Expected: failed cards float to the top of the lane or get a red lane marker; the link opens the failed filter.
- Screenshots: `a1-light-full.png`, `a5-showall.png`, `c3-failedlink.png`.

**5. Drag is not explained where the user tries it** (Persona A)
- Steps: press on a card and drag to another lane.
- Saw: no grab cursor, no hint, no response; the only explanation is a 12 px line under the board that is below the fold at 1440x900 (y=1260) and under a long lane on a phone.
- Expected: a short note in the lane or board header ("Cards move when their checks pass; they cannot be dragged"), or a small toast on a drag attempt.
- Screenshot: `a4-dragging.png`.

**6. Card to detail breaks vocabulary and leaves no visible way back** (Persona A, B)
- Steps: click any card, read the page, try to return.
- Saw: a different page ("Work, 21 on the board") with a list grouped as "Needs you / Marked merged, not verified / In progress / Absorbed", not the lanes the card came from. Card phrase "Waits for your live test" becomes "Your live test, waiting for you". Titles differ across pages (Evidence: "Ops audit log: accept the folder..." vs card "Accept the Administrator folder in the ops log"). No "Back to board" control; Escape does nothing; going back loses the scroll position.
- Expected: a visible "Back to the board" link at the top and the same words on both pages; ideally a side panel that keeps the board in place.
- Screenshots: `a4-detail.png`, `a5-detail-full.png`.

### Minor

1. Planning shows "2" but one of them is a dashed, non-clickable "Draw the factory board / Folded into another item". In Healthy, Planning says "1 SAMPLE" with a lane that shows "Nothing here" and "Show 1 folded". Count and visible content disagree. (A, C)
2. "Show all 13" stays in the middle of the lane after opening, with no "show fewer"; Delivered then grows to ~1700 px while the other lanes are slabs of empty beige. (A, B) `a5-showall.png`.
3. Equal-height lanes leave large dead areas (Planning, Checking; the whole board when empty; very visible on the phone, `b4-phone-board.png`). (A)
4. Empty bar segments have 1.26:1 (light) and 1.12:1 (dark) contrast against the card, and segment meaning is only in a hover tooltip, so on touch it is unreadable. Pass versus fail also relies on green and red hue; the segments have no icon or shape difference. Card text itself passes (min 5.4:1 light, 6.3:1 dark). (A)
5. Text is small: ages, "last change", chips and lane subtitles are 12 px. Card titles are 14 px. Acceptable on desktop, small on phone. (A)
6. "29 h in this stage" and "last change 3 h ago" are counted from a capture that is ~14 h old; the only hint is a hover tooltip on the age and the page strip. On real use this makes "29 h" look like the truth. (A)
7. Automatic mover on preview: the Building footer still says "Not running. Nothing moves these by itself yet" and every card still says "Factory by hand". The footer also shows on empty lanes in Healthy and First run, where it means nothing. (C)
8. Returning from an item page always lands at the top of the board. (B)
9. When tabbing, the focused card scrolls under the sticky header and its top edge is clipped. (B) `b1-tab20.png`.
10. Touch targets under 44 px on the phone: "Show 1 folded" 28 px, "Why?" 36x24, "See as a list" 17 px high, the details summaries 28 px, "Reset prototype state" 24 px. (A)
11. At 1024 wide the board scrolls sideways with only two lanes visible and no cue; the "Scroll sideways" text appears only on the phone layout. On the phone the cue is that the next lane peeks in, which works, but the text cue is under a long lane. (B)
12. First-run says "Tell the factory what to build" with no button or link near it; the only control is "Ask Claude" in the header. (C)
13. Disconnected stacks three messages: the beige sample strip, a red "Disconnected" strip and a red "Stuck" hero, all saying the local server does not answer. "Review and approve" on the board looks active though the strip says buttons that act are switched off (it only navigates; Approve itself is disabled on the next page, which is correct). (C)
14. Usage limited, Optional check red and Cloud blind look the same as real data on the board; only the strip, or the banner, distinguishes them. (C)
15. At 1920 wide the To do cards stay 290 px and wrap their titles, and the board starts at y=515, below the fold of a 1080 screen. (A)
16. Header chip "Needs you" and the "Needs you" banner repeat each other; with "To do" this is the same message three times on the first screen. (A)

## What worked well

- Honesty: the "Sample preview, not happening now" strip names what is invented in every non-real state, and says what is real. "13 delivered, none proven. Why?" and its dialog are plain and fair ("Nothing here says the work is bad").
- Plain words, a plain banner, and a To do row that tells you the next action and a time estimate ("about ten minutes").
- Strong focus rings in both themes; Escape closes every popup; all states switch without errors; skeleton loading state; clamped long titles.
- Text contrast passes in both themes; dark mode is a real design, not an inversion (lane stripes, bar colours, and banners adapt).
- Phone layout is sensible: lanes scroll sideways with snapping and the next lane peeks in; stat tiles stack.
- Calm density: no more than about six pieces of information per card.
