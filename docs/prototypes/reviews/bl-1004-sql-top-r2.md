Cost: about 95000 tokens, 16 min (reviewer's own estimate; replace with the completion note's figures)

# Goldfish review, round 2: bl-1004-sql-top-PROTOTYPE.html

Reviewer: new agent, no earlier context. I read only PIPELINE.md (steps 5 and 7), KNOWN-CONFUSIONS.md and UX-CHECKLIST.md before this. I did not read round 1, the design gate, research, specs or decisions.
Method: Chromium (playwright-core) at 1440x900 and 390x844. I read innerText for every state of the switcher and both "Why" and "Watched list" variants, all three time ranges, every deadlock mark, every row, every "?", Esc on the mark panel and the "See top statements" paths. I took 8 screenshots. No console errors in any state. I did not look at light theme (screenshot budget used up).

## Newbie story ("the app got slow at 14:00, was it the database?")

1. I open Charts for BG-SRV-UK-01. Last hour is 14:00 to 15:00, so my problem sits at the left edge. That's fine.
2. The amber banner says "About 7 deadlocks and 1 new plan". That is a clear first answer: something happened in SQL Server. One focal point, and it scans well.
3. The deadlock lane shows diamonds at 14:01 and 14:14, and a ring "about 2" at 14:10. Processor use looks calm (36 % average). Lock waits spike at the same times. So it was probably locking, not CPU. I could work this out in about 10 seconds. Good.
4. I click the 14:01 diamond. "A deadlock happened here… The recording does not say which sessions or statements were in it." That's honest. Its button is "See top statements for this hour". The panel opens inline and pushes both charts down, so the dotted line I was matching against moves away (m4).
5. Top statements: the banner says "New plan seen for Statement 7F00A1C". The green card just above it says "Slowest query plans (Query Store): No query changed plan". Which one is true? The last sentence of the banner explains it, but I had already stopped (M4).
6. The table is sorted by CPU. My question is about slowness and waiting (lock waits), so I want the statement that spent the most time waiting. "CPU time ▼" looks like a sort control. I can't change the sort, though, and Total time can't be sorted (M1).
7. I open 7F00A1C. The banner told me "Worth a look if it got slower after that". Nothing here shows whether it got slower: no before/after, no trend (M2). I get a "Copy code" button and a hex code. Nothing says where to use the code (M3). I end at a dead end, holding a hex string.
8. Other states mostly work. "Not recorded" leads to "Open What to record" or "Open status". "Error" offers Try again and Open status. "Totals low" says the totals are lower than the real ones. The 24 h and 7 d ranges count per bin, and the totals add up (13 and 17).

Text budget: 69 visible words on the first screen at 1440 (limit 120). No sentence over 20 words that I saw. Scan test: passes. The banner, then the lane, then the charts read top to bottom, and the text is not a wall. ADHD scan: one focal point (the amber banner with its teal button), and marks use shape (diamond, ring, dashed line) plus colour. Balance: good. Most explanation sits behind "?" or a row click. The one exception is the new-plan banner, which has four sentences.

## Findings

### Blocker
None.

### Major

**M1. Only CPU sorts the table, but slowness is about waiting.**
Where: the Top statements table header. "CPU time in this range ▼" looks like a sort control but is not a button, and no other header is one.
Why it matters: the screen's own story is "lock waits and deadlocks". A statement that waited on locks has a high Total time and a low CPU time (7F00A1D: 9.2 s CPU, 31.0 s total). Under a CPU sort it ranks low, and among 50 watched statements it can drop off the shown rows.
Fix: make CPU time and Total time sortable header buttons with aria-sort (no new text). Or, if the build can't sort, remove the ▼ so the header doesn't look clickable.

**M2. The advice asks for a check the screen can't do.**
Where: the new-plan banner ("Worth a look if it got slower after that") and the row detail ("a likely cause if this statement got slower after it").
Why it matters: nothing on the screen shows whether the statement got slower after 14:31. There's no per-plan average, no trend and no before/after. The reader is told to judge something with no way to judge it.
Fix: if the series holds per-plan totals, show two numbers in the row detail: "Average per run: 1.9 ms before 14:31, 2.3 ms after". If it doesn't, replace the advice with where to compare. For example: "Compare the two plans in Query Store (?)". Shorten the banner by the same amount (one in, one out).

**M3. "Copy code" is a dead end.**
Where: every expanded row (Statement code 0x…, Copy code, Plan code 0x…).
Why it matters: the code is the only handle to the real query, because the text is deliberately not shown. Nothing says what to do with it. A first-time investigator has a hex string and no next step. The checklist says every state has a way forward.
Fix: add a "?" next to Copy code: "This is SQL Server's query hash. Find the query with it in Query Store or sys.dm_exec_query_stats." Keep it one line, behind the "?", with no inline text.

**M4. A green "No query changed plan" sits right above an amber "New plan seen".**
Where: the last "What happened" card ("Slowest query plans (Query Store): No query changed plan") and the first block of the Top statements card. They are next to each other at 1440 after "See top statements".
Why it matters: "is everything fine?" gets two opposite answers in one glance. The explanation is the fourth sentence of the amber block, after most readers have stopped.
Fix: change the green card's status to "No slow query changed plan" (one word added) and delete "The Query Store card above looks only at the slowest plans." (one sentence out). That keeps one in, one out and removes the contradiction where you see it.

### Minor

**m1. The banner's primary button leads nowhere useful in quiet states.**
Where: banner with Deadlocks "None" plus Statements "Nothing heavy" ("No deadlock" + teal "See top statements"), and with both set to "Not recorded". Also "Nothing heavy" while deadlocks exist: the card says "Nothing to do here." under a banner that warns of 7 deadlocks.
Fix: when nothing needs attention, the banner reads "No deadlock, no heavy statement" with the ok icon and no primary button. When deadlocks exist, drop "Nothing to do here." from the empty statements card.

**m2. "about 2 more" on the lane: more than what?**
Where: the ring at 14:35 next to the 14:31:40 diamond. The meaning (3 counted, 1 already drawn exactly) shows only after a click.
Fix: label the ring "+2" (or "about +2"). The panel already explains it.

**m3. Binned counts drop "about", and the legend line is ungrammatical.**
Where: Last 24 hours and Last 7 days. The chips show "4" and "7" (both partly counted), and the legend says "Includes counted ones, number is about".
Fix: show "~4" and "~7" on approximate bins, with the legend "~ about: includes counted deadlocks".

**m4. Opening a mark pushes the charts away.**
Where: clicking any deadlock mark at 1440. The panel is inserted under the lane and moves both charts down by about 225 px.
Fix: show the panel as an overlay anchored to the mark (it already has a pointer), so the dotted line in the charts stays in place.

**m5. The new-plan sentence appears twice.**
Where: the banner ("Seen at 14:31. Often normal. Worth a look…") and the expanded row ("A new plan was seen at 14:31. Often normal; a likely cause…").
Fix: in the row keep only "New plan at 14:31", the plan codes and the "?".

**m6. At 390 the new-plan banner squeezes into a narrow column.**
Where: phone width. The text runs about 7 lines beside the "Show statement" button.
Fix: below about 520 px, put the button under the text, at full width.

**m7. Long ranges drop UTC from the range line.**
Where: Last 24 hours and Last 7 days ("24 Dec 15:00 to 25 Dec 15:00 your time (UTC+4)"). Last hour also shows UTC.
Fix: use one format: "… your time, … UTC".

**m8. "Name not visible" gives no cause or fix.**
Where: row "Procedure 1977058079, name not visible", which expands to "SQL Server did not give it to the recorder."
Fix: add a "?" with the likely cause (for example, the recorder's login can't see that database's definitions) and Open status.

**m9. "SQL Server too old" ends in "Nothing to do here."**
Where: Statements "Not recorded", Why "SQL too old".
Fix: name the minimum version ("Needs SQL Server 20xx or later"). Upgrading is the user's choice, but it is the way forward.

**m10. "Over 50" leaves the start of the hour empty with no hint.**
Where: Deadlocks "Over 50". The lane starts at 14:06 ("Showing the newest 50 of 73"), so 14:00 to 14:06 looks calm, but 23 deadlocks there are not drawn.
Fix: shade the undrawn part of the lane and label it "23 earlier, not drawn".

## Counts
Blocker 0, major 4, minor 10.

## Triage (step 8, author, 25 Dec 2026; the stop rule: no round 3)

Words on first screen: 118 (round 1: 119). One in, one out: the ring's "about 2 more" became "about +2"; the new-plan banner went from four sentences to three; the row detail lost its repeated new-plan sentence, the Copy code tooltip and "SQL Server did not give it to the recorder"; the too-old card lost "Nothing to do here."; the per-run average, the sort caveat and the three "?" texts sit behind a row click or a "?".

| # | Fixed / rejected | What changed, or why not |
|---|---|---|
| M1 | fixed | CPU time and Total time are header buttons with aria-sort (phone: "Sort by" chips). They reorder the rows the server returned; the rank and sums stay the server's, the # column shows only under the CPU order, and under Total time one line says the list still holds the statements that used the most CPU (a wait-heavy statement outside the 20 by CPU is still not shown; open below). |
| M2 | fixed | Chose both honest options: the answer holds range sums and runs per statement, not timings per plan, so an opened row shows "Average per run in this range" (total and CPU time), and the banner now says "Often normal. Query Store can show whether it got slower." No before/after is drawn. |
| M3 | fixed | A "?" beside Copy code: "This is SQL Server's query hash. Find the query with it in Query Store or sys.dm_exec_query_stats. The plan codes are its query plan hash there." The tooltip went. |
| M4 | fixed | As proposed: the Query Store card reads "No slow query changed plan" and the banner's "The Query Store card above looks only at the slowest plans." went. This changes one status line of the approved sqlchecks card; flagged for the owner at approval. |
| m1 | fixed | Deadlocks None plus Nothing heavy: "No deadlock, no heavy statement", ok icon, no primary button. With deadlocks, the empty card drops "Nothing to do here.". Both Not recorded keeps the button, because the card it opens holds "Open What to record" or "Open status". |
| m2 | fixed | The ring reads "about +2" ("about" kept: the count is approximate). |
| m3 | fixed | Approximate bins read "≈4", legend "≈ About: includes counted deadlocks". "≈", not "~", because the run 1 self-check found "~2" reads like "-2". |
| m4 | rejected | An overlay anchored to the mark covers the same dotted lines and marks it is read against; the run 1 self-check moved the note out of the way for that reason. In the flow the lines stay visible, only lower. |
| m5 | fixed | The row keeps "New plan seen at 14:31", the "?" and the two plan codes. |
| m6 | fixed | At phone width a status box puts its button under the text, full width. |
| m7 | fixed | One format for every range: "24 Dec 15:00 to 25 Dec 15:00 your time, 24 Dec 11:00 to 25 Dec 11:00 UTC". |
| m8 | fixed | "Procedure id 1977058079, name not visible" has a "?": SQL Server gives the name only to a login with rights in that database, the recorder's read-only login has none there, whoever runs the database can look the id up (`docs/blackbox/BL-1004-object-name-design.md`, grant record). No Open status: it would not change the name. |
| m9 | fixed | "This SQL Server is too old for this view. It needs SQL Server 2016 or later." (bb:qhash uses DATEDIFF_BIG, `internal/bbsql/extras_qhash.go`, SQL Server 2016 and later); "Nothing to do here." went. |
| m10 | fixed | Over 50: the lane before the oldest drawn deadlock is hatched, and the key adds "23 older, not drawn" next to "Showing the newest 50 of 73 deadlocks" (inside the lane the words would collide with the first bar). |

Open after this round (no round 3, PIPELINE stop rule): whether the server should also return the statements with the most total time (M1, a spec and server change, not a prototype one); the Query Store card wording change (M4); m4 stays as is.
