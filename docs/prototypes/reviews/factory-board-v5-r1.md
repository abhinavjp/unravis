# Factory control centre prototype: independent usability review v5-r1

Build under review: the standalone page `docs/prototypes/factory-board/factory-board-prototype.html`, footer says "Build 0d9c79d49703". Reviewed cold, from what a person sees and can do. I read no other repository file. Driven with headless Playwright at 1440x900, 1920x1080, 1024x768 and 390x844; a fresh browser context for each run. Screenshots are in `C:\Users\Abhinav\AppData\Local\Temp\claude\s\660158681616\scratchpad\gf3\` (names below are relative to that folder).

## Verdict: PASS WITH CHANGES

- Blockers: 0. Majors: 7. Minors: 14.
- Complexity rating: **3 of 5** (1 = effortless, 5 = overwhelming). The Home screen alone feels about 2.5. The overall product feels 3 because the Details pages are dense and the first screen is wrapped in prototype chrome.
- The simplification worked on Home. One banner, one inbox, four columns and three numbers is a real improvement. The page does not yet earn "simple" in three places: what is wrapped around Home, what is behind Details, and a few places where the simple surface says something the deeper pages contradict.

### Top three sources of complexity

1. Chrome above the content. A three-line "Frozen copy..." paragraph (times in three formats) and a "Prototype only: preview a state" bar sit above the real content. Opened, the bar is 3 rows of 17 chips plus 2 buttons. At 390 wide the first card starts around y=370.
2. Repetition and vocabulary on Home. The same "you must act" message appears four times: the header pill "Needs you", the banner "Needs you", the column heading "Needs you 2" and the banner sentence "Start with...". The same set of items is called Delivered, marked merged, proven, verified and checked. Two of five columns are noise (Planning holds a dead item "Factory board: Folded into another item", and Checking is "Nothing here").
3. Details pages. The approval page is 3,386 px tall (SHA-256, commit hash, absolute Windows path, 12 automatic-check rows). Evidence is 39 near-identical rows ("attested", "observed", "label only: prepush:81d9eba. Nothing to open"). Health "Show more" and Activity use internal vocabulary (conductor, dispatcher, L0 to L5, wave 1, goldfish-review, fidelity-gate, ".forge").

## Pass A: Newbie (fresh context, 1440x900)

### 1. What the page tells me in 15 seconds
"This is a control screen for some automated software factory. It wants me to approve a spec and a prototype (about ten minutes) and do a live test (about twenty minutes). It says nothing is stuck. What the factory is doing right now, I cannot tell: six things are listed as 'Building' but nothing says anyone is working on them."

Things competing for attention: about 12 (frozen-copy paragraph, prototype toggle, brand plus "prototype" tag plus status pill, Ask Claude, Details, banner, inbox card 1, inbox card 2, four board columns with about 13 rows, three number cards, footer). Ignored without effort: the frozen-copy paragraph, the prototype bar, the footer, Details, most of the Building rows. Interactive elements on Home: 39.

### 2. Complexity: 3 of 5. Top three: see above.

### 3. First thing I am asked to do
"Review and approve" (1 click) opens the approval page. I read to the "What approving records" panel, pressed Approve (2nd click), saw an inline question "Approve revision 0d9c79d4 for everyone?", and pressed "Yes, approve" (3rd click). Result: it saved, and Activity shows one row. See findings 4 and 6 for what went wrong around it. Esc did not close the inline question (minor, F17).

### 4. Find tasks

| Task | Found | Clicks | Did the label tell me? |
|---|---|---|---|
| Exact version being approved and its review evidence | Yes. Revision, hash, commit, file path, plus a "This build: not reviewed yet by an independent reader" paragraph and the older verdicts. | 1 (Review and approve) | Yes for "approve"; "Review and approve" did not say that the exact version lives there, but it is the obvious place. |
| Why delivered items are not proven, and what happens next | Why: yes, in a dialog. What happens next: only partly. The dialog's "Open Evidence" button leads to 39 rows. The real answer ("nobody does it by itself; every move is manual") is in Health > Show more > "Today (real)". | Why: 1. Next: 3 (Details, Health, Show more) | "Why?" told me exactly what I got. "Show them" lists the 13 items inline. Nothing on Home says who acts next. |
| Where an earlier decision is recorded | Yes, round R1, the five answers, who and when. | 2 (Details, Decisions) | Yes. But Decisions says "1 waiting" while Home says "Needs you 2". The page explains why in a sentence. |
| Which helper job belongs to which work | Not answerable. Every job (29 of 29) is "not linked"; the page says so honestly. | 2 (Details, Jobs) | "Jobs" alone would not tell a first-timer these are helper AI workers; the subtitle does. The answer is "none are linked yet". |
| What happens if the factory stops, who restarts it | Yes, a clear "Who restarts what" table: watchdog restarts two parts, everything else "Nobody" or "You". | 3 (Details, Health, Show more: "how the factory recovers...") | The Show more label names "how the factory recovers", good. The menu item "Health" alone would not make me look there. |
| Getting faster or cheaper | Yes, honestly: "no trend yet", cost "unknown". | 1 (click the SPEED card) | Yes. The card name is SPEED and the page is "Efficiency"; mild name mismatch. |

### 5. Missing things a newbie needs
- Any sign the factory is alive: last thing done, last heartbeat, "idle" or "working". "Running now" is buried in Health > Show more.
- After approving, Home does not offer "Tell the factory to begin wave 1". That button exists only on the approval page (F4).
- A two-line plain summary of what the spec says. The owner is asked to approve four documents (596 lines) with nothing in the page that summarises them.
- Who or what is working on each "Building" item, and any expected time.
- Your own Claude usage or quota (honestly reported as unreadable on Health, but not visible on Home where "Usage limited" would matter).

## Findings

Severity key: blocker = cannot do the job or is misleading in a way that causes a wrong decision; major = a person is likely to be misled or stopped; minor = friction or polish.

### Majors

**F1. Major. Persona: Newbie, Operator. The Real-now state line says "nothing is stuck" while the same screen and its Details pages say otherwise.**
Steps: open the page; read the banner; click "Show them" in Delivered; open Details > Health.
Saw: banner "Start with 'Approve the factory spec and prototype'; nothing is stuck." Delivered "Show them" lists items tagged "A check failed" (4 of them, none retried; Health: "4 items marked merged have a failed check"). Health also lists Cloud threads and your Claude quota as Blind. In the Cloud blind preview the same page says "Cannot tell" and "Stuck shows unknown, because stuck cloud work would go unseen", so by its own rule the real data should say "Cannot tell". Six Building items have nothing running and no mover, so by the page's own definition ("cannot go on by itself") they are stalled.
Expected: the real state to follow the same rule as the previews, or a visible reason why not.
Screenshots: `a_first_1440.png`, `a_showthem.png`, `c_Cloud_blind.png`.

**F2. Major. Persona: Newbie. "Building 6" implies activity that is not happening.**
Steps: read the Building column, then Details > Health > Show more > "Running now".
Saw: six rows under "Building" with hollow circles and no status except the one waiting for you. Health says "Hub: nothing running", "Automatic mover not built: nothing plans or moves work by itself". The Work page calls the same rows "In progress", with "Still open: build steps verified, tests before push".
Expected: a column name that says what is true ("Open, nobody working on it") or a visible idle marker.
Screenshot: `a_first_1440.png`.

**F3. Major. Persona: Operator. Activity says an approval and a review passed that other pages say have not happened.**
Steps: Details > Activity.
Saw: "Complete the autonomous software factory: gate, owner-approved: pass" and "gate, goldfish-review: pass" (8 Dec 04:11 UTC). The Work page for the same item shows "Prototype: your approval ... Not recorded". The approval page says "not reviewed yet by an independent reader" and "goldfish-review stays open". The approval page does explain the earlier build f92dcafb, but Activity does not name which build passed.
Expected: Activity names the old build or marks the rows as superseded.
Screenshots: `a_p_activity.png`, `a_p_work.png`.

**F4. Major. Persona: Newbie, Clumsy. After I approve, the approval page contradicts itself and Home drops the next step.**
Steps: Review and approve, Approve, Yes, approve. Look at the page; go Home.
Saw: (a) the green "Approved ... Tell the factory to begin wave 1" banner lands above the fold of the scrolled page, so the first thing visible after confirming is a greyed "Approved" button with no explanation. (b) After scrolling up, the red banner still says "You approved the earlier build ... so it needs your approval again". (c) Home no longer shows a card for starting wave 1; the Needs you list shrinks to the live test and the banner says "Start with Blackbox wizard pop-up", although the approval page said "You tell the factory to begin wave 1 yourself". That action is only on the approval page.
Expected: success message in view, stale banner removed, and a "Begin wave 1" card on Home.
Screenshots: `a_after_approve.png`, `b_approved_page.png`, `a_home_after_approve.png`.

**F5. Major. Persona: Operator. Health pages say "nothing unreadable" or "reachable" in states where that cannot be true.**
Steps: Preview Healthy, First run, Loading, Disconnected; open Details > Health in each.
Saw: Healthy and First run: "Nothing is stopped and nothing is unreadable." directly above four Blind rows (mover, cloud threads, your quota, head commit). Loading ("Nothing is known yet"): Sources all show "Read ... reachable". Disconnected ("the local server does not answer"): Sources show "Local hub Read: reachable" and "Work item files Read". Also in Real now the 7-day hub load is 96%, above the 90% rule Health itself quotes, and no note says so (the "Usage limited" preview does show a note).
Expected: Sources and Problems agree with the state line.
Screenshots: `c_Healthy_Health.png`, `c_Loading_Health.png`, `c_Disconnected_Health.png`.

**F6. Major. Persona: Newbie. The approval page asks a non-reader to approve a 600-line spec with no plain summary, and is 3,386 px of hash, path and test tables.**
Steps: Review and approve; scroll.
Saw: "about ten minutes" next to a decision that covers four documents (275, 130, 91 and 100 lines) and no summary of what they say. The page shows a 64-character hash, a commit id, a relative and an absolute Windows path, an 12-row automatic-checks table, three screenshots, and "10 reports on earlier builds". The thing that matters (what approving allows) is in a side panel, with Approve sitting inside it. It also states this build is "not reviewed yet by an independent reader", so the owner is asked to approve something the page itself says is unreviewed.
Expected: the decision, in 3 lines, first; the hash and tables folded.
Screenshot: `a_p_approve_factory-complete.png`.

**F7. Major. Persona: Newbie. Evidence page is 39 near-identical rows in internal vocabulary.**
Steps: Details > Evidence.
Saw: "Recorded, unproven" 35 times; columns "Kind: attested / observed", "Commit", "Against the item's newest commit: no commit recorded", evidence cells "label only: prepush:81d9eba. Nothing to open". The Failures table says "not recorded" in all three reason columns for all four rows. The summary line at the top is clear; the table adds nothing a person can act on.
Expected: group by item, or show the four failures and the count only; hide commit and kind.
Screenshot: `a_p_evidence.png`.

### Minors

**F8. Minor. Operator. Disconnected is labelled "Stuck", and numbers are not marked stale.** Steps: preview Disconnected. Saw: "Stuck: The local server does not answer", plus a sample banner and a red Disconnected banner (three messages), while all numbers (12 min check, 0 of 13) are shown with no age on the cards. The page's own rule elsewhere is "Cannot tell". Screenshot: `c_Disconnected.png`.

**F9. Minor. Newbie. "Real now" is the name of the default preview, but the data is a frozen copy 12 h old.** The toolbar says "showing: Real now" under a banner saying "Frozen copy". Expected: "Real data (frozen copy)".

**F10. Minor. Newbie. "Needs you" is on Home four times and in more places elsewhere.** Header pill, banner, column heading, board tags; Work page filter and group; Decisions page: "Needs you on Home counts 2: 1 decision, 1 live test" (explained, so not wrong, but the explanation is needed). It is not wrong to repeat it, but on Home the banner and the first card say the same thing. Confusing only mildly; the banner could carry the count and the list could drop its heading.

**F11. Minor. Operator. Counts differ between Home and Work without a label.** Home: Planning 2, Building 6, Checking 0, Delivered 13. Work: Needs you 2, Marked merged 13, In progress 5, Absorbed 1. Blackbox wizard pop-up is in Building on Home and in Needs you on Work; "Factory board" is Planning on Home and Absorbed on Work. Sum is 21 in both, which is good.

**F12. Minor. Newbie, Operator. Same-thing-different-name.** Delivered / marked merged / merged / proven / verified / passed / checked; Verified card vs Health "not verified" vs Evidence "unproven". Menu "Approval", button "Review and approve", page title "Approve the factory spec and prototype", card "Needs you". SPEED card leads to "Efficiency".

**F13. Minor. Newbie. Text is small.** Body text is 13 px and status text ("Waits for your live test", "about ten minutes", the board's row status, card labels) is 12 px. Contrast passes in my look (no tool-measured ratio). At 1920 the content stops at about y=760 of 1080 and the text is not larger, so the extra width is unused and the board stays small. At 1440 the board sits in about 70% width without issue.

**F14. Minor. Clumsy. The Details menu stays open when focus tabs out of it.** Open with Enter, Tab past the links: the menu remains open and covers content while focus is on the prototype bar. Escape works and returns focus to the button; clicking outside closes it; choosing a link closes it and moves focus to the page heading (good). Arrow keys do nothing (acceptable for a link list). Accessibility: the open and closed state is announced (accessibility tree: disclosure triangle, expanded false/true).

**F15. Minor. Newbie. "Jobs" tells a first-timer nothing, and its main table is 12 rows of "not linked".** Details label does not say helper workers; page opens with three counts and then a table in which every Work item cell is "not linked". The honest note under it is good. Same for "Health" as the place to find "if it stops".

**F16. Minor. Newbie. Activity is dominated by internal events.** 40 of 156 rows such as "skipped, started at implement (light work item) (2 times)", "gate, packets-verified: pass", "Command to mark which sources the AI...: linked". The All / You / Factory filter helps; the owner's own actions are rare in it.

**F17. Minor. Clumsy. Inline approval confirm ignores Escape, and Back drops it silently.** Esc on "Approve revision 0d9c79d4 for everyone?" does nothing (the "Not yet" button works). Browser Back while it is open leaves the page and Forward returns with the confirm gone. Reload mid-approval returns to an un-approved page with no confirm (safe). "For everyone" is odd for one owner.

**F18. Minor. Newbie. Internal vocabulary appears outside Home.** conductor, dispatcher, mover, wave 1, goldfish-review, fidelity-gate, L0 to L5, `.forge/<item>/`, "n = 29 runs", "slowest 1 in 10". The "How to read this page" panel defines some, not these. Home is clean of them (good); the footer has ".forge/<item>/" and "Reset prototype state" on every page (three Reset buttons on the approval page).

**F19. Minor. Operator. Loading state leaves a blank grey bar where the numbers go, and an empty column region.** The state line is honest ("Nothing is known yet"). Screenshot: `c_Loading.png`.

**F20. Minor. Clumsy. "Simulate the answer file arriving" is a greyed chip with no explanation in most states**, and the prototype toolbar has two extra buttons and a sentence repeated from the footer.

**F21. Minor. Newbie, Operator. "Check failed" preview calls one failed check "Stuck", but the real data's four failed checks are not.** The page defines stuck as "stopped and cannot go on by itself"; the Delivered-items case differs (merged already), but nothing on Home says that. Related to F1.

### Checked and fine
- No horizontal overflow at 1920, 1440, 1024 or 390 on any page I opened; no console or page errors in any run.
- Bad hashes: `#/nope`, `#/work/zzz`, `#/approve/zzz`, `#/approve`, `?pv=bogus`, malformed percent-encoding and an HTML-looking id all give a plain message with a way back; the HTML was shown as text, not run; a 3,000-character query changed nothing.
- Ask Claude: empty save says "Write something first."; the field stops at 2,000 characters; a double click on Save created one request ("req-001"); resizing from 1920 to 390 to 1024 with the dialog open kept it usable. Double-clicking "Yes, approve" recorded one approval.
- Back closes the "Why?" dialog; Esc closes dialogs and returns focus to the button that opened them.

## Pass C: Operator, preview states (Home, Health, Jobs in each)

| State | State line, pill | Inbox, board, three numbers | Sample marked | Blind or failed shown as unknown | Notes |
|---|---|---|---|---|---|
| Real now | "Needs you", "nothing is stuck" | 2 / 2,6,0,13 / 0 of 13, 12 and 19 min, not measured | n/a | Verified 0 of 13 is honest. | See F1, F2 |
| Healthy | All clear | 0 cards / 20 delivered / 20 of 20 | yes, chips on each | n/a | Health contradiction (F5) |
| Needs you | Needs you | 4 cards | yes | n/a | fine |
| Check failed | Stuck, names the item | board row tagged "Stuck: a check failed" | yes | n/a | F21 |
| Usage limited | Needs you | unchanged | banner only | note on Health, not on Home | fine |
| Hub down | Stuck, "See why" | unchanged, SPEED still shown (a GitHub figure) | banner | Hub unknown with age on Jobs and Health | good |
| Source unreadable | Cannot tell | Speed "unknown" | banner | Yes. But Verified "0 of 13" stays as known although merges come from GitHub | minor |
| Watchdog silent | Cannot tell | unchanged | banner | Yes | good |
| Claude asks | Needs you, 3 | card added | yes | n/a | fine |
| Optional check red | Needs you | unchanged | banner | note on Health | fine |
| Cloud blind | Cannot tell | unchanged | banner | Yes | contradicts Real now (F1) |
| Several problems | Stuck | one worst-first line, "Others cannot be ruled out" | yes | Yes | good |
| First run | All clear | empty with guidance, 0 of 0 | yes | "no runs yet" | fine |
| Loading | Loading | blank | n/a | yes on Home | Health says Read (F5), F19 |
| Disconnected | Stuck | buttons off, stale | banner | not on cards | F8 |
| Recovery underway | Stuck | unchanged | banner | rows invented, marked | fine |
| Automatic mover on | Needs you | 13 delivered, 11 proven, 70% | yes | n/a | fine |

Nothing on Home says "passed", "verified", "done" or "queued" that the same screen contradicts, except "nothing is stuck" (F1). "Queued" appears after saving a request, with the honest note "Saved, not sent: nothing starts it yet".

## What worked well
- Home is genuinely lighter than described in the brief: one banner, one list for me, one board, three numbers, no strip, no badges.
- Honesty about the data is consistent and plain: "13 marked merged, none proven. Why?" with a clear dialog ("Nothing here says the work is bad. It says the factory cannot show that it is good."), "not measured yet", "unknown", "Blind", "not linked".
- Preview states are all marked "sample" on the figures that are invented, with a "Back to real data" control; sample and real are separable at a glance.
- Bad-address handling, Esc and Back handling for dialogs, the single-save behaviour and the Details menu's announced open/closed state are all good.
- The "Who restarts what" table answers a hard question in six rows.
- Layout holds at all four widths; one column on a phone is clean.
