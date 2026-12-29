# BL-1008 decisions for you (Windows services recorder)

How to answer: type in chat, for example `BL-1008 D-1 A`, or `BL-1008 all recommended`. You do not need a message id or a date; Forge clarify (the step that writes your answer into this file) records the time. Only things that change what you see or can do, what is stored, or are costly to undo are asked here. Each has a recommendation. The packets are written for the recommended answer. If you do not answer, the recommended answer is built (the last line of each decision says what that means and what a later change costs).

What changes on a Live server: nothing in this item changes a Live server by itself. The new recorder reaches a server only through your normal update, which is a change on a Live server. You will need to: type "update the recorder on <server name>" in chat for each server you want service states on (UK-01 first). Until you do, that server records no services, and the screens say "Not recorded".

## Words used here

| Word | Meaning |
|---|---|
| Recorder | the small program on each server that writes the Blackbox files |
| Blackbox | the recording of one server |
| Windows service | a program Windows starts by itself, such as IIS (`W3SVC`) or SQL Server (`MSSQLSERVER`) |
| AI agent (also written RC Agent) | the AI that investigates Live servers for you; it reads the Blackbox |
| Doors | the ways to read the same data: CLI (commands), MCP (tools for the AI), Code mode (small scripts), and the screen |
| rc.84, rc.85 | release candidate number 84 and 85 of Unravis (not the AI agent) |
| UK-01 | `BG-SRV-UK-01`, the Live web server used for proof |
| BL-1011 round | the one meeting where you look at every new screen and approve it |
| Forge clarify | the step where your chat answer is written into this file |

## D-1 Which services are watched by default

Kind: Choice.

Your words in the backlog: "default IIS, SQL Server, Redis/Memurai, Mongo and Unravis services plus any you add". Several real services fit each of those words, so a list has to be picked.

| Option | What it watches | What it costs |
|---|---|---|
| A (recommended) | IIS (two services), SQL Server and every named instance of it, SQL Server Agent (the job runner), Redis or Memurai, MongoDB, and the three Unravis services. A service that is not installed on a server is simply not shown there. | At most 16 rows on a server; the list is fixed in the program. |
| B | A plus SQL Browser, MSDTC (Windows distributed transactions) and the Salt minion | 3 more rows on most servers. The Salt minion is how the AI agent reaches the server; if it is down the agent is blind, so you would see that too. |
| C | Only your strict words: no SQL Agent, no SQL Browser | Fewest rows. A stopped SQL Agent (nightly jobs not running) goes unseen. |

Recommendation: A. SQL Agent counts as "SQL Server" for anyone asking "why did the nightly job not run". The Salt minion is not in your list, and you can add it with one command (D-2).
What you lose if you say C: a stopped SQL Agent is not seen.
You will need to: nothing for this choice itself (the update step is in the note at the top).
Blocks: the list of services the recorder watches by default ([P-01]).
Your answer: A Status: answered (2026-12-08).
Owner answer (2026-12-08): A. Default services: IIS (two services), SQL Server and every named instance, SQL Server Agent, Redis or Memurai, MongoDB, and the three Unravis services.
What changed: Nothing: the packets were already written for A. BL-1008 D-1 is no longer part of the gate "OWNER BL-1008 D-1 to D-4"; that gate now covers D-2 to D-4.
If you do not answer: A is built. Changing later costs a new build and a recorder update on each Live server that already has it (a change on a Live server, needs your typed message).

## D-2 How you add a service of your own

Kind: Confirm.

Add a service by its exact short name only (as `sc query` shows it, at most 8 added, with `unravis-blackbox config set services.watch add <name>`), not by a name ending in `*` that matches many services (recommended; a `*` name could swell the lane past the 16-row cap).
Blocks: how the add command checks a name ([P-01], [P-08]).
Your answer: A: add a service by its exact short name only, at most 8 added; IIS site names are a separate follow-up. Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp, decision page ws3 round 4, after an independent re-research the owner asked for).
If you do not answer: exact names only are built. Changing later costs a new build (a `*` name is a separate backlog item, BL-1008c).

## D-3 Write every reading, or only changes

Kind: Confirm.

Every reading (every 15 seconds) stores the state of every watched service, about 2.8 MB a day per server (worked out on paper: about 12 services at about 40 bytes, 5,760 readings a day; not measured yet; the default keep of 7 days and 2 GB is far above it), so a missing reading shows as a gap and never as a guessed state (recommended); the other way stores a row only when something changes plus one row a minute, which is smaller but cannot tell a gap from "no change".
Blocks: the shape of what is recorded and how it is read ([P-01], [P-04]).
Your answer: A Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XH7HXFko8cwq9u56fuhUwaDi, decision page ws3 round 1).
If you do not answer: every reading is built. Changing later costs a new build and an update on each Live server (you can also slow the readings with one setting, `config set host.services --every 60`, at no cost).

## D-4 Also record the stop code Windows gives when a service stops

Kind: Choice.

When a service stops, Windows keeps one whole number, the exit code (0 means a normal stop; any other number means it stopped on an error). It is a number, not a name, path, command line or account. It lets you tell a crash from a planned stop, which the state alone cannot. It is not in your narrow list (state, change time, restart count).

| Option | Meaning |
|---|---|
| A (recommended) | Record it, only while the service is stopped (left out while running). It costs nothing extra: it comes in the same read. |
| B | Do not record it. |

Recommendation: A, because it answers "did it crash".
What you lose if you say B: a crash and a planned stop look the same in the lane, and the AI agent has to ask the Windows event log instead (slower, and not always possible).
Blocks: whether the exit code is recorded, shown and described ([P-01], [P-04], [P-05]).
Your answer: A Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XH7HXFko8cwq9u56fuhUwaDi, decision page ws3 round 1).
If you do not answer: A is built. Changing later costs a new build (and, to start recording it after the fact, an update on each Live server).

## D-5 May the AI agent see service names such as W3SVC?

Kind: Choice.

Question: when the AI agent reads a server's recording straight from that server's own files (the file reader used through Salt), may it see the name of a service, for example `W3SVC` or `MSSQLSERVER`? Today that reader replaces every free-text field with a placeholder, and the Salt tool cannot switch that off.

| Option | What the agent sees |
|---|---|
| A (recommended) | Names made only of safe characters (letters, digits and `_ . $ - #`, up to 64 characters), and nothing else about a service. The name is treated as data, never as an instruction. The recorder only ever writes names from its fixed list or your own typed list. |
| B | No names. The agent reads "a service stopped" without saying which one, or sees scrambled names such as `name-3fa9c1`, which are not useful. It gets real names only through the dashboard's tools, which a server without the dashboard does not have. |

Recommendation: A, with a test that a recording holding a path or an account in a service name is dropped.
What you lose if you say B: the AI agent cannot tell you which service stopped when it reads a server directly.
Blocks: how the file reader and the Salt tool show service names ([P-07]).
Your answer: A Status: answered (2026-12-23, owner message cmsg_01DwkXosespyiK2P96Piv7XH7HXFko8cwq9u56fuhUwaDi, decision page ws3 round 1).
Owner note with the answer (2026-12-23, verbatim): "But also, if possible, it's friendly. If the IIS site is shown, the actual name is difficult to identify. In that case, if we know that it's IIS, we can actually show the actual site name, which is stored in IIS itself, so the user will come to know easily, if possible. This is a pattern for IIS, but similarly for anything else." Not built by A; it needs its own item (a friendly name read from the service's own configuration, such as the IIS site name, kept to the same safe-name rule).
If you do not answer: A is built. Changing later costs a new build; no recorded data changes.

## Waits for prototype (BL-1011 round, rc.85)

You will need to: in the BL-1011 meeting, look at the prototype of the "Windows services" lane and say "approved" or what to change. Until you do, the lane is not built. The command-line, AI tool and Code mode answers are built and work without it.

Listed so the prototype brief is complete; the backend does not depend on them.

1. How the lane looks: one row per service with a coloured band and a word legend, or a stacked step line (you asked for "a step line with change markers").
2. The words and colours for the nine states (running, stopped, paused, starting, stopping, resuming, pausing, not installed, could not be read). "Starting" and "paused" must look different (one monitoring product merges them and it confuses).
3. How a change and a restart are marked (a thin tick and the time when you hover), and how many markers show before they merge.
4. A service that is not installed on this server: a row that says so, or no row. And the one-line note for names you added that were not found, and for services left out when more than 16 matched.
5. A gap (no reading) drawn as a gap, never as stopped.
6. The first-screen sentence ("N services watched, M changed state in this window, K stopped"), and the empty state when no watched service is installed.
7. Where "add a service" lives (the collector picker of the Open status pop-up or the chart lane picker), and the help words for a first-time investigator.
8. Order of rows: changed first, then automatic-start, then the rest (a suggestion, not checked).

Lane look: answered (2026-12-25, owner message cmsg_01DwkXosespyiK2P96Piv7XHJ5tRLr5enQohmrZZdF2XET), verbatim: "APPROVE A: the Windows services chart draws one coloured bar per service with the state written in it".
Prototype: approved (2026-12-27, owner message cmsg_01DwkXosespyiK2P96Piv7XHEtX6h8byKgMfGriH57seVx, decision page ws3 round 6, ws3-decisions R6 rev1), verbatim: "BL-1008.prototype: APPROVE: build the Windows services chart (BL-1008) as the prototype draws it, at a50ca50de".
The approved prototype is `web/prototype/blackbox-charts-services-PROTOTYPE.html` as at commit a50ca50de (sha256 `127fd3d2dc30b32aae8c4019b0373f0951e865d52e070e0f7ccbfc17ae730e3a`). Questions 2 to 8 above are answered as that prototype draws them (its "?" note). Contract: `docs/prototypes/contracts/blackbox-charts-services.md`; spec: `docs/prototypes/blackbox-charts-services/SPEC.md`.

## Not decisions (written down so nobody asks)

- The Windows services recorder is optional and on by default, and you can switch it off with `config set host.services on|off`: the backlog text already asks for that and for a "throttled" marker when the recorder is under load. The core recorder part cannot be switched off.
- Names only, never a path, command line or account: your rule, enforced by a test.
- Nothing ever starts, stops or restarts a service: your rule.
- No contract number is taken by this item: one later step raises it once for rc.84 for everyone (SHARED-RULES R2); this item only adds new optional fields.
