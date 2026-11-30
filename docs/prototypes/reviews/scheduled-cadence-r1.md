Cost: 86763 tokens, 1.6 min

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium
(Method note: opened by Playwright Chromium at 1440x900 and 390x844. Visited all 4 scenario pills, the collapsed group in each, and every "?" button. No dark/light switch exists. Landing state = "Busy server" pill selected? No: I first saw the text with Busy-server content, which is the default.)

## Tasks
1. Partly: There is no graph on this screen at all, so I cannot match a "gap" to anything. The only answer is hidden: I must click the dashed bar "Read less often, by design / 3 parts ▾", find "Server facts - once an hour", then click its "?" to read "Gaps between readings of this part are normal. They are not a fault, and the recorder is not under pressure." I got there by guessing that "Server facts" means "the server's facts". Nothing on the first screen says gaps are normal.
2. Partly: "Held back: Web workers / still reading / ?" then "?" says "The last reading of this part had not finished, so this round skipped it. Nothing else was affected." What happened: answered after the "?". Which part: "Web workers", but I do not know if that is a part of the server or of the recorder. Do I have to do anything: not stated; "Nothing else was affected" only implies no. The word "held back" next to "Held back: Watched program activity / recorder busy" is worse: the "?" says "the recorder was using more of this PC's processor than its limit". "This PC" may not be the server. In the "Odd note" state, "The recorder held a reading back" names no part and its "?" says "nothing more is shown" (no part, no reason, no action).
3. Yes (only after expanding): "Server facts - once an hour", "Log and config file paths - once an hour", "SQL Server error log - once a minute". Not visible on the first screen. In the "A reading keeps failing" state the group says "2 parts" and "Log and config file paths" disappeared with no explanation.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen (Busy server, default) | P: "Timeline notes" and "PROTOTYPE · wording only" tell me it is a list of notes, but not for which server or day | P: three "Held back" rows and "The recorder started again" | P: row names a part, but "recorder busy" vs. which machine is unclear | N: only times (10:52, 10:40, 08:12), no order language | N: amber bars suggest trouble; no statement that it is fine or not | N: no button says what to do; only "?" |
| Calm day | P | P: just "The recorder started again" with 08:12 | Y (none) | N | P: nothing is amber, but no word says "fine" | N: nothing to do, not stated |
| Busy server | P | P | P | N | N | N |
| A reading keeps failing | P | P: "Held back: .NET Framework programs / retrying later" twice | P: names the part, not why it fails or what is failing | N: "failed three times in a row" is only in "?" | N: "retrying later" with no time | N |
| Odd note from the recorder | P | N: "The recorder held a reading back" twice | N: no part named | N | N: footer "2 by-design notes were not understood and are left out" implies hidden info | N |
| Group opened "Read less often, by design" | P | Y: lists parts and intervals | Y (none) | P | P | N |

## Scan test
Takeaway in one sentence: Several "held back" notes with a busy/recorder reason and one "started again" note, with a collapsed bar above I did not understand.
Scan or read: read (the amber rows scan, but their meaning needs the "?" text)
Visual or wall of text: Mostly short rows, not a wall. Heaviest block is the "?" text under rows ("The recorder was using more of this PC's processor than its limit, so it read this part less often. The core readings (CPU, memory, disk, network) were never slowed.", 31 words), repeated word for word under two rows.
Rough words on first screen: ~55

## Findings
1. [major] [disconnected] Page has no graph or server picker; scenario pills "Calm day / Busy server / A reading keeps failing / Odd note from the recorder" at top.
   Expected: the gap-in-a-graph situation from task 1 to be visible or linked.
   What I saw / thought: only a list of notes. Nothing tells me which graph, server or time range they belong to.
   Why it lost me: I cannot connect "once an hour" to a gap I am looking at.
2. [major] [hidden-state] Dashed bar "Read less often, by design  3 parts  ▾", top of every state.
   Expected: the answer to "which parts are looked at only now and then" in view.
   What I saw / thought: it looks like a header or filter. Click expands, and clicking again collapses; nothing on the bar says click me except the tiny ▾. Also the count chip "3 parts" does not say which.
   Why it lost me: the main reassurance (gaps are normal) is behind a collapsed bar plus a "?" per row.
3. [major] [wrong-signal] Amber-bar rows "Held back: ..." with ⏸ icon, in Busy server and failing states.
   Expected: the colour to separate fault from normal.
   What I saw / thought: warning colour reads as "problem". The "by design" rows are plain grey with no colour, but "still reading" and "recorder busy" chips look like statuses of the same kind.
   Why it lost me: I cannot tell if I must act; no row says "no action needed".
4. [major] [no-next-step] Every row, every state.
   Expected: one line saying whether I need to do anything.
   What I saw / thought: only "Nothing else was affected" or "never slowed" in a "?".
   Why it lost me: no explicit "nothing to do" and no button for the failing/"retrying later" case.
5. [major] [jargon] Chips "still reading", "recorder busy", "recorder memory", "retrying later".
   Expected: plain words for the cause.
   What I saw / thought: "recorder memory" is a cause fragment, not a sentence. "still reading" vs the "?" text ("had not finished... skipped") are not the same thing to me.
   Why it lost me: chips look like statuses but I must open "?" to decode each.
6. [major] [disconnected] "Held back: Web workers" etc. vs. group parts "Server facts", "SQL Server error log".
   Expected: same names for the same thing.
   What I saw / thought: "Held back" parts and "read less often by design" parts are different lists with no link; I do not know if "Held back" parts are also on a schedule.
   Why it lost me: I cannot tell "held back" from "by design" without reading both "?" texts.
7. [major] [other] "A reading keeps failing" state: group says "2 parts" and "Log and config file paths" is gone; "Odd note" state has no group at all.
   Expected: same list of by-design parts.
   What I saw / thought: parts vanish silently.
   Why it lost me: I thought something got turned off; nothing tells me.
8. [major] [disconnected] "Odd note" rows "The recorder held a reading back" with "?" saying "nothing more is shown".
   Expected: a part name or reason.
   What I saw / thought: a dead end: no part, no reason, no action.
   Why it lost me: I cannot answer which part or whether to worry.
9. [minor] [hidden-state] Clicking any "?" button.
   Expected: some sign that it toggled.
   What I saw / thought: text appears under the row; the "?" looks identical open or closed, and each must be opened one by one.
   Why it lost me: I could not tell the state without scrolling.
10. [minor] [too-much-text] The two identical 31-word "?" texts under "Held back: Watched program activity" and "Held back: Watched programs: processor and memory"; "Gaps between readings... not under pressure" repeated under all three group rows.
    Expected: one explanation per kind.
    What I saw / thought: same paragraph repeated; could be one note on the group or just "Normal" tag.
    Why it lost me: repeats text the layout already shows.
11. [minor] [jargon] Row "Held back: Watched programs: processor and memory" and "Held back: Watched program activity".
    Expected: clear difference.
    What I saw / thought: two near-identical names at the same time, a colon inside a colon.
    Why it lost me: I cannot tell if these are one problem or two.
12. [minor] [outside-knowledge] "?" text "The core readings (CPU, memory, disk, network)", "SQL Server error log", "ASP.NET", ".NET Framework programs", "Web workers".
    Expected: plain words.
    What I saw / thought: I only guessed these are server technology names.
    Why it lost me: not explained on screen.
13. [minor] [hidden-state] Row text "The recorder started again" with "?" saying "The earlier run had stopped cleanly."
    Expected: a visible indication that this is fine.
    What I saw / thought: the blue "i" row sits at the bottom and looks like a warning-adjacent item; the reassurance is in the "?" only.
    Why it lost me: cause and result are separated.
14. [minor] [other] Footer "2 by-design notes were not understood and are left out." (Odd note state) and "Notes use the recorder's real formats and part names. No live server data yet." (all states).
    Expected: a clear meaning.
    What I saw / thought: "by-design notes" is not explained, and "recorder's real formats" is builder language.
    Why it lost me: I cannot tell whether data is missing or whether this page is a demo.
15. [minor] [other] Times "10:52", "10:40", "08:12" at right of rows.
    Expected: a date/zone or "today".
    What I saw / thought: bare times with no date or time zone, ordering newest first without saying so.
    Why it lost me: I cannot match them to a graph gap.
16. [minor] [wrong-signal] Scenario pills "Calm day / Busy server / A reading keeps failing / Odd note from the recorder" at 390 wide.
    Expected: obvious that these are demo switches.
    What I saw / thought: they look like filters for the list; only the small "PROTOTYPE" label says otherwise.
    Why it lost me: pressing them changes the list without telling me it is a sample.

## Balance
right (the screen is short); but the real answers are hidden in "?" and a collapsed bar, so the visible text is too sparse for the three tasks and the hidden text is repetitive.

## Words I could not explain
recorder: all rows (whose recorder, on which machine)
parts / part: "3 parts", "this part", "Held back: ..." (part of the server? of the recorder?)
Held back: every amber row
Web workers: row 1 of Busy server
Watched program activity / Watched programs: processor and memory: Busy server rows 2-3
recorder memory: chip on "Held back: ASP.NET"
retrying later: chip on ".NET Framework programs"
core readings: "?" text
by-design notes: footer in Odd note state
Server facts, Log and config file paths: group rows
PROTOTYPE · wording only: header

## Outside knowledge used
That "Server facts once an hour" means the thing a graph of a server shows with hourly gaps; that CPU/memory/disk/network are the server's own normal vitals; that ASP.NET, .NET Framework and SQL Server are server software; that "recorder" is the collecting program and "this PC" means the recorded machine; that "held back/skipped" in a monitoring tool is not an error.
