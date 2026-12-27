# BL-1009 Fast paths: decisions for you

How to answer: type in chat, for example `BL-1009 D-1 A`, or `BL-1009 all recommended`, or `BL-1009 go ahead` for every decision marked "Kind: Confirm" (those are technical defaults; you can accept them with one word). You do not need a message id or a date; Forge clarify (the step that writes your answer into this file) records the time. Each decision has a recommendation; the spec and packets assume it. If you do not answer, the recommended answer is built; the last line of each decision says what that means and what changing your mind later costs.

Settled by an earlier rule of yours and not reopened: no timeouts on server reads (`docs/blackbox/LOAD-NOT-DURATION.md`); the requirement for "explicit timeouts" is met by size limits and the "still running" answer instead.

The RC Agent team's requirements document (a PDF) numbers its requirements R1, R2 and so on. "R9" is requirement 9 (fast reads).

Words used here:
- **Blackbox recorder:** the small program on each server that writes the recording files (one file per hour).
- **Per-minute summary:** for each minute and each figure, a short record (how many readings, their total, the lowest and the highest). Builders call it a roll-up.
- **Raw:** the real readings in the hourly files, one every 15 seconds.
- **Live host:** a real server that Unravis reads (for example BG-SRV-UK-01). Changing something on it changes a Live server and needs your own typed message in chat.
- **The agent:** the AI that investigates through the Unravis tools (the RC Agent).
- **The doors:** the ways to reach the same answer: the command line (CLI), the MCP tools, Code mode, and the Salt module on a server.
- **Forge clarify:** the step where your chat answer is written into this file.
- **BL-1011 round:** the one meeting where you look at every new screen and approve it.

## D-1 Where are the per-minute summaries built?

Kind: Choice (and a step for you).

| Option | What happens | What it costs |
|---|---|---|
| A. The recorder builds one when each hour closes, and catches up old hours slowly (recommended) | Every reader (command line, MCP, charts, Salt on a server) finds the summary beside the hourly file. | A little recorder work once an hour at low priority, plus extra disk (D-1b). Each Live host needs the new recorder (changes a Live server, needs your typed message). |
| B. The reader builds it the first time someone reads, and keeps it | No recorder update. But a reader would have to write into the recorder's folder, which readers never do today, and the first long read is as slow as now. | Writes by readers: a safety change. |
| C. Only the dashboard keeps its own cache | Works for this PC and pulled copies, not for the file reader on a server (`ops blackbox`). | Not what BL-1009 says ("stored beside the hourly files"). |

Recommendation: A. It is what BL-1009 says and the only one that helps the agent on a server.
You will need to (only if you choose A and want summaries on a Live server): type "update the recorder on <server name>" in chat for each server, UK-01 first. Until you do, that server still reads raw readings as today.
Blocks: the per-minute summary work: the recorder part and the faster long reads ([P-05] to [P-08]).
Your answer: A Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XH7HXFko8cwq9u56fuhUwaDi, decision page ws3 round 1). Each Live host's recorder update still needs the owner's own typed message.
If you do not answer: A is built. Changing later costs a new build and a recorder update on every Live host that already has it (changes a Live server, needs your typed message).

## D-1b How much disk may the summaries use? (answer later, when the number exists)

Kind: Choice.

Decision later, not now. The number does not exist yet: the first measuring step ([P-04]) works it out and writes it into `docs/blackbox/FASTPATHS-FOOTPRINT.md`. You will see the measured number before any summary-building change is merged.

The target (not a promise): summaries take at most a quarter of the raw size. With a reading every 15 seconds a minute holds 4 readings, so a summary is not automatically small. Summaries count inside the same size limit as the recordings (`keep.maxGB`; today UK-01 needs 3 GB for 30 days). When the folder is full, summaries are removed first and real readings last, so the number of days of real readings you keep does not fall because summaries exist.

| Option | What |
|---|---|
| A. Accept the target (a quarter of the raw size) if the measured number meets it (recommended) | The summary packets merge once the measured number is at or under the target. If the real size misses the target, building stops and you decide again with the number. |
| B. You name a different number once you see the measurement | Same, with your number. |

Blocks: whether the summary-building changes are merged and shipped ([P-05] to [P-08]); a builder may write them meanwhile.
Your answer: "Yes, use the extra space" (decision sheet, 26 December 2026, 12:48 UTC, cmsg_01VVUHoHEyyvssnDwyqE3iAcPhULQ5B2RcCzD7xPEugeBP). That is option A: an hour whose summary would pass a quarter of its recording keeps none. Status: answered.
If you do not answer: nothing about disk is merged. The summary-building changes stay built but not merged, and the agent keeps reading raw readings as today.

## D-2 What can the caller ask for, and what happens when they ask for nothing?

Kind: Confirm.

The agent may ask for `raw` (real readings), `auto` (Unravis chooses: summaries for a long window, real readings for a short one; this is the default), or a whole number of minutes from 1 to 60, which is what the requirements document asks for and includes the BL-1009 words (recommended: on a long window the summary gives the same count, lowest, highest and average as the real readings, so the default only makes long reads faster).
Blocks: the words the tools show for choosing summary or real readings ([P-09] to [P-12]).
Your answer: C: every reading (raw) stays the default; per-minute summaries only when a caller asks for auto or 1 to 60 minutes; the charts and the tool text ask for auto on long windows. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHUiZw1FzDVFPtdnVd1soVn9, decision page ws3 round 2). This differs from the option the plan assumed: the packet that builds it updates spec.md and plan.md first.
If you do not answer: option A above is built. Changing later costs a new build and a new contract section.

## D-3 What does "still running" look like?

Kind: Confirm.

When one read would be too big to answer at once, Unravis answers "still reading, ask again in N seconds" with a number to ask again with (today the agent just waits), built now on the dashboard route (recommended), only for callers that ask for it so the charts keep working as they do today; the other ways are to wait for a separate backlog item (BL-388) or to have no such answer.
Blocks: the "still reading" answer ([P-13], [P-14]).
Your answer: None (changed): no "still reading" answer is built; the chart-data read keeps answering with what fits and says how far it got. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for). This differs from the option the plan assumed: the packet that builds it updates spec.md and plan.md first.
If you do not answer: A is built. Changing later costs a new build.

## D-4 Build per-minute audit summaries or two audit comparisons at once?

Kind: Choice.

The requirements document also asks for two things BL-1009 does not carry: (1) per-minute summaries of the audit data (the part that asks your audit databases for a comparison, which takes about 5 minutes today), and (2) two audit comparisons running at once.

Today the agent's first look at an incident (audit data, server data and SQL for one server, over two hours of time) is meant to finish in 60 seconds.

| Option | What |
|---|---|
| A. Neither now; measure first (recommended) | The measuring steps time the server half and, where an audit source is connected, the audit half of that first look. If the audit part alone is over 60 seconds, a new backlog item is written with the numbers and you decide then. Nothing changes about how many audit reads run at once (one audit comparison at a time). |
| B. Add an audit per-minute summary to BL-1009 | Probably a new way of reading each audit source; it can touch live audit databases. Needs a design and may need a new agent, which is deferred and needs your go. |
| C. Allow two audit comparisons at once | More load on live audit databases, which you asked us to limit. |

Recommendation: A, because BL-1009 says "measure, then fix numbers".
What you lose if you say A: nothing is built for the audit half now. If that part is slow, the agent's first look stays slower than 60 seconds until a new item is built from the measured numbers.
Blocks: nothing is held now; it decides only whether a new backlog item is added after the live measurement ([P-19]).
Your answer: A: nothing new built for audit reads now; measure the audit part of the agent's first look first. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for).
If you do not answer: A. Nothing is built for the audit half; the numbers are measured and shown to you. Changing later costs nothing now (it becomes a new item).

## D-5 Should Unravis cut a long list of audit sources into groups of 8?

Kind: Confirm.

The audit tools take at most 8 sources in one call and about 30 Live sources exist, so Unravis cuts a long list of source names into groups of 8 on the same compare call, runs them one after another (never two audit queries at once), and shows each group as its own comparison with its own result number (recommended); the other ways are a new tool for batches, or leaving the cutting to the agent as today (not checked yet whether each audit source has a name the agent can use as written; the builder reads that code first and tells you if this option has to change).
Blocks: whether the agent can send a long list of audit sources in one call ([P-15], [P-16]).
Your answer: A new option (plan, don't run): with more than 8 audit sources the tool plans the groups and refuses before any query, returning the groups for the agent to run one call at a time. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for). This differs from the option the plan assumed: the packet that builds it updates spec.md and plan.md first.
Built 2026-12-26, not live-verified: with 9 to 40 sources every tool that takes `sourceIds` (compare, activity, patterns, daily, hour grid, endpoint daily, stall minutes) refuses before any query and returns the groups; see REQ-024 in `spec.md`.
If you do not answer: A is built, after the "still running" answer of D-3 because it uses the same ticket. Changing later costs a new build.

## D-6 Do per-process lists go into the per-minute summary?

Kind: Confirm.

No: the charts keep a top-8 list of processes by CPU, memory and private bytes, and a summary of every process name would be the biggest part of a per-minute summary, so a long-window chart says "Zoom in for the process list" (recommended; the other way keeps the top 8 processes per minute, with about three times more figures).
Blocks: whether the process panel works on long windows and how big the summaries are ([P-03]).
Your answer: A new option: no per-minute process lines; each hourly summary keeps a small busiest-processes list (about top 8 by peak CPU and top 5 by memory). Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for). This differs from the option the plan assumed: the packet that builds it updates spec.md and plan.md first.
If you do not answer: A is built. Changing later costs a new build (the recorder rebuilds the summaries).

## Waits for the prototype (BL-1011 round, rc.85), not decided here

You will need to: in the BL-1011 meeting, look at the prototype of the chart label and say "approved" or what to change. Until you do, the chart screen is not built. The command-line, AI tool and Code mode answers are built and work without it.

- The exact words of "per-minute summary" and "Zoom in for every reading".
- Where the label sits and whether it is a chip or a line.
- The shape of the "Show every reading" control and of the "still reading" state.
- How an hour with no summary is drawn inside a summary window.

Built ahead of that round on 26 December 2026 (packet P-18, under your rule of that day that small, reversible screen changes need no approval, cmsg_01VVUHoHEyyvssnDwyqE3iAcFv6zjSs96dWFW5QLkGHn2L): on a range over 2 hours the charts draw the lines of the per-minute summary first, with one line of text in the place where "Reading the recording…" stands, and then load every reading as before. When the load is done the screen is the one you know; nothing was moved or added to it. The four points above are still open and nothing of them was built.
