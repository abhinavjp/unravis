Cost: about 182,000 tokens over two runs (the first run could not open the file and was resumed with the Playwright path), about 5 min.

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The first screen is "Start an investigation / Your cases on this computer / No cases yet". Nothing there mentions a recorder or "today". I found "Blackbox" in the top bar by trial. That opens a side panel with "BG-SRV-UK-01 | Running | Last sample: 12:04, 30 Nov | Open status". Then "Open status" shows "Ready. The recorder is writing samples on time. Nothing to do." and "Gaps: none". It works only if you guess that "Blackbox" means the recorder. The panel's own blurb ("Think of the black box in an aeroplane") helps. Nothing says what "today" covers or what "Ready" is measured against.
2. Partly: In the "A real gap" example day, "Open status" still says "Ready. The recorder is writing samples on time. Nothing to do. It is recording." Beside it, "Gaps: 1 gap, the longest 14 minutes". These contradict each other. "Open charts", then "What happened", does explain it: "Partly ready", "10:20 to 10:34 The recorder was stopped and started again. No samples for 14 minutes." I could not tell from the status panel whether a gap is a problem, and the "Partly ready" chip is on the charts screen only. The row's "?" says nothing about whether I must act.
3. Partly: In the "Busy server" day, "What happened" lists "Held back: Web workers, still reading, No action needed" and "Held back: Watched program activity, recorder busy". I could not tell whether "held back" means the server was slowed or the recorder skipped a reading. The "?" on a row says "The last reading of this part had not finished, so this round skipped it. Nothing else was affected. Nothing for you to do." So it is the recorder skipping, not the server. The server slowdown I had to infer from numbers: "Processor busy: Highest 87.0% at 10:48" and "Disk queue Highest 2.14". Nothing says that is a problem or what to do about it. On the screen alone I cannot say which part of the server was slowed or why.

## Story test
(table as returned: first screen P/N; Blackbox panel P; Open status Normal day Y; Open status A real gap contradictory; Open status Busy / failing / Odd identical to Normal day; BG-SRV-DB-02 Open status did nothing; Charts view P; What happened A real gap Y; Busy server P; A reading keeps failing P; Odd note P)

## Scan test
Takeaway in one sentence: A case-starting screen with a list of example-day buttons on top; I did not find any recorder health at a glance.
Scan or read: read
Visual or wall of text: The first screen is mostly plain headings and short sentences, not a wall. The Blackbox panel and the status panel are lists of "label | value" lines with little iconography. The heaviest text blocks are the "In a nutshell" paragraph and the long note "Unravis reads your servers. ..." The Charts screen is much heavier.
Rough words on first screen: about 100 (98 counted in the page text at 1440x900)

## Findings
1. [blocker] [wrong-signal] Status panel, "A real gap" day, "Ready. The recorder is writing samples on time. Nothing to do. It is recording." beside "Gaps: 1 gap, the longest 14 minutes". Only after Open charts and What happened does "Partly ready" appear. I would take the wrong action (do nothing).
2. [major] [hidden-state] Example days "Busy server", "A reading keeps failing", "Odd note": the status panel is word for word the Normal day; differences only show in What happened, two clicks deeper.
3. [blocker] [dead-end] "Open status" on the BG-SRV-DB-02 "Stopped" card did nothing.
4. [major] [no-next-step] First screen "Start an investigation": only cases; "Blackbox" is one of five identical small buttons; "Servers" does nothing.
5. [major] [dead-end] Top bar buttons "Explain simply", "Servers", "AI access", "Glossary", "UTC", "Theme", "rc.69": clicking changed nothing.
6. [major] [jargon] "Held back: Web workers, still reading", "Held back: Watched programs: processor and memory, recorder busy", "Held back: .NET Framework programs, retrying later": cannot tell whether "held back" refers to the server or the recorder; "Web workers", "Watched programs", "still reading", "recorder busy" mean nothing. Only the "?" explains.
7. [major] [disconnected] Busy server: "Held back..." rows versus Charts table "Processor busy Highest 87.0% at 10:48" and "Disk queue Highest 2.14 at 10:36": no link, no verdict on 87% or 2.14.
8. [major] [wrong-signal] "A reading keeps failing": every row says "No action needed" / "Retries by itself" next to Windows event "Application Error 1026 ..." with no meaning attached.
9. [minor] [dead-end] Charts View buttons "Latest compared" and "Everything": page text the same as What happened.
10. [minor] [dead-end] "Check again" in the status panel: no visible change.
11. [minor] [dead-end] "Quick questions" buttons, e.g. "Is the disk slow?": charts and table unchanged, no answer.
12. [minor] [hidden-state] "What the recorder noted ... 3 parts | Show": the explanation that separates harmless from bad ("On purpose: these parts are looked at on a schedule, not held back.") is collapsed.
13. [minor] [other] Odd note: "2 notes about normal gaps were in a format this page cannot read, so they are not listed." No next step.
14. [minor] [jargon] Charts header: "Perfmon-style charts: the same Windows counters", "(% Processor Time)" unexplained.
15. [minor] [too-much-text] Charts screen help blocks and the "Step 9" lines at the bottom of the status panel ("Incident window", "Reference window") unrelated to the question.
16. [minor] [disconnected] "Ready" (status panel) versus "Partly ready" (charts header, gap day) versus card "Running": three state words for one server.

## Balance
too wordy; the three worst places: the Charts screen (help block, Windows events description, long counter names), the "Held back" rows with their reasons, and the bottom of the status panel (the "Step 9" form).

## Words I could not explain
Blackbox; Held back; Web workers, Watched programs, Watched program activity; still reading / recorder busy / recorder memory / retrying later; Partly ready; Ready; Perfmon-style, Windows counters, Event ID, Event Viewer; Step 9, Incident window, Reference window; Normal gaps, by design; Disk queue, Committed Bytes; rc.69, UTC.

## Outside knowledge used
"CPU 87% busy" is high; a "Disk queue" above about 1-2 is bad; Windows event 7036 is routine; "Perfmon" is a standard Windows measure; "Servers", "Theme" and "UTC" in a top bar are normally clickable.
