# BL-1005 decisions for you

These are the questions only you can answer: they change what you see or can do, or are hard to undo. Everything else was decided in `spec.md`. The recommendations are mine; none is decided until you say so.

**How to answer.** Reply in chat, for example `BL-1005 D-1 A`, or `BL-1005 all recommended`. You do not need a message id or a date: the step called Forge clarify copies your answer into this file and records the time. Until you answer, the line `Status: open` stays and the work is built for my recommendation (what that means for each question is in its last line).

**Two kinds of question.** `Kind: Choice` changes what you see or can do, or is hard to undo. `Kind: Confirm` is a technical default you can accept with "go ahead".

## Words used here

- **Blackbox**: the small recorder program on a server. It writes the recording files that Unravis shows.
- **Coverage**: a table that says, for one Blackbox, which kinds of data it recorded, from when to when, and whether each kind is up to date.
- **Kinds of data**: host numbers (processor, memory, disk), programs running, Windows events, SQL Server, IIS request logs (IIS is the Windows web server), waiting web requests, Windows services.
- **Sign of life**: the host reading the recorder writes every round. If the newest host reading is more than 5 minutes old, the whole Blackbox is not recording.
- **Steady kinds** write something every round while their collector is on (programs, SQL, IIS request logs, waiting web requests, Windows services). **Quiet kinds** write only when something happens (Windows events, crash dumps).
- **The other doors**: the command line (CLI), the AI tool (MCP) and Code mode. They give the same answer as the screen.
- **The requirements document**: the RC Agent team's requirements document (a PDF). It numbers its requirements R1, R2 and so on. "R7" is requirement 7 (coverage and health); "R5" asks for the SQL verdict in coverage and "R8" asks coverage to show the earliest available time.
- **BL-1011**: the one meeting where you look at every new screen prototype and approve it.
- **rc.84, rc.85**: release candidate numbers 84 and 85 of Unravis. **UK-01**: BG-SRV-UK-01, the Live web server used to prove things on real data.

## D-1: Which kinds of data are judged by the Blackbox's sign of life alone

Kind: Choice

**Question.** When nothing has happened on a quiet server, Windows events show "stale" although the recorder is alive. Should that be fixed for Windows events and crash dumps only, so a dead SQL or IIS collector on a live recorder still shows "Behind by N minutes"?

| Option | What you see |
|---|---|
| A | Only the quiet kinds (Windows events, crash dumps) follow the sign of life. A steady kind shows "Behind by N minutes" when its newest record is more than 5 minutes older than the newest host reading. |
| B | Every kind follows the sign of life only. Simplest, but a recorder that is alive with a dead SQL or IIS collector reads as fresh. |
| C | A different allowance for each kind (for example SQL 15 minutes). Most precise, but the real SQL rhythm must be measured first. |

**Recommendation: A.** It fixes the live finding (Windows events no longer show as stale on a quiet host) and keeps the point of requirement R7: a live recorder with one dead kind is the case the investigator must not miss. The 5 minutes is the allowance the code already uses. C can come later once the SQL rhythm is measured; it is not known today.

Blocks: the published answer of the command line, the AI tool and Code mode, and the data behind the screen cannot be merged until you answer (packets P-02, P-03, P-04). The shared code underneath goes on (P-01, P-01b).
You will need to: nothing.
Your answer: A Status: answered (2026-12-08).
Owner answer (2026-12-08): A. Only the quiet kinds (Windows events and crash dumps) are judged by the host sign of life; a steady kind shows Behind after 5 minutes.
What changed: The owner gate "BL-1005 D-1 and D-2" is removed from the graph: the [M] merge hold on BL-1005 P-02, P-03 and P-04 is gone. Builds already use A.
If you do not answer: I build and test A, but the corrected answers (P-02, P-03, P-04) stay unmerged, so rc.84 goes out without the Windows events fix; changing your mind after they are merged means a second change to what the AI agent reads.

## D-2: Show a row for kinds a host never recorded

Kind: Choice

**Question.** On a host with no IIS or no SQL, should the table still carry a row for each of the seven kinds?

| Option | What you see |
|---|---|
| A | The answer (command line, AI tool, Code mode and the screen's data) always lists all seven kinds. A kind that was never recorded reads "Not recorded". The screen may fold the never-recorded rows into one line under the table ("Not recorded on this computer: IIS request logs, Windows services"). |
| B | Only kinds that were recorded, or that the recorder says are switched on, get a row (today's behaviour for SQL). |

**Recommendation: A.** Requirement R7 says "A missing source must read as 'not collected', never as 'no problem'." With B an AI agent cannot tell "IIS is not here" from "the IIS log is broken". Cost: a few extra "Not recorded" rows on hosts with no IIS or SQL.

Blocks: the same merges as D-1 (the list of rows is part of the published answer; P-02, P-03, P-04), and what the screen folds into one line (P-08 onward).
You will need to: nothing.
Your answer: A Status: answered (2026-12-08).
Owner answer (2026-12-08): A. The answer always lists all seven kinds; a kind that was never recorded reads Not recorded.
What changed: Same gate removed; BL-1005 P-02, P-03 and P-04 may merge as soon as their other conditions hold.
If you do not answer: I build and test A, and the corrected answers (P-02, P-03, P-04) stay unmerged until you answer, as for D-1.

## D-3: What "first record" means on the screen

Kind: Confirm

**Question.** Name the time column "First in the last 24 hours" and add one line saying how far back the Blackbox keeps data (A, no recorder change, recommended), or get a true first-ever time for each kind (B, a recorder change that needs your go under the rule "no new collector or agent without your go")?

Blocks: only the column words in the prototype and the screen (P-07, P-09); no backend packet waits on it.
You will need to: nothing.
Your answer: ____ (type A or B in chat) . Status: open
If you do not answer: A is built; the column is called "First in the last 24 hours" and no recorder changes.

## Prototype approval (BL-1011)

Kind: Choice (a gate, not a question about options)

You will need to: in the BL-1011 meeting, look at the Coverage prototype (id `blackbox-coverage`, made by P-07) and say "approved" or what to change. Until you do, the three screen pieces (P-08, P-09, P-10) are not built. The command-line, AI tool and Code mode answers are built and work without it.

Your answer: ____ (type "approved" or what to change, in chat) . Status: open
If you do not answer: the screen is not built, so it comes later than rc.85; the doors and the data behind them ship as planned.

## Waits for prototype (BL-1011 decision round)

These are shown in the prototype, not asked now:

1. Layout: one table per host with status chips, or a chip row plus a table; how many words fit on the first screen.
2. Where the retention line and the SQL verdict sit (a strip at the top or under the table).
3. How the never-recorded rows fold (D-2 A) and the wording of "Quiet" for Windows events.
4. Remote hosts: the screen text when the SQL verdict is "not reported" ("This server's recorder cannot say; run the read-only check on that computer").
5. The two entry points: a "Coverage" button in the Blackbox status pop-up and a link on the charts page. The existing "Open charts" doorway stays.
6. Auto refresh (none, or every 60 seconds while open) and an "as of" time line.
7. Plain words for the status chips (a proposal is in `spec.md`).
8. The saved-copy line and the "This PC's clock looks wrong" line.
