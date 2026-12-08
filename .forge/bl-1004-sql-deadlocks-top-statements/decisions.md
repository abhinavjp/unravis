# BL-1004 decisions for the owner

Each decision changes what the owner sees or can do, what is stored, or is costly to reverse. The packets in `plan.md` assume the recommended option; the "blocks" line says which packet changes if the owner picks another.

## D-1 Where does the "object name" come from?

R1 asks for "a stable query hash and object name (procedure/function)". Today no object name is recorded anywhere (`context.md`, "Where the item text is wrong", point 1).

| Option | What it means |
|---|---|
| A. Hash and plan fingerprint only in this release (recommended) | The panel shows a short hash, a plain label "statement 0x1A2B..." and the numbers. A one-line note says object names are not recorded yet. A design note (packet P-03) prepares option B or C for review. |
| B. Add a new SQL statement that reads procedure names | New allowlisted statement on `sys.dm_exec_procedure_stats` with `OBJECT_NAME(object_id, database_id)`. Gives "top procedures", but it cannot be joined to a query hash (that view has no hash). Needs a new approved source in the lint, a security review, and probably a grant for object visibility. |
| C. Extend `bb:qhash` with the statement's object through the text function | Joins hash to object (`dm_exec_sql_text(...).objectid`), the only way to get "this hash belongs to procedure X". The text function is banned except in `bb:qtext`; heavier (the APPLY runs per cached plan, as `extras_qtext.go` says). Needs a lint exemption, a review and a measured cost. |

Why A: the owner's rule is no new collector without his go (`CLAUDE.md`), B and C each add one statement and a reviewed grant question: Microsoft says `OBJECT_NAME` "returns NULL ... if a caller does not have permission to view the object", and the C8 grant has no object permission, so on UK-01 the names may come back empty. A one-read check on UK-01 (packet P-08 step) can settle that before anyone chooses. Blocks: P-03 only (B or C turns it into a build packet after the security record P-00 exists). Does not block P-01, P-02, P-05, P-06.

## D-2 Which source draws the deadlock marker?

| Option | What it means |
|---|---|
| A. Both, without double counting (recommended) | If the hourly event-file read (Deep) has an exact time, draw a marker at that time (kind `deadlock`). Where there is no file time for that stretch, draw a softer marker from the counter `deadlocksPerSec` (kind `deadlock-seen`, "the server counted a deadlock in this reading", time is the reading time). The counter is in every profile and is the only source that can work on UK-01 today. |
| B. Counter only | Works on every profile and costs nothing new. No exact time and no "hour" granularity beyond the sample interval. |
| C. Event file only | Exact times, Deep only, one file scan an hour. Nothing shows on Standard or Everything. |

Why A: it shows something on the live host now and gets exact where the owner has paid for Deep. Blocks: P-01 (the rule for dedupe), P-07 (marker words). If the owner picks B or C, P-01 drops one of the two code paths.

## D-3 Turn the Deep profile on at BG-SRV-UK-01 for the live proof, and when

Deep adds the hourly event-file scan and the 5-minute qhash read. Microsoft's page says Standard and Enterprise editions keep up to 10 x 100 MB system_health files, so the hourly scan can read up to 1 GB, under today's 5 s per-statement limit (BL-812 is not done: a slow read counts toward the failure ladder).

| Option | What it means |
|---|---|
| A. Measure first, then switch (recommended) | The owner (or the DBA) runs the read-only measurement from `docs/blackbox/BL-810-822-footprint.md` ("Measure on a live instance before enabling") in SSMS and sends the numbers. If the scan is slow or heavy, do BL-812 first. Then the owner types the go for `blackbox.sqlprofileset profile deep`. |
| B. Switch to Deep now and watch | Faster, but a heavy scan on a production server is found out by the customer. |
| C. Prove on a sandbox SQL Server only | Safe, but not the real data path the owner asked for; UK-01 stays unproven. |

Why A: no remote write happens without the owner's own typed message, and nothing heavy runs before the cost is known. Blocks: P-08 (live proof), BL-791 and BL-808 ticks.

## D-4 Query text in the Top statements panel

R1: "Query text optional and off by default". The text is recorded only when the owner switched it on (`sql.queryText`, scrubbed), but nothing reads it back, so no screen shows it.

| Option | What it means |
|---|---|
| A. Never shown in this panel in this release (recommended) | Hash, plan fingerprint and numbers only. No code reads `qtext` back, so there is nothing to leak. A follow-up backlog item adds "show text behind a click" after the security record. |
| B. Show the scrubbed text behind a click when the switch is on | Needs a `qtext` read-back (new decoder, size caps, the scrubber re-applied at read time), a click-to-reveal control, a first-time-reader warning, and the security record to clear it first. Same text goes to CLI, MCP and Code mode, or the doors say "text is shown in the window only". |

Why A: the item text allows it but the review that must clear text (FID-10 and DEV-8 in `docs/prototypes/fidelity/`) is open, and Redgate and Datadog show how risky an always-on text view is. Blocks: P-05 and P-06 copy (a "text is off" line), and a new packet if B.

## D-5 Pick candidates by recent change in the SQL (the BL-816 limit)

Today the SQL picks the top 51 by lifetime CPU (`extras_qhash.go:48`), so a statement that only just got hot may be missing until it climbs. Everything after that already ranks by change.

| Option | What it means |
|---|---|
| A. Leave the SQL as it is, say so in the panel (recommended for rc.84) | One plain sentence: "the heaviest statements overall are watched; one that only just started may take a few minutes to appear". |
| B. Change the ORDER BY to CPU per second of plan age (`creation_time`), same single statement, same 51 rows | Surfaces young hot plans. It is a heuristic, a new text for the allowlist, a lint fragment and a review addendum. Needs live data to show it helps. |
| C. A second statement for "recent plans" | More load: breaks BL-816's own budget (zero extra statements). Not recommended. |

Why A: B should be decided from UK-01 numbers (packet P-04 waits for them). Blocks: P-04 only.

## D-6 What do we call a plan change?

The recorder sees the plan cache, not the plan history. A second plan fingerprint for a statement can appear because a plan changed, because the cache dropped and rebuilt a plan, because a pair rose into the top 51, or because the older recording had no fingerprint. Only Query Store can say "the plan really changed", and it needs rights the grant does not have.

| Option | What it means |
|---|---|
| A. Say "a new plan was seen" and show both fingerprints (recommended) | Honest. Marker text: "New plan seen for statement 0x1A2B at 14:05". |
| B. Say "plan changed" | Shorter, but wrong in the cases above. |
| C. Add Query Store reads | Real plan history, but needs `VIEW DATABASE PERFORMANCE STATE` per database and a new collector. Out of scope without the owner's go (BL-794 area). |

Why A: it is true on the real data path and does not need a new right. Blocks: P-01 (field name `planSeen`), P-05 copy, P-06 copy. The R1c requirement text says "plan changes"; the owner's answer decides whether A satisfies it.

## Waits for prototype (BL-1011), not asked here

- Where the Top statements panel sits (a drawer from the chart, a tab beside "What happened", or a card under the SQL lines), and how a click on a deadlock marker jumps to it.
- Columns and their order (hash, CPU, time, reads, runs, plans) and the default sort label; whether "Total in range" is a toggle.
- How many rows show before "show more" (the data allows 20).
- The words on the first screen (for example "2 deadlocks and 1 new plan in the last hour") and the four "no data" reasons.
- Marker colours and shapes for `deadlock` and `deadlock-seen`, and how they read at 390 px.
