# BL-1010 decisions for you

> **Replan 2026-12-08.** Everything in this item except P-06 (the audit actor helper) is deferred last: the owner's main flow has no central Unravis (the RC agent reaches the Salt master, the master reaches the minion, the minion reaches that server's own Unravis). Answered: D-2 and D-8 A. The other decisions stay open and are asked again only when the owner re-opens the central flow.

Central pull finished: Unravis copies the Blackbox files of a Live server to this PC and keeps them up to date. Ten questions, in two groups: **5 choices** (D-2, D-4, D-5, D-8, D-10: they change what you see or can do, or are hard to undo) and **5 confirmations** (D-1, D-3, D-6, D-7, D-9: a technical default, one sentence each; you can simply say "go ahead"). Item folder: `.forge/bl-1010-central-pull/`.

How to answer: in chat, type `BL-1010 D-2 A` (one decision) or `BL-1010 all recommended`. You do not need a message id or a date; the step that writes your answer into this file (Forge clarify) records the time. Under each question, "Status" and "Your answer" are filled in by that step.

What this item never does: change a server. It only reads servers and writes on this PC. Any change on a Live server stays your own typed message in chat.

Two steps are yours whatever you answer (they are not decisions): the Salt permission for UK-01 is not in place yet (BL-992), so you ask the Salt master's administrator for it (steps in `context.md`, "Blocked on the owner"), and you type your go in chat before the first real pull on UK-01.

## Words used here

- **Pull** = copy the Blackbox files of a server to this PC. A pull only reads the server.
- **Salt** = the tool the company uses to reach its servers. The **Salt master** is the one server that passes our requests on. A **computer** in this item is one server that the master knows by a name (its Salt name, called its minion id, for example `BG-SRV-UK-01`).
- **UK-01** = `BG-SRV-UK-01`, the live web server used for proof.
- **Keep up to date** = the switch that makes Unravis pull a computer again and again while the app is open.
- **rc.84, rc.85** = release candidates 84 and 85 of Unravis (test builds before a release). **RC Agent** = the AI agent that investigates Live servers (not the same "RC").
- **The requirements document** = the RC Agent team's requirements (a PDF). It numbers its requirements R1, R2 and so on; "R3" is requirement 3 (central pull), "R4" is the dashboard that runs all day, "R8" is how long Live servers keep files.
- **BL-1011 meeting** (the prototype round) = the one meeting where you look at every new screen as a clickable page and say "approved" or what to change, before it is built.
- **The doors** = the command line (CLI), MCP and Code mode: the three ways an AI or a script reaches the same facts as the screen.
- **Recorder** = the small program on a server that writes the Blackbox files.

## Choices

### D-2: Which Live servers are pulled, and who widens the Salt permission

Kind: Choice (needs a step from you)
Status: answered (2026-12-08). Your answer: CUSTOM (not A, B or C)
Owner answer (2026-12-08): Any server that exists can be selected; no restriction (not only UK-01). Still no remote write without the owner's own typed message.
Owner's words: any server that exists can be selected, no restriction.
What changed: The central pull is deferred to the very end (label later), see the new direction in REPLAN-2026-12-08.md. When it is built, its server list must not hard-code UK-01 or a name pattern. The gate "Salt permission" stays: the Salt master administrator still has to let the account run the command on each server (open question in the replan).

Question: today the Salt master lets the account `rcagent` run commands on BG-SRV-UK-01 only (`docs/ops/REMOTE-SALT-SUDOERS.md`, tier 2). The command Unravis uses to copy lets that account run any program as the most powerful Windows account on that server. The requirements document (R3) wants every Live app and SQL server collecting. Who gives the permission for the other servers, and how widely?
- A. UK-01 first, to prove the whole path. Later, for each further server, you ask the person who runs the Salt master to let account `rcagent` run commands on that server. Unravis cannot do this. Until they do, that server cannot be copied (recommended).
- B. Give the permission now for a whole group of servers by name pattern (for example `BG-SRV-UK-0[2-6]`, as the document's example does).
- C. Use a narrower Salt command that only reads bytes of a file, so the permission is not "any program". It has not been checked yet on binary files (I check it before building), and a security review decides.
Recommendation: A for the first release candidate, and ask the security reviewer whether C is worth building. B gives that power on many servers before one is proven.
You will need to: ask the Salt master's administrator for the permission, once for UK-01 now and later once for each further server. The change on the Salt master is made by that administrator, not by Unravis.
Blocks: what you can prove live on any server other than UK-01. Nothing in the build waits for it. [P-21 step 8; informs P-20]
If you do not answer: A. Only UK-01 is copied; every other server stays uncopied until you ask for it.

### D-4: Keeping a computer up to date while Unravis is closed

Kind: Choice
Status: open. Your answer: ____ (type A or B in chat).

Question: the design says scheduled copies run only while the Unravis window is open, under your own Windows sign-in, and the Salt password is never copied to another account (`docs/remote/SERVERS-DESIGN.md` 4.7). Requirement R4 (the dashboard running all day with nobody signed in) would need that password to be reachable by a background service account. Which wins?
- A. Only while the app is open. A copy that was missed shows "Not caught up", and the next time the app opens it catches up once (recommended for this release).
- B. Also while nobody is signed in: the saved Salt password is given to the background service account.
Recommendation: A. B moves a Salt sign-in secret to a second account; that is a security decision for the review and for BL-956, not a default. It can follow once R4 exists.
Considered and ruled out: never schedule (manual and command-line pulls only). It makes the item pointless.
Blocks: whether copies keep running when you close Unravis (with A they stop, and you see "Not caught up" until you reopen it). [P-12; B would be a new item]
If you do not answer: A. Copies run only while Unravis is open.

### D-5: How far back to pull, and how long to keep the files on this PC

Kind: Choice
Status: open. Your answer: ____ (type A or B in chat).

Question: these are the starting numbers for a computer that is kept up to date: how many days back to pull, and how long this PC keeps a file after the server has deleted it. The server keeps 30 days (R8, BL-994). Once the server has deleted a day's file, the copy on this PC may be the only copy left.
- A. Pull the last 30 days. After the server deletes a day's file, this PC keeps its copy 30 more days, then removes it. That is about 60 days on this PC, about 3 GB per computer (my arithmetic, not measured) (recommended).
- B. Pull 7 days (the Servers case-window figure, `SERVERS-DESIGN.md` 11) and keep a copy 7 more days after the server deletes it.
In both cases you can change both numbers for each computer on the screen. Lowering them removes files from this PC, so the app asks you first (D-10).
Recommendation: A. A file this PC has never seen leaving the server's list is never deleted: the clock starts only when a run sees it missing. The per-run size cap (default 2 GiB, you can set 0.1 to 64 GiB) stops a first run from being huge.
Cost note: BL-732 pulled about 98.5 MB for two days (26 to 28 Nov), so 30 days is roughly 1.5 GB and 60 days roughly 3 GB per computer (my arithmetic, not measured). The first fill through Salt may take hours; it takes the newest files first and stops at the size cap, and the next runs carry on. 27 computers at 3 GB is about 80 GB; the app skips a run when the PC drive has under 5 GiB free.
Blocks: the starting numbers and the clean-up of old files on this PC. [P-08, P-09, P-12]
If you do not answer: A. 30 days back, 30 more days kept, editable per computer.

### D-8: Making the copy easy on the server changes the command Unravis sends

Kind: Choice
Status: answered (2026-12-08). Your answer: A
Owner answer (2026-12-08): A. Low priority and a short pause for scheduled copies only, after the security review approves the new command.
What changed: The owner gate "BL-1010 D-8" is removed from the graph (answered). BL-1010 P-11 and P-12 are deferred last with the rest of the central pull; the rule "the security review (P-20) approves the new command before it runs on a server" is written in P-11 and P-20.

Question: each piece of a copy (128 KiB) starts a short program on the server. "Low priority" means that program first tells Windows to run it below normal priority, so it gives way to the server's real work. For scheduled copies, Unravis would tell the server to run each piece at low priority with a short pause between pieces, so it does not slow the server. This changes the command Unravis sends to a Live server. A security review checks the new command before it ships.
- A. Do it for scheduled copies only; manual copies stay exactly as they are (recommended).
- B. Do it for every copy.
- C. Change nothing on the server: limit only our own side (one copy at a time, a speed limit). A scheduled copy may then compete with the server's own work.
Recommendation: A, after the security review approves the new command. C is the fallback if the review, or the measurement on UK-01, shows that the priority line does nothing.
Blocks: whether scheduled copies are told to run at low priority on the server. [P-11; the scheduler P-12 is built to use it]
If you do not answer: the low-priority change is not built, because it changes what is sent to a Live server, and the scheduler waits for it. Manual pulls, the command-line verbs and the screens go on. Answer A (or C, which builds the scheduler without it) and the scheduler moves.

### D-10: Lowering the number of days deletes older copies on this PC

Kind: Choice
Status: open. Your answer: ____ (type A or B in chat).

Question: if you change the window from 30 days to 3, the next run removes the files that the server deleted more than 3 days ago (D-5). That cannot be undone once the server has dropped the day, and the only copy of old evidence can be the one on this PC. Should the app stop and ask first?
- A. Yes. Before saving, the screen (and `unravis servers keep-current` without `--yes`) says how many files and how many GB the next runs will remove, and you confirm (recommended).
- B. No. Save and say it afterwards.
Recommendation: A. It is one extra click.
Blocks: whether lowering the number of days asks you first, on screen and on the command line. [P-09, P-15, P-22]
If you do not answer: A. The app asks first.

## Confirmations (a technical default; say "go ahead", or tell me what to change)

### D-1: The two new screens join the one prototype meeting

Kind: Confirm
Status: open. Your answer: ____ (type "go ahead" or what to change).

I will show the two new screens (the "Keep this computer up to date" switch with its last-pulled time on the Servers screen, and the "Pulled from this computer" line on the Blackbox view) as one small clickable prototype, `servers-keep-current`, in the same BL-1011 meeting as the other items' screens, because you asked for one meeting (a separate later meeting would only delay the build, and building without a prototype breaks your prototype-first rule).
You will need to: look at the prototype in that meeting and say "approved" or what to change; until you do, these screens are not built.
Blocks: when the four screens can be built (the Servers switch, the Blackbox line, the log-filing dialog, the 8-at-a-time note). The command-line and AI-tool parts are not held. [P-15, P-16, P-17, P-18]
If you do not answer: the screens go into the one meeting.

### D-3: More than 20 computers on one saved Salt server

Kind: Confirm
Status: open. Your answer: ____ (type "go ahead" or what to change).

I will raise the limit from 20 to 60 computers per saved Salt server, so all 27 computers of your Salt master fit on one saved server (with 20 they do not; saving the master twice would hide a limit you only meet when it fails, and "no limit" is not worth the risk; the list of saved servers stays capped at 50).
Blocks: how many computers one saved server can hold; it stays 20 until this is built. [P-19]
If you do not answer: the limit becomes 60.

### D-6: A saved Blackbox with the same name as a pulled copy

Kind: Confirm
Status: open. Your answer: ____ (type "go ahead" or what to change).

When you already saved a recorder under the same name as a pulled computer (for example `BG-SRV-UK-01`), I will name the pulled copy `BG-SRV-UK-01 (pulled copy)` and say why on the screen, so nothing you set up is replaced or deleted (the other choice, asking you each time which one keeps the plain name, adds a step and makes the pull wait).
Blocks: the name a pulled copy gets in your Blackbox list. [P-07]
If you do not answer: the new copy gets the "(pulled copy)" name only when the plain name is taken.

### D-7: Old time-stamped saved Blackboxes from earlier pulls

Kind: Confirm
Status: open. Your answer: ____ (type "go ahead" or what to change).

I will leave the old saved Blackboxes named like `... (pulled 28 Nov 15:20)` alone and add a "Remove old pulled copies" button that shows a count and tells you which ones a saved case uses, because renaming or merging them automatically would silently break those cases.
Blocks: the clean-up button for old pulled copies. [P-18]
If you do not answer: they are left alone and the button is built.

### D-9: Which screen shows "last pulled"

Kind: Confirm (decided in the prototype meeting)
Status: open. Your answer: ____ (you pick in the prototype; type "go ahead" for the default).

I will put "Pulled from BG-SRV-UK-01, last pulled 12 min ago, keeping up to date" on the saved Blackbox row and at the top of its status pop-up, and leave the step 9 card (the card that shows host and network numbers) untouched; you can choose the step 9 card, or both, when you see the prototype.
You will need to: pick in the prototype meeting if you want something other than the default.
Blocks: which screen carries the last-pulled line. [P-16]
If you do not answer: the saved Blackbox row and its status pop-up.
