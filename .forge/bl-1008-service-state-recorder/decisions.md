# BL-1008 decisions for the owner

Only things that change what he sees or can do, what is stored, or are costly to reverse. Each has a recommendation. The packets are written for the recommended answer; the packet names say which one a different answer would change. None of these block the first three packets (P-01 to P-03); they block the packet named under "Blocks".

## D-1 Which services are watched by default

The owner's words: "default IIS, SQL Server, Redis/Memurai, Mongo and Unravis services plus any the owner adds". Several real services fit each word. The hourly facts list today also holds SQL Browser, MSDTC and the Salt minion (`internal/blackbox/facts.go:185`).

| Option | What it watches | Cost |
|---|---|---|
| A (recommended) | `W3SVC`, `WAS` (IIS); `MSSQLSERVER` and every `MSSQL$<instance>`, `SQLSERVERAGENT` and every `SQLAgent$<instance>`; `Redis`, `Redis*` and `Memurai*`; `MongoDB`; `UnravisBlackbox`, `UnravisBlackboxSql`, `UnravisKeeper`. Only those that are installed on the host get a row. | At most 16 rows in practice; fixed prefixes only, set in code. |
| B | A plus `SQLBrowser`, `MSDTC` and `salt-minion` | 3 more rows on most hosts. `salt-minion` is how the RC Agent reaches the server; if it is down the agent is blind. |
| C | Only the owner's strict words (no SQL Agent, no Browser) | Fewest rows; a stopped SQL Agent (jobs not running) is not seen. |

Recommendation: A. SQL Agent is part of "SQL Server" for a person asking "why did the nightly job not run". Salt minion is not in the owner's list, and he can add it (D-2) in one command.
Blocks: P-01 (default list constant).

## D-2 How the owner adds a service

Today there is no screen for it and the UI waits for the prototype. For the recorder the choice is how a name is typed.

| Option | Meaning |
|---|---|
| A (recommended) | Exact service names only (the short Windows service name, as `sc query` shows). A name is checked: letters, digits and `_ . $ - #`, up to 64 characters, at most 8 added. `unravis-blackbox config set services.watch add <name>` and `remove <name>`; it is the same locked, rolled-back settings path as `counters.extra`. A screen for it comes with the prototype. |
| B | Also allow a trailing `*` (a prefix such as `MyApp*`) | One name can match many services and swell the lane (the 16-row cap would then cut some). |

Recommendation: A. Datadog's own page warns that a pattern matches every name that starts with it; exact names keep the lane readable and the cap predictable.
Blocks: P-01 (settings validation) and P-08 (the command).

## D-3 Write every round, or only changes plus a heartbeat

| Option | What is stored | What the reader gets |
|---|---|---|
| A (recommended) | The state of every watched service in every round (15 s). About 0.4 KB per round for 10 services, about 2.4 MB a day per host before compression (estimate, not measured; the 7 day, 2 GB default keep is far above it). | A gap in the recording is a gap in the lane. The reader never has to guess a state between two records. A change is seen as the first round that differs. |
| B | A row only when something changes, plus one row a minute | Smaller files. A gap and "no change" look alike unless the reader knows the heartbeat; more reader code and more room for error. |

Recommendation: A. It follows the repo rule that a missing reading is a gap, never a state, and it keeps the series code the same as every other group. The owner can slow it with the catalogue (`config set host.services --every 60`).
Blocks: P-01 (sample shape) and P-04.

## D-4 Record the number Windows gives when a service stops

When a service stops, Windows keeps one whole number, the exit code (`dwWin32ExitCode`; 0 means a normal stop). It is a number, not a name, path, command line or account. It lets a reader tell a crash from a planned stop, which the state alone cannot. It is not in the owner's narrow list (state, change time, restart count).

| Option | Meaning |
|---|---|
| A (recommended) | Record it, only while the service is stopped (field `exitCode`; omitted when running). |
| B | Do not record it. Crash and planned stop look the same; the agent has to ask the events log. |

Recommendation: A. It is one number, costs no extra call (it comes in the same status read), and answers "did it crash". If the owner says no, remove REQ-009 and the `exitCode` line of P-01 and P-04.
Blocks: P-01, P-04, P-05 (descriptions).

## D-5 Service names through the file reader (`unravis ops blackbox`, MCP `ops_blackbox`, Salt)

The reader that the RC Agent uses on a server prints no text unless `--include-text` is given, hashes key names with unusual characters, and the Salt module cannot pass `--include-text` at all (`tools/salt/_modules/unravis.py:40-45`). So a services answer through that door would show states with no service names, or with names like `name-3fa9c1`, which is useless.

| Option | Meaning |
|---|---|
| A (recommended) | In the `services` group only, the service name passes the reader without `--include-text` when it matches the safe pattern (letters, digits, `_ . $ - #`, up to 64 characters). It is still marked untrusted data, never an instruction. Names are the thing the owner asked to record, and the recorder itself only ever writes names from its fixed default list or the owner's own typed list. |
| B | Keep the reader's rule as it is; services answers need `--include-text` and cannot come through Salt. The RC Agent would get service state only through the MCP series tool, which is not available on a server without the dashboard. |

Recommendation: A, with a test that a planted recording holding a path or an account in a service name field is dropped.
Blocks: P-07.

## Waits for prototype (BL-1011 round, W1)

Listed so the prototype brief is complete; the backend does not depend on them.

1. How the lane looks: one row per service with a coloured band and a word legend, or a stacked step line (the owner asked "a step line with change markers").
2. The words and colours for the nine states (running, stopped, paused, start pending, stop pending, continue pending, pause pending, not installed, unreadable). Pending and paused must stay apart (Datadog merges them and it confuses).
3. How a change and a restart are marked (a thin tick and the time in the tooltip), and how many markers show before they merge.
4. A service that is not installed on this host: a row that says so, or no row.
5. A gap (no sample) drawn as a gap, never as stopped.
6. The first-screen sentence ("N services watched, M changed state in this window, K stopped"), and the empty state when no watched service is installed.
7. Where "add a service" lives (the collector picker of the Open status pop-up or the chart lane picker), and the help words for a first-time investigator (`docs/prototypes/KNOWN-CONFUSIONS.md`).
8. Order of rows: changed first, then automatic-start, then the rest (hub suggestion, unverified).

## Not decisions (written down so nobody asks)

- Optional tier, default on, switchable with `config set host.services on|off`: the backlog text already asks for it and for `throttled` markers, and `Always` (core) cannot be switched off (`internal/blackbox/catalogue.go:122`).
- Names only, no path, command line or account: owner rule, enforced by a test (REQ-004).
- No write to any service: owner rule and Datadog and PRTG show why it matters (PRTG can restart a service; the recorder never does).
