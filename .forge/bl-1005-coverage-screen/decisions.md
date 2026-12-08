# BL-1005 decisions for the owner

Only things that change what the owner sees or can do, or are costly to reverse. Recommendations are mine; none is decided.

## D-1: Which data types are judged by the host heartbeat alone

**Question.** The recorder has one heartbeat: the host sample it writes every round. Some data types only appear when something happens (Windows events, crash dumps). Others are written every round (processes, SQL, IIS log, queue, service state). Should every type be judged "stale" by the heartbeat only, as the item text says?

| Option | What it means |
|---|---|
| A | Only the sparse types (events, dumps) follow the heartbeat. A steady type is "Behind" when its newest record is more than 5 minutes older than the heartbeat. |
| B | Every type follows the heartbeat only. Simplest, but a recorder that is alive with a dead SQL or IIS-log collector reads as fresh. |
| C | A per-type allowance table (for example SQL 15 minutes). Most precise, needs measured cadences first. |

**Recommendation: A.** It fixes the live finding (events no longer stale on a quiet host) and keeps R7's point: a live recorder with one dead type is the case the investigator must not miss. The 5 minutes is the existing `staleAfterSeconds`. C can come later when SQL cadence is measured (UNVERIFIED today).
**Blocks:** the MERGE of P-02, P-03 and P-04 (the published contract and route are the costly part to reverse). P-01 and P-01b may start and merge first.

## D-2: Show rows for types a host never recorded

**Question.** On a host with no IIS or no SQL, should the table still carry a row for each of the seven types?

| Option | What it means |
|---|---|
| A | The answer (CLI, MCP, Code mode, screen data) always carries all seven rows; a never-recorded type has `recorded: false` and the status "Not recorded". The screen may fold the never-recorded rows into one line under the table ("Not recorded on this host: IIS log, service state"). |
| B | Only types that were recorded, or that the recorder says are switched on, get a row (today's behaviour for SQL). |

**Recommendation: A.** R7: "A missing source must read as 'not collected', never as 'no problem'." With B the agent cannot tell "IIS not here" from "IIS log broken". Cost: a few extra rows, and tests that pin "SQL row dropped when not recorded" are rewritten.
**Blocks:** the MERGE of P-02, P-03 and P-04 (the row list is part of the contract); P-08 onward for what the screen folds.

## D-3: What "first record" means on the screen

**Question.** The per-type first and last come from a 24 hour read. For a Blackbox that keeps 30 days, a per-type "first record" of 24 hours ago is true for the window but is not the first record ever. R8 asks coverage to show the earliest available time.

| Option | What it means |
|---|---|
| A | Column is named "First in the last 24 hours". One line per host says "Keeps data back to <earliest> (kept for N days)" from `retention.earliest` (already built). No recorder change. |
| B | A true per-type first-ever time. Needs the recorder to store a first-seen time per group, or a 30-day read per type. That is a recorder or heavier-read change, so it needs the owner's go (backlog rule: no new collector or agent without go). |

**Recommendation: A.** Every type rides on the host sample, so the host's earliest is the earliest the Blackbox can serve for every type. B adds cost for a number the investigator rarely needs.
**Blocks:** P-07 (prototype columns) and P-09. No backend packet waits on it.

## Waits for prototype (BL-1011 decision round)

These are shown in the prototype, not asked now:

1. Layout: one table per host with status chips vs a chip row plus a table; how many words fit on the first screen (text budget, KNOWN-CONFUSIONS 2026-11-27).
2. Where the retention line and the SQL verdict sit (header strip vs under the table).
3. How the never-recorded rows fold (D-2 A) and the wording of "Quiet" for events.
4. Remote hosts: the screen text when the SQL verdict is `not-reported` ("This server's recorder cannot say; run the read-only check on that host").
5. The two entry points: a "Coverage" button in the Blackbox status pop-up and a link on the charts page. The existing "Open charts" doorway stays (KNOWN-CONFUSIONS 2026-12-07).
6. Auto refresh (none, or every 60 s while open) and an "as of" time line.
7. Plain words for the status chips (proposal in `spec.md`).
