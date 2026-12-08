# BL-1002 decisions for you (IIS request log chart)

Reply in chat as `BL-1002 D-1 A`, or `BL-1002 all recommended`. You do not need a message id or a date; Forge clarify (the step where your answer is written into this file) records the time. You only answer in chat.

Each decision is tagged **Kind: Choice** (it changes what you see or can do, or is hard to undo) or **Kind: Confirm** (a technical default you can accept with "go ahead"). Recommended answers are marked. If a decision is still open when a build step starts, the builder builds the recommended option and says so in the PR.

Words used here: **Blackbox** is the recording that a small program (the **recorder**) writes about one server. **UK-01** is BG-SRV-UK-01, the Live web server used for proof. **The doors** are the three ways to read the same numbers: the `unravis` command line (CLI), the MCP tool for AI tools, and Code mode. **Remote write** is a change made on a Live server; it happens only after you type the message yourself in chat. **rc.84 and rc.85** are release candidate numbers 84 and 85 of Unravis. **BL-1011** is the one meeting where you look at every new screen (the prototype) and approve it.

## D-1. How does the chart know why a website has no line?
Kind: Choice

The backlog item asks for a plain reason when a website has no line, including "log format not read". Six of the seven reasons (reset, rollover, no time-taken column, layout not confirmed, behind, unreadable) are flags the recorder already writes for each website. The seventh, "log format not read", is not: a website whose log is written hourly, weekly, by size, or in an older log format is left out silently, and when every website is like that the whole group goes quiet with no reason in the recording. Nothing in the data says which.

| Option | What it means for you |
|---|---|
| A. Change the recorder so it writes a small count with the reason (log format, logging off, central log). This changes a Live server, so it needs your typed message. | You see the exact reason on screen, and the same words in the command line, AI tool and Code mode. Each Live server needs a recorder update before it can show the reason; a server not yet updated shows B's sentence. |
| B. No recorder change. The card says one fixed sentence when a website has no line at all: "Not read. Usually logging is off, or the log is not a daily W3C file." | Nothing to install. It cannot say which reason, and cannot tell a left-out website from one with no traffic. |

Recommended: **A**, with B's sentence as the fallback on servers whose recorder is not updated yet. A guess in the app that is sometimes wrong is worse than a one-field recorder change.
You will need to: type "update the recorder on <server name>" in chat, for each server where you want the exact reason. Nothing is installed on a Live server without that message.
Blocks: the recorder change, the left-out numbers in the answers, and the final wording of the "no line" card. Everything else goes on. (P-14, P-04)
If you do not answer: A is built and shipped in rc.84, nothing is installed on any Live server, and servers show B's fixed sentence until you type the update message. Changing your mind later costs a new build, and an update on every Live server that already has it.
Your answer: ____ Status: open

## D-2. Does "IIS request logs" get its own tick in "What to record"?
Kind: Choice

Today the check picker has one always-on row "Web server (IIS)" and no way to switch the log reading off from the screen (only by editing the recorder's settings file by hand). The reading opens log files on the server's disk (numbers only) and is on by default whenever IIS is there.

| Option | What it means for you |
|---|---|
| A. Its own row "IIS request logs (numbers only)", default on, with how much work it costs the server and the folder permission it needs | You can switch the reading off from the screen, and the command line and AI tool can too. |
| B. Only add one figure line to the always-on "Web server (IIS)" row | Smaller. No switch; the entry is informational. |

Recommended: **A**. It is the only group that opens log files, and someone who reads "numbers only" will want to see that it can be switched off. Default on keeps today's behaviour.
Blocks: the new row in "What to record". (P-10)
If you do not answer: A is built in rc.85 with the screens (default on, so nothing changes until you untick it). Changing later costs a new build.
Your answer: ____ Status: open

## D-3. Real numbers for the prototype and the proof
Kind: Choice

No real IIS request-log number exists today (this group was never run on real IIS). You test only with live data, so the prototype should show UK-01's numbers, with each website reduced to its site number. That needs the recorder on UK-01 to be a build that has this group, and IIS there to write daily W3C log files. If it is not, one recorder update on UK-01 is needed, and that is a remote write.

| Option | What it means for you |
|---|---|
| A. I read what UK-01 already records now (read only). Only if the group is missing there, I ask you, and you type the update message; then one hour of real numbers is captured. | Real numbers; a change on a Live server only if needed, only with your message. |
| B. You type the update message now, before anything is read, so the new recorder runs for a day first. | More traffic to look at, but a change on a Live server you may not need. |

Recommended: **A**. The first step is a read-only look; you are asked only if it shows the group is missing.
Considered and ruled out: showing the prototype on labelled demo numbers only. It breaks your rule that you approve on live data, so it is only the fallback banner if the read is blocked.
You will need to: only if the numbers are missing, type "update the recorder on UK-01" in chat. Later, for the proof, open one IIS log file on UK-01 for one chosen minute, count its requests and tell me the number (I give you the website and the minute; I compare it with the card and they must differ by at most 1 request).
Blocks: the read of UK-01, then the prototype, then the live proof. (P-05, P-06, P-11)
If you do not answer: A happens: I read UK-01 (read only) and ask you again only if the numbers are missing. If the read is blocked, the prototype shows demo numbers under a clear "demo numbers" banner, and nothing is ticked as live-verified.
Your answer: ____ Status: open

## D-4. Counts per reading, or per minute
Kind: Confirm

The chart says "counted in each reading of about 15 seconds" (using the real length of each reading), so it equals the command line, AI tool and recording exactly; say `BL-1002 D-4 B` only if you want a per-minute figure instead, which would then differ from those three until they change too.
Blocks: the chart labels and axis words. (P-07, P-06)
If you do not answer: the "counted in each reading" wording is built. Changing later costs a new build (labels only).
Your answer: ____ Status: open

## D-5. When the reading was switched off, how exact is the chart?
Kind: Confirm

When the reading was switched off, the chart says in plain words that no numbers were recorded and the reading may have been switched off, with no times; exact times ("switched off 09:00 to 11:30") would need the recorder's settings history, which the chart does not read today, so say `BL-1002 D-5 B` only if you want that as its own later item.
Blocks: the one sentence shown for those stretches. (P-07, P-09)
If you do not answer: the plain-words sentence is built; exact times are not built. Changing later costs a new item and a new build.
Your answer: ____ Status: open

## Waits for the prototype (not asked now)

Your step: in the BL-1011 meeting, look at the prototype and say "approved" or what to change. Until you do, the screens are not built. The command-line, AI tool and Code mode answers are built and work without it.

- Card layout: one card per website stacked, or a website chooser with one card; where status classes, exact 5xx and slow buckets sit; how many websites show before "show more".
- How the flag reasons look (a note under the card, markers on the axis, or both).
- Whether the quick question "Is the website slow or failing?" exists and which lines it picks.
- Colours of status classes (not red for 4xx alone; the existing palette rules apply).
