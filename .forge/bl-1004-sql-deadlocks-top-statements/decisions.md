# BL-1004 decisions for you (SQL deadlocks, plan changes and top statements)

Reply in chat as `BL-1004 D-3 A`, or `BL-1004 all recommended`. You do not need a message id or a date; Forge clarify (the step where your answer is written into this file) records the time. You only answer in chat.

Each decision is tagged **Kind: Choice** (it changes what you see or can do, what is stored, or is hard to undo) or **Kind: Confirm** (a technical default you can accept with "go ahead"). The last item, the prototype approval, is a **Gate**. Recommended answers are marked. The packets in `plan.md` assume the recommended option. If a decision is still `open` when a build step starts, the builder builds the recommended option and says so in the PR; a packet that needs your answer says so in its Depends on.

## Words used here

- **The RC Agent team's requirements document** (a PDF) numbers its requirements R1, R2 and so on; "R1b" and "R1c" are parts b and c of requirement 1 (deadlocks, and plan changes with top statements).
- **Blackbox**: the small recorder program on a server. It writes the recording files that Unravis draws as charts.
- **UK-01**: BG-SRV-UK-01, the Live web server used to prove things on real data.
- **Deep**: a heavier SQL recording setting. It reads a SQL Server log file once an hour (for exact deadlock times) and a list of busy statements every 5 minutes. The lighter settings keep only a count of deadlocks. UK-01 is on the "everything" setting today; that does not include Deep.
- **Deadlock**: two SQL sessions that wait for each other; SQL Server stops one of them.
- **Statement code (hash)**: a short code (`0x` and 16 characters) that SQL Server gives each statement shape. It is not the statement's text.
- **Plan**: the way SQL Server decides to run a statement. A plan code is a short code for that way.
- **The doors**: the three ways other than the screen to get the same answer: the command line (CLI), the AI tool (MCP) and Code mode.
- **A remote write**: any change made on a Live server. It happens only after you type the message yourself in chat; an agent never does it alone.
- **SSMS**: Microsoft's tool for looking at a SQL Server.
- **BL-1011**: the one meeting where you look at every new screen (the prototype) and approve it.
- **rc.84, rc.85**: release candidate numbers 84 and 85 of Unravis.

## D-1. Where does the "object name" come from?
Kind: Choice

The RC Agent team asks for "a stable query hash and object name (procedure/function)". Today no procedure or function name is recorded anywhere. Do you want this release to show statement codes only, or also procedure names?

| Option | What you see and pay |
|---|---|
| A. Statement code and plan code only in this release | The panel shows a short label such as "Statement 0x1A2B..." and the numbers, with one line saying procedure names are not recorded yet. Costs nothing on the server. A short design note prepares B or C for a later security review. |
| B. Also list procedure names | The panel can show "top procedures" as a second list beside the statements, not matched to statement codes (matching is C). SQL Server may hide some names from Unravis's read-only SQL login, so UK-01 may show blanks. Adds one new read of SQL Server and needs a security review first. |
| C. Match each statement code to its procedure | Shows "this statement belongs to procedure X". The recorder reads more on the SQL Server every 5 minutes; it needs a security review, a measurement first and an exception to the rule that bans reading statement text. |

Fact (corrected 2026-12-22 after review): a statement can be matched to its procedure in two ways, both drafted in `docs/blackbox/BL-1004-object-name-design.md`: through SQL Server's text function (option C there), or through the plan handle, which Microsoft's procedure view shares with the statement view, and `sys.dm_exec_plan_attributes`, which gives the object and database ids without the text function (option D there). Both read the whole plan cache, need an exception in the SQL safety check (the text function for C, the `_handle` ban for D) and the security review. B, C and either matching way all write procedure names into the recording, which needs your go.

Recommended: **A**. Your rule is no new collector without your go, and B and C each add a SQL read and a rights question. One read-only check on UK-01 can settle the rights question before anyone chooses.
Blocks: only the design note about procedure names; nothing else waits. (P-03; B or C would become a new build step after the security review record exists)
If you do not answer: A is built in rc.84 (statement codes only, no procedure names). Changing later costs a new build, and a security review if you pick B or C.
Your answer: round 4 page option B (match each top statement to its procedure; this file's option C): record procedure ids for the top statements and send names to every door. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for). This differs from the option the plan assumed: the packet that builds it updates spec.md and plan.md first.

## D-2. Which source draws the deadlock marker on the timeline?
Kind: Confirm

The marker uses both sources without counting a deadlock twice (the exact time from the hourly log read where it exists, otherwise a softer marker from SQL Server's own deadlock counter at the time of the reading, which is the only source that works on UK-01 today); say `BL-1004 D-2 B` for the counter only or `D-2 C` for the log only.
Blocks: the rule against double counting and the words on the marker. (P-01, P-07)
If you do not answer: both sources are used, as written. Changing later costs a new build.
Your answer: A, with one change: deadlock marks use both sources without counting one twice; the counter mark says roughly how many deadlocks it stands for and is hidden only when exact log times account for all of them. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for). This differs from the option the plan assumed: the packet that builds it updates spec.md and plan.md first.

## D-3. Turn Deep on at UK-01 for the live proof, and when
Kind: Choice

UK-01 is on the "everything" setting. "Deep" is a heavier SQL setting that adds the hourly log-file read and the five-minute list of busy statements. Switching UK-01 to Deep is a remote write. The hourly log read can be small (20 MB) or large: Microsoft says Standard and Enterprise editions keep up to 10 files of 100 MB, so one read could cover up to 1 GB, against today's limit of 5 seconds per read (the planned fix, BL-812, is not done).

| Option | What you see and pay |
|---|---|
| A. Measure first, then switch | Your step: ask your SQL administrator to open SSMS on the UK-01 SQL Server and run a short list of read-only checks that I will give you (nothing is changed), and send you the results. Paste the results here. If the hourly log read is slow or large, I fix that first (BL-812). Only then you type "switch UK-01 to Deep". If you never do, Deep stays off. |
| B. Switch to Deep now and watch | Faster. A heavy read on a production server would be found out by the customer. |
| C. Prove it on a test SQL Server only | Safe, but not the real data path you asked for. UK-01 stays unproven. |

Recommended: **A**. No change happens on a Live server without your own typed message, and nothing heavy runs before the cost is known.
You will need to: (1) ask your SQL administrator to run the read-only checks and paste the results in chat; (2) later, type "switch UK-01 to Deep" yourself; (3) type the rollback message too if anything turns out heavy.
Blocks: the live proof on UK-01 and the ticks for BL-791 and BL-808. Everything else goes on. (P-08)
If you do not answer: nothing is switched on at UK-01. The deadlock counter is proven live (it already records), the Deep-only parts (exact deadlock times and the Top statements numbers) stay unproven on live data and unticked, and I say so plainly in the live-check file. Changing your mind later costs nothing but time.
Your answer: A Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XH7HXFko8cwq9u56fuhUwaDi, decision page ws3 round 1). UK-01 switches to Deep only on the owner's own typed message.

## D-4. May the Top statements panel ever show the SQL query text?
Kind: Choice

"Query text optional and off by default" is what the RC Agent team asks. Query text is the actual wording of the SQL, which can hold names and values. The recorder stores it only when you switched the text setting on (and then scrubbed), but nothing reads it back, so no screen shows it.

| Option | What you see and pay |
|---|---|
| A. Never shown in this panel in this release | Statement code, plan code and numbers only. Nothing reads the stored text back, so there is nothing to leak. A follow-up item can add "show text behind a click" after the security review record. |
| B. Show the scrubbed text behind a click when the text setting is on | New read-back code with size limits, scrubbing applied again, a click-to-reveal control, a warning for a first-time reader, and the security review record first. The command line and AI tools either show the same text or say "text is shown in the window only". |

Recommended: **A**. An earlier review of showing query text is still open, and an always-available text view is risky.
Blocks: a "text is off" line in the panel; B would be a new build step. (P-05, P-06)
If you do not answer: A is built in rc.85 with the screens (no text anywhere, one line saying text is off). Changing later costs a new item and a new build.
Your answer: round 4 page option B: scrubbed query text on every door after an independent review (the round 4 page also says after BL-1211 H10's protection). Note: CLAUDE.md's rule that no statement text leaves the recorder's machine must be updated in the same change, with the owner's word. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for). This differs from the option the plan assumed: the packet that builds it updates spec.md and plan.md first.

## D-5. Pick the watched statements by recent change in the SQL
Kind: Confirm

The recorder keeps watching the 51 statements that used the most CPU overall, and the panel says in one sentence that a statement that only just became heavy may take a few minutes to appear; say `BL-1004 D-5 B` only if you want the watched list ordered by "busiest for its age", which needs UK-01 numbers and a security review first.
Blocks: only the "statements picked by recent change" part. (P-04, built only if you say B)
If you do not answer: nothing about the SQL read changes; the one-sentence note is shown. Changing later costs a security review and a new build.
Your answer: A new option (split list): 25 places by total CPU, the rest by CPU per minute since cached (the round 4 page also sets a 5-minute floor), measured in the UK-01 read-only checks before use; falls back automatically to today's list (the 50 with the most total CPU) with the panel sentence reworded, if the measurement shows a real cost. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for). This differs from the option the plan assumed: the packet that builds it updates spec.md and plan.md first.

## D-6. What do we call a plan change?
Kind: Choice

The RC Agent team's text says "plan changes". Is "A new plan was seen" good enough for them, or do you need exactly "plan changed"? The recorder sees SQL Server's plan cache, not its plan history. A second plan code for a statement can appear because the plan really changed, because SQL Server dropped and rebuilt a plan, because the statement just rose into the watched 51, or because an older recording had no plan code. Only Query Store (SQL Server's own history feature) can say "the plan really changed"; it needs extra rights on every database and a new collector.

| Option | What you see and pay |
|---|---|
| A. Say "A new plan was seen" and show both plan codes | Honest. Marker text: "New plan seen for statement 0x1A2B at 14:05". |
| B. Add Query Store reads | Real plan history, but extra rights on every database and a new collector, which waits for your go. |

Considered and ruled out: saying "plan changed". It is shorter but wrong in the cases above.
Recommended: **A**. It is true on the real data path and needs no new right.
Blocks: the field name and the panel and marker words. (P-01, P-05, P-06)
If you do not answer: A is built ("A new plan was seen"). Changing later costs a new build, and a new collector if you pick B.
Your answer: A: call it "A new plan was seen" and show both plan codes. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHUiZw1FzDVFPtdnVd1soVn9, decision page ws3 round 2).

## D-7. Accept the plan-cache read of the SQL recorder (security finding F-02), Deep only
Kind: Choice

Added 2026-12-08 from the security review record `docs/blackbox/BL-810-822-security-review-record.md` (finding F-02, question Q8, condition 3 of "Conditions before Deep is turned on anywhere"). On 2026-11-13 an Opus review rejected query-statistics deltas for BL-102 (`docs/research/blackbox-sql-security-review.md` line 11: "scans the whole plan cache"). The recorder's `bb:qhash` read (BL-822) reads `sys.dm_exec_query_stats` every 5 minutes: it groups the whole plan cache and only the reply is capped at 51 rows. The review record says it is acceptable only with conditions and only after you accept the reversal in writing.

| Option | What you see and pay |
|---|---|
| A. Accept it in Deep mode only, with five guard rails | The qhash read may run in Deep mode. Guard rails: (1) Deep only, never in a default or Everything profile; (2) measured on the target server under comparable load before Deep is chosen; (3) switched back off if the measured CPU or reads are not small against the server's load; (4) no change of cadence or cap without a new footprint record; (5) your written acceptance recorded beside BL-102 (done by this answer). |
| B. Keep the 2026-11-13 rejection | The Top statements numbers and the plan-seen marker would have no data. BL-1004 P-01 and P-02 would need a different source. |

Recommended: **A**. It is the only source of the Top statements numbers and it is bounded and off by default.
Blocks: nothing in the build; it is condition 3 before Deep is turned on anywhere.
If you do not answer: Deep stays off everywhere and the Top statements numbers stay unproven on live data.
Your answer: A Status: answered (2026-12-08).
Owner answer (2026-12-08): A. Accept the plan-cache (qhash) read in Deep mode only, with the five guard rails. The reversal of the 2026-11-13 BL-102 rejection is recorded.
What changed: Reversal noted beside the rejection (docs/research/blackbox-sql-security-review.md and BL-102 in docs/BACKLOG.md) and in the security review record (finding F-02 is accepted by owner). Guard rails 1, 2, 3 and 4 and the other conditions (the live measurement, D-3 A and the owner typed switch on UK-01) still stand: this answer does not switch Deep on anywhere. BL-1004 P-00, P-01, P-02, P-04 and P-08 now say so.

## Prototype approval (BL-1011 round)
Kind: Gate

Your step: in the BL-1011 meeting, look at the prototype of the Top statements panel and the deadlock markers (one prototype, id `bl-1004-sql-top`) and say "approved" or what to change. Until you do, these three screen pieces are not built. The command-line, AI tool and Code mode answers are built and work without it.
Blocks: all three screen pieces of this item. (P-05, P-06, P-07)
If you do not answer: the screens are not built; the doors, the security review record and the live proof of the counter go on.
Your answer: ____ Status: open

## Waits for prototype (BL-1011), not asked here

- Where the Top statements panel sits (a drawer from the chart, a tab beside "What happened", or a card under the SQL lines), and how a click on a deadlock marker jumps to it.
- Columns and their order (Statement, CPU time, Total time, Disk reads, Times run, Plans seen) and the default sort label; whether "Total in range" is a toggle.
- How many rows show before "show more" (the data allows 20).
- The words on the first screen (for example "2 deadlocks and 1 new plan in the last hour") and the four "no data" reasons.
- Marker colours and shapes for `deadlock` and `deadlock-seen`, and how they read at 390 px.
