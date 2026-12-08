# BL-1009 Fast paths: decisions for the owner

Only things that change what the owner or the agent sees, what is stored or what it costs. Each has a recommendation; the spec and packets assume it. Settled by an earlier owner rule and not reopened: no timeouts on server reads (`docs/blackbox/LOAD-NOT-DURATION.md`), so PDF R9 "explicit timeouts" is met by byte limits and the "still running" answer.

## D-1 Where are the per-minute summaries built, and how much disk may they use?

| Option | What happens | Cost |
|---|---|---|
| A. The recorder builds one when each hour closes, and catches up old hours slowly (recommended) | Every reader (CLI, MCP, charts, Salt on a server) finds the summary beside the hourly file. Needs the new recorder on each host, so Live hosts need an update (a remote write: your own typed message for each). | A little recorder work once an hour at low priority; extra disk, counted inside `keep.maxGB` (RETENTION-LIVE: UK-01 needs 3 GB for 30 days today) |
| B. The reader builds it the first time someone reads, and keeps it | No recorder update. But a reader would have to write into the recorder's folder, which the readers never do today, and the first long read is as slow as now. | Writes by readers: a safety change |
| C. Only the dashboard keeps its own cache | Works for a local PC and pulled copies, not for `ops blackbox` on a server. | Not what BL-1009 says ("stored beside the hourly files") |

Recommendation: A. It is what BL-1009 says and the only one that helps the RC Agent on a server. Disk target, to confirm with the P-01 and P-02 numbers: summaries take at most a quarter of the raw size. At the 15-second cadence a minute holds 4 readings, so a summary is not automatically small; P-04 reports the real number before anything is built. If it cannot meet the target, you decide again with the number.
Blocks: P-05 to P-08.

## D-2 What can the caller ask for, and what happens when they ask for nothing?

| Option | What |
|---|---|
| A. `raw`, `auto` (default), or a whole number of minutes from 1 to 60 (recommended) | Matches both BL-1009 (`minute|raw`) and the PDF (`resolution (1-60 min)`, line 168). `minute` is accepted as 1. `auto` uses the summary for long windows and summaries, raw for short ones. |
| B. Only `raw` and `minute` (BL-1009 text) | Smaller. The agent cannot ask for 5-minute steps. |
| C. Default `raw`, summary only when asked | No change for anyone who does not ask. The agent must learn to ask, and the 7-day summary stays slow unless it does. |

Recommendation: A. In `auto` a long summary is lossless against raw (REQ-009), so the default only makes the long reads faster. Raw is still one word away.
Blocks: REQ-010, REQ-021, the tool texts.

## D-3 What does "still running" look like, and what does it wait for?

BL-388 (result handles in the backend) is not built; today there is one result slot of 10 minutes (`internal/mcp/bridge.go:23`).

| Option | What |
|---|---|
| A. A small handle store now, on the dashboard series route; the answer carries a status (`running`, `ready`, `failed`, `expired`), a retry hint and how long it is kept (recommended) | Works on the real path now. Same 10-minute life as BL-388, so BL-388 can adopt it. `ops_blackbox` gets no handle: it is a one-shot child and, with summaries, it is fast; if it is still too big it answers "partial" and says to ask for `resolution` minute. |
| B. Wait for BL-388 | Nothing ships for "still running" until an unscheduled item (size M) is built. |
| C. No handle; rely on summaries only | The RC Agent still waits on a raw read that is too big. |

The trigger is the predicted size of the read (files and bytes from the manifest), never elapsed time, so it follows your rule. Handles use a status object inside the normal answer (the Azure and RFC 9110 pattern), not MCP Tasks, which needs the client to opt in.
Recommendation: A.
Blocks: P-13, P-14.

## D-4 R9 also asks for two things BL-1009 does not carry. Build either?

1. "Per-minute summaries per API and source" for the audit data (the Mongo side, where the 5-minute comparison is).
2. "Concurrent read-only calls".

| Option | What |
|---|---|
| A. Neither now; measure first (recommended) | P-01 and P-02 time the host half and, where a source is connected, the audit half of the 2-hour first look. If the audit part alone is over 60 s, a new item is written with the numbers. Concurrency stays as it is (8 file reads at once, 2 reader slots, one audit comparison at a time). |
| B. Add an audit per-minute summary to BL-1009 | Probably a new read-side aggregation per source; it can touch live Mongo sources. Needs a design and may need a new agent, which is deferred and needs your go. |
| C. Allow two audit comparisons at once | More load on live audit databases, which you asked us to limit. |

Recommendation: A. It follows "measure, then fix numbers" in BL-1009.
Blocks: nothing in W0. Decides whether a new backlog item is added after P-19.

## D-5 What is the "8-source batch reader"?

The audit tools take at most 8 sources a call (`internal/audit/models.go:13`). About 30 Live sources exist.

| Option | What |
|---|---|
| A. A list of source names on the same compare call; Unravis makes batches of 8 and runs them one after another; the answer lists each batch with its own result id and status; batches are not merged (recommended) | One call from the agent, no new tool, never more than one audit query at a time. A plain note says each batch is its own comparison. |
| B. A new tool for batches | New tool name, bigger contract change. |
| C. Leave it to the agent to split the list | No change; the agent already can. This is the status quo. |

Recommendation: A, shipped after A of D-3 because it uses the handle. How audit sources are resolved by name is UNVERIFIED (`grep -n "sourceIds" internal/mcp/schema.go` shows ids, not names); P-15 starts by reading that code and may change this option.
Blocks: P-15, P-16.

## D-6 Do per-process lists go into the per-minute summary?

The charts keep a top-8 list of processes by CPU, memory and private bytes. A summary of every process name would be the biggest part of a roll-up.

| Option | What |
|---|---|
| A. No (recommended) | A summary answer says `processes` are not in the per-minute summary and the chart shows "Zoom in for the process list". Smallest disk. |
| B. Yes, top 8 processes per minute | Longer windows keep the process panel. About three times more figures. |

Recommendation: A for now; ask again after P-04 shows the real sizes.
Blocks: REQ-019 and P-03.

## Waits for the prototype (BL-1011), not decided here

- The exact words of "per-minute summary" and "Zoom in for every reading".
- Where the label sits and whether it is a chip or a line.
- The shape of the "Show every reading" control and of the "still reading" state.
- How an hour with no summary is drawn inside a summary window.
