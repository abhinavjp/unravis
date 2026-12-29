# Sources

A source is where Unravis reads from: an audit log, a SQL Server or a MongoDB. Unravis only reads from a source.

## The Sources drawer

Press the sources button in the header to see the sources Unravis knows and to choose which ones to include in the analysis.

![The Sources drawer, dark](screenshots/P1/p1-connections-dark.png)
![The Sources drawer, light](screenshots/P1/p1-connections-light.png)

The demo uses sample sources and does not let you add real ones, so the pictures above show the drawer with adding blocked. Pictures with a connected source arrive with the connection phase.

## SQL Server, MongoDB, grants and the profiler guide

A case can read a SQL Server and a MongoDB server on top of its audit logs. They answer two questions the logs cannot: did the database slow down, and when did it start. Unravis only reads. It never changes a server, never runs a grant for you and never switches a profiler on.

The case page has a section called Sources and connections. It holds seven tabs: Connections, Sources, Read SQL Server, Read MongoDB, Add data, Add another day and Combinations.

Pictures for this page come from the screenshot tool (see `screenshots.md`). Each screen below has a dark and a light picture. They were made on a developer PC and are replaced when the reference runner regenerates the baselines.

### Saved connections

The connections list shows every saved connection, SQL Server and MongoDB, in one list. Each row shows its name, whether a password is saved, and the result of its last test.

![The connections list, dark](screenshots/P7/p7-connections-dark.png)
![The connections list, light](screenshots/P7/p7-connections-light.png)

- A test says only Works, Failed or Not tested. These three words are for a connection test and nothing else. A source is never "Works". It is Ready, Partly ready, Cannot test yet or Failed.
- The last test result is kept only while the page is open. It is not saved in the case.
- A saved password is never shown and never sent back to the screen. A row only says that one is saved. Passwords are sealed on this computer with Windows data protection, and only when you tick Remember password.
- Forget asks once. It removes the saved connection and its password. It does not touch the server.
- You can save up to 40 SQL Server connections. At 40 the add button is disabled and the page says so. If a 41st is sent anyway, the server refuses it (409) and nothing is removed.
- A wrong password shows Failed with the server's own message. It never shows the password.
- The demo has a sample SQL Server and a sample MongoDB already saved, and it keeps what you add only while it runs. It never opens a real connection and never keeps a password. Type the database name AuditDb to read a day that works, NoGrantDb to see the grant script, EmptyDb to see Nothing read, and for MongoDB ProfilerOffDb to see the profiler guide.

### Saved connections on a PC set up for everyone (the key keeper)

When Unravis is installed for everyone on a PC, saved passwords live in the Unravis Key Keeper service, not in Unravis (see "Saved passwords on a PC set up for everyone" in the Security page). The connections list looks the same, with three differences.

A row whose password is saved says "Password held by the key keeper". Test, the fixed checks and Add data still work with it: the keeper runs them and sends back only the result. The note under the list says where passwords are kept.

![A saved connection held by the key keeper, dark](screenshots/P14/p14-connection-saved-dark.png)
![A saved connection held by the key keeper, light](screenshots/P14/p14-connection-saved-light.png)

When the keeper service is not running, the page says so above the list and offers Check again. Nothing that needs a saved password runs until it is back. Connections that need no password still work. The page does not mistake this for the demo.

![The key keeper is not running, dark](screenshots/P14/p14-keeper-stopped-dark.png)
![The key keeper is not running, light](screenshots/P14/p14-keeper-stopped-light.png)

Saved connections you made before the PC was set up for everyone are still in your own folder. The page counts them and offers Move them, or Not now. After the move, the page offers Remove old copies, which asks once. The old files are removed only then, and only once every one of them is in the keeper. Where this page is the whole screen, Move them is its main button and + SQL Server is outlined while the card shows; on case home, which has its own main button, both are outlined.

![Move saved connections to the key keeper, dark](screenshots/P14/p14-migrate-dark.png)
![Move saved connections to the key keeper, light](screenshots/P14/p14-migrate-light.png)

The demo shows these three states only for the pictures. It never runs a keeper and never keeps a password.

#### Audit sources from a saved MongoDB link

On a PC set up for everyone, an audit source added from a saved MongoDB link is opened by the key keeper, with the password it stores. Unravis never receives that password. The keeper reads the audit log for it and sends back only the answers. A source whose password you typed is opened by your own Unravis, as before, and the keeper never sees it.

In the Audit sources menu, a source the keeper opened says "Password held by the key keeper". This is a sticker, not a button. Nothing asks for a password.

![An audit source opened by the key keeper, dark](screenshots/P14b/p14b-source-held-dark.png)
![An audit source opened by the key keeper, light](screenshots/P14b/p14b-source-held-light.png)

When the keeper is not running, those sources stay in the menu, their sticker says the password cannot be used until the keeper runs again, and a note above the list says they cannot be read. Sources whose password you typed still work. Remove still works: it only takes the source off the list.

![Audit sources while the key keeper is not running, dark](screenshots/P14b/p14b-source-stopped-dark.png)
![Audit sources while the key keeper is not running, light](screenshots/P14b/p14b-source-stopped-light.png)

- A read the keeper refuses because it is not running, or because it closed the source, makes the page read the source list again. A source the keeper closed leaves the list the way Remove takes it off, and you add it again from the saved link.
- The keeper closes the sources of an Unravis that has not asked for anything in 8 hours, and when it restarts. It keeps sources open for at most 16 running Unravis programs at once, 4 per Windows account. Past that it answers that it is full (`keeper-full`), and you close another Unravis or wait.
- One analysis reads either sources the keeper opened or sources your Unravis opened, not both (`keeper-mixed`). Only the timeline across sources takes both at once. The limit of 8 sources counts both kinds together.
- The keeper opens sources with the normal limits. A broad scan, which `--allow-broad-scans` allows in your own Unravis, is refused for a source the keeper opened. A source opened from a saved link always uses these default limits. When a message says to raise a limit (for example `--allow-broad-scans` or `--docs-examined-budget`), that flag changes nothing for such a source. To scan wider, type the password so your own Unravis opens the source.
- The keeper reads for every Unravis on the PC, so it keeps a share of its connections for other work and answers a read it has no room for with "busy, try again" (`keeper-audit-busy`, 503). Wait a few seconds and ask again. A read the keeper runs for a source stops after at most 90 seconds, or sooner when the page stops waiting, and an answer larger than 64 MiB is refused as over a limit.
- Error codes: `keeper-stopped` (503, the keeper is not running), `keeper-source-gone` (404, the keeper closed the source), `keeper-mixed` (400), `keeper-full` (503), `keeper-audit-busy` (503, the keeper has no room for another read right now).

The demo shows these two states only for the pictures (`#keeper=saved` and `#keeper=stopped`). It never runs a keeper.

#### Giving an audit source a stable name

An audit source normally gets a random id. A caller of the sources API can instead choose one, such as `norfolk-live`, by sending it as `id` when it adds the source. There is no screen or command-line flag for this yet, so the name is set through the API only.

- A name is lowercase letters, digits and hyphens, 3 to 48 characters. It cannot start or end with a hyphen or hold two hyphens in a row. Words Unravis uses itself (`schema`, `fields`, `coverage`, `stats`, `sources`, `all`, `none`, `new`, `default`, `local`, `demo` and a few more, and anything starting `demo-`) are refused, and so is a name that looks like a random id (32 letters and digits from 0-9 and a-f). A bad name answers 400 `source-name-invalid` with these rules.
- A name must be unique. One already used by another source answers 409 `source-name-taken`: "Name already used by another source. Choose a different name."
- A name saved on one connection's link is also refused for a different collection or connection, even when the first source is not open right now (for example after a restart that could not reach it). The 409 `source-name-taken` message then says which saved connection holds the name. Opening the same collection again under its own name is allowed. If two saved links already hold one name (saved before this rule), the older one keeps it.
- If a new source is refused because its name belongs to another source, Unravis closes the source it had just opened without reserving the name, so the real owner can still open it. If that cleanup fails, the failure is written to the Unravis log and the message says the source was not added.
- After you remove a source, its name cannot be given to a different database or collection while Unravis keeps running, whether the source was opened here or in the key keeper and whichever of the two the new source goes to. Adding the same source again may use it. This memory is not kept across a restart, and only names you chose are remembered (a random id is never asked for as a name, so it needs no memory). Two requests for the same name at the same moment open only one source; the other is refused as taken.
- A named source that came from a saved link keeps its name across a restart: the saved link stores it and Unravis reopens the source under it. A source with no chosen name gets a new random id each start, as before. If the name is taken at that point, the source fails to reconnect and does not fall back to a random id; the reconnect message says "the name saved for it is already used by another source" and asks you to remove a source and press Start tracing again. If another saved connection holds the same name, the message names that connection and asks you to press Connect and enter the password: connecting it by hand gives it a new name, so it no longer clashes. If the saved name no longer passes the rules, the message says "the name saved for it is no longer allowed" and asks you to press Connect. If you open a collection again without typing its name, the link keeps the name it had, so after the next restart the source comes back under it (in the meantime it has a random id).
- One case is not covered: if the key keeper restarts and loses its seat while Unravis keeps running, the list of removed names it kept in memory is forgotten. Names saved on links are still guarded, but a name freed by a removal and held by no link can then be given to a different source until Unravis restarts.
- The name is a label you choose. It is never made from a password, a server address or a file path. Everywhere a source id is shown (MCP, command line, the API) it is this name.

This is the form for one SQL Server connection. Save, Test and Cancel are all outlined while the form sits on case home, because case home already has its main button. Leave the password box empty on an edit to keep the saved password.

![The SQL Server connection form, dark](screenshots/P7/p7-sql-form-dark.png)
![The SQL Server connection form, light](screenshots/P7/p7-sql-form-light.png)

This is the same form after Test: the word Works and the server version sit under the buttons, and no password is shown.

![A SQL Server connection test that works, dark](screenshots/P7/p7-sql-test-ok-dark.png)
![A SQL Server connection test that works, light](screenshots/P7/p7-sql-test-ok-light.png)

### Read SQL Server

Read SQL Server reads one day of a SQL Server with four fixed read-only checks. Nothing you type is ever run as a query.

| Check | Reads | Answers |
|---|---|---|
| Server start and thread pool | server start time and thread pool waits | D5, D12, D13 |
| Error log | the SQL Server error log | D5 |
| Query Store | hourly query timings, regressions and plan changes | D3, D14, D15 |
| Agent jobs and backups | jobs and backups that overlap the incident | D11 |

A check that cannot run says Cannot test yet and shows the permission it is missing with the lines to fix it. The question is then left unanswered. It is never a No and never a pass. Only a check that ran, and is Ready, gives an answer. The whole read is Ready when every check ran, Partly ready when some did, Cannot test yet when none could and Failed when the server could not be read.

This is Read SQL Server. With no SQL Server read yet it says Cannot test yet, shows the grant script and offers to add one.

![Read SQL Server, dark](screenshots/P7/p7-step-7-dark.png)
![Read SQL Server, light](screenshots/P7/p7-step-7-light.png)

### Grants for the owner to run

Unravis never runs a grant. The panel writes the script, you copy it, and the owner of the server runs it in SSMS. Run it once per login.

SQL Server 2019 and earlier name some permissions differently from 2022 and later, so each has its own script. Do not run the 2022 script on 2019.

| Check | SQL Server 2022 or later | SQL Server 2019 or earlier |
|---|---|---|
| Server start and thread pool | VIEW SERVER PERFORMANCE STATE | VIEW SERVER STATE |
| Error log | VIEW ANY ERROR LOG | no narrower grant exists; the check stays Cannot test yet unless the owner chooses to allow securityadmin |
| Query Store | VIEW DATABASE PERFORMANCE STATE | VIEW DATABASE STATE |
| Agent jobs and backups | read on msdb (SQLAgentReaderRole) | read on msdb (SQLAgentReaderRole) |

These pictures show the same panel with each version chosen (2019 and 2022). Type the login and the audit database to fill them into the script. The version is read from the server on a read, and 2022 is assumed when it is unknown.

![The grant script for SQL Server 2019 or earlier, dark](screenshots/P7/p7-grant-script-2019-dark.png)
![The grant script for SQL Server 2019 or earlier, light](screenshots/P7/p7-grant-script-2019-light.png)
![The grant script for SQL Server 2022 or later, dark](screenshots/P7/p7-grant-script-2022-dark.png)
![The grant script for SQL Server 2022 or later, light](screenshots/P7/p7-grant-script-2022-light.png)

The same scripts are available without the window. `unravis connections grant-script sql` prints the SQL Server script (add `--sql-version 2019` for 2019 or earlier, and `--login` and `--database` to fill in the names); `mongo` and `mongo-profiler` print the MongoDB roles script and the profiler guide. `unravis connections access-check NAME` runs Check access on a saved SQL Server connection and says which rights the login has and which it is missing. It signs in with the login the app saved, so you never type a password there. An AI client has the same two as the MCP tools `connections_grant_script` and `connections_check_access`, and Code mode as `unravis.connections_grant_script` and `unravis.connections_check_access`.

### Read MongoDB

Read MongoDB reads the MongoDB server itself, not the audit logs. The user needs the clusterMonitor role on admin and the read role on the audit database. The panel shows the script for the owner to run in mongosh.

Read MongoDB currently checks the slow operations the profiler recorded (answer M6) and when they began. Other Mongo questions need a time series and are not read yet. The screen says so rather than guessing.

This is Read MongoDB. With no MongoDB server read it says Cannot test yet and shows the roles script and the profiler guide.

![Read MongoDB, dark](screenshots/P7/p7-step-8-dark.png)
![Read MongoDB, light](screenshots/P7/p7-step-8-light.png)

### MongoDB server versions

Unravis reads MongoDB 4.4 or newer with its main driver, and keeps a separate path for MongoDB 3.4 (which this build cannot use yet; see the known limit below). When it connects to a MongoDB source it reads the server's version from the connection handshake (no command is run on the server, and nothing is changed there) and remembers it, per server, in a sealed file in your own user folder. The file holds the server's version, a short key made from its host names with a secret that only this Unravis install keeps (a keyed hash: never the names themselves, and the key cannot be turned back into a name by trying names) and the connection label you gave, or the word connection and the connection's id when you gave none. A memory written by an earlier test build (before the keyed hash) is upgraded once: its servers are listed under new keys, and each takes its lasting key, with what was remembered about it, at its next connect. It never holds a host, a password or a link.

- **Check connection** and **Add source** on a server this build cannot read say which MongoDB it runs and that nothing was changed, for example "This server runs MongoDB 3.4. Unravis reads MongoDB 4.4 or newer, so it cannot read this server. Nothing was changed on the server." When the version cannot be read the sentence is "This MongoDB server version is not supported. Unravis reads MongoDB 4.4 or newer. Nothing was changed on the server."
- **When a server's MongoDB changes** (it was upgraded or moved back) so that it needs the other driver path, Unravis does not switch drivers by itself, so the source is not opened. The New connection form shows the change in a box: which MongoDB it was, which it is now, which driver read it and which one the new version needs. **Accept and open** records your decision and opens the source with the driver the new version needs. **Not now** leaves the source closed and the change waiting; it is offered again at the next try and stays in the list below. A change that keeps the same driver path (for example 7.0 to 8.0) is only noted: the source opens, and its row in the Sources list says "MongoDB on {label} changed from 7.0 to 8.0. Unravis reads it the same way as before." A change on a server this build never read is only noted too.
- **In the Sources list**, each MongoDB audit source shows the MongoDB release it runs and the driver that reads it, for example "MongoDB 8.0, main driver".
- **After an install or an update**, the saved sources are opened again on start, and the same check runs for each MongoDB source, so a server that changed while Unravis was not running is caught then.

From a command line or an AI client:

    unravis sources mongo-versions list
    unravis sources mongo-versions accept --key KEY

`list` shows each remembered server (key, label, MongoDB version, driver path, when it was seen) and any change that waits. `accept` takes the key that `list` shows. Accepting with the command does the same as Accept and open in the app; add the source again afterwards. `unravis sources list` shows the MongoDB line of each source too (column MONGODB), with the same-driver notice under the table. Accepting is your decision: an AI client can list the versions (the MCP tool `audit_get_mongo_versions`, read only) but cannot accept a change.

Known limit in this build: the driver the 3.4 path uses needs MongoDB 3.6 or later, so a real MongoDB 3.4 server cannot be read yet (tested against real MongoDB 3.4, 4.2, 4.4, 6.0, 7.0 and 8.0 servers). Check connection, `unravis sources mongo-versions list` and the MCP tool all say that the server runs MongoDB 3.4 and that Unravis reads MongoDB 4.4 or newer. A way to read MongoDB 3.4 again is planned (BL-1239).

### The profiler guide

The MongoDB profiler is how slow operations are seen. It is off by default. The Switched on? guide explains why it matters, what it costs, and the steps. It has three scripts: Check that it is on (read-only), Switch it on and Switch it off again. The switch-on script replaces the profiler record collection, so older records are lost. Pick a quiet moment, run it as a MongoDB administrator, then read the database again. Unravis cannot switch it on and never tries. The guide appears on Read MongoDB and carries the database name you gave.

### Add data

Screen: Add data tab. It has five cards: SQL Server, MongoDB, Blackbox, Files and Another day. **Add a Blackbox** opens the Blackbox page, the same one the header opens, where a Blackbox is added and then used in this case. It is off in a closed case. Each card says how many saved connections are ready and how many reads the case already holds. Adding reads the new data on its own and does not touch what is there. A step that ran before the new data arrived is marked Out of date, rerun. It does not change by itself.

The same five cards open from the header's Import button, in the drawer. The Files card says how many files the case already holds. The Another day card says how many sources can be read by day, and is off when there are none.

![Add data in the Import drawer, dark](screenshots/P7/p7-import-drawer-dark.png)
![Add data in the Import drawer, light](screenshots/P7/p7-import-drawer-light.png)

When the drawer closes on the Investigation timeline and the sources there were picked by hand, a file that was just added is switched on too. A source you switched off stays off. At most 8 sources can be traced at once. If a switch would go past that, it is not made and a short note says to switch one off first.

### The Sources list

The Sources tab lists every source in the case. Each row shows the file or database name, the lane it feeds, whether its time zone is known, and its Environment, Portal and API. An audit database row also says how many documents it holds and how old the newest one is. The environment buttons above the list show one environment at a time.

**Details** opens a row. **Edit labels** changes its Environment, Portal and API, and the first save makes the labels when the file had none. For a file that writes the clock of its computer, such as an application log, the row also has a field for that computer's time zone. It applies to every file from that computer. A file whose time rule was fixed when it was read is corrected by adding it again.

The list of computers is one list, shared by every case and every browser tab. Each time a computer is added or its time zone is changed, Unravis checks that the list is still the one the page read. If another tab, or a scan, saved first, the save is refused and nothing is written: the screen says the list changed and asks you to reload the page, review the computers and save again. What you typed stays on your screen, and the computers the other tab saved are kept.

![The Sources list with one row open, dark](screenshots/P7/p7-sources-list-dark.png)
![The Sources list with one row open, light](screenshots/P7/p7-sources-list-light.png)

On a narrow window the rows stack.

![The Sources list on a narrow window, dark](screenshots/P7/p7-sources-list-dark-narrow.png)
![The Sources list on a narrow window, light](screenshots/P7/p7-sources-list-light-narrow.png)

### Add another day

Add another day reads more hours of a SQL Server the case already holds, for example the day after a fix. The times start as the same hours on the next day and are UTC. They are read as typed and strictly: a time that cannot be read is refused, not guessed.

![Add another day, dark](screenshots/P7/p7-add-day-dark.png)
![Add another day, light](screenshots/P7/p7-add-day-light.png)

- Only SQL Server can be read by day. MongoDB is listed as Not by day, because the profiler keeps only the latest entries and an older day cannot be read.
- A day is added next to the days already held. Nothing is replaced.
- Reading exactly the same hours again is a re-check and is allowed.
- Hours that overlap a day already held for the same server and database, without being the same, are refused. Nothing is read.
- With no SQL Server day in the case, the screen says so and asks you to read one first.

### When nothing could be read

This screen appears when the server answered but every check came back Cannot test yet and none has a grant to fix. The case is not broken. The hours may be wrong, or that hour is before the system was used. The screen lists what the case can and cannot answer and offers Add another day or Add data. It never says a check passed. In the capture demo it is the case Report export timeouts, 18 October, which holds one SQL Server day with nothing read.

![Nothing could be read, dark](screenshots/P7/p7-nothing-read-dark.png)
![Nothing could be read, light](screenshots/P7/p7-nothing-read-light.png)

### What each combination can answer

The Combinations tab shows what each set of sources can answer, so you know what to add next.

| What the case holds | Steps it can answer | Steps that say Cannot test yet |
|---|---|---|
| Mongo audit logs only | 0, 1 (partly), 2, 3 (A, C and D), 4, 6, 10 (from what exists) | 3 (O needs IIS), 5, 7, 8, 9 |
| + IIS logs | adds O in step 3, and queueing in 4 | 5, 7, 8, 9 |
| + SQL Server | adds 7, and the jobs and error log lanes of 5 | 8, 9 |
| + MongoDB server (profiler, clusterMonitor) | adds 8: slow operations first, connections with clusterMonitor | 9, the host lanes of 5 |
| + Blackbox (web server), and one on the SQL host | adds 9 and the host lane of 5, and SQL host counters | none from missing sources |

The last row of the tab says what the case holds today. Application logs add lines to Step 5 only. A Query Store export is for SQL you cannot connect to. Neither is needed to start.

## Copy logs and recordings from a server (Servers)

**Servers** gets Blackbox recordings and logs from a server onto your PC, so you do not copy files by hand. Unravis connects over SSH to the server that runs the Salt master, shows what is there, and copies the parts you choose. It only reads; it never changes anything on the server. The steps are: Connect, Trust the key, Choose machines, Reach them, See what they have, Copy to your PC and In your timeline.

- **Connect.** Give the **Salt master address** (the name or IP address of the server that runs the Salt master), the port (most servers use 22), your user name and how you sign in: a password, like PuTTY, or a key file your admin gave you. The password or key is sent once, sealed on this PC and never shown again.
- **Trust the key.** Unravis asks the server for its key without sending your password. Compare the fingerprint with the one your server admin gives you. What good looks like: the fingerprint from your PC and the one from the server are the same. If they differ, stop and tell your admin. If the key changes later, Unravis stops and does not sign in.
- **Choose machines and reach them.** Pick the machines you want data from. Unravis checks each one: the connection to the main server, the connection to the machine, the permission to read files, and the list of recordings and logs. Unravis only reads folders on the list you allow. When a check needs your admin, **Commands to run** gives the commands that only read, and **Copy a note for your IT admin** copies a message you can send.
- **Copy to your PC.** Choose the time to copy: **Case window + reference** or **Case window only** when the case has its windows, or the last 24 hours, 3 days or 7 days. While the copy runs, **Current file progress** shows the file being copied and the time chip says how long is left (see [A copy from a server is slow or looks stuck](troubleshooting.md)).
- **In your timeline.** Recordings are saved in the Blackbox view, where a case can use them as a source, and the copied logs are listed with a button to save each file.

From a command line: `unravis servers list`, `servers browse`, `servers plan` (what a copy would take), `servers test --id ID` (check the connection and the folders), `servers config-history --id ID` (the recorder settings changes), `servers pull --yes` to copy and `servers pull-status` to follow it. An AI client can list, browse, plan and check (`servers_list`, `servers_browse`, `servers_plan`, `servers_check`, `servers_config_history`) but cannot start a copy.

## Command line and AI tools

| On screen | Command | AI tool |
|---|---|---|
| The connected sources | `unravis sources list` | `audit_list_sources` |
| Source detail and coverage | `unravis sources show`, `unravis sources coverage` | `audit_get_source_coverage` |
| Find on this PC | `unravis sources scan` | `discover_scan` |
| Host map | `unravis hosts list` | `hosts_list` |
| MongoDB version notice | `unravis sources mongo-versions list` | `audit_get_mongo_versions` |

A new connection with a password, or a file you pick, is made in the app. `unravis sources import-list` can save many sources that use connections already saved (a dry run unless `--yes`), and no AI tool can do that. Accepting a new MongoDB version is your own decision: `unravis sources mongo-versions accept` has no AI tool.

Of the tools above, an AI host with limited access can use only `audit_list_sources`.
