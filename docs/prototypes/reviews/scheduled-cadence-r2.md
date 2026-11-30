Cost: 86317 tokens, 1.5 min

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

How I looked: the browser pane would not run the file (static snapshot), so I drove it in Chromium via Playwright. Rendered text only, no source. I clicked all 4 "Example day" chips, the "Show/Hide" bar, and every "?" in each state. No light/dark switch exists on screen. Screenshots: desktop (1), mobile (1), plus a dark-scheme try that I did not inspect.

## Tasks
1. No: There is no chart anywhere on this screen. The only related words are "once an hour" (beside "Server facts" and "Log and config file paths") and "read this part less often" inside a "?" answer. Nothing says that a gap on a chart means one of these causes, or that a gap is or is not a fault. I could only guess the link.
2. Yes: Under "Held back: Web workers" the "?" says "The last reading of this part had not finished, so this round skipped it. Nothing else was affected. Nothing for you to do." That answers what happened, what was affected, and whether I must act. It is hidden behind a "?" for each row. The answer differs per row, and for the failing rows it says "if it keeps failing, the note repeats here", which is a watch-and-wait step, not an action. I could not tell what the "still reading" chip adds.
3. Yes: The "Normal gaps, by design" bar, once I click "Show", lists "Server facts once an hour", "Log and config file paths once an hour", "SQL Server error log once a minute". It is closed by default, and the "3 parts" chip does not say which parts. Also, "once a minute" for the error log is not "now and then". On the "Calm day" state it is the only visible hint.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Landing (Busy server, preselected) | P: "Timeline notes" plus "PROTOTYPE · wording only"; I could not tell what it is a timeline of, or for which server | P: three "Held back" rows and one "The recorder started again" | N: rows name parts such as "Web workers" but not where they live | N: no order given; times 10:52, 10:40, 10:40, 08:12 run newest first with no label | P: only after opening each "?" does it say "Nothing for you to do"; the amber bar suggests warning | P: "?" buttons are the only action, and the answer says nothing to do |
| Calm day | P | Y: one "i" note, "The recorder started again" | N: none | N | P: "?" says "stopped cleanly" | N: no action, and the page does not say that is fine |
| Busy server + Show | P | P: the cadence box says "Nothing is wrong and there is nothing to do" | N | N | P | N |
| A reading keeps failing | P | P: "Held back: ASP.NET / .NET Framework programs", chips "recorder memory", "retrying later" | P: names the part, but not the cause or the server | P: "failed three times in a row", "tries again by itself" | N: the failures are described as ongoing | P: "if it keeps failing, the note repeats here"; no way to check, and no one to tell |
| Odd note from the recorder | P | N: "The recorder held a reading back" twice, with no part named; the footer says "2 scheduled notes were not understood and are left out" | N: no part is named | N | N: the screen says "not shown" yet shows them | P: "Nothing for you to do" only after opening "?" |
| Normal gaps box (Show) | P | Y | N | N | Y: "Nothing is wrong" | N |

## Scan test
Takeaway in one sentence: A list of four notes about a recorder holding back readings, with amber bars and short grey labels, and four buttons at the top to switch examples.
Scan or read: scan, until I tried to learn why; the reasons are all behind "?".
Visual or wall of text: Mostly visual and short on first sight, with one dashed bar, amber and blue note cards, and small chips. Once the cadence panel is open it becomes a text block. The heaviest block is the "On purpose: these parts are looked at on a schedule..." paragraph. The "?" answers repeat the sentence "Nothing for you to do." on almost every row.
Rough words on first screen: about 75 at 1440x900.

## Findings
1. [major] [disconnected] No chart or timeline on screen, and the task wording (a gap on a chart) has no counterpart.
   Expected: a gap on a line and a note beside it that explains it.
   What I saw / thought: I got a list of notes and a dashed box. Nothing ties "once an hour" or "read this part less often" to a gap in a line.
   Why it lost me: I cannot answer "is that a fault?" from this screen.
2. [major] [wrong-signal] Odd note state: footer "2 scheduled notes were not understood and are left out" versus the "?" answer "...so it is not shown".
   Expected: the notes are either shown or hidden.
   What I saw / thought: two rows titled "The recorder held a reading back" are visibly shown.
   Why it lost me: the text contradicts what is on screen, so I do not trust either. "Scheduled notes" is also a new term, since the rows say "held back".
3. [major] [no-next-step] The "Odd note" state and the rows titled "The recorder held a reading back" name no part and give no cause.
   Expected: which part, and why.
   What I saw / thought: only "Nothing for you to do" after clicking "?".
   Why it lost me: I cannot tell whether it matters, or which part is affected.
4. [major] [hidden-state] The "Normal gaps, by design" bar is collapsed, and the part names and rates are behind "Show ▾". "3 parts" does not name them.
   Expected: the answer to "which parts are only looked at now and then" visible, or at least named.
   What I saw / thought: the answer to my question is hidden, and it disappears in the "Odd note" state altogether.
   Why it lost me: I nearly missed it. After I clicked "Show", the label changed to "Hide ▴" with no other signal.
5. [major] [hidden-state] Rows in "Busy server": an amber "Held back" row gives no verdict until the "?" is opened.
   Expected: a status word such as "No action needed" on the row.
   What I saw / thought: amber bar plus pause icon reads as a warning. The "?" button is a tiny circle.
   Why it lost me: a careful person would suspect a fault before opening anything.
6. [minor] [jargon] "Held back: Web workers", "Watched program activity", "Watched programs: processor and memory", "ASP.NET", ".NET Framework programs".
   Expected: plain names.
   What I saw / thought: I cannot tell what a "web worker" or a "watched program" is. This is outside knowledge.
   Why it lost me: the part names are the whole row.
7. [minor] [jargon] Chips "still reading", "recorder busy", "recorder memory", "retrying later".
   Expected: a reason in plain words.
   What I saw / thought: "recorder memory" is ambiguous (the recorder's own memory?). "recorder busy" versus "still reading" overlap.
   Why it lost me: the chips look like statuses but carry no action and are not clickable.
8. [minor] [too-much-text] The "?" answers repeat the same sentences: "Nothing for you to do." on almost every note, "The core readings were never slowed", "The recorder was using more of this PC's processor than its limit..." (30 words), and the identical wording on two rows.
   Expected: shorter text.
   What I saw / thought: the repetition could be one icon or a green "no action needed" mark.
   Why it lost me: I had to open every "?" separately; two rows (10:40) have identical answers.
9. [minor] [jargon] "core readings (CPU, memory, disk, network)", "SQL Server error log", "Log and config file paths", "Server facts".
   Expected: plain wording.
   What I saw / thought: "CPU" and "SQL" are outside knowledge. "Server facts" is vague, and "once a minute" for the error log contradicts the idea of "now and then".
   Why it lost me: it sits in the answer to Task 3.
10. [minor] [other] "Calm day" and the "The recorder started again" row.
    Expected: if it started again, something stopped.
    What I saw / thought: "The earlier run had stopped cleanly" is the only reassurance, and it appears only behind "?".
    Why it lost me: "started again" alone reads like a crash or restart.
11. [minor] [hidden-state] Clicking a different "Example day" chip: the open "?" panels and the cadence panel reset or change with no cue. In "Odd note" the cadence bar disappears altogether.
    Expected: a visible explanation of why the bar is gone.
    What I saw / thought: the bar vanished with no explanation.
    Why it lost me: it removes the one place that answers Task 3.
12. [minor] [wrong-signal] Heading "Timeline notes" plus the green "PROTOTYPE · wording only" tag and the footer "Sample notes in the recorder's real formats. No live server data yet."
    Expected: which server, which timeline.
    What I saw / thought: no server name, no date, no hint what "recorder" is.
    Why it lost me: I do not know where I am, or what the notes belong to.
13. [minor] [other] Mobile 390px: the "?" and time wrap onto a second line for some rows, but there is no horizontal scroll. The first chip reads as selected only through colour. Times lack a date or AM/PM, and the order of the rows is not labelled.
    Expected: clear order and day.
    What I saw / thought: I could not tell whether "10:52" is today.
    Why it lost me: no day shown.

## Balance
right for the first screen (short, scannable); too sparse for the answers a person needs on the surface (verdict per row, part names in the schedule box, a link to chart gaps). The three worst places: the "?" paragraphs, the "On purpose: ..." paragraph in the "Normal gaps" box, and the footer "Sample notes in the recorder's real formats...".

## Words I could not explain
Recorder: header, rows, footer.
Held back: every row title.
Web workers: "Held back: Web workers".
Watched program activity / Watched programs: row titles.
ASP.NET, .NET Framework programs: row titles in "A reading keeps failing".
still reading, recorder busy, recorder memory, retrying later: chips.
Server facts, Log and config file paths: cadence box.
SQL Server error log: cadence box.
core readings (CPU, memory, disk, network): "?" answers.
scheduled notes: footer in "Odd note".
by design: bar title.
PROTOTYPE · wording only: header tag.

## Outside knowledge used
That "held back" meant a skipped or delayed measurement rather than a fault.
That "CPU", "SQL Server", "ASP.NET" and "memory" are server things.
That a "chart gap" is where the recorder skipped a reading. The screen has no chart, so the link to Task 1 came entirely from my own knowledge.
That the "?" circle opens an explanation.
