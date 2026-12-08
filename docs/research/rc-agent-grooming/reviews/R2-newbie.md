# R2 newbie review (fresh reader, round 2)

Reader: an investigator who knows nothing about Unravis internals. Files read: the ten `decisions.md` files (BL-1002 to BL-1010, BL-1012) and the `## Goal` section of each `context.md`. Nothing else.

Kind column: **Choice** = a real owner call (changes what you see, what you can do, or what is hard to undo). **Confirm** = a technical or already-decided default; a first-time owner has no basis to choose; could move to "I will proceed unless you object". **Gate** = approve a prototype. **+step** = answering also leaves you a task on a Live server or with another person (see R2N-03 to R2N-09).

## Count

- Open decisions written as D-n: **52** (BL-1002: 5, BL-1003: 4, BL-1004: 6, BL-1005: 3, BL-1006: 4, BL-1007: 5, BL-1008: 5, BL-1009: 6, BL-1010: 10, BL-1012: 4).
- Plus **2** explicit prototype-approval gates written as open items (BL-1004, BL-1005). Every UI item also needs its prototype approved in the one BL-1011 round.
- Plus **1** decision that does not exist yet: the BL-1009 disk number ("Number to approve later", BL-1009 D-1).
- Table below: **54 rows** (52 + 2 gates).
- Of the 52: **28 are real choices, 24 are confirmations or technical defaults.**

## Decision table (the owner's decision list)

| # | Item | D-n | Plain question | Recommended | Blocks what | Kind |
|---|---|---|---|---|---|---|
| 1 | BL-1002 IIS log chart | D-1 | When a website has no line on the IIS chart, do you want the recorder changed so the chart can say exactly why (needs a recorder update on each Live server), or one fixed sentence for everyone? | A: change the recorder, show the fixed sentence on servers not yet updated | The recorder change, the site lines, and the wording of the "no line" card | Choice +step |
| 2 | BL-1002 | D-2 | Add a tick box "IIS request logs (numbers only)" in What to record, so you can switch log reading off from the screen? | A: yes, default on | The What to record picker entry | Choice |
| 3 | BL-1002 | D-3 | To get real IIS numbers for the prototype: first read what UK-01 already records and ask you for a server update only if numbers are missing, or do you send the update message now? | A: read first | The read of UK-01, then the prototype | Choice +step |
| 4 | BL-1002 | D-4 | Should the chart say "requests counted in each reading of about N seconds" (as recorded), or convert to requests per minute? | A: as recorded | Chart labels and axis words | Confirm |
| 5 | BL-1002 | D-5 | When IIS log reading was switched off, show plain words with no times, or exact "switched off 09:00 to 11:30"? | A: plain words (B only as its own later item) | The sentence shown for those stretches | Confirm |
| 6 | BL-1003 IIS queue chart | D-1 | Show the per-pool waiting lines and the machine-wide waiting numbers on two cards, or on one card? | A: two cards | Card and line names, prototype | Choice |
| 7 | BL-1003 | D-2 | Confirm: the "0 is normal in Integrated mode" note stays on the ASP.NET line only, not on the pool lines. | Confirm (no change needed) | Nothing hard | Confirm |
| 8 | BL-1003 | D-3 | When no request is waiting, should "oldest waiting request" show as a gap with the words "No line here: nothing was waiting", or as a zero? | A: gap with words | Label wording, prototype, card | Confirm |
| 9 | BL-1003 | D-4 | On the Investigation timeline, keep one lane for the busiest app pool, or one lane per pool? | A: one lane, busiest pool | The timeline lane | Confirm |
| 10 | BL-1004 SQL deadlocks and top statements | D-1 | Accept that this release shows statement codes only and says procedure names are not recorded, or also record procedure names (new SQL read, security review)? | A: codes only | The design note for procedure names only | Choice |
| 11 | BL-1004 | D-2 | Where should a deadlock marker on the timeline come from: both the hourly log read (exact time) and SQL's own counter (reading time), only the counter, or only the log? | A: both, without double counting | The marker rule and marker words | Confirm |
| 12 | BL-1004 | D-3 | Turn on the heavier "Deep" SQL recording at UK-01 for the live proof: measure first (you or your SQL administrator run read-only checks, then you type your go), switch now, or test only on a test SQL Server? | A: measure first | The live proof on UK-01 and ticking BL-791, BL-808 | Choice +step |
| 13 | BL-1004 | D-4 | May the Top statements panel ever show the SQL query text? | A: never in this release | The "text is off" line; a new item if B | Choice |
| 14 | BL-1004 | D-5 | Leave the way the recorder picks which statements to watch as it is, and say so in one sentence on the panel, or change the ordering? | A: leave it, say so | The "statements picked by recent change" part only | Confirm |
| 15 | BL-1004 | D-6 | Are the words "A new plan was seen" good enough for a plan change, or do you need the real "plan changed" (needs SQL Query Store reads, new rights, a new collector)? | A: "A new plan was seen" | Field name, panel words, marker words | Choice |
| 16 | BL-1004 | gate | Do you approve the Top statements and deadlock marker prototype (`bl-1004-sql-top`) in the BL-1011 round? | Your call after seeing it | All three screen pieces of BL-1004 | Gate |
| 17 | BL-1005 Coverage screen | D-1 | On the Coverage table, should events and crash dumps count as fresh whenever the recorder is alive, while the other kinds (SQL, IIS and so on) show "Behind by N minutes" when their own newest record is more than 5 minutes older? | A: yes | The published answer and the Coverage route (merge) | Choice |
| 18 | BL-1005 | D-2 | Should the table always list all seven kinds of data, writing "Not recorded" for a kind that was never recorded, or only list recorded kinds? | A: always all seven | The published answer and the Coverage route | Choice |
| 19 | BL-1005 | D-3 | Name the first-time column "First in the last 24 hours" plus one line "keeps data back to ...", or get a true first-ever time (recorder change)? | A: 24 hours plus the retention line | Prototype columns and the Coverage screen | Confirm |
| 20 | BL-1005 | gate | Do you approve the Coverage prototype (`blackbox-coverage`) in the BL-1011 round? | Your call after seeing it | The three Coverage screen pieces | Gate |
| 21 | BL-1006 Bulk add sources | D-1 | Accept that only 8 sources can be open at once, so "the agent's list shows every Live database" becomes "saved and readable by the agent", and you tell the RC Agent team? | A: accept and tell them | The wording of requirement R6 and one live-proof step | Choice +step |
| 22 | BL-1006 | D-2 | Bulk list in JSON only, with "Download an example" and "Start from my saved connections", or also CSV? | A: JSON only | The request shape; no CSV code | Confirm |
| 23 | BL-1006 | D-3 | If 3 of 30 rows are refused, may Save still save the other 27 ("Save 27, skip 3"), or must every row pass first? | A: save the valid ones | The Save button words and one test | Choice |
| 24 | BL-1006 | D-4 | Build a way to remove saved sources, or not now (the screen says how to take one away today)? | A: not now | The wording of one "saved" sentence | Choice |
| 25 | BL-1007 AI-readable mark | D-1 | To let the AI agent read a saved connection: the screen prepares a command that an administrator pastes into a terminal (no switch in the window), or a real switch that opens the Windows administrator prompt? | A: prepared command | The whole screen design | Choice |
| 26 | BL-1007 | D-2 | One saved connection can allow only one database and collection, so 30 sources need 30 saved connections (limit 40). Accept this? Please also confirm your 30 sources are, or will be, on separate saved connections. | A: accept | The card wording and the live proof | Choice +step |
| 27 | BL-1007 | D-3 | Tick several connections and copy one block of commands to paste once, or one connection at a time? | A: tick several | The panel design | Confirm |
| 28 | BL-1007 | D-4 | Show "Allowed on 8 Dec 2026, 14:02 UTC (change 5)" only, or also the administrator's name (needs a key keeper change and review)? | A: date and change number only | Nothing in the first wave | Confirm |
| 29 | BL-1007 | D-5 | When the panel opens, tick none of the eight reads (you or the administrator choose), or tick all eight? | A: none ticked | The panel wording | Choice |
| 30 | BL-1008 Windows service state | D-1 | Which Windows services are watched by default: IIS, SQL Server plus SQL Agent, Redis or Memurai, Mongo and the Unravis services (A); A plus SQL Browser, MSDTC and Salt minion (B); only your strict list without SQL Agent (C)? | A | The default list in the recorder | Choice |
| 31 | BL-1008 | D-2 | Add a service by its exact name only, or also allow a name ending in `*` (prefix)? | A: exact names only | Service-name checking and the add command | Confirm |
| 32 | BL-1008 | D-3 | Record every watched service in every reading (about 2.4 MB a day, estimated), or only changes plus one row a minute? | A: every reading | The recorded shape and the series code | Confirm |
| 33 | BL-1008 | D-4 | Also record the stop code Windows gives when a service stops (shows crash versus planned stop)? | A: yes | Recorder fields, series, descriptions | Choice |
| 34 | BL-1008 | D-5 | May the AI agent see service names like W3SVC when it reads a server's recording directly? | A: yes, safe characters only | The direct-read part (P-07) | Choice |
| 35 | BL-1009 Fast paths | D-1 | Who builds the per-minute summaries: the recorder when each hour closes (needs a recorder update on each Live host), the reader on first read, or only the dashboard cache? And later you approve a disk number. | A: recorder | The summary packets and their merge | Choice +step |
| 36 | BL-1009 | D-2 | What may the caller ask for, and what is the default: raw, auto, or 1 to 60 minutes (A); only raw and minute (B); default raw (C)? | A: auto default | Tool texts and two requirements | Confirm |
| 37 | BL-1009 | D-3 | When one read is too big, build now a "still reading, ask again" ticket, wait for another item (BL-388), or none? | A: build now | The ticket store packets | Confirm |
| 38 | BL-1009 | D-4 | The requirements PDF also asks for per-minute audit summaries and two audit comparisons at once. Build neither now and measure first? | A: neither now | Nothing now; maybe a new item later | Choice |
| 39 | BL-1009 | D-5 | Should Unravis cut a long list of audit sources into groups of 8 for the agent, or leave that to the agent? | A: Unravis cuts into groups of 8 | The audit batching packets | Confirm |
| 40 | BL-1009 | D-6 | Keep per-process lists out of the per-minute summary (chart says "Zoom in for the process list")? | A: keep them out | Summary size | Confirm |
| 41 | BL-1010 Central pull | D-1 | Show the two new screen pieces ("Keep this computer up to date", "Pulled from this computer") in the same prototype round as the others? | A: yes, one prototype | All screen packets | Confirm |
| 42 | BL-1010 | D-2 | Which Live servers get pulled, and who widens the Salt permission: UK-01 first then one server at a time (A), a whole group of servers now by pattern (B), or a narrower Salt command after a security review (C)? | A | The live proof on any server except UK-01 | Choice +step |
| 43 | BL-1010 | D-3 | Raise the limit of 20 computers per saved Salt server to 60 (the master has 27), keep 20 and save the master twice, or no limit? | A: 60 | The saved-server limit | Confirm |
| 44 | BL-1010 | D-4 | Keep a computer up to date only while Unravis is open (A), or also when nobody is signed in by giving the Salt password to a background account (B)? | A: only while open | The scheduler | Choice |
| 45 | BL-1010 | D-5 | How far back to pull and how long to keep old files on this PC: 30 days and keep 30 more days after the server drops a file (A), 7 and 7 (B), or you type days per computer (C)? | A, with C as an editable field | The starting numbers and the local clean-up | Choice |
| 46 | BL-1010 | D-6 | If a saved Blackbox already has the same name as the pulled copy, name the new one "BG-SRV-UK-01 (pulled copy)", or ask you each time? | A: rename the new one | The save step | Confirm |
| 47 | BL-1010 | D-7 | Leave the old time-stamped saved Blackboxes and offer "Remove old pulled copies" (A), or rename and merge them automatically (B)? | A: leave and offer remove | The clean-up button | Confirm |
| 48 | BL-1010 | D-8 | For scheduled pulls only, change the text sent to the server so it runs at low priority with a pause between pieces (A); do it for all pulls (B); or limit only our own side (C)? | A, after the security review | The server-side command text | Choice |
| 49 | BL-1010 | D-9 | Put "Pulled from X, last pulled 12 min ago" on the saved Blackbox row and the status pop-up (A), on the step 9 host card (B), or both (C)? Decided in the prototype round. | A | Which screen file is edited | Confirm |
| 50 | BL-1010 | D-10 | If you lower the number of days, should the app first tell you how many files and GB will be removed from this PC and ask you to confirm? | A: yes | The settings screens and the command | Choice |
| 51 | BL-1012 Ranked answers | D-1 | In the agent's ranked list, put first the figure that started changing earliest (A), the one that changed most (B), or give two lists (C)? | A: earliest | The order rule and the saved example answers | Choice |
| 52 | BL-1012 | D-2 | What counts as "normal" for a figure: the quiet first quarter of the same window (A), a second window the caller gives (B), or the same length of time just before (C)? | A | One input if changed later | Confirm |
| 53 | BL-1012 | D-3 | Which figures may appear in the list: every figure the answer holds (A), or only the groups the caller asked for (B)? | A | The input set | Confirm |
| 54 | BL-1012 | D-4 | Should the ranked list be on only when the agent asks for it (A) or always on (B)? | A: only when asked | Tool text and the contract wording | Confirm |

Not counted but silently decided (BL-1012, "Not asked, decided in the spec"): list capped at 10; words "changed first" and "changed most"; both rises and falls count; no screen. See R2N-27.

## Findings (most important first)

### R2N-01. No item says what happens if you do not answer, or answer late, per decision
- File: all ten files; example `.forge/bl-1004-sql-deadlocks-top-statements/decisions.md`
- Quote: "If a decision is still `open` when a packet starts, the builder builds for the recommended option and says so in the PR body."
- Why: this is builder talk. An owner reads: "if I do nothing, what do I get, by when, and what does changing later cost?" That is not stated per decision. Several recommendations are hard to reverse (recorder updates on Live servers, key keeper format, a published answer shape), others are cheap.
- Replacement (put under each decision, one line): "If you do not answer: the recommended option (A) is built and shipped in rc.84. Changing your mind later costs: <one of: nothing / a new build / an update on every Live server>." And one line in each file header: "Reply in chat as `BL-1004 D-3 A`, or `BL-1004 all recommended`. You do not need a message id or a date."

### R2N-02. Owner has no quick way to answer; the answer format asks for a message id and UTC time
- File: `.forge/bl-1004-sql-deadlocks-top-statements/decisions.md` (same in 1005, 1007)
- Quote: "Owner answer: ____ (message id, UTC time)"
- Why: a non-programmer does not have a message id. The files also disagree (1004/1005 ask message id and UTC time, others ask a date).
- Replacement: "Your answer: ____ (type A, B or C in chat; Forge clarify records the time)". Use the same line in all ten files.

### R2N-03. BL-1002 D-1 hides a change on every Live server inside a "Cost" cell
- File: `.forge/bl-1002-iis-log-chart/decisions.md`
- Quote: "Recorder change, a few bytes per sample, needs a new recorder build on each server before the reason shows there."
- Replacement: "Option A means updating the recorder program on every Live server where you want the exact reason. Each update is a change on a Live server, so it happens only after you type 'update <server name>' in chat. A server that is not updated yet shows B's fixed sentence."

### R2N-04. BL-1004 D-3 hides a job for you or your SQL administrator in a table cell
- File: `.forge/bl-1004-sql-deadlocks-top-statements/decisions.md`
- Quote: "You, or the person who manages that SQL Server, run the read-only measurement in SSMS (the list "Measure on a live instance before enabling" in `docs/blackbox/BL-810-822-footprint.md`) and send the numbers."
- Replacement: "Your step: ask your SQL administrator to open SQL Server Management Studio on the UK-01 SQL Server, run the read-only checks I will give you (a short list, nothing is changed), and send you the results. Paste the results here. If the hourly log read is slow or large, I fix that first. Only then you type 'switch UK-01 to Deep'. If you never do, Deep stays off and the Top statements panel is proven on a test SQL Server only (not live data)."

### R2N-05. BL-1006 D-1 hides "tell the RC Agent team" and speaks about "he"
- File: `.forge/bl-1006-bulk-add-sources/decisions.md`
- Quote: "**Who tells whom:** he tells the RC Agent team that R6 changed (Unravis sends no message)."
- Replacement: "Your step: tell the RC Agent team that requirement 6 now means 'every Live database is saved and the agent may read it', not 'every Live database is in the agent's list of open sources'. Unravis does not send this message for you."

### R2N-06. BL-1010 D-2 hides a request to the Salt administrator
- File: `.forge/bl-1010-central-pull/decisions.md`
- Quote: "A. UK-01 first. Prove the whole path. Then you (or the person who runs the Salt master) give the same permission one server at a time (recommended)."
- Replacement: "A. UK-01 first. Later, for each further server, you ask the person who runs the Salt master to let account `rcagent` run commands on that server. Unravis cannot do this. Until they do, that server cannot be pulled."

### R2N-07. Hidden owner tasks inside "Done when" sentences (goal sections)
- BL-1002 `context.md`: "the owner's own read of a log file for one minute matches the card within one request" . Replacement: "Your task: open one IIS log file on UK-01 for one chosen minute, count the requests, and tell me the number. I compare it with the card; they must differ by at most 1 request."
- BL-1004 `context.md`: "the owner's own confirmation of the deadlock count". Replacement: "Your task: read the deadlock count from SQL Server yourself, or ask your SQL administrator, and tell me. I compare it with the chart."
- BL-1005 `context.md`: "on BG-SRV-UK-01 when the Salt reader is allowed again (owner step). Stop-a-recorder proof is an owner step (a write)". Replacement: "Your steps: (1) ask the Salt administrator to allow the read on UK-01 again. (2) Only if you want the 'stopped recorder' proof: type 'stop the recorder on <server>' in chat. This stops recording on that server until it is started again."
- BL-1006 `context.md`: "After his own typed go (`--yes` is owed under BL-992), Save writes the links". Replacement: "Your step: type 'go save the list' in chat before the first real Save."
- BL-1007 `context.md`: "After the owner (an administrator, in his own elevated terminal) runs the command the screen prepared". Replacement: "Your step: open a terminal with 'Run as administrator', paste the command the screen shows, then press 'I ran it'."
- BL-1008 `context.md` done-when item 2: "done by the owner on a test service, see plan step W2". Replacement: "Your step: on a test service (not a real one), stop it and start it once, and type the time you did each in chat."
- BL-1002 D-3 table, option A: "you say 'update UK-01 recorder' in your own words". Replacement: "Your step, only if the numbers are missing: type 'update the recorder on UK-01'."

### R2N-08. The prototype gates are written for a builder, not the owner
- File: `.forge/bl-1004-sql-deadlocks-top-statements/decisions.md` (same in 1005)
- Quote: "A UI builder checks this line before starting; if it says `open`, the builder stops."
- Replacement: "Your step: in the BL-1011 meeting, look at the prototype and say 'approved' or what to change. Until you do, these screens are not built. The command-line, AI tool and Code mode answers are built and work without it."

### R2N-09. Third person "the owner" / "he" in files you are meant to answer
- Files: 1002, 1003, 1006, 1007, 1010, 1012 `decisions.md`
- Quote: "he tells", "the owner's text is explicit", "What he sees" (1006, 1007 table headers).
- Replacement: use "you" everywhere ("What you see"). Mixed voice makes you unsure which lines are yours.

### R2N-10. Packet ids, requirement ids and file paths in the "Blocks" lines
- File: all ten files
- Quotes: "Blocks: P-14 and P-04 (recorder and series lines)" (1002 D-1); "Blocks: the label wording in P-02, the prototype P-05, P-06 and P-08." (1003 D-1); "Blocks: REQ-010, REQ-021, the tool texts." (1009 D-2); "Blocks the Save-button copy and the e2e title `UIT-BL1006-04`" (1006 D-3).
- Replacement pattern: "What waits for your answer: <plain thing>. Everything else goes on." (see the "Blocks what" column in the table above for the wording).

### R2N-11. Unexplained requirement and document names: R1, R3, R4, R6, R7, R8, "the PDF", "the item text"
- File: 1005 D-1 "as the item text says", 1005 "Requirement R7", 1006 D-1 "Requirement R6 says", 1009 D-2 "the PDF (`resolution (1-60 min)`, line 168)", 1012 D-1 "The PDF asks for ... (lines 169, 192)".
- Replacement: define once in each header: "The RC Agent team's requirements document (a PDF) numbers its requirements R1, R2, ... R12. 'R6' is requirement 6." And replace "lines 169, 192" with the plain request: "the PDF asks the answer to show 'what moved first'".

### R2N-12. BL-1009 D-1 asks two decisions at once and leaves the second one unspecified
- File: `.forge/bl-1009-fast-paths/decisions.md`
- Quote: "Two parts. Decision now: which program builds the summaries. Number to approve later: how much disk they use. That number does not exist yet."
- Replacement: "Decision now (D-1): who builds the summaries. Decision later (D-1b): how much disk they may use. You will see the measured number before any summary packet is merged; if you do not answer, nothing about disk is merged." Also state in the A row: "Each Live host needs a recorder update; each update is a change on a Live server and needs your typed message."

### R2N-13. "For the builder" lines and source paths inside owner questions
- File: 1004 D-1 ("`lintApprovedFrom`, `internal/bbsql/allowlist.go`"), 1004 D-3 ("`blackbox.sqlprofileset -Name profile -FnArgs deep`"), 1004 D-4 ("`qtext` decoder in `internal/blackbox/sqlsamples.go`"), 1004 D-5 ("`ORDER BY` on CPU per second of plan age using `creation_time`"), 1005 D-2 ("`recorded: false`"), 1008 D-1 ("`internal/blackbox/facts.go:185`").
- Replacement: move all "For the builder" lines to `plan.md`; the decision file keeps only what you see and pay.

### R2N-14. "UNVERIFIED" and "[unverified]" shown to the owner without saying what they mean
- Files: 1007 D-2 ("`UNVERIFIED` today"), 1007 D-5, 1009 D-5, 1010 D-2 ("`[unverified]`"), 1009 context.
- Replacement: "Not checked yet. I will check it before building (for example by reading the code or one server)." And say who checks.

### R2N-15. BL-1004 D-6 hides a second question about the requirement
- File: `.forge/bl-1004-sql-deadlocks-top-statements/decisions.md`
- Quote: "The R1c requirement text says "plan changes"; the owner's answer decides whether A satisfies it."
- Replacement: "Question: the RC Agent team's text says 'plan changes'. Is 'A new plan was seen' good enough for them, or do you need exactly 'plan changed'? If you need 'plan changed', it needs SQL Query Store reads, extra rights on every database and a new collector, which waits for your go."

### R2N-16. BL-1008 D-5 cannot be restated in one plain sentence
- File: `.forge/bl-1008-service-state-recorder/decisions.md`
- Quote: "Today that reader hides all free text unless a special switch is given, and the Salt tool cannot give that switch."
- Reader's attempt: "Can the AI see names like W3SVC when it reads a server's recording directly?" What changes on screen: nothing; the AI's answer shows or hides the name.
- Replacement: "Question: When the AI agent reads a server's recording straight from that server, may it see the service name (for example W3SVC)? Today it sees every text field replaced by a placeholder. If you say no, it will read 'a service stopped' without saying which one."

### R2N-17. BL-1008 D-1 service list written as wildcard patterns
- File: `.forge/bl-1008-service-state-recorder/decisions.md`
- Quote: "`W3SVC`, `WAS` (IIS); `MSSQLSERVER` and every `MSSQL$<instance>`, ... `Redis`, `Redis*` and `Memurai*`; ..."
- Replacement: "IIS (two services), SQL Server and every named instance, SQL Server Agent, Redis or Memurai, MongoDB, and the three Unravis services. A service that is not installed on a server is simply not shown."

### R2N-18. BL-1008 D-3 uses "round" and estimates in KB
- Quote: "About 0.4 KB per round for 10 services, about 2.4 MB a day per host before compression (estimate, not measured ...)"
- Replacement: "Every reading (every 15 seconds) stores the state of every watched service: about 2.4 MB a day per server (my estimate, not measured yet). Option B stores less but cannot tell a gap from 'no change'."

### R2N-19. BL-1009 D-2, D-3, D-5, D-6 and BL-1012 D-2, D-3, D-4 are not owner choices
- File: `.forge/bl-1009-fast-paths/decisions.md` and `.forge/bl-1012-ranked-answers/decisions.md`
- Quote: "A. `raw`, `auto` (the default), or a whole number of minutes from 1 to 60 (recommended)" (1009 D-2); "Only when asked: the agent sets `rank: true` (the CLI uses `--rank`)" (1012 D-4).
- Why: they set the shape of a tool the AI agent calls. An investigator cannot weigh them. They remove clarity from the decision list (7 rows).
- Replacement: move to a section "I will proceed on these unless you object": "BL-1009 D-2, D-3, D-5, D-6 and BL-1012 D-2, D-3, D-4: recommended option in each. Reply 'object' with the number if you want to discuss."

### R2N-20. BL-1009 D-3 uses "ticket", "resultId", "Azure and RFC 9110 pattern"
- Quote: "For the builder: the status object follows the Azure and RFC 9110 pattern, not MCP Tasks ... A ticket is called `resultId` in MCP and Code mode."
- Replacement: remove (it is builder detail). Keep: "When a read would be too big, Unravis answers 'still reading, ask again in N seconds' with a number to ask again with. Today the agent just waits."

### R2N-21. BL-1009 D-4 mentions "the 5-minute comparison" and "2-hour first look" with no definition
- Quote: "(the part that asks your audit databases, where the 5-minute comparison is)" and "the audit half of the 2-hour first look"
- Replacement: "Today the agent's first look at an incident (audit data, server data and SQL for one server, two hours of time) is meant to finish in 60 seconds. I will measure how long each part takes. If the audit part is over 60 seconds I write a new item with the numbers and ask you."

### R2N-22. BL-1010 D-5 and D-10 are one decision about deleting data; D-5 option C contradicts itself
- File: `.forge/bl-1010-central-pull/decisions.md`
- Quote: "C. You type a number of days per computer. (A and B only set the starting numbers; this field exists in every case.)"
- Why: C is not an alternative; the editable field exists in every case. The options then reduce to 30/30 versus 7/7. And "delete a local file only 30 days after the server itself stopped listing it" cannot be restated at first read.
- Replacement: "Decision: starting values. A: pull the last 30 days; once the server deletes a day's file, this PC keeps its copy 30 more days, then removes it (about 60 days, roughly 3 GB per computer). B: 7 and 7. In both cases you can change the numbers per computer on the screen. Lowering them removes files from this PC and cannot be undone once the server has dropped that day, so the app asks you first (this absorbs D-10)."

### R2N-23. BL-1010 D-8 relies on "the grammar" and gives no on-screen consequence
- Quote: "That changes the text Unravis sends to the server, and that text is checked by a strict set of rules (the grammar) kept in our code."
- Replacement: "Question: for scheduled copies, Unravis would tell the server to run the copy at low priority and pause between pieces, so it does not slow the server. This changes the command Unravis sends to a Live server. A security review checks the new command first. If you say C, nothing changes on the server and a scheduled copy may compete with the server's own work."

### R2N-24. BL-1010 D-1 is not a real choice and mixes option layout
- Quote: "Should you see them in the same round as BL-1002 to BL-1009? - A. Yes ... - B. In its own round later."
- Why: you already asked for one round (the text says so). Option B delays the build. Same style problem: D-1 to D-10 use bullets, other items use tables.
- Replacement: move to "I will proceed unless you object": "The two new BL-1010 screens join the one BL-1011 prototype round."

### R2N-25. BL-1010 D-9 puts a file name in the question
- Quote: "`BlackboxHostCard.svelte` is the card that reads host and network numbers for two windows (step 9)."
- Replacement: "Which screen shows 'last pulled'? A: the saved Blackbox row in the list and the top of its status pop-up. B: the card in step 9 of the Blackbox view that shows host and network numbers. C: both."

### R2N-26. BL-1010 D-2 option C jargon: "cmd.run", "file.seek_read", "binary safety", SYSTEM
- Quote: "The command Unravis needs (`cmd.run`) can run any PowerShell as SYSTEM" and "`file.seek_read`, which only reads bytes of a file ... (research note G says its binary safety is `[unverified]`)"
- Replacement: "The command Unravis uses today lets the account run any program as the most powerful Windows account on that server. A narrower command that only reads file bytes exists but has not been tested on binary files; a security review decides."

### R2N-27. BL-1012 has four silent decisions presented as "not asked"
- File: `.forge/bl-1012-ranked-answers/decisions.md`
- Quote: "The list holds at most 10 items. Words are "changed first" and "changed most". ... Both rises and falls count ... BL-1012 adds no screen."
- Replacement: add the same plain header as the other items: "Nothing on a screen changes. This changes the order and content of a list the AI agent reads." and keep the four bullets under "I will proceed unless you object."

### R2N-28. BL-1012 D-1 uses "onset", "size test", "size rank"
- Quote: "Only figures that passed the size test are listed, so tiny early wobbles are not first. Each item also carries its size rank."
- Replacement: "Only figures that changed by a meaningful amount are listed, so a tiny early wobble is not shown first. Each item also says where it ranks by how much it changed."

### R2N-29. BL-1002 D-4 and D-5 contain code names and paths
- Quote: "the window length is already in the answer (`iisLog.coverSec`)" (D-4); "the recorder keeps a signed history of settings changes on the server (`internal/blackbox/configchange.go`)" (D-5); "Blocks: the REQ-027 sentence in P-07 and P-09" (D-5).
- Replacement: D-4: "The chart will say 'counted in each reading of about 15 seconds' using the real length of the reading." D-5: "The recorder keeps a record of when settings were changed, but the chart does not read it. Reading it is a separate piece of work."

### R2N-30. BL-1002 goal and D-1 use unexplained log and chart words
- Quote: "status classes 2xx to 5xx, exact 500, 502, 503 and 504, slow above 1, 5 and 30 s, and p50, p95, p99 and max `time-taken`. Plain names, Perfmon-style site names." and "hourly, weekly, size-based, NCSA or IIS-format".
- Replacement: "How many requests succeeded (2xx), were redirected (3xx), failed because of the visitor (4xx) or the server (5xx); how many were slow (over 1, 5, 30 seconds); and how long the slowest few percent took (p95 means 95 of 100 requests were faster)." And D-1: "a site whose log is written hourly, weekly, by size, or in an older log format."

### R2N-31. BL-1003 D-3 leans on an outside program by name
- Quote: "(windows_exporter documentation and source; UK-01 not yet read)"
- Replacement: "(the open-source Windows counter program that many teams use says the number does not exist while the queue is empty; I have not yet checked this on UK-01)."

### R2N-32. BL-1005 D-1 question is hard to restate
- Quote: "Should every kind be called "stale" or "fresh" by the sign of life only, as the item text says?"
- Replacement: "Question: when nothing has happened on a quiet server, Windows events show 'stale' even though the recorder is alive. Fix that for events and crash dumps only, so a dead SQL or IIS collector on a live recorder still shows 'Behind by N minutes'?"

### R2N-33. BL-1006 D-3 compares to other products and gives a test name
- Quote: "Some products stop until every row is fixed (Entra: ... ; Bitwarden rejects the whole import)." and "Blocks: Save-button copy and the e2e title `UIT-BL1006-04`."
- Replacement: delete both; keep the two options and: "The command line already saves the valid rows and reports the rest."

### R2N-34. BL-1007 D-1 option A and D-3 depend on each other without saying so
- Quote (D-3): "With D-1 A each saved connection needs one command in an administrator terminal."
- Replacement: header line under D-3: "Only matters if you answered A on D-1. If you answer B on D-1, skip D-3." Also tell the owner that BL-1006 D-1 relies on BL-1007 D-2 and D-3 ("30 allow steps"), so the three should be answered together.

### R2N-35. BL-1005 D-3 and BL-1010 D-3 name the limit but not the effect on screen
- BL-1010 D-3 quote: "The saved file stays small (1 MiB cap, `registry.go:43`); a limit still stops a runaway list."
- Replacement: "With 60 you can save all 27 computers of your Salt master on one saved server. With 20 you cannot list all of them."

### R2N-36. Remote writes are explained only in the header, not where a decision causes one
- Files: 1002 header ("Remote write ... needs your own typed message"), 1004 header, 1009 header; the decisions that cause one do not say "this is a remote write" (1002 D-1 A, 1009 D-1 A, 1008 recorder rollout).
- Replacement: add the phrase "(changes a Live server, needs your typed message)" in the option cell wherever a recorder update on a Live server is involved. Applies to BL-1002 D-1, BL-1008 (the recorder with services), BL-1009 D-1, BL-1010 D-2.

### R2N-37. BL-1004 D-2 and D-3 make the owner infer what Deep means
- Quote: "UK-01 records the "everything" setting, which does not include the Deep reads."
- Replacement: "UK-01 is on the 'everything' setting. 'Deep' is a heavier SQL setting that adds the hourly log-file read and the five-minute list of busy statements. UK-01 is not on Deep today."

### R2N-38. BL-1005 D-2 builder consequence mixed into the owner's cost
- Quote: "Cost: a few extra rows, and tests that pin "the SQL row is dropped when not recorded" are rewritten."
- Replacement: "Cost: a few extra 'Not recorded' rows on hosts with no IIS or SQL."

### R2N-39. Word "wizard" and "Forge clarify" not explained
- Files: 1002/1003 ("the owner sees these in one wizard round (BL-1011 ...)"), all headers ("Forge clarify writes the answer").
- Replacement: "BL-1011 is the one meeting where you look at every new screen and approve it. 'Forge clarify' is the step where your answer is written into this file; you only answer in chat."

### R2N-40. 1003 context and 1010 context: "Perfmon" and "minion id" used as if known
- Quote: "the same minute in Perfmon (`HTTP Service Request Queues`) matches" (1003 Done when); "host names equal to the Salt minion ids" (1010 Problem).
- Replacement: "the same minute in Windows Performance Monitor (Perfmon) shows the same number; who opens Perfmon: you or me?" and "a server's Salt name (its minion id), for example BG-SRV-UK-01".
