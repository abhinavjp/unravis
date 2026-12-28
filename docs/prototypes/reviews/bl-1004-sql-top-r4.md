Cost: estimate, about 70k tokens, 15 min (fresh reviewer, round 4)

# BL-1004 Top statements and deadlock marks: goldfish review r4

Reviewer: new agent, no earlier reviews, design-gate files, research, specs or decisions read. Read only PIPELINE.md (step 5), KNOWN-CONFUSIONS.md, UX-CHECKLIST.md and the prototype.

How: Chromium (playwright-core), 1440x900 and 390x844, dark and light (light once). Clicked every Deadlocks state (Exact + counted, Counted only, None, Not recorded, Over 50), all three time ranges, the "?" by the deadlock key, Which statements?, Show deadlocks, Show on chart, a bar, Top statements then, Show the whole hour, Where to find them, arrow keys on the bars, the Top statements jump and one opened row. No console errors. No sideways scroll at 390. 8 screenshots.

Question I played: "The app got slow at 14:30. Were there deadlocks, when, how many, and what should I look at next?"

## Verdict in one line

The deadlock part now answers "were there, when, what next" at first sight on a desktop: one headline, a bar per minute on the same time axis as CPU and lock waits, a time-first list, and two clear next steps. It still stumbles on "how many" (every count says "about"), on the Over 50 state, and on a phone, where the bars are too thin to read or tap.

## Story as a first-time investigator (1440, Exact + counted, Last hour)

1. Headline "About 7 deadlocks and 1 new plan" with a warning triangle: I know at once there were deadlocks. Good focal point.
2. "Deadlocks per minute": 4 red bars, the tallest at 14:31, right above the CPU spike and the lock-wait spike. "When" is answered in under 5 seconds. Solid = "3 exact", hatched = "about 4 counted only". The "?" explains both in plain words.
3. "Show deadlocks" jumps to "Deadlocks in this hour": 4 rows, time first, newest first, each with "Show on chart". 14:31 row says "About 3 deadlocks, 1 at 14:31:40 (exact), about 2 counted only". 3 + 1 + 2 + 1 = 7, matches the headline.
4. Clicking the 14:31 bar shades 14:31 on every chart, narrows Top statements to 14:30 to 14:35, and offers "Top statements then". The note "The recording does not link them to a deadlock" stops me from over-reading the table. Good honesty.
5. "Which statements?" says the recording does not keep them and points to system_health in SSMS. That is a real next step.

What I understood only from outside knowledge: "system_health", "Extended Events", "xml_deadlock_report", "SSMS" (behind a button, acceptable for a DBA); what a "plan" is.

## Findings

### Blocker

None.

### Major

**M1. Every deadlock count says "about", so "how many?" has no firm answer.**
Where: headline "About 7 deadlocks", key "about 4 counted only", list "About 3 deadlocks", "About 2, counted only", tooltip, live text; worst in Counted only ("About 7 counted only") and Over 50 ("About 73").
Why: a counter rise is a whole number. "About" reads as "we do not really know", and nothing says how far off it can be. The "?" says "a rough count" without the reason. For the owner's complaint (not understandable) this is the word that still blurs the main answer.
Fix: state the number firmly and put the uncertainty on the time, not the count: headline "7 deadlocks (3 with exact time)"; key "3 exact time", "4 time within 15 s"; list row "3 deadlocks: 1 at 14:31:40, 2 between 14:31:30 and 14:31:45". If the count really can be wrong, say which way once behind the "?" ("can be 1 higher if the recorder restarted") and use "at least 7" instead of "about". One in, one out: this removes words.

**M2. Over 50 state: three different totals and the incident sits off the list.**
Where: Deadlocks = Over 50, Last hour.
What I saw: headline "About 73 deadlocks", key "50 exact (newest only)", "about 23 counted only", list shows 5 rows (14:56 down to 14:52) and "Show all 61 rows". 73 deadlocks, 61 rows, 50 exact: I cannot tell what "newest only" means (were older exact times dropped? turned into counted?), and the 14:31 incident I came for is not in the first 5 rows.
Fix: (a) key "50 newest with exact time, 23 older counted only" or a "?" that says older exact times are not kept; (b) the button counts the same unit as the headline: "Show all 73 deadlocks (61 rows)" or say rows group a 15-second reading; (c) when a bar is not selected, keep newest first but add "Click a bar to list that minute" next to the list title, so the way to 14:31 is visible.

**M3. Phone width: the deadlock bars are 2 to 3 px wide, hatched and solid look the same, and in Over 50 the tap areas are 5 px.**
Where: Phone width, Deadlocks per minute, all states with bars; worst in Over 50 (52 hit areas, 5 px each, measured).
Why: on a phone the chart no longer answers "exact or counted" and a bar cannot be tapped reliably. The list rescues "when", but the chart is the first thing on screen.
Fix: at 390 use wider bins (per 2 minutes for the hour, per hour for 24 hours) so bars are at least 8 px, or switch the hatched part to a lighter fill plus an outline that reads at 3 px; make each hit area at least 24 px by merging neighbouring bars into one target, or let a tap anywhere on the lane select the nearest bar.

### Minor

**m1. Selecting a bar hides the solid/hatched key and moves the chart down about 70 px.**
Where: any "Show on chart" or bar click, 1440 and light theme. The key row is replaced by the selection sentence plus "Show the whole hour" on its own line.
Fix: keep the key row and put the selection sentence in a fixed-height line below it (reserve the height when nothing is selected), "Show the whole hour" on the same line as "Top statements then".

**m2. Two buttons open the same text about which statements were in a deadlock.**
Where: "Which statements?" next to the key and "Where to find them" under the list; both show the system_health paragraph.
Fix: keep one (under the list, where you are when you want it) or make the one by the key jump to it. The list footer then says "Which statements? Where to find them" once.

**m3. The "Recorder restart" key is far from its mark.**
Where: the small triangle under the deadlock time axis (about 14:06); its key "Recorder restart" sits under the Lock waits chart, about 300 px lower. On 24 hours the "Not recorded" band key is there too.
Fix: put the key line directly under the deadlock lane's axis, or add a tooltip on the triangle ("Recorder restarted 14:05:50 to 14:06:00").

**m4. 24 hours: "across a gap" key and "about 2, time unknown" label are hard to read.**
Where: Last 24 hours. The key swatch is a tiny dashed line; the label floats inside the grey gap band; "time unknown" contradicts the "counted only" rows, which do have a 15-second window.
Fix: label it "2 during the gap, 17:10 to 17:50" (the real gap times) and drop the separate key item; the grey band already says "Not recorded".

**m5. 24 hours time axis shows "15:00" at both ends with no day.**
Fix: first and last tick "24 Dec 15:00" and "25 Dec 15:00", or a day marker at midnight.

**m6. "Show deadlocks" is the primary button but the chart under it already shows them; the button only scrolls to the list and the chart scrolls away.**
Fix: rename to "List deadlocks" (says what happens), or scroll so the lane and the list's first rows are both in view.

**m7. Not recorded state offers two equal buttons ("Open What to record", "Open status").**
Fix: one primary (the one that fixes it), the other as a link.

## Scan and balance

First screen at 1440 scans: one headline, one chart lane with a two-item key, numbers not sentences. Text is behind "?" and buttons. The deadlock list is short and time-first. Light theme readable (hatch visible on light). The Top statements card I only checked lightly: an opened row is dense (code, plan codes, averages) but collapsed by default.

## Checklist items I could tick

- Next step in every Deadlocks state: yes (Which statements?, Top statements then, Open What to record, Open status, See top statements).
- State shown in place with shape plus colour: yes at 1440 (solid vs hatched); no at 390 (M3).
- Numbers carry unit and meaning: mostly; "about" weakens them (M1).
- Same name everywhere: "counted only" used consistently; "exact" consistent.
- No jump on expand: fails on bar selection (m1).

## Triage (step 6, author, 28 Dec 2026)

Round 4 is the second fresh review, so by the stop rule there is no further round: everything left is fixed here or rejected below. Words on first screen: 119 (round 3: 120). In: the plan count as a chip beside the heading (+3) and the restart key, now right under the deadlock axis (+2). Out: the key lost its numbers, which the heading now carries (-2), and "Which statements?" left the lane head (-2). Precheck: FAIL 0, WARN 6 (`bl-1004-sql-top-precheck/precheck-output-run8.txt`).

How many, and why not one firm total (M1). Owner decision D-2 (23 Dec) says the counter mark gives a rough count, and the recorder facts agree: the counter is SQL Server's "Number of Deadlocks/sec", kept as a per-second rate and read every 15 seconds (`internal/blackbox/sqlhost.go`, KindPDHRate), so turning it back into a count can be 1 off; it restarts at 0 when SQL Server restarts, and a missed or late reading stretches the interval. An exact time is one recorded event from the log read, so that number is firm. The words now say a number firmly only where it is firm: "3 exact and about 4 counted deadlocks"; with no counted part "3 deadlocks" (no "about"); with no exact part "About 7 deadlocks, counted only". The total of the two is never given as one firm number, and "at least" was ruled out because a counted number can also be 1 high. The reason is said once, behind the lane "?".

| Finding | Fixed / rejected | What changed, or why not |
|---|---|---|
| M1 | fixed | Exact numbers firm, only counted numbers say "about" (see above), in the heading, the bar tooltip and name, the selection line, the list ("1 exact and about 2 counted", sub-line "Exact: 14:31:40") and What happened. The "?" now says why a counted number is rough. The plan count moved to a chip so the heading keeps the deadlock numbers whole (8-word heading limit). |
| M2 | fixed | (a) Heading "50 exact and about 23 counted deadlocks", key "Exact, newest 50" and "Counted, older", the "?" "keeps exact times for the newest 50 of 73 deadlocks. The 23 older ones show as counted.": one split everywhere. (b) "Show all 61 rows" now has "A row is one exact time or one 15-second reading." beside it. (c) "Pick a bar to list only its time." beside the list title; the Over 50 example now holds the 14:31 incident (5 deadlocks in that minute, the tallest exact bar, above the CPU spike), and a click on it lists those 5. |
| M3 | fixed | Under 500 px wide each bar covers 5 minutes (24 hours: 2 hours, 7 days: a day): measured at 390, bars 13 to 14 px and every tap area 25 px, Over 50 included. The counted part has a lighter fill and a 1.5 px outline, so it reads apart from solid at that width. The heading says "Deadlocks per 5 minutes". |
| m1 | fixed | The key and "?" stay in the lane head while a bar is selected. The selection line and its two buttons sit in a fixed 40 px line under the time axis that holds the restart key when nothing is selected, so the charts do not move (measured at 1440). |
| m2 | fixed | "Which statements?" removed from the lane head; the list footer button reads "Which statements? Where to find them". |
| m3 | fixed | The restart and not-recorded key is that line right under the deadlock axis, next to the triangle it explains (it still has its hover title). |
| m4 | fixed | The gap bracket reads "about 2 in the gap, 17:09 to 17:50" (the reading's own times); the "across a gap" key item and "time unknown" are gone. |
| m5 | fixed | 24 hours: first and last tick "24 Dec 15:00" and "25 Dec 15:00". |
| m6 | fixed | Banner button renamed "List deadlocks" (it goes to the list). |
| m7 | fixed | Not recorded: "Open What to record" is the button, "Open status" a link. Not primary, so the banner button stays the one focal point. |

Counts: 10 fixed (3 majors, 7 minors), 0 rejected. Kept: D-4 (no statement text), only recorded data, the Top statements card, the "Top statements ↓" link and `?order=first`. Measured after the fixes: selecting a bar leaves the Processor chart at the same place (y 582 at 1440); at 390 the 24-hour gap is still a bracket with its own times, and every bar and the bracket have a 24 to 25 px tap area. Open: tap areas at desktop width in Over 50 are one minute wide (about 14 px; the review measured phone width only); Impeccable and AI Slop Detector are pending on the PC.
