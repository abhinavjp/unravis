# BL-1003 decisions for you (IIS request queue chart)

Reply in chat as `BL-1003 D-1 A`, or `BL-1003 all recommended`. You do not need a message id or a date; Forge clarify (the step where your answer is written into this file) records the time. You only answer in chat.

Each decision is tagged **Kind: Choice** (it changes what you see or can do, or is hard to undo) or **Kind: Confirm** (a technical default you can accept with "go ahead"). Recommended answers are marked. If a decision is still open when a build step starts, the builder builds the recommended option and says so in the PR.

Words used here: **HTTP.sys** is the part of Windows that takes web requests in and holds them until a website is ready (a "queue"); IIS is the Windows web server that runs the websites. An **app pool** is one group of websites that IIS runs together; each pool has its own queue. The **`http` group** is the name of this set of numbers in Unravis's Blackbox recording; its name stays the same in the command line and the tools. **The doors** are the three ways to read the same numbers: the `unravis` command line (CLI), the MCP tool for AI tools, and Code mode. **Integrated mode** is the usual way IIS runs ASP.NET websites; in it, the ASP.NET application queue counter always reads 0 (Microsoft's documentation says so). **UK-01** is BG-SRV-UK-01, the Live web server used for proof. **rc.84 and rc.85** are release candidate numbers 84 and 85 of Unravis. **BL-1011** is the one meeting where you look at every new screen (the prototype) and approve it.

## D-1. What is "Waiting requests per pool", and what happens to the machine-wide numbers?
Kind: Choice

The item asks for a group named "Waiting requests per pool" with the app pool as the line name. Today the `http` group holds two kinds of lines: per-pool queue lines, and three machine-wide numbers (requests waiting inside ASP.NET, requests held back by bandwidth limits right now, and the same per second). Calling the whole group "per pool" would label the machine-wide numbers as pool queues, which they are not.

| Option | What it means for you |
|---|---|
| A. Two cards under one group: "Waiting requests per pool" (per-pool lines only) and "Waiting inside ASP.NET and held by limits" (the three machine-wide lines) | Honest names; the command line, AI tool and Code mode keep their names. |
| B. One card named "Waiting requests per pool" with everything | Matches the item text; the machine-wide lines look like a pool called nothing. |

Considered and ruled out: moving the machine-wide lines into another group (it changes what the command line, AI tool and Code mode return, and is costly to undo).

Recommended: **A**.
Blocks: the card and line names on the screen, and the prototype you will approve. (P-02, P-05, P-06, P-08)
If you do not answer: A is built (two cards); the names are shown to you in the prototype. Changing later costs a new build.
Your answer: ____ Status: open

## D-2. The "0 is normal in Integrated mode" note stays on the ASP.NET line only
Kind: Confirm

Microsoft says only the ASP.NET application queue counter is always 0 in Integrated mode, not the per-pool queue, so the note stays on that one line and the pool lines just say "0 means nothing was waiting" (the backlog text puts it on the pool group, which is wrong); say `BL-1003 D-2 no` only if you want something else.
Blocks: nothing hard; the wording of the line names and the card captions. (P-02, P-05, P-07)
If you do not answer: the note stays on the ASP.NET line only, as written here. Changing later costs a new build.
Your answer: ____ Status: open

## D-3. How does the "oldest waiting request" look when nothing is waiting?
Kind: Confirm

Windows gives no value for the oldest waiting request while a pool's queue is empty (the open-source Windows counter program many teams use says so in its documentation; I have not yet checked this on UK-01), so the chart shows a gap with the words "No line here: nothing was waiting." instead of a zero, following your rule that a gap is never a zero; say `BL-1003 D-3 B` only if you prefer a zero.
Blocks: the caption wording, the prototype and the card. (P-02, P-05, P-08)
If you do not answer: the gap with the words is built. Changing later costs a new build.
Your answer: ____ Status: open

## D-4. Investigation timeline: the busiest pool only, or one lane per pool?
Kind: Confirm

The Investigation timeline (the screen that lines up events and numbers from a recording) keeps its one lane "Web requests queued" showing the busiest pool, now naming that pool in its tooltip; one lane per pool, chosen by name, would wait for a request to pick pools (the Open charts card already shows every pool); say `BL-1003 D-4 B` only if you want per-pool lanes.
Blocks: the timeline lane wording. (P-07)
If you do not answer: the busiest-pool lane is built, with the pool named in its tooltip. Changing later costs a new item and a new build.
Your answer: ____ Status: open

## Waits for the prototype (not asked now)

Your step: in the BL-1011 meeting, look at the prototype and say "approved" or what to change. Until you do, the screens are not built. The command-line, AI tool and Code mode answers are built and work without it.

- Many pools: busiest 5 shown with a chooser, or all as thin lines; the colour rule for pools.
- Whether a "limit 1000 unless changed" help line shows next to the size.
- How a pool that appears or disappears (recycle, `#2` names) is drawn.
- Whether the quick question "Are web requests waiting?" becomes "Is a website queueing?" and picks per pool.
- The first-sentence caption of the card.
