Cost: about 90k tokens, about 15 min

```
GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: In "State: One queueing" the banner says "OrdersPool had up to 38 waiting." and "The oldest waited 6 s.", and the Requests waiting chart shows a green line climbing at the right. That tells me requests waited. The first screen ("Normal") says "Nothing waited in this range." so there the answer is No. I cannot tell "which website": the screen only gives "OrdersPool" (the "?" says a pool is a group of websites) and never names a website. "This morning" cannot be matched either: the chart only has "-24 h" and "Latest" at the ends, no clock times.
2. Partly: In "State: Rejected burst" the red banner says "ApiPool turned requests away." and "Its queue reached 1000." and the "Requests turned away (RejectedRequests)" chart shows a spike. "When": No. The chart has only "-24 h" and "Latest", no times, and hovering or clicking the chart shows nothing. "How many": No. The y-axis says 50/100 and the unit says "unit not confirmed"; the legend says "peak 1000" for the queue, not the turned-away count. I would have to guess about 100.
3. Partly: It measures requests that arrived at the server and are waiting for a website to pick them up ("Requests that reached the server and are waiting for a website to pick them up. Usually 0."). Look first at the coloured banner at the top of the card ("Nothing waited in this range." / "OrdersPool had up to 38 waiting."). That is a guess from layout; no text says "start here". The second group, "Waiting inside ASP.NET and held by limits", I could not describe except "three other numbers, all 0".

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Normal (first screen) "Charts: BG-SRV-UK-01" | P: a charts box for a server; no word says what the server or Blackbox is | Green banner "Nothing waited in this range." | No problem shown | N/A | Yes, green tick and "now 0" on every row; I guess "range" means 24 hours | None offered; chips for range and scale, "Close charts" |
| One queueing | P | Amber banner "OrdersPool had up to 38 waiting." | OrdersPool; the chart line only rises at the far right | Line rises to "Latest" and is still rising; no time given | No (amber warning), but how bad is unclear | None. No "what to do" for a queue of 38 |
| Rejected burst | P | Red banner "ApiPool turned requests away. Its queue reached 1000." | ApiPool; spike near the right of the charts, no time | Queue rose to 1000, then fell to 0 (inferred from line shape) | Looks over now ("now 0") but nothing says it is over | None |
| Age empty | P | Banner "OrdersPool had up to 9 waiting." "now 0, peak 9" | OrdersPool | Past event | Probably fine | None. "Age empty" is a prototype label; no word on screen explains why the age chart is empty |
| 30 pools | P | Banner for OrdersPool 31 waiting; only 5 of 30 pools listed | OrdersPool | N/A | Unknown for the 25 hidden pools | "Choose pools (5 of 30)" is a visible action |
| Long names | P | "api.example.com pool (blue)#2 had up to 22 waiting." | A pool with a long name | N/A | Unknown | None |
| Recycled | P | "OrdersPool had up to 60 waiting." with "OrdersPool no reading now, peak 60" and "OrdersPool#2" | OrdersPool, split into two rows | Sentence below the list: "OrdersPool restarted about 3 hours ago. Its readings go on as OrdersPool#2." | Unclear: first row says "no reading now" | None |
| Not readable | P | "Not read: waiting requests." "The recorder could not read these counters on this server." | The first card, no data at all | N/A | No | "Try again" and "Open Blackbox status" (prototype note only, no status screen) |
| No IIS | P | "No web server queues here." "This server has no IIS pools... Nothing to do." | None | N/A | Yes | Only "Close charts" |
| Loading | P | "Reading the recording..." | N/A | Waiting | Unknown, no progress or time | None |
| Error | P | "The recording could not be read." "Nothing is lost. Try again." | Unknown, no cause given | "Tried 3 times" counter appears after repeated tries | No | "Try again" |
| Second card / Command line | P | Card 2 sits below card 1, and a collapsed "Use it from the command line" opens three command rows with "Copy" | N/A | N/A | N/A | "Copy" gives "Copied" |
| Lane picker "Investigation timeline: lanes" | N: appears as a new box with no link to the chart I came from | Tick lanes, "Add chosen lanes" gives "One lane added to the timeline." | N/A | N/A | Yes | "Back to charts" goes back to whatever state came before |
| Closed ("BG-SRV-UK-01 / another server / Open charts") | P | Charts box gone; page shows only a server name, "another server" and "Open charts" | N/A | N/A | N/A | "Open charts" |

## Scan test
Takeaway in one sentence: A dark "Charts" box with time and scale pills and a "Waiting requests per pool" card with a green tick saying nothing waited.
Scan or read: scan on the first screen (banner and list of four pools with "now 0"); below the fold it turns into read.
Visual or wall of text: Mostly visual at the top: banner with icon and colour bar, line samples, charts. Not a wall. But every chart carries a title, a unit word, a sentence and a "Numbers" link, so the page repeats itself 7 times. The heaviest block of text is the first card header: "Requests that reached the server and are waiting for a website to pick them up. Usually 0." plus the chart caption lines like "0 means nothing was waiting. Queue limit: 1000 unless changed."
Rough words on first screen: about 120 visible at 1440x900 (about 237 in the whole Normal page, counting the yellow prototype bar)

## Findings
1. [major] [disconnected] "Waiting requests per pool" banner and rows, states "One queueing", "Rejected burst" (and all)
   Expected: the name of the website that was slow.
   What I saw / thought: only pool names (OrdersPool, ApiPool, Tenant11Pool). The "?" says a pool is a group of websites, but no screen says which websites are in a pool.
   Why it lost me: task 1 asks "which website"; I can only answer with a pool name and a guess.
2. [major] [no-next-step] Every chart x axis: "-24 h" and "Latest" only; the banner "ApiPool turned requests away." has no time
   Expected: a clock time or a date for the spike, or at least a time on hover.
   What I saw / thought: hovering and clicking on a chart line did nothing. The "Numbers" tables show Last/Average/Lowest/Highest but no time.
   Why it lost me: "when did it happen" cannot be answered; I only know it was "near the right side".
3. [major] [disconnected] "Requests turned away (RejectedRequests)" chart vs. banner "Its queue reached 1000." (state "Rejected burst")
   Expected: one number for how many were turned away.
   What I saw / thought: the chart peaks near 100 and says "unit not confirmed"; the queue says 1000. The two numbers do not match and no sentence adds them up.
   Why it lost me: task 2 "how many" is a guess.
4. [major] [wrong-signal] "Is a website queueing?" (square button next to the Scale pills), state "One queueing"
   Expected: an answer or a jump to the first card.
   What I saw / thought: pressing it silently removes DefaultAppPool and ReportsPool from the list and adds a line "Yes. OrdersPool had up to 38 waiting, ApiPool had up to 4 waiting. Showing these 2 pools." It looks like a question box, not a filter. Nothing shows it is switched on; it does not look different afterwards.
   Why it lost me: hidden state; I did not know how to undo it until I pressed it again. A question as a button label reads like a heading.
5. [major] [jargon] Card titles: "Requests waiting (CurrentQueueSize)", "Oldest waiting request (MaxQueueItemAge)", "Requests turned away (RejectedRequests)", "Requests arriving (ArrivalRate)"
   Expected: plain words only.
   What I saw / thought: the second words in brackets mean nothing to me; they sit in the same bold line as the real title.
   Why it lost me: the title is longer and harder to scan. "Requests arriving" and "Requests waiting" look alike.
6. [major] [jargon] Card "Waiting inside ASP.NET and held by limits" with "Held by bandwidth limits", "Newly held by bandwidth limits", "(Current Blocked Async I/O Requests)", "0 is normal in Integrated pipeline mode for ASP.NET."
   Expected: a hint on whether I need to care.
   What I saw / thought: three more kinds of "waiting" with different words. The caption sentences use ASP.NET, Integrated pipeline mode, Async I/O.
   Why it lost me: I cannot tell how this card relates to "Waiting requests per pool", directly above. The green "All three stayed at 0." helps most.
7. [major] [too-much-text] Under every chart: "Numbers" link, a unit word ("requests", "seconds, expected", "unit not confirmed"), a caption sentence, and "-24 h ... Latest" axis labels, repeated 7 times
   Expected: one shared time axis and a short label.
   What I saw / thought: 7 charts all with "-24 h" and "Latest"; 5 charts show a flat line at 0 with a full header in the "Normal" state.
   Why it lost me: the page is long and mostly says "0" again and again. Could be one row of 0s.
8. [minor] [wrong-signal] Pool rows in the legend ("ApiPool ... now 0", "OrdersPool ... now 38")
   Expected: clicking a pool highlights its line or opens it.
   What I saw / thought: they look like list items I can press, but pressing did nothing visible.
   Why it lost me: I could not tell if my click worked.
9. [minor] [jargon] "unit not confirmed" next to "Requests turned away" and "Requests arriving"
   Expected: a unit (per second, per minute).
   What I saw / thought: it reads as "the numbers may be wrong".
   Why it lost me: I do not know whether to trust the chart. Also "seconds, expected" beside "Oldest waiting request" is not clear: expected by whom?
10. [minor] [jargon] "Turned away with a 503 when the queue is full." (Requests turned away card) and, in the "?" help, "That refusal is written to a different log (HTTPERR). This chart does not read it."
    Expected: plain words and what the visitor sees.
    What I saw / thought: 503 and HTTPERR are unexplained. The HTTPERR sentence tells me this chart might miss some turned-away visitors, which makes me doubt task 2.
    Why it lost me: outside knowledge; and it hints at a gap in the data without saying how big.
11. [minor] [hidden-state] "Last hour / 6 hours / 24 hours" pills and "Normal / Log (x10 steps)"
    Expected: a visible change near where I clicked.
    What I saw / thought: the axis labels at the bottom of each chart change ("-60 min", "-6 h"), and one pool vanished from the list when I chose "Last hour" ("No line for 3 pools" instead of 2); the highlighted pill is the only other sign. Switching to Log adds "216 points at 0 are not drawn on the log scale. Switch to Normal to see them." under the chart, far below the pill.
    Why it lost me: "Log (x10 steps)" means nothing to me; the message that zeros disappear is at the bottom of the card.
12. [minor] [disconnected] "State: Recycled": "OrdersPool no reading now, peak 60", "OrdersPool#2 now 0" and a sentence below the list
    Expected: the explanation next to the odd row.
    What I saw / thought: two rows with nearly the same name; the "#2" meaning is in a sentence under the list: "OrdersPool restarted about 3 hours ago. Its readings go on as OrdersPool#2."
    Why it lost me: I first thought two different pools. The word "restarted" is fine, but the pairing is not obvious.
13. [minor] [no-next-step] "Open Blackbox status" in "Not readable"
    Expected: a status screen.
    What I saw / thought: only "Prototype: this opens the Blackbox status pop-up on the Recorder card." appeared. In the real app I would not know what it opens or what a "recorder" is. "Try again" goes to "Reading the recording..." and returns "Tried 2 times. Still not read.", with the count appended inside the red text, not near the button.
    Why it lost me: no way for me to fix it; "Check that the recorder account can read Perfmon counters" needs an expert (outside knowledge).
14. [minor] [hidden-state] "Choose pools (5 of 30)" and "Show all as thin lines" (state "30 pools")
    Expected: a visible result of my click.
    What I saw / thought: "Show all as thin lines" only turned bolder; I could not tell whether anything changed. In the chooser, "Busiest first. You can draw up to 6 at a time." sits next to a button called "Show all", so the limit seems to be contradicted. Unticking a pool just removed its row and a legend line; "Show busiest 5" closed the dialog with no message.
    Why it lost me: unclear if the 25 other pools are shown, summarized or lost.
15. [minor] [too-much-text] Card intro: "Requests that reached the server and are waiting for a website to pick them up. Usually 0." plus caption under the chart: "0 means nothing was waiting. Queue limit: 1000 unless changed." plus the "?" help with four sentences
    Expected: one place to explain it.
    What I saw / thought: the same idea ("0 = nothing waiting") appears three times in the same card. Could be the "?" alone.
    Why it lost me: reading the same thing again made me wonder whether the second one means something different.
16. [minor] [other] "Lane picker" ("Investigation timeline: lanes"): "Processor busy ?", "Web requests queued ?", "Requests turned away ?"; "Back to charts"
    Expected: a clear link to the charts I was on.
    What I saw / thought: a different box about a timeline, lanes and "Add chosen lanes" with no link to the chart I came from. After "Back to charts" the screen returned to the earlier state (I saw "The recording could not be read." come back). "One lane added to the timeline." appears below the buttons, which I could have missed.
    Why it lost me: I do not know what a lane or the timeline is. I never saw where the lane ended up.
17. [minor] [dead-end] "State: No IIS": "No web server queues here." / "Nothing to do."
    Expected: a way to see why or which server.
    What I saw / thought: only "Close charts". "IIS" is not explained in plain words. After closing, the page shows "BG-SRV-UK-01", "another server", "Open charts"; I did not know what "another server" does.
    Why it lost me: ends in a screen with no next step except close.
18. [minor] [outside-knowledge] Yellow top bar and "Decisions" button ("PROTOTYPE", "State: ...", "Decisions", "Light theme", "?")
    Expected: not to confuse the product with the review controls.
    What I saw / thought: "Decisions" opens "Decisions: 1 of 5" with choices A and B; the controls sit on the same screen as the product and are clickable like it. Several state names ("Age empty", "Recycled", "Page", "View") are labels for the reviewer and mean nothing to a customer.
    Why it lost me: I had to try each button to learn which are product and which are not. The Light theme switch toggles the label to "Dark theme" and works as expected; at 390 px width nothing overflows sideways.
19. [minor] [no-next-step] "Nothing waited in this range." (state "Normal")
    Expected: how long the range is, in this sentence.
    What I saw / thought: "range" is whichever pill is highlighted; at 24 hours it means a day, and I had to look back up at the pills.
    Why it lost me: small, but the reassurance (green tick) depends on the pill I was not looking at.
20. [minor] [too-much-text] "Use it from the command line" (collapsed section): "Command line" `unravis blackbox series --group http`, "AI tools (MCP)" `blackbox_get_series`, "Code mode" `unravis.blackbox_get_series`
    Expected: nothing a non-developer needs.
    What I saw / thought: three code lines and "The same lines as the cards, pool by pool. The three machine-wide lines come first." Collapsed by default, so fine, but "MCP" and "Code mode" are unexplained.
    Why it lost me: noise for a goldfish; the heading "Use it from the command line" sits in the middle of an answer to my questions.

## Balance
too wordy; the three worst places: (1) the seven chart headers, each with a raw counter name in brackets, a unit tag and a caption, (2) the "Waiting inside ASP.NET and held by limits" card with its explanations of three zero values, (3) the repeated "0 means nothing waiting / Usually 0" explanations in the first card. At the same time, the screen is too sparse where it matters: no times and no turned-away count (tasks 2).

## Words I could not explain
CurrentQueueSize, MaxQueueItemAge, RejectedRequests, ArrivalRate: chart titles in brackets
pool / OrdersPool / ApiPool / DefaultAppPool: banner, legend (only the "?" explains "pool")
IIS: "No IIS" state, "?" help
503: "Turned away with a 503 when the queue is full."
HTTPERR: "?" help for the card
ASP.NET, Integrated pipeline mode: "Waiting inside ASP.NET" card
Async I/O, Blocked, bandwidth limits: "Held by bandwidth limits" cards
Perfmon, "HTTP Service Request Queues", "recorder account": "Not readable" state
Log (x10 steps): Scale pill
unit not confirmed: chart tags
seconds, expected: "Oldest waiting request" tag
#2 (OrdersPool#2): "Recycled" state legend
Blackbox / Recorder / Unravis: header and "Open Blackbox status"
MCP, Code mode: "Use it from the command line"
lane, timeline: "Lane picker" state
peak: "now 0, peak 4" in the legend (guessed: highest in the range)

## Outside knowledge used
That a "pool" is something that holds websites (explained only inside the "?"), that 503 is a "server busy" error a visitor sees, that a rising line means a queue is growing, that a spike on the "turned away" chart means "visitors were refused", and that a "recorder" is a background tool that samples the server. I also assumed the first card is the main one because it is at the top.
```
