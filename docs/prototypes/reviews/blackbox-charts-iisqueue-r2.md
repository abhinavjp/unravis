Cost: about 90k tokens, about 15 min

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: In "One queueing" the amber banner says "OrdersPool (orders.example.com, shop.example.com) had up to 38 waiting at 15:00. The oldest waited 6 s." and the help says "Waiting means a request reached the server and no website has picked it up yet", so yes, requests waited in a line. Which website: the banner names a pool holding two websites (orders.example.com, shop.example.com); nothing says which of the two was slow. The banner is also past tense ("had") while the row beside it says "now 38", so I could not tell whether it is still happening. Nothing on screen links this to "slow" or to "this morning" (15:00, no date).
2. Partly: In "Rejected burst" the banner says "ApiPool (...) turned requests away at 11:20. Up to 83 turned away. Queue reached 1000." So a time (11:20) and a number (83). But "up to 83" has no unit per second or minute and no total, "requests" is not "visitors", the word "error" never appears, and the "Requests turned away" chart has no time labels. I cannot say how many visitors in total, nor how long it lasted. Also no date next to 11:20.
3. Yes: Card title "Waiting requests per pool" plus "Requests waiting for a website. Usually 0." tells me it counts requests waiting for a website. First thing to look at: the banner at the top of the card (amber triangle or green tick), then the first chart "Requests waiting". The second card says "Do I need to care? Only if the first card shows waiting requests", which confirms the first card comes first. I had to open the "?" to learn what a "pool" is.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen, "Normal" (Charts: BG-SRV-UK-01) | P: a "Charts" box for a server named BG-SRV-UK-01, but no hint what "Blackbox" or the server is | Green tick "Nothing waited in 24 hours." | None | None shown; nothing ran | Yes, green banner and "now 0" on every pool | None visible (could be the three "Show chart" links, nothing says they matter) |
| "One queueing" | P: same box; amber banner is the only clue what changed | "OrdersPool ... had up to 38 waiting at 15:00." | OrdersPool, 15:00; the green line rising to the right edge | Line climbs from about 09:00 to now; ApiPool had a small bump at about 22:50 (from the Numbers table) | No; amber triangle | None visible. No "what to do", and not clear if it is still going ("now 38") |
| "Rejected burst" | P | "ApiPool ... turned requests away at 11:20. Up to 83 turned away. Queue reached 1000." | ApiPool, 11:20 to about 12:10; turned-away chart spike | Waiting rose to 1000, then requests were turned away, then back to 0 | No now: "now 0, peak 1000" so it ended | None visible |
| "Recycled" | P | "OrdersPool ... had up to 60 waiting at 11:50." plus "no reading now" on the same row | OrdersPool, 11:50; then a note far below the rows | OrdersPool restarted about 3 hours ago and continues as "OrdersPool#2" | Unclear: "no reading now" vs "now 0" on the #2 row | None visible |
| "30 pools" | P | Banner for OrdersPool 31 waiting; only 5 pools drawn | OrdersPool, Tenant11Pool, others | "Choose pools (5 of 30)" opens a list; max 6 | Unclear: 25 pools hidden, only a count says so | "Choose pools" / "Show all as thin lines" (button gave no visible text change) |
| "Not readable" | P | "Not read: waiting requests." | The recorder account cannot read counters | Try again leads to "Loading" then back here with "Tried 2 times. Still not read." | No, but the card below still says green "All three stayed at 0." | "Try again" / "Open Blackbox status" (shows a "Prototype: ..." note in the prototype) |
| "No IIS" | P | "No web server queues here." | None | None | Yes: "Nothing to do." | "Close charts" |
| "Loading" | P | "Reading the recording..." | None | Reading | Unknown, no timing or cancel | Only "Close charts" or the x |
| "Error" | P | "The recording could not be read. Nothing is lost. Try again." | The recording | After Try again: Loading, then the same error with "Tried 2 times." | No | "Try again" |
| "Lane picker" | N: "Investigation timeline: lanes" appears with no link to the Charts box I was in | A list with "Processor busy" and "Web requests queued" | n/a | n/a | n/a | "Add chosen lanes" / "Back to charts" |

## Scan test
Takeaway in one sentence: A server called BG-SRV-UK-01 with four named pools, all "now 0", a green tick saying nothing waited in 24 hours, and a lot of "Show chart" links.
Scan or read: scan for the banner, read for everything else
Visual or wall of text: Mostly visual on the first screen (tick, banner, coloured dash legend, one chart per row). The legend rows (pool name plus grey website names) and the three "Nothing waited, 0 the whole time" rows read as text. Below the fold it becomes charts with small text.
Rough words on first screen: about 140 (about 25 of them the yellow prototype bar)

## Findings
1. [major] [hidden-state] Banner in "One queueing": "OrdersPool (...) had up to 38 waiting at 15:00."
   Expected: To know if it is still happening.
   What I saw / thought: Past tense "had up to 38", but the row says "now 38" and the line is still rising at the right edge. I thought it was over, then thought it was not.
   Why it lost me: I cannot tell whether to act now or whether it is history.

2. [major] [no-next-step] Banner in "One queueing" and "Rejected burst" (amber triangle)
   Expected: A hint about what a problem like this means or what to look at next.
   What I saw / thought: Only a fact (38 waiting, 6 s). The only guidance is "Usually 0." in the subtitle. Nothing says whether 38 or 6 s is bad, or what to do.
   Why it lost me: I am told something happened, but there is no step I can take.

3. [major] [disconnected] Banner and rows: "OrdersPool (orders.example.com, shop.example.com)"
   Expected: The website that was slow.
   What I saw / thought: A pool covering two websites. I cannot tell which of them (or both) had customers waiting.
   Why it lost me: Task 1 asks for one website; I can only name a pool and two candidates.

4. [major] [disconnected] "Requests turned away" row and chart, "Rejected burst" state; banner "Up to 83 turned away"
   Expected: A number and a time for visitors who got an error.
   What I saw / thought: "Up to 83" with no unit; the chart has a 0/50/100 axis and no time labels (the only time labels, "15:05 03:00 15:00", sit under "Requests arriving", a separate chart). The word "error" is never used.
   Why it lost me: I cannot say how many or for how long; I can only say 11:20 and "83".

5. [major] [wrong-signal] Rows "Requests turned away", "Held by bandwidth limits", "New requests held by limits": "Nothing waited, 0 the whole time"
   Expected: "Nothing turned away" or similar for each.
   What I saw / thought: The same sentence "Nothing waited" is reused for things that are not waiting.
   Why it lost me: The sentence is wrong for "turned away" and makes me doubt the other rows.

6. [major] [jargon] Card title "Waiting inside ASP.NET and held by limits" and its helper "Do I need to care? Only if the first card shows waiting requests and this shows more than 0."
   Expected: What ASP.NET and "limits" mean for me.
   What I saw / thought: ASP.NET is an unexplained product name; "limits" is not explained; the rule is a double condition I had to read twice.
   Why it lost me: I cannot tell what this card is for, and "All three stayed at 0." does not say which three.

7. [major] [wrong-signal] "Not readable" state: green banner "All three stayed at 0." under the amber "Not read: waiting requests."
   Expected: Some warning that the numbers could be unreliable.
   What I saw / thought: One card says counters cannot be read; the next claims all stayed at 0 with a green tick.
   Why it lost me: I would trust a green tick that may not be real.

8. [minor] [too-much-text] "Not readable": two stacked warnings, "Not read: waiting requests. The recorder could not read these counters on this server." then "Not read: HTTP Service Request Queues. Check that the recorder account can read Perfmon counters."
   Expected: One message and one next step.
   What I saw / thought: Same fact twice. Second one uses "HTTP Service Request Queues" and "Perfmon", which I do not know, and "recorder account" which I cannot act on.
   Why it lost me: I cannot tell who should fix it or how. Could be one line plus a "?" for details.

9. [minor] [hidden-state] "Try again" in "Not readable"
   Expected: A visible change when I pressed it.
   What I saw / thought: It flashes "Reading the recording..." and returns to the same screen. Only a small appended "Tried 2 times. Still not read." tells me anything happened.
   Why it lost me: I would click repeatedly and not know if it did anything.

10. [major] [disconnected] Chart lines vs legend (pool rows with coloured dash samples)
   Expected: To know which line is which on the chart without matching colour and dash style.
   What I saw / thought: Lines have no labels. In "One queueing" two lines (OrdersPool green solid, ApiPool amber dashed) are matched only by colour or dash pattern against the legend above, which is scrolled away from the chart.
   Why it lost me: I had to scroll up to the legend to know which pool a line was.

11. [minor] [wrong-signal] Pool rows (e.g. "OrdersPool (...) now 38")
   Expected: Rows are only a legend.
   What I saw / thought: They are buttons: clicking one silently changes the others (the other lines fade), with no label like "Selected" and no hint they are clickable; clicking again undoes it.
   Why it lost me: Hidden state, and I could not tell why the burst line went dim.

12. [minor] [hidden-state] "Show only queueing pools: off"
   Expected: A button saying what it will do.
   What I saw / thought: It describes the current state, not the action. After clicking it said "...: on" and a line "Showing 2 queueing pools: OrdersPool (38), ApiPool (4). Show all pools" appeared.
   Why it lost me: I did not know it was a switch until I pressed it; two controls then do the opposite of each other.

13. [minor] [jargon] "Log (x10 steps)" next to "Scale Normal"
   Expected: A plain choice.
   What I saw / thought: "Log" is unexplained; when chosen, the text "1057 points at 0 are not drawn on the log scale. Switch to Normal to see them." appears.
   Why it lost me: I do not know why I would pick it, and the message talks about "points".

14. [minor] [jargon] Under "Numbers": "Counter name: CurrentQueueSize", "MaxQueueItemAge", "RejectedRequests", "ArrivalRate"; also in the "?" panel
   Expected: Plain column titles.
   What I saw / thought: Programmer names shown in a monospace line above each table; the table columns "Last Average Lowest Highest Highest at" are fine but have no dates.
   Why it lost me: Noise for a first-time investigator; "Highest at 11:35" with no date is vague.

15. [minor] [too-much-text] Legend rows: "ApiPool (api.example.com, auth.example.com, +1 more)", "OrdersPool (orders.example.com, shop.example.com)"
   Expected: Short names.
   What I saw / thought: Every row repeats websites in grey; in "Long names", "api.example.com pool (blue)#2 (api.example.com)" repeats the same name twice. The "+1 more" hides a site name.
   Why it lost me: The names crowd out the numbers; I could not see what "+1 more" is.

16. [minor] [jargon] "Recycled" state: "OrdersPool restarted about 3 hours ago. Its readings go on as OrdersPool#2." and row "OrdersPool ... no reading now, peak 60"
   Expected: The note next to the row it explains.
   What I saw / thought: The explanation sits below all four rows, away from OrdersPool. "#2" and "no reading now" are not explained.
   Why it lost me: I thought a pool was missing, and the banner still names the old OrdersPool.

17. [minor] [too-much-text] "Requests waiting" / "Oldest waiting request" row text: "Nothing waited, 0 the whole time" next to "Show chart", three times in each card
   Expected: One short result per row.
   What I saw / thought: Six rows with the same sentence in the first screen's two cards; "Show chart" appears six times. The row with chart in other states ("0 means nothing was waiting. Queue limit: 1000.") is also long.
   Why it lost me: Repetition; the green banner already says it. Could be one "all 0" line and one "Show all charts".

18. [minor] [jargon] "Oldest waiting request": "Has no value while nothing is waiting." and table cell "no reading"
   Expected: "0" or "none".
   What I saw / thought: Chart shows a line only at times when something waited; the table shows "no reading" in the Last column, which looks like a failure (same words as "Not read").
   Why it lost me: I could not tell "no data" from "nothing waited".

19. [major] [disconnected] Time axis: "15:05 03:00 15:00" under the "Requests arriving" chart only
   Expected: Times under every chart, or one shared axis.
   What I saw / thought: The charts I care about (Requests waiting, Oldest waiting request, Requests turned away) have no time labels; the only axis is under a different chart and the three labels do not read left to right.
   Why it lost me: I could not read "when" from a chart line.

20. [minor] [no-next-step] "30 pools": "Choose pools (5 of 30)" dialog "Busiest first. You can draw up to 6 at a time."
   Expected: To know why more checkboxes cannot be ticked.
   What I saw / thought: After ticking one pool (6 of 30) all other boxes became disabled with no message at that moment; the pool names ".NET v4.5", ".NET v4.5 Classic" are unexplained.
   Why it lost me: Disabled with no reason; "Show all as thin lines" shows no visible text change.

21. [minor] [jargon] Section at the bottom, "Use it from the command line": "unravis blackbox series --group http", "AI tools (MCP)", "blackbox_get_series", "Code mode"
   Expected: Skip or plain help.
   What I saw / thought: A collapsed section with names I do not know.
   Why it lost me: Not for me. It is collapsed, which is good, but the labels give no hint who it is for.

22. [minor] [disconnected] "Lane picker" state: "Investigation timeline: lanes ... Processor busy, Web requests queued ... Add chosen lanes"
   Expected: A name matching the chart card.
   What I saw / thought: "Web requests queued" is not the same words as "Waiting requests per pool"; "lane" and "investigation timeline" appear nowhere else on the Charts screen.
   Why it lost me: I could not tell whether this is the same thing.

23. [minor] [outside-knowledge] "Loading" state: "Reading the recording..."
   Expected: To know what "the recording" is.
   What I saw / thought: No idea what is recorded, by whom, and how long it takes; no cancel except the x or "Close charts".
   Why it lost me: Unknown duration, no hint.

24. [minor] [other] Prototype bar: "Decisions" dialog says "Decisions: 1 of 5" while the "?" note says "D-1 to D-4"; "390 px" shows a narrow frame inside a 1440 window and the yellow bar stays full width
   Expected: Consistent counts.
   What I saw / thought: Count mismatch, and the real narrow layout is only approximated.
   Why it lost me: Prototype-only; counted so the reviewer knows.

## Balance
too wordy; three worst places: (1) the second card "Waiting inside ASP.NET and held by limits" with its "Do I need to care?" line, (2) the stacked "Not read" messages in "Not readable", (3) the repeated "Nothing waited, 0 the whole time" rows and long pool names with websites in every legend row.

## Words I could not explain
pool: legend rows and card title (explained only in the "?" panel)
ASP.NET: card title "Waiting inside ASP.NET and held by limits"
held by bandwidth limits, New requests held by limits: rows in the second card
Log (x10 steps): scale chip
Queue limit: 1000: under "Requests waiting"
turned away: the term is never tied to "error" or "refused"
Counter name: CurrentQueueSize, MaxQueueItemAge, RejectedRequests, ArrivalRate: "Numbers" tables and "?" panel
Highest at: table column
no reading vs Not read: table cells and banner
OrdersPool#2: Recycled state
HTTP Service Request Queues, Perfmon, recorder account: "Not readable" state
BG-SRV-UK-01, Blackbox, "the recording", "recorder": header and states
.NET v4.5 Classic: pool chooser
lane, Investigation timeline: Lane picker
MCP, Code mode: command-line section

## Outside knowledge used
That a "pool" is a group of websites came only from the "?" help; without it the word means nothing. I assumed "turned away" means visitors saw an error. I assumed 15:00 and 11:20 are today's times on a 24-hour clock. I assumed "queue" is a line of waiting requests because the task said "in a line".
