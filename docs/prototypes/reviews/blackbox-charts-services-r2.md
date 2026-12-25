Cost: about 110k tokens (reviewer's own estimate; replace with the completion note), 20 min

# Goldfish review, round 2: blackbox-charts-services-PROTOTYPE.html

Fresh reviewer, no earlier context. Real Chromium, 1440x900 and 390x844, dark and light, 8 screenshots. Story used: "IIS went down this morning. What happened to the services?" Every state of the state switcher was opened (text read from innerText). Clicked: each "?", every mark, cluster and service name, the legend, Windows events, zoom and Back, Last hour / 6 hours / 24 hours, Only changed services, Close charts, Esc, Tab. No console errors, no sideways scroll at 390.

## Story (six questions, default state "Stopped and back")

1. **What is this?** Yes. "Charts: BG-SRV-UK-01", card "Windows services", one bar per service.
2. **Where am I?** Yes. Unravis > Blackbox > the charts of one server. The close button and Close charts are clear.
3. **What happened?** Partly. I see "IIS web sites stopped at 13:02:15", then in small grey text "Running since 13:41:00". I had to work out myself that it was down 39 minutes, and from the bold line alone I first thought it was still down (see M1).
4. **Where is the problem?** Yes, at once. The changed service is the top row and the red "stopped" block is the only non-green thing on screen.
5. **In what order did it happen?** Yes, once I clicked the "2" mark: stopped, starting at 13:40:45, running at 13:41:00. Zoom works and "Back to the wider range" returns.
6. **What do I do next?** Yes. "Windows events near 13:02" is the right next step for a crash. In the gap state the next step is "Open Blackbox status".

Understood only from outside knowledge: W3SVC, WAS, Memurai, "app pools", what a service "stop code" is (the "?" covers the last one well).

## Text budget and scan

- First screen at 1440, without the prototype bar: about 112 words. Inside the 120 budget, with little room left.
- Scan test: it scans. The focal point is the banner, and the squint test shows one red block among green bars. The word "running" repeats in every bar (owner decision, lane look A); with 9 to 16 rows it is noisy but readable, so not a finding.
- ADHD scan: at most 3 attention items (amber chip, banner, red block). State uses words, fill and marks, never colour alone. Detail (changes table, command line, help) is collapsed.
- Balance: one banner breaks the budget (M2); the rest is short.

## Findings

### Blocker

None.

### Major

**M1. The headline does not say how long the service was down, or that it is fine now.** Where: banner in "Stopped and back" (also "16 services" and "Long names"). The bold line "IIS web sites stopped at 13:02:15." with a warning icon reads as "it is down". The answer ("Running since 13:41:00") is in the grey second line, and the outage length (39 min) is left for the reader to subtract. "Paused" already does this right ("was paused for 42 minutes. 09:10:15 to 09:52:15."). The same event is also worded two ways: "Running since 13:41:00" (6 hours) and "started again at 13:41:00" (Last hour, zoom).
Fix: use the Paused pattern, with no added words. Bold line "IIS web sites was stopped for 39 minutes."; second line "13:02:15 to 13:41:00, running again now. Stop code 1067: a crash. ?". Use "running again" / "started again" in every range.

**M2. The gap banner is three sentences and 27 words, and hard to parse.** Where: "Gap and unreadable", banner second line: "Their state then is not known, not stopped. 1 service could not be read at times; 1 service not at all. No stop in the readings that exist." That breaks the banner budget (one sentence, 20 words at most). The counts repeat what the rows already show: the two top rows carry "could not be read" chips.
Fix: keep one sentence, "State unknown in that gap, not stopped; no stop seen outside it." Drop the counts, since the row chips say it. Put the "unknown is not stopped" rule behind the card's "?" if more is needed.

### Minor

**m1. A 39-minute outage is called a "restart".** Where: the name details ("Restarted once in the last 6 hours"), the "2" cluster ("Restarted once", "starting → running, restart") and the teal restart mark at 13:41. To an investigator, "restarted" sounds like a quick bounce or an automatic recovery, not a crash followed by 39 minutes down. Fix: count it as a restart only when the stop is short; otherwise say "started again after 39 min". Or keep the word and put the length next to it: "Restarted once (down 39 min)".

**m2. "Stop code 1067: an error." says nothing.** Where: the banner in "Stopped and back"; also "Stop code 3: an error" and "Last stop code 1: an error". The "?" says the useful part: "ended unexpectedly, as in a crash". Fix: write "Stop code 1067: a crash." inline. It is shorter, it matches "Stop code 0: stopped on purpose, not a crash", and the "?" stays as it is.

**m3. The 24-hour axis shows 14:30 twice and no day.** Where: the 24 hours range, axis "14:30 20:30 02:30 08:30 14:30". "This morning" is easy to find, but it is not clear which 14:30 is today. Fix: put the day on the first tick and at midnight, as in "Yesterday 14:30 … 00:00 Today … 14:30".

**m4. The "left out" note uses Windows service ids, and there is no way to see those services.** Where: "16 services", "Left out because more than 16 matched: MSSQL$TENANT06, SQLAgent$TENANT06, UnravisKeeper." The rows use display names ("SQL Server instance TENANT05"). Fix: use the display names ("SQL Server instance TENANT06, …, Unravis Keeper") and the ids only in the tooltip, as the rows do. Add one line on how to see them (a "?" pointing to the command line, or "Only changed services").

**m5. "Added, not found on this server: OrdersWorker." is unclear.** Where: "Not installed", the note under the rows. It does not say who added it, or to what. Fix: "Watched, but not on this server: OrdersWorker."

**m6. "Could not be read" has no reason and no next step of its own.** Where: "Gap and unreadable", the chip "Could not be read at times" and the row "could not be read in this range" (SQL Server Agent for instance REPORTING). The only button, "Open Blackbox status", is about the gap. Fix: put a "?" on the chip with the likely causes (no permission to read this service, the service was removed) and a link to the same Blackbox status.

**m7. The "Many restarts" second line needs to be read twice.** Where: "13:41:00 to 13:55:30. 3 stops seen; 2 restarts were too quick to see a stop. Last stop code 1: an error." Fix: "5 restarts in 14 minutes, 13:41:00 to 13:55:30. Last stop code 1: a crash. ?" Move the "too quick to see a stop" detail into the "10" cluster details, where the list shows it anyway.

## Checked and fine

Esc closes details first, then the charts, and focus goes back to the mark. The Tab order follows the screen. Long names are cut in the middle with the full name and id in a tooltip. Only changed services shows "Showing 1 of 9 services" with "Show all services". The empty, not recorded, loading and error states each have one plain action. At 390 the details box stays on screen and Close charts stays visible. Light theme is readable.

## Triage

| Finding | Fixed / rejected | What changed or why not |
|---|---|---|
| M1 | fixed | A stop that is over reads like the pause, in every range and zoom: "IIS web sites was stopped for 39 minutes." / "13:02:15 to 13:41:00, running again now. Stop code 1067: a crash. ?". The amber warning icon stays (same as Paused: something happened, nothing is down); red stays for "is stopped now". |
| M2 | fixed | Gap banner second line is one sentence of 12 words: "State unknown in that gap, not stopped; no stop seen outside it." The counts are gone; the rows' "Could not be read" chips carry them. |
| m1 | fixed | A restart after a stop of 2 minutes or more says how long it was down: row details "Restarted once after 39 minutes down", the grouped mark "starting → running, back after 39 minutes down". Short bounces (Many restarts) keep "restart". The teal mark stays. |
| m2 | fixed | Banner words per code: 1067 "a crash", 1 "a failure", 3 "a missing file or folder", 0 unchanged; the "?" keeps the longer meaning. Only 1067 is called a crash, because codes 1 and 3 are not crashes. |
| m3 | fixed | When the range crosses midnight, the first tick and the first tick of the new day carry the day: "Yesterday 14:30 · 20:30 · Today 02:30 · 08:30 · 14:30" (3 ticks at 390, no overlap). |
| m4 | fixed in part | The left-out note uses the rows' plain names ("SQL Server instance TENANT06, …, Unravis Keeper"). Rejected the "how to see them" line: left-out services are never recorded (REQ-003, REQ-023), so no screen can show them. |
| m5 | fixed | "Added to the watch list, but not on this server: OrdersWorker." Kept "Added", the CLI's word (REQ-026), and said what it was added to. |
| m6 | fixed | The chip is part of the row button, which already opens the details with "Open Blackbox status"; those details now give the likely cause ("Often its account may not read this service, or the service was removed."). |
| m7 | fixed | "Memurai (Redis for Windows) restarted 5 times." / "13:41:00 to 13:55:30, 15 minutes. Last stop code 1: a failure. ?". The restarts too quick to see a stop stay in the grouped mark's list ("restarted between two readings"). |

Words on first screen (one in, one out): the M1 banner added 5 words (120 to 125). Taken out: the chip "1 service changed" became "1 changed", the legend item "changes close together" became "grouped" (its "?" text unchanged), and the prototype's own yellow bar went from "Example data, no real server." to "Example data only." (not part of the real screen). Final: 120 of 120.
