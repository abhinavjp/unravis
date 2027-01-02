import{$p as e,$r as t,Cm as n,Dm as r,Em as i,Fm as a,Hm as o,Jm as s,Jp as c,Jr as l,Km as u,Lm as d,Mm as f,Nn as p,Pm as m,Qm as h,Qp as g,Qr as _,Rm as v,Sm as y,Um as b,Vm as x,Xp as S,Yp as ee,Zm as C,Zp as te,Zr as w,ah as T,bm as E,ch as D,dh as O,dm as k,ei as A,em as ne,fm as re,gh as ie,gi as ae,hh as oe,hm as se,jm as ce,km as le,mh as j,mi as M,nh as ue,oh as N,qm as P,ri as de,sh as F,th as I,tm as fe,uh as L,vh as pe,xh as R,xm as me,yh as z,yi as he,ym as ge,zf as _e,zm as B}from"./index-BOCpnkmC.js";function ve(e){let t=(e?.version??``).trim();if(!t)return``;let n=/^\d/.test(t)?`v`+t:t,r=[],i=(e?.commit??``).trim().slice(0,7);i&&r.push(`build `+i);let a=(e?.date??``).trim();return a&&r.push(a),`Unravis `+n+(r.length?` (`+r.join(`, `)+`)`:``)}var ye="# The analysis screens\n\nThese screens help you find what was slow, and when. Some compare a current period with a reference period, and some read one time window. Keep Unravis running with a source connected. The same answers are available from the command line and from AI tools. All of them only read.\n\n## Command line and AI tools\n\n| On screen | Command | AI tool |\n|---|---|---|\n| Traffic and slowness, the ranked APIs | `unravis audit compare`, `unravis audit groups` | `audit_compare`, `audit_get_groups` |\n| Operation table | `unravis audit operations` | `audit_get_operations` |\n| One API's timeline | `unravis audit timeline`, `unravis audit timelines compare` | `audit_get_timeline`, `audit_compare_timelines` |\n| Patterns | `unravis audit patterns` | `audit_get_patterns` |\n| Patterns, minute by minute | `unravis audit stall-minutes` | `audit_get_stall_minutes` |\n| Daily and hour views | `unravis audit daily`, `unravis audit hourgrid`, `unravis audit endpoint-daily` | `audit_get_daily`, `audit_get_hourgrid`, `audit_get_endpoint_daily` |\n| Requests and request volume | `unravis audit requests`, `unravis audit slowest`, `unravis audit breakdown` | `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown` |\n| Activity around a time | `unravis audit activity` | `audit_get_activity` |\n| Slow call | `unravis call trace` | `audit_get_call_trace` |\n\nRun `unravis audit guide` (AI tool `audit_get_guide`) first: it says how to read the numbers and what they cannot prove. `unravis glossary` explains each word. Add `--help` to a command to see what it needs.\n\nAn AI host with limited access (AI access in the app) can use only compare, groups, timeline, compare timelines and breakdown from this table, plus requests, slowest and activity if you approved evidence. The other tools are for an AI tool you run yourself on this PC. In code mode each AI tool above is a function with the same name, for example `unravis.audit_compare`.\n",be='# Unravis Blackbox\n\nThe Blackbox is a small program that sits on a server and keeps a flight recorder of it. When an incident happens, Unravis reads the recording and shows what the server was doing at that minute. The recorder only reads the server. It writes only its own folders (the recordings, snapshots and, with the SQL service, its own SQL folder) and, at install, its own Windows service and program folder.\n\n## Place\n\nOpen **Blackbox** in the header, on any screen. The list shows every Blackbox Unravis knows, each with a sticker for its state, how it is reached, the last sample and how often it samples. The Blackbox is not part of a case: it records all the time, before any incident.\n\n![The Blackbox list, dark](screenshots/P9/p9-blackbox-list-dark.png)\n![The Blackbox list, light](screenshots/P9/p9-blackbox-list-light.png)\n\n**Place a Blackbox** starts a four-part wizard. Nothing is saved until the last part.\n\n1. **Name.** Letters, numbers and dashes, up to 63 characters. Keep it the same as the server name so cases find it.\n\n![Place a Blackbox, part 1 of 4, dark](screenshots/P9/p9-wizard-1-dark.png)\n![Place a Blackbox, part 1 of 4, light](screenshots/P9/p9-wizard-1-light.png)\n\n2. **Where.** On this PC, Unravis installs the recorder as a Windows service (Windows asks for administrator approval). On another server, Unravis builds a zip, the pack, that you copy there. The pack holds the recorder program, `blackbox.json` and a README. It holds no passwords and no data. If a Blackbox is already installed on this PC, the first choice is off.\n\n![Place a Blackbox, part 2 of 4, dark](screenshots/P9/p9-wizard-2-dark.png)\n![Place a Blackbox, part 2 of 4, light](screenshots/P9/p9-wizard-2-light.png)\n\n3. **Settings.** The sampling interval (5, 15, 30 or 60 seconds), what to record, how long to keep it, the size limit, the free disk to keep, the folder, the port and the address it listens on. The defaults match the table in What it records. The listen address stays `127.0.0.1` unless you change it (decision A53).\n\n![Place a Blackbox, part 3 of 4, dark](screenshots/P9/p9-wizard-3-dark.png)\n![Place a Blackbox, part 3 of 4, light](screenshots/P9/p9-wizard-3-light.png)\n\n4. **Review.** One screen with every choice. **Install and start here** or **Download the pack** is the only button that changes anything.\n\n![Place a Blackbox, part 4 of 4, dark](screenshots/P9/p9-wizard-4-dark.png)\n![Place a Blackbox, part 4 of 4, light](screenshots/P9/p9-wizard-4-light.png)\n\n**On this PC.** Install runs the recorder\'s own `install` through a small helper that Windows asks you to approve. Unravis makes the read key itself and seals it on this PC with Windows data protection the moment it exists. It is shown again only when you press **Show** or **Copy** on that Blackbox\'s status screen, and only for the Blackbox on this PC: the row stays masked until then, is hidden again after 30 seconds, and the key is never written to a log, a case file or a stored answer. A key you typed for another server is never shown back. If the install fails, it is undone and nothing is left half done. The page then offers **Start**, **Stop**, **Apply settings** (restarts the service with new settings), **Snapshot now** (copies the recordings into one folder) and **Remove**. Remove keeps the recordings unless you tick **Delete the recordings too**, which needs the exact Blackbox name typed.\n\n**While the recorder restarts.** When you change a setting, update the recorder, start or stop it, change the level of detail or save a login, Unravis restarts the recorder for you, and Windows may ask for your OK first. During that time the status says **Applying your change** and "The recorder is restarting. This usually takes under a minute." (or "Waiting for your OK in the Windows permission window."). It is not shown as an error, and the sources keep their last known readings. Only if the recorder has not answered 90 seconds after the restart does the real **Recorder Unreachable** card appear, with what to check: that the Blackbox service is running (Services, Unravis Blackbox), then press **Check** again. When the recorder answers again the status goes back to normal and says "Restarted. Recording again." once. The same state is in `unravis blackbox status`, in the AI tool and in Code Mode (a `restarting` field with the start time and the reason); `unravis-blackbox status` shows it when the Unravis app is running on this PC and is the one restarting the recorder. A Blackbox on another server is never shown as restarting.\n\n**On another server.** The pack is a zip named `unravis-blackbox-<name>.zip`. Copy it to the server, unzip it, and run `unravis-blackbox.exe install` as an administrator (see Install). The name comes from the pack\'s `blackbox.json`, so you do not need to type it. The install prints the read key once on that server; copy it then, and use it in Add. For a Blackbox on another server Unravis offers script steps only. It never stops, starts or removes anything there.\n\n## Add\n\n**Add one by folder, share or address** adds a Blackbox that already exists. Type one of:\n\n- a folder on this PC, for example `D:\\UnravisBlackbox`;\n- a network share, for example `\\\\web-b\\UnravisBlackbox`;\n- an address and port, for example `web-b:7788`.\n\nUnravis does not scan the network. It only goes where you point it. Only an address needs a read key. A folder or a share needs none, so the field is not shown. The key is sent once to be tried, then sealed with Windows data protection and kept on this PC. It is never put in a case file or an export, and it is not shown again. A wrong or old key can be replaced with **Type a new read key**.\n\nAdd checks the place first and reports one of the states below. Adding the same Blackbox twice, by the same place or by the same server name and recorder name, is refused with a note that it is already in the list. Redirects are never followed. If a share drops while it is being read, the Blackbox shows **Unreachable**. **Check again** reads it afresh.\n\n**Scan this PC** looks for a Blackbox installed on this PC. If it finds one that is not in the list, it offers **Add it to the list**.\n\n## States\n\nEvery Blackbox is in one of nine live states, plus **Pulled copy** (below the table). The sticker carries the word, and the readiness word is what a case step says: **Ready**, **Partly ready** or **Cannot test yet**. A sticker is never colour alone.\n\n| State | Readiness | What it means and what to do |\n| --- | --- | --- |\n| Running | Ready | Nothing to do. It is recording. |\n| Running late | Partly ready | No sample for more than three intervals. On the server, open Services, find UnravisBlackbox and restart it. |\n| Stopped | Partly ready | Start it again. On this PC press Start. On another server use Services. For another server the app says: Start it from Services on that server. Unravis does not start another server. |\n| Disk low | Partly ready | Free space on that drive, or lower the size limit. Recording resumes by itself. For a Blackbox read by address, the sticker shows Disk low when the drive has less than 10% free, whatever `minFreePercent` is set to; for a folder or share it comes from the recorder\'s own pause event. If it is still recording, the app says: Free space on that drive, or lower the size limit, before it pauses. |\n| Clock differs | Partly ready | Fix the clock on that server. Until then, events less than a second apart are not put in order. |\n| Not found | Cannot test yet | Check the folder, share or address, then check again. |\n| Unreachable | Cannot test yet | Check that the server is on and that Unravis can reach and read it, then check again. For an address the app says: Check that the server is on. Check that Listens on is the server address, not 127.0.0.1. Check that the port is open to this PC. Then check again. |\n| Incomplete | Partly ready | Some recording files could not be read to the end. Press Check again. If it stays, copy the files again. The recording has gaps. A gap of up to 2 minutes only warns. A longer gap makes the minutes inside it "Cannot test yet". |\n| Not placed | Cannot test yet | Place a Blackbox before you need it. Until then host steps say "Cannot test yet". |\n\n**Pulled copy** (Partly ready) is a snapshot taken from a server and saved here. It is not a recorder that is running now, so it shows its last sample time and nothing is expected to update. Stopped is Partly ready because the recordings are kept and can still be read. Clock differs means the server clock and this PC differ by more than a second. Not found means the folder, share or address does not exist. Unreachable means nothing answered, the key was refused, or the share dropped. Not placed is a this-PC entry whose service is gone; place a Blackbox again, or forget the place.\n\n![State Running, web-a, dark](screenshots/P9/p9-state-running-dark.png)\n![State Running, web-a, light](screenshots/P9/p9-state-running-light.png)\n\nThe Blackbox on this PC also shows its read key, masked. **Show** reveals it for 30 seconds and **Hide** puts it away at once. **Copy** puts it on the clipboard without showing it. (Not with the key keeper: there Show and Copy are refused; see [Security](security.md).) This is for giving the key to another PC\'s Unravis. The demo key in the picture is made up.\n\n![The read key of web-a shown, dark](screenshots/P9/p9-read-key-dark.png)\n![The read key of web-a shown, light](screenshots/P9/p9-read-key-light.png)\n\n![State Running late, web-b, dark](screenshots/P9/p9-state-running-late-dark.png)\n![State Running late, web-b, light](screenshots/P9/p9-state-running-late-light.png)\n\n![State Stopped, web-old, dark](screenshots/P9/p9-state-stopped-dark.png)\n![State Stopped, web-old, light](screenshots/P9/p9-state-stopped-light.png)\n\n![State Disk low, web-c, dark](screenshots/P9/p9-state-disk-low-dark.png)\n![State Disk low, web-c, light](screenshots/P9/p9-state-disk-low-light.png)\n\n![State Clock differs, web-d, dark](screenshots/P9/p9-state-clock-differs-dark.png)\n![State Clock differs, web-d, light](screenshots/P9/p9-state-clock-differs-light.png)\n\n![State Not found, old-box, dark](screenshots/P9/p9-state-not-found-dark.png)\n![State Not found, old-box, light](screenshots/P9/p9-state-not-found-light.png)\n\n![State Unreachable, web-e, dark](screenshots/P9/p9-state-unreachable-dark.png)\n![State Unreachable, web-e, light](screenshots/P9/p9-state-unreachable-light.png)\n\n![State Incomplete, web-f, dark](screenshots/P9/p9-state-incomplete-dark.png)\n![State Incomplete, web-f, light](screenshots/P9/p9-state-incomplete-light.png)\n\n![State Not placed, web-g, dark](screenshots/P9/p9-state-not-placed-dark.png)\n![State Not placed, web-g, light](screenshots/P9/p9-state-not-placed-light.png)\n\n**Clock differs** is only checked for an address, where the server reports its own clock. **Disk low** for a folder or share comes from the recorder\'s own pause and resume events in the manifest. A recording in a newer format than Unravis knows, a refused key and a throttled address all show as **Unreachable**, with the reason in the detail line.\n\n## SQL Server: deeper checks in the charts\n\nIf the Blackbox\'s SQL service is on (an administrator runs `unravis-blackbox install-sql`, runs the printed grant in SSMS, then runs `enable-sql`), **Open charts** also lists a group called **SQL Server: deeper checks**. It draws what the service read from the local SQL Server: requests running at once and how many were blocked, the time requests spent in each wait type, tasks waiting for a processor, queries waiting for memory, tempdb use, the time a read or write to a database file took, and the state of availability-group databases. Running backups, restores and database consistency checks (DBCC) are counted in the requests figure. These are numbers only: no query text, login, program or database name is recorded or shown, unless an administrator turns on the deep profile with query text. A database is shown by its number.\n\nWhat the SQL service collects is set by `sql.profile` in `blackbox.json`: `standard` (the default, the original checks), `everything` (more checks) or `deep`. `sql.extras` adds single checks by name. `sql.queryText` is off by default and counts only with the `deep` profile; then the service also keeps the text of the heaviest statements, with literals and credentials removed.\n\n`sql.queryStore` is off by default and works with every profile. An administrator turns it on with `unravis-blackbox config set sql.queryStore on`. The service then reads, one database at a time, the 20 plans with the longest runs of the last hour from each user database that has Query Store on: run and processor times, how often each ran, whether the plan is forced and how many plans the query had. A database, plan and query are numbers; no text and no database name is kept. The recorder\'s login needs a user in each database it should read (`unravis-blackbox grant` prints the lines), and nothing more: a database where it has more rights is left out and says so. Databases with auto-close on are never opened. Read it with `unravis blackbox series --group sqlDmv.queryStore`.\n\nTo see where SQL recording stands, an administrator runs `unravis-blackbox sql-status`. It says in plain words whether the SQL service is not installed, needs the grant, is working or is turned off, and gives the one next step. It never connects to SQL and starts nothing. After a failed connect it also says why in one word: connect, tls, login, timeout, query or other. This is the first thing to run on a server you have not seen before. `setup-sql` is the one-call path Unravis itself uses: it installs the SQL service if needed, saves the login (or uses Windows sign-in) and starts it.\n\nFor a named SQL instance, or a port that is not the default, set `probe.instance` or `probe.port` (not both; the SQL Server must be on this PC). The same settings can be changed with `config set`.\n\nThe service\'s folder can only be opened by administrators, so Unravis reads these files through the Blackbox\'s own address, with the same read key as the rest. A Blackbox added as a folder or share shows a note instead of the lines. A line is left out for a moment where the service took no reading (for example the first minute after it starts, when waits have nothing to be compared with); it is never drawn as 0.\n\n### A SQL login instead of Windows sign-in\n\nBy default the SQL service signs in to the local SQL Server with its own Windows account. If it must use a SQL login instead, or the SQL Server is on another machine, an administrator runs `unravis-blackbox set-sql-login --login-stdin` and gives it `{"server":"...","user":"...","password":"..."}`. The safer way to deal with a certificate that cannot be checked is to pin it: run `unravis-blackbox sql-fetch-cert` (this PC only, administrator only; it reads the server\'s public certificate and saves it, with no login), then `unravis-blackbox config set probe.serverCertificate fetched`. Add `"trustServerCertificate":true` only if the certificate still cannot be checked. Before it sends anything (the first packet, the certificate exchange, the login or the password), the SQL service and `sql-fetch-cert` check that the program that answered on this PC\'s SQL port is a Windows service or runs under a service account, the same check as for Redis and MongoDB. Any other program (for example one a user started while SQL Server was stopped) is sent nothing: the SQL service reports `listener-not-trusted` and tries again later, and `sql-fetch-cert` stops with `fetch-not-trusted` and saves no certificate. A SQL Server that runs in a container or as a program someone started by hand is refused the same way. The check is made on the connection itself (the process that accepted it, found in the IPv4 and IPv6 connection tables), not on whoever listens on the port, and a connection that the table does not show is refused. A server typed as `::1` is still refused before any connection (use `.` or `localhost`); when `localhost` leads to the IPv6 loopback address, that connection is checked by the same rule. `sql-fetch-cert` still waits for a slow server, but stops with `fetch-timeout` when the server sends nothing at all for a minute. The login is saved sealed inside the service\'s own folder. It is not in the settings file, the logs, a pack or a case, and Unravis never shows it. `clear-sql-login` deletes it. `unravis-blackbox remove-sql --confirm-name NAME` (the Blackbox name) removes the SQL service and prints a revoke script that you run yourself in SSMS; the Blackbox never runs it. The same limits apply: the login may only read performance data, and the service does not record while it has more rights than read-only.\n\nWhen SQL Server shows **No access** for a recorder that signs in with a SQL login, the script on the card, in the step-by-step guide and in the note for the administrator grants the two read rights to that SQL login (for example `[blackbox_reader]`), not to the recorder\'s Windows account, and creates nothing, because the login already exists. The login name is written as one bracketed SQL name with any `]` doubled, so no name can add SQL of its own. A name that cannot be written that way (empty, starting with a space, longer than SQL Server\'s 128-unit limit, or with a semicolon, `--`, `/*`, `*/`, a character that does not print, or a look-alike of SQL punctuation such as a fullwidth bracket) is not written at all: the card then shows the Windows-account script and the line that says to give the same rights to the SQL login. The same grant comes from `unravis blackbox fix-script sql --login NAME` and from the MCP tool `blackbox_get_fix_script` with `login`.\n\nFrom a command line, `unravis blackbox status` says how the recorder signs in to SQL Server ("SQL Server sign-in: the SQL login blackbox_reader"), and the SQL card\'s command is `unravis blackbox fix-script sql --login blackbox_reader`, so the script it prints is the same grant. An AI client reads `sqlSignIn` and `sqlLogin` in the recorder block of `blackbox_get_status` and passes the login to `blackbox_get_fix_script`.\n\n## IIS request logs in the charts\n\nWhen the recorder reads the IIS logs of a web server, the charts show one card for each website, the busiest first, in the group **IIS request logs** (open the charts from the server\'s row in the Blackbox list). A card has strips for requests, failed requests (4xx and 5xx), server error codes, slow requests, response time, reading the log, and the part of the log not read yet. The line under the card name says, in plain words, whether requests failed or were slow in the window.\n\n- **Pick lines.** In the side list, the group **IIS request logs** has one entry per website. Tick a line to add it to that site\'s card. **More lines** under a card adds the exact error codes, the slow requests or the reading health. **Only slow-or-failing lines** shows requests, 5xx failures, the 95th percentile time and requests over 5 seconds for the busiest site.\n- **Gaps are not zeros.** A break in a line means the log was not read then (the recorder was off, or the log could not be opened); a 0 means it was read and nothing happened.\n- **Sites that are not read.** IIS logs are read only for sites with logging on and a daily W3C log file. When the recorder says why some sites were left out (log not daily, logging off, one central log for all sites), the card list ends with that sentence, counted by reason, and **How to turn logging on**; when every site was left out, the sentence shows in place of the cards. A recorder that does not write the reason yet shows no sentence. A site whose log folder is a link or junction (or a mount folder) is not read either: nothing behind the link is listed or read, and its card shows **Not readable** (the reason on the card does not name the link yet). Point IIS at the real folder to read it again.\n- **Switched off.** When the IIS lines stop while the recorder carries on, the charts say that reading the IIS logs was switched off. On this PC, **Open What to record** goes to the recorder\'s own What to record, where the row **IIS request logs (numbers only)** turns the reading on or off. Only numbers are kept: no address, page name or user name.\n- **AI helpers.** The same numbers come from `unravis blackbox series --group iisLog`, the MCP tool `blackbox_get_series` and `unravis.blackbox_get_series` in Code mode. The group\'s own lines `iisLog.leftOutNotDaily`, `iisLog.leftOutOff` and `iisLog.leftOutCentral` count the sites left out and why.\n- **Which route is slow.** Off until you switch it on with `unravis-blackbox config set web.iisroutes on` on that server. The recorder then also splits the counts by route: a method and a pattern such as `/api/payslips/{id}`. The rule is strict, so that a name can never be kept: a part of the address is shown only when it is made of words from the program\'s own short list of technical words; the first part only when it is a known root such as `api` (anything else there is `{app}`, because it is often a client\'s folder); and directly after a collection such as `employees` or `clients`, or at any place that has once held a number, a name or a code, only an action such as `search` or `export`. Everything else is `{id}`. Many of your product\'s own words are therefore hidden at first, and several routes are counted together as `/api/{id}/{id}`. To see them by name, write your routes under `iisRouteTemplates` in `blackbox.json` (see Settings); a request that matches one is recorded under exactly the text you wrote, so write no name, number or client into a template. **Disk:** the split makes every sample larger. A busy web server with 8 sites writes about 110 MB more a day (about 470 MB a day in all for that group at the worst case tried), so with the default limit of `maxGB` the recording reaches back fewer days than before; raise `maxGB` or expect a shorter history. Rank the routes by slow time, errors or requests with `unravis blackbox iis-routes`, the MCP tool `blackbox_get_iis_routes` or Code mode. On the server itself, with no app running, `unravis ops blackbox --iis-routes` gives the same ranking from the recording files (also through Salt: `unravis.blackbox iis_routes=True`). There is no chart for it yet.\n\n## Waiting requests per pool in the charts\n\nOn a web server, the charts also show **Waiting requests per pool**: the busiest five app pools (a pool is a group of websites that run together, each with its own queue) on four strips: requests waiting, the oldest waiting request, requests turned away and requests arriving. The line at the top says in plain words which pool had requests waiting and when, or which pool shows requests turned away and when that was first seen in the window.\n\n- **Usually 0.** Any waiting means a website is slower than it should be. Websites in one pool share one queue, so Unravis cannot tell which of them was slow.\n- **More than five pools.** **Choose pools** picks up to six to draw; **Show all as thin lines** draws the others faintly behind them. **Show only queueing pools** draws only the pools that had waiting requests.\n- **Lines at 0** fold to one row (for example "Nothing waited"); **Show chart** opens them. The oldest waiting request has no value while nothing is waiting, so when the pools drawn never had a request waiting, its strip says "No line here: nothing was waiting." instead of drawing 0.\n- **Numbers** under a strip gives the last, average, lowest and highest value of each pool and the counter\'s Windows name.\n- The second card, **Waiting inside the website engine (ASP.NET)**, holds the three machine-wide lines. Only look there if the first card shows waiting requests.\n- The units of the oldest waiting request and of requests turned away are as the series answer gives them; they are not yet checked on a live server. The text says "count not confirmed yet" where it cannot tell how many requests were turned away. Requests arriving are per second.\n- When the answer carries fewer lines than were recorded, the card says some are not listed.\n- The same lines come from `unravis blackbox series --group http`, the MCP tool `blackbox_get_series` and `unravis.blackbox_get_series` in Code mode.\n\n## Redis and MongoDB on the server\n\nThe recorder can collect Redis figures, slow command names, latency spikes and client counts from this PC. It can also collect MongoDB connections, operations, memory, queues and active operations. Give each a read-only user. For MongoDB on this PC, enter `localhost`, this machine\'s own name (for example `uk-01-mongo.brainpayroll.co.uk`) or its own IP address, with the port.\n\n- `unravis-blackbox redis-status` and `unravis-blackbox mongo-status` say in plain words where each stands and the one next step. When a read-only user is the next step, they print the script for it (for `redis-cli` or `mongosh`) that you run yourself. For Redis the script creates a user named `unravis-bb` that can only run the read commands the recorder needs. They never connect and never read the login.\n- `set-redis-password` and `set-mongo-credentials` test the login against the server and save it sealed for this PC. MongoDB requires `--mongo-address HOST:PORT` and accepts `--auth-db NAME`. Use `--test-only` to run the same MongoDB check and keep nothing. `--accept-wide` accepts a MongoDB user with more than read-only rights. `clear-redis-password` and `clear-mongo-credentials` remove the saved login.\n  At the console you can use `-a` for the Mongo address, `-t` for the TLS mode, `-c` for the CA file and `-n` for the Redis certificate name, and with no credential source the commands prompt for the Mongo user and password or the Redis password, with the password hidden as you type.\n- **MongoDB on another server.** Test only and Start recording each require acceptance of the warning. For `set-mongo-credentials`, pass `--accept-remote`. The CLI returns `mongo-address-not-local` when acceptance is missing or the address is a prohibited special-use address. The dialog API returns an `acceptToken` with its warning. The confirmation sends that token with `acceptRemote: true` for the same action, address, Encryption setting, CA file path, authentication database and saved link. The token expires after 10 minutes or when Unravis restarts.\n\n  > This address is another server. A Blackbox records the machine it runs on, so readings from here describe this PC, not that server. Install the Blackbox on that server to record it.\n\n  Choose an Encryption setting for a remote endpoint. To allow an unencrypted SCRAM exchange, explicitly type `--mongo-tls off` at the CLI or send `"tlsMode":"off"` to the dialog API, including when using a saved link that connects without TLS. With Insecure, the certificate is unchecked, so Unravis cannot tell whether it reached the right server. With System or Custom, the certificate is checked. The Blackbox service keeps connecting to the accepted endpoint over the network.\n\n  The recorder\'s LocalSystem account makes a direct IPv4 connection to the accepted host and port. System and Custom bind the endpoint with the certificate. Off and Insecure also seal the IPv4 address selected at acceptance. If the name stops resolving to that IP, or the login was saved under the earlier rules without an IP, review the endpoint and accept it again. IPv6 literals, link-local, unspecified, multicast and limited broadcast addresses cannot be pinned. The status shows **Another server (accepted)** and the endpoint.\n\n  Saving a remote pin records the source, host and Encryption mode in the administrator audit history. If the audit write fails, the login stays saved and the CLI prints a warning to stderr. Its JSON and the dialog API return `remoteAuditRecorded: false`, and the API includes an `auditWarning` for the dialog. Tests and local saves do not write a remote acceptance entry.\n- **MongoDB encryption (TLS).** `set-mongo-credentials` takes `--mongo-tls off|system|custom|insecure` (default `off`: a plain connection, nothing changes for an existing login) and `--mongo-ca-file PATH`:\n  - `off`: no TLS. A Mongo that requires TLS closes this connection; the answer is `mongo-tls-needed` ("This Mongo may require an encrypted connection (TLS). Set Encryption to On ...").\n  - `system`: TLS, trusting the certificates this machine trusts (the Windows machine store, which is what the recorder reads: it runs as LocalSystem).\n  - `custom`: TLS, trusting only the CA certificate file you give with `--mongo-ca-file` (a full path, PEM text, certificates only: a file with a private key is refused). The system store is not added. The command reads the file (an administrator action) and keeps its text inside the sealed login. The file must be an ordinary file on a local disk of this machine. Refused with `mongo-ca-file` ("The CA file could not be read or is not a certificate. It must be an ordinary file on a local disk of this machine ..."): a file on a network share (also through a mapped drive, or through a folder link that leads to a share), a file that is itself a link, and a file Windows keeps as a reparse point, such as a OneDrive online-only file or a deduplicated file. A folder link earlier in the path that leads to a local folder is accepted. Copy it to a local folder such as `C:\\certs` and give that path.\n  - `insecure`: TLS, but the certificate is **not checked**. Use it only on a network you trust.\n\n  With `system` or `custom`, type the name on the certificate in `--mongo-address`. The answers include `mongo-tls-name` (the name does not match), `mongo-tls-untrusted` (the issuer is not trusted), `mongo-tls-invalid` (“The certificate is expired or not valid yet. Nothing was saved.”), and `mongo-tls-refused` (Mongo did not take an encrypted connection). `mongo-unreachable` means there was no answer. `login-handover` means the password was not handed over in time or was already used: type it again and press Save. `mongo-handover-mismatch` means the Blackbox and Unravis disagree about this connection\'s settings or versions (address, Encryption, CA file path, authentication database or ticket version): “The Blackbox and Unravis disagree about this connection\'s settings or versions. Update both to the same version, then try again. Nothing was saved.”\n- **The uk-01 case.** Mongo 7.0 with `net.tls.mode: requireTLS`, a certificate for the server\'s host name and a private CA, `bindIp` 0.0.0.0:\n\n  ```\n  unravis-blackbox set-mongo-credentials --mongo-address uk-01-mongo.brainpayroll.co.uk:27017 --mongo-tls custom --mongo-ca-file "C:\\path\\ca.pem" --credential-stdin\n  ```\n\n  (or `--secret-handover ID --keeper-pipe NAME` instead of `--credential-stdin`; add `--auth-db NAME` and `--accept-wide` as needed). The user and password are read from standard input as JSON `{"user":"...","password":"..."}`, never from an argument.\n- **Redis encryption (TLS).** A Redis that listens only on a TLS port (`tls-port 6379`, `port 0`) closes a plain connection. `set-redis-password` and the new `set-redis-tls` take `--redis-tls off|system|custom|insecure` (default `off`: a plain connection, nothing changes for an existing install), `--redis-ca-file PATH` (only with `custom`) and `--redis-server-name NAME`:\n  - `off`: no TLS. A Redis that requires TLS closes this connection; the answer is `redis-tls-needed` ("Redis closed the connection before it answered. This Redis may require an encrypted connection (TLS). Set Encryption to On ...").\n  - `system`: TLS, trusting the certificates this machine trusts (the Windows machine store, which is what the recorder reads: it runs as LocalSystem). Needs `--redis-server-name`.\n  - `custom`: TLS, trusting only the CA certificate file you give with `--redis-ca-file` (a full path, PEM text, certificates only: a file with a private key is refused). The system store is not added. The command reads the file (an administrator action) and keeps its text inside the sealed setting. The file must be an ordinary file on a local disk of this machine. Refused with `redis-ca-file` ("The CA file could not be read or is not a certificate. It must be an ordinary file on a local disk of this machine ..."): a file on a network share (also through a mapped drive, or through a folder link that leads to a share), a file that is itself a link, and a file Windows keeps as a reparse point, such as a OneDrive online-only file or a deduplicated file. A folder link earlier in the path that leads to a local folder is accepted. Copy it to a local folder such as `C:\\certs` and give that path. Needs `--redis-server-name`.\n  - `insecure`: TLS, but the certificate is **not checked** (a certificate must still be sent). Use it only on a network you trust.\n\n  The connection is always to this machine (127.0.0.1); the Blackbox has no host option for Redis. A certificate is for a name, not for 127.0.0.1, so `--redis-server-name` is the name that is on the certificate (the server\'s own name, not `localhost`); it is only the name the certificate is checked against. The answers are fixed: `redis-tls-name` (the name does not match), `redis-tls-untrusted` (the issuer is not trusted; give the CA file), `redis-tls-invalid` (expired or not valid yet), `redis-tls-refused` (this Redis did not take an encrypted connection; set Encryption to Off), `redis-ca-file` and `redis-ca-key` (the CA file could not be read, or it holds a private key), `redis-tls-mode` (the flags do not fit together). `redis-unreachable` still only means no answer at all.\n\n  The setting is kept sealed, in its own file (`tls.sealed`) in the locked `redis` folder next to `password.sealed`, so a Redis with TLS and **no password** works too. No file means off. The order never changes: the connection to 127.0.0.1, then the check of which program answers on the port, then the TLS handshake (which checks the certificate, unless `insecure`), and only then, if Redis asks for it, the password. A password is never sent to a program that failed the first check, and never over a connection whose certificate failed (`insecure` is the one choice that skips that check).\n- `set-redis-tls --redis-tls MODE ...` saves only the encryption setting (no password), after one PING test that sends no password (`--skip-test` saves without it). `set-redis-tls --clear` (or `--redis-tls off`) removes the setting. `set-redis-password` with the same flags saves both in one step; without `--redis-tls` it leaves the saved setting as it is and uses it for its test; `--redis-tls off` removes it.\n- **The uk-01 case (Redis).** Redis with `tls-port 6379`, `port 0`, a certificate for the server\'s host name and a private CA:\n\n  ```\n  unravis-blackbox set-redis-password --redis-tls custom --redis-ca-file "C:\\path\\ca.pem" --redis-server-name uk-01-redis.brainpayroll.co.uk\n  unravis-blackbox set-redis-tls --redis-tls custom --redis-ca-file "C:\\path\\ca.pem" --redis-server-name uk-01-redis.brainpayroll.co.uk\n  ```\n\n  The first reads the password from standard input (or `--credential-stdin` JSON, or `--secret-handover ID --keeper-pipe NAME`) and saves it with the setting; the second is for a TLS Redis that asks for no password. Not verified on a live server yet.\n- The login is never printed, and it is not in `blackbox.json`, a pack or a case. These commands need an administrator. Unravis can hand a typed password to these commands through the key keeper, which holds it only until the command fetches it once.\n\n## Check a database\'s connection\n\nOpen the Blackbox panel (Blackbox in the header, or More > Blackbox on a narrow window), then More under a recorder. A recorder is the small program that watches a server\'s databases. Under Connections, Check connection signs in to SQL Server, Redis or MongoDB once and only reads; Check all three does the three one after the other. When all three are set up and pass, the summary says "All three work. Nothing to fix." A database with nothing saved says Not set up, and What was checked says that nothing was tried. When this PC was asked and has no recorder, the panel says so; you can still check the databases of a recorder on another server.\n\nEach database has a badge: **Works** when the check signed in and read, **Login refused** when the user name or password was refused, **Cannot reach** when the server did not answer, **Failed** for any other problem (the line under it says which), **Not set up** when nothing is saved, and **Not checked yet** before the first check. From a command line, `unravis blackbox check sql` (or `redis`, `mongo`; add `--connection NAME` for a saved connection) checks one database and its Result line says the same words (Works, Not set up, Login refused, Cannot reach or Failed), with the short reason code after a failure. An AI client uses `blackbox_check_connection`.\n\n## Connect MongoDB: a user that can do more than read\n\nWhen the MongoDB user you test has any right beyond reading, the Connect pop-up says: "This MongoDB user can do more than read. The recorder should have its own read-only user." The recorder still only reads. Make the read-only user with the script in step 2, or tick I accept this to go on with that user. In the Blackbox tutorial, Skip tour saves it as seen; press Esc to close the tour and see it later.\n\n## What happened in a recording\n\nOpen charts, then **What happened**, to see the timeline of the time range you are looking at: crash dumps, restarts of the recorder, Windows events, and time with no recording.\n\n- **Restart marks.** Each mark on the Restarts lane starts with **Restart at** and the time, then says what kind of start it was. A start after a clean stop is called **Clean stop and restart**: the earlier run stopped cleanly and there is nothing for you to do.\n- **Held back.** When the recorder held back a reading, the list under the timeline says **Held back:** and which reading, with the reason. A reading this copy of Unravis does not know is called **Reading held back**, still with the reason. If the recorder\'s note cannot be read at all, the line also says that this copy of Unravis cannot show which reading was held back, or why.\n- **Windows events.** The list gives each event\'s ID. Look up event IDs in Event Viewer on the recorded PC.\n- **Recording health.** The table under the timeline gives the Blackbox state, the samples in this range, the time with no recording and the recording files.\n\nThe network lines are called **Network data in** and **Network data out**, with the Perfmon counter name in brackets (Bytes Received/sec, Bytes Sent/sec).\n\nFrom a command line, `unravis blackbox events --host NAME --start T --end T` lists the markers with a MEANING column that gives each the title What happened gives it, such as Clean stop and restart, Held back with the reading (by its id, as `unravis blackbox series` names it) and its reason, or a reading read less often by design. An AI client gets the same facts from `blackbox_get_events` (each marker\'s `restart`, `heldReason`, `group` and `everySeconds`); the recorder\'s own note text is never shown.\n\n## Use in a case\n\nStep 9, Host and network, asks one question: was the web server or the SQL server short of CPU, memory or disk? A case that names a Blackbox as a source reads it once, for the incident window and the reference window. The case keeps only the Blackbox name. It never keeps the address, the folder or the read key.\n\nTo use one, open the case, open **Blackbox** in the header, open the Blackbox and press **Use in this case**. A case reads one Blackbox, so press **Stop using it in this case** before choosing another. Stopping only takes the name out of the case. The Blackbox and its recordings are as they were.\n\n![Step 9 read from web-a, dark](screenshots/P9/p9-step-9-dark.png)\n![Step 9 read from web-a, light](screenshots/P9/p9-step-9-light.png)\n\nThe panel can also run the same read by hand: open a Blackbox, open **Step 9: choose the windows to read**, type the two windows and press **Read the host for these windows**. This is how the pictures here were made. In this release the host data gives CPU, memory, disk and network. Checks that need the database or the process list stay **Cannot test yet**, so Step 9 is at most **Partly ready**.\n\n### Gaps\n\nA recording can have holes: the PC was busy, the service was restarted, the share dropped. Missing minutes are never counted as zero.\n\n- A gap of **2 minutes or less** only warns. The check runs on the minutes that exist.\n- A gap of **more than 2 minutes** is not tested. Those minutes say **Cannot test yet**, and the warning lists each one with its start, end and which window it falls in.\n\nWhere the long gap falls matters. A gap of more than 2 minutes in the incident window hides minutes of the very window being judged, so the host step cannot be read as flat and says Cannot test yet. The same gap in the reference window only means the usual level is known from fewer readings, so the answer is weaker and reads Partly ready rather than Cannot test yet.\n\n![A gap longer than 2 minutes in the reference window of web-b, dark](screenshots/P9/p9-gap-warning-dark.png)\n![A gap longer than 2 minutes in the reference window of web-b, light](screenshots/P9/p9-gap-warning-light.png)\n\nIf the Blackbox is removed from this PC while a case uses it, the entry stays and shows Not placed. The case says the Blackbox could not be read, and Step 9 is not Ready. If the entry is also forgotten, the case says the Blackbox is no longer in the list. The case itself is not changed. Reading never changes the Blackbox.\n\nScreenshots in this page are made on a developer PC. The CI runner is the reference renderer, so they are replaced on the next CI run.\n\n## About the recorder\n\nThe sections below describe the recorder program itself.\n\n## What it records\n\nAt every sample (`intervalSeconds`, 15 by default) it writes one line. Most sources run at every sample; a few run less often (for example the server facts and the file paths once an hour, and the free space of every drive once a minute). The `collectors` setting can change how often a source runs.\n\n- CPU use of the whole machine, available memory, committed memory, disk queue length and network bytes in and out.\n- Free space of every fixed drive (up to 16, by drive letter), as a percent and in bytes.\n- The busiest processes: name, process id, start time, CPU seconds, CPU percent, working set, private bytes, handles and threads.\n- Process starts and exits (`procStarts`, `procExits`): how many processes started and how many ended since the previous process read, from the same process list (nothing more is read). The first read after the recorder starts is marked `procBaseline` and has no counts. A process that starts and ends between two reads is not seen. With the process scope `all` (`record.processScope`) it also writes `procStartNames`, the image names of up to 10 started processes (the file name only, never a path, command line or user), and `procStartNamesMore`, how many other names were left out. With any other scope (top 10 is the default) only the counts are written, so the name of a short-lived program such as an admin tool or installer is not recorded. With `record.processes` off none of this is recorded.\n- A catalogue of the `*.log` files found in `logPaths` (path, size, last write time). It does not open, copy or read the content of those files.\n- Web and network: HTTP queues, IIS, ASP.NET, TCP connections and resets, and the processes holding the most TCP sockets (process id, how many sockets, and how many of them are waiting or established; never a name or an address).\n- Runtime and programs: .NET memory and threads, CPU, memory and IO of the programs you watch (`targets`), and selected Windows events. When a recording is read into a case, each watched program is shown by a label of that case, such as `pool-1a2b3c4d` or `service-1a2b3c4d`, never by its app pool or service name. The same program keeps its label in that case. If the case cannot make such a label, the program figures are left out and the import says so.\n- Server facts: versions, services, certificate end dates, the crash dump list, the places of logs and settings files (path, size, time, never content), boot time and network link speeds, and VM counters on a virtual machine.\n- SQL Server on the same PC: host counters and the SQL ERRORLOG, apart from the deeper checks above. If you saved a list of SQL counters in the picker (`sql.hostCounters`), only the counters on that list are read. The picker shows thirteen; eleven more (cancels, logins, log and tempdb space, memory targets and others) are read only when you add their names to the list. `unravis-blackbox config show` names the ones your list leaves out.\n- Redis and MongoDB, when you set them up. A remote MongoDB requires explicit acceptance for its exact address. Both need a read-only login.\n- Extra Windows counters and extra paths that you add yourself in `counters` and `paths`.\n\nRun `unravis-blackbox config show` to see every source with its id, what it reads and whether it is on.\n\nIt does not record request bodies, passwords, environment variables or command lines.\n\nRecordings are plain text, one JSON line per sample, one file per hour: `bb-YYYYMMDD-HH.ndjson`. A `manifest.json` next to them lists the files and is rewritten atomically. If two samples are more than three intervals apart, the manifest records a gap, with its cause when the recorder knows it (for example `disk-low`), so the case screens show "no data" instead of a flat line.\n\nSettings are in `blackbox.json`. Before install it sits next to the program in the unpacked zip; install keeps the live copy in `%ProgramFiles%\\Unravis Blackbox`, next to the installed program (see Install):\n\n| Setting | Default | Meaning |\n| --- | --- | --- |\n| `name` | computer name | The name shown in Unravis and in the service description |\n| `folder` | `D:\\UnravisBlackbox` (`C:\\UnravisBlackbox` with no D: drive) | Where recordings go |\n| `intervalSeconds` | 15 | Seconds between samples |\n| `keepDays` | 7 | Delete recordings older than this |\n| `maxGB` | 2 | Delete the oldest recordings above this size |\n| `minFreePercent` | 10 | Delete the oldest recordings when the drive has less free space |\n| `port` | 7788 | Status page port |\n| `bind` | `127.0.0.1` | Address the status page listens on. Loopback means only this computer can reach it (decision A53) |\n| `record.processes` | true | Record the busiest processes |\n| `record.logsCatalogue` | true | Record the log file catalogue |\n| `record.copyLogsOnSnapshot` | false | Include log files in a snapshot |\n| `logPaths` | IIS log folder | Folders searched for log files |\n| `probe` | empty | How the SQL service reaches the local SQL Server: `port` or `instance` (not both), and a certificate to trust (`serverCertificate`, or `certificate` with `hostNameInCertificate`) |\n| `sql` | standard set | `profile` (`standard`, `everything`, `deep`), `extras`, `queryText` |\n| `targets` | none | Up to 32 app pools or Windows services (`kind` `appPool` or `service`, and `name`) to record in detail |\n| `collectors` | every source every sample | Switch single sources on or off and set how often each runs. Two are off until switched on: `proc.netcore`, and `web.iisroutes`, which splits the IIS request counts by route (read it with `unravis blackbox iis-routes`; it uses more disk, so the history gets shorter) |\n| `iisRouteTemplates` | none | Only with `web.iisroutes`. Your own route names, for example `["/api/payslips/{id}/lines", "/api/bacs/{id}"]`. Each starts with `/`, has 1 to 8 parts of letters, digits, `.`, `_` and `-` (at least one letter) or a placeholder such as `{id}` that stands for any one part; no query, no `%`, no spaces, no empty part; at most 64 entries of at most 120 characters. A wrong entry refuses the whole file and names the entry. Letter case does not matter; the first matching entry wins. The names are yours: never write a person, a client or a number into one. Another PC that reads the recording shows these routes by name only when its own `blackbox.json` lists the same entries |\n| `counters` | none | `extra`: more Windows performance counters to record |\n| `paths` | none | `extra`: more files or folders to report (path, size and time only) |\n| `redis` | standard set, port 6379 | What is read from Redis on this PC |\n| `mongo` | standard set, port 27017 | What is read from MongoDB on this PC |\n| `autoUpdate` | install | `mode`: `install`, `notify` or `off` (no network call), and `intervalMinutes` |\n\nThis table lists the settings of the file. `unravis-blackbox config show` prints the settings in force.\n\n## Install\n\nCopy `unravis-blackbox.exe`, `blackbox.json` and `README.txt` to the server. Open PowerShell as administrator in that folder and run:\n\n```\n.\\unravis-blackbox.exe install\n```\n\nWithout `--name`, the name is the one in the pack\'s `blackbox.json`, or the computer name when there is no pack. Add `--name web-b` to choose a name, `--folder E:\\Rec` to choose the folder, `--port 7790` for another port, `--bind 10.0.0.5` (or `0.0.0.0`) to let other computers reach the status page; see Status page below. Add `--json` for one line of machine-readable output. A success has `"ok":true` and the fields `readKey`, `service`, `folder`, `port`, `name`, `exePath` and `configPath`; a failure is `{"ok":false,"reason":"port-busy","message":"..."}` with one of the reasons listed below.\n\nIt does these things, in this order:\n\n1. Checks the install can work: administrator rights, no Blackbox installed yet, port free, folder writable with at least 1 GB free, and that antivirus has not quarantined the program.\n2. Makes the recordings folder and the program folder `%ProgramFiles%\\Unravis Blackbox`, and restricts both so only administrators and the system can change them (ordinary users can still read the recordings folder). The service runs as the system account, so it never runs the program from the unpacked zip, where other users might be able to replace it: install copies `unravis-blackbox.exe` into the program folder, and keeps `blackbox.json` and the fingerprint of the read key there too.\n3. Creates the `UnravisBlackbox` Windows service from that copy (automatic start, restarts itself after a crash).\n4. Starts the service and opens its status page once to check that it answers.\n\nThe read key is printed once:\n\n```\nInstalled. The UnravisBlackbox service is running.\nFolder: D:\\UnravisBlackbox\nProgram and settings: C:\\Program Files\\Unravis Blackbox\nStatus port: 7788\n\nRead key (shown once, copy it now):\n  ubk-...\n\nOnly a fingerprint of the key is kept on this server.\n```\n\nCopy the key now. Unravis asks for it in Add. If you lose it, remove and install again to get a new one.\n\nIf something fails, the install says why and undoes everything it started, so a second try starts clean. The reasons, as the install reports them:\n\n| Reason | Meaning | What to do |\n| --- | --- | --- |\n| `no-admin` | Not run as administrator | Open PowerShell as administrator |\n| `service-exists` | A Blackbox is already installed | Use `apply` to change settings, or `remove` first |\n| `port-busy` | Another program uses the port | Choose another with `--port` |\n| `folder` | The folder is read-only or has under 1 GB free | Choose another with `--folder` |\n| `antivirus` | The program file was removed or changed during install | Allow `unravis-blackbox.exe` in the antivirus, then retry |\n| `other` | Something else went wrong | Read the message |\n\nOther commands:\n\n| Command | What it does |\n| --- | --- |\n| `start` / `stop` | Start or stop recording. Recordings are kept |\n| `apply` | Check `blackbox.json`, then restart with the new settings. A broken file is refused and nothing is stopped |\n| `snapshot` | Copy the recordings (and, if set, the log files) to `<folder>\\snapshots\\<name>-YYYY-MM-DD-HHMM` |\n| `run` | Record in this window instead of as a service. Ctrl+C stops it |\n| `version` | Print the version |\n| `update` | Replace the installed program with this one and restart the service if it was running. Settings, key and recordings are kept; the old program is kept as `.old` |\n| `bundle` | One zip for one question: the recordings of the last `--since` (default 2h, up to 7d), the settings, the newest server facts and a list of every file with its SHA-256, in `<folder>\\snapshots`. `--out` names it |\n| `config set`, `config show`, `config validate`, `config history`, `config rollback` | Change one source or setting (checked, applied, watched for a minute and rolled back by itself if the recorder is not healthy), print the settings in force, check a file, list the last 20 changes, or put back the settings from before the last change |\n| `sql-status`, `sql-fetch-cert`, `setup-sql`, `set-sql-login`, `clear-sql-login`, `remove-sql` | The SQL service; see SQL Server above |\n| `redis-status`, `set-redis-password`, `clear-redis-password`, `set-redis-tls`, `mongo-status`, `set-mongo-credentials`, `clear-mongo-credentials` | Redis and MongoDB; see above |\n| `vm-probe` | Read-only: list which VMware counters this host has and what they read |\n| `diag-probe` | A read-only test: ask one running .NET process (`--pid`) for 20 seconds of runtime counters, then stop |\n\nEvery command also accepts `--config FILE` (the `blackbox.json` to use), `--key-file FILE` (the read key fingerprint) and `--json` (one line of machine-readable output).\n\n## Remove\n\n```\n.\\unravis-blackbox.exe remove\n```\n\nstops and removes the service, deletes the stored fingerprint of the read key and the installed copy of the program (when it is not the one running the command; if you run `remove` from the program folder, `unravis-blackbox.exe` stays and can be deleted by hand). The recordings stay. The installed `blackbox.json` (and its `.bak`) is deleted with the program copy; a copy next to an unpacked zip stays.\n\nAfter an install, run `apply`, `remove` and the other commands from the program folder, or from the unpacked zip: they use the installed `blackbox.json` when there is one.\n\nTo delete the recordings too, type the Blackbox name so a slip cannot do it:\n\n```\n.\\unravis-blackbox.exe remove --delete-recordings --confirm-name web-b\n```\n\nThis deletes only the files the Blackbox made (recordings, `manifest.json`, leftovers and the `snapshots` folder). It removes the folder itself only if nothing else is in it.\n\n## Housekeeping\n\nThe Blackbox cleans up after itself and this cannot be turned off, so it cannot fill the drive. At start and then about once a minute it deletes the oldest recordings when any of these is true:\n\n- A recording is older than `keepDays`.\n- All recordings together are over `maxGB`.\n- The drive has less than `minFreePercent` free.\n\nThe file being written is never deleted. If Windows will not let a file go (a reader has it open), the Blackbox skips it, carries on with the next file and the other limits, notes it in the manifest, and tries again at the next pass; a recording that is paused for a full drive stays paused until the drive really has room. Age deletes at most 6 files per pass, and skips the pass right after the clock jumps forward, so a wrong clock cannot erase the history in one go. Snapshots are not touched by housekeeping: delete them yourself when you have what you need.\n\nIf the drive is still low after everything older has gone, recording pauses, the status page shows state `disk-low`, and recording resumes by itself once there is room. The pause shows up as a gap with cause `disk-low`.\n\n## Status page\n\nThe recorder runs a small read-only web server on `port`. It answers only GET and HEAD. Every answer needs the read key in the `X-Blackbox-Key` header, except the plain `/` line, which answers without a key from this PC only (from elsewhere it is 404). The key is never accepted in the address. An address that sends too many wrong keys in a minute is turned away for a while, and at most 8 requests are served at the same time.\n\n| Path | Answers |\n| --- | --- |\n| `/status` | State, counts and free space (below) |\n| `/manifest` | The manifest of recordings |\n| `/files` | The list of recording files |\n| `/files/<name>` | One recording file |\n| `/diag` | The recent text of the recorder\'s own diagnostics log |\n| `/sources` | Where the logs of this server are (paths and counts only) |\n| `/sql/files/<name>` | One file of the SQL service, read through this address because its folder is administrators only |\n\nStates: `running`, `running-late` (the newest sample is more than three intervals old, for example under heavy load), `disk-low` and `stopped`.\n\nEvery answer carries the Blackbox clock in `time`, so Unravis can show a clock difference between the server and the PC reading it.\n\nThe page listens on this computer only (`127.0.0.1`) until you opt in. To let Unravis read it from another PC, do both: set `bind` to the server address (or `0.0.0.0`) in `blackbox.json` and run `apply` (or install with `--bind`), and add a Windows Firewall rule for the port that allows only the addresses you type. Without both steps nothing on the network can reach it.\n\nCaptured `/status` answer from a foreground run of `unravis-blackbox run`, 30 seconds at the default 15 second interval (`p8-status-json`; the computer name and version are replaced):\n\n```json\n{"format":1,"time":"2026-10-27T20:38:08.6343162Z","name":"web-b","version":"0.1.0","host":"SERVER01","state":"running","run":"16f9a0caf978","intervalSeconds":15,"started":"2026-10-27T20:37:30.7575331Z","firstSample":"2026-10-27T20:37:30.757Z","lastSample":"2026-10-27T20:38:00.757Z","samples":3,"files":1,"bytes":9890,"gaps":0,"freePercent":35.62075395669758,"minFreePercent":10,"keepDays":7,"maxGB":2,"manifestOK":true,"writeOK":true,"probe":{"enabled":false}}\n```\n\nA wrong or missing key gets HTTP 401:\n\n```json\n{"error":"the read key is missing or wrong","format":1,"time":"2026-10-27T20:38:08.6715332Z"}\n```\n\n## Command line and AI tools\n\n| On screen | Command | AI tool |\n|---|---|---|\n| Open status | `unravis blackbox status` | `blackbox_get_status` |\n| Charts and events | `unravis blackbox series`, `unravis blackbox events`, `unravis blackbox facts` | `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_facts` |\n| Suspects and Diagnostics | `unravis blackbox suspects`, `unravis blackbox diagnostics` | `blackbox_get_suspects`, `blackbox_get_diagnostics` |\n| Host card (incident against a normal window) | `unravis blackbox host-reading` | `blackbox_get_host_reading` |\n| Coverage and history | `unravis blackbox coverage`, `unravis blackbox history` | `blackbox_get_coverage`, `blackbox_get_history` |\n| Checks and fix steps | `unravis blackbox doctor`, `unravis blackbox check`, `unravis blackbox fix-script` | `blackbox_doctor`, `blackbox_check_connection`, `blackbox_get_fix_script` |\n| What is recorded and disks | `unravis blackbox record get`, `unravis blackbox disks get` | `blackbox_get_record`, `blackbox_get_disks` |\n\n**A note for another server\'s admin.** Unravis cannot check or change another server. When a Blackbox there needs help, its status offers **Copy a note for the server admin**. The note names the server and what is wrong, and asks the admin to run `unravis-blackbox doctor` in PowerShell as administrator on that server and send back what it prints. The check only reads and changes nothing. The note holds no password.\n\n**Save a bundle for support** is in Check this PC once three checks in a row find the same problem, unless the recorder is not installed, its settings cannot be read or its recordings folder is missing (the bundle needs all three). Windows asks for your approval each time, then the recorder saves the last 2 hours of its own notes into one zip in the recordings folder, under `snapshots`, and the screen shows where. Send support the zip and the `.manifest.json` file beside it, which lets them check that the zip arrived whole. It changes no settings. It needs administrator approval because the recordings folder and the recorder\'s settings can be changed only by administrators. There is no command or AI tool for it, because a person has to be at the Windows approval prompt. A server admin can run `unravis-blackbox bundle --since 2h` in an administrator window on that server instead.\n\n**Take a snapshot** on this PC\'s recorder asks Windows for your approval each time, because the recordings folder can only be changed by administrators. If you say no, nothing is changed. From a terminal, run `unravis-blackbox snapshot` in PowerShell as administrator. MCP and Code mode cannot take a snapshot.\n\n`unravis blackbox record set` and `unravis blackbox disks plan` only say what a change would do. Make the change in the app. Add `--help` to a command to see what it needs. An AI host with limited access cannot use these tools. They are for an AI tool you run yourself on this PC.\n',xe=`# Cases

A case keeps one investigation together: the files you added, your theories, the health checks you ran, and the story of what you did. Cases are saved on this computer, in your Unravis folder.

## The case list

The start page lists your cases. Open one, type a case code, restore a case from a case file, or create a new case. A closed case is marked Closed.

![The case list, dark](screenshots/P1/p1-case-list-dark.png)
![The case list, light](screenshots/P1/p1-case-list-light.png)

The case list pictures show made-up cases from the capture demo. They are not real investigations.

## Create a case

On the start screen, the card Start with your logs has the button Create a new case. Press it. The guide walks you through the steps. Step 1 asks what you are looking at.

![Create a case, step 1, dark](screenshots/P1/p1-create-1-dark.png)
![Create a case, step 1, light](screenshots/P1/p1-create-1-light.png)

Step 2 is Sources. It can be skipped, and data can be added after the case is made. **Import files** opens one card for each type of file: IIS logs, Application logs, Query Store export and the others. Each card says what the file gives, where such files usually sit, and which kinds of file it takes. Press the card's button, or drag files onto the page. Nothing is read until the case is made.

![Create a case, step 2, the cards for each type of file, dark](screenshots/P1/p1-create-files-dark.png)
![Create a case, step 2, the cards for each type of file, light](screenshots/P1/p1-create-files-light.png)

On a narrow window the cards stack in one column, and the page does not scroll sideways.

![Create a case, step 2, the cards for each type of file, dark, narrow](screenshots/P1/p1-create-files-dark-narrow.png)
![Create a case, step 2, the cards for each type of file, light, narrow](screenshots/P1/p1-create-files-light-narrow.png)

### Pressing Create twice, reloading, or closing the window

Each run of the guide has its own request number, kept in this browser tab. Unravis makes one case for one request number. So these all end with one case, not two:

- You press Create twice, or press it again because nothing seemed to happen.
- You reload the page in the middle of Create. The same title picks up the same request number.
- The computer or Unravis stops in the middle of Create. When Unravis starts again it finishes the steps that were left.

If you press Create for a case that was already made and then archived, you see "This case was already made. Find it on the start screen." Starting the guide again from the start, or changing the title, makes a new case.

## Case home

Case home shows what happened so far, in order, oldest first. It shows only what the case has saved: when it started, the files you added, your theories and your health checks.

![Case home, dark](screenshots/P1/p1-case-home-dark.png)
![Case home, light](screenshots/P1/p1-case-home-light.png)

On a narrow window:

![Case home on a narrow window, dark](screenshots/P1/p1-case-home-dark-narrow.png)
![Case home on a narrow window, light](screenshots/P1/p1-case-home-light-narrow.png)

## Health checks

Health checks look at the SQL Server or MongoDB your logs depend on and say in plain words what looks healthy and what needs a look. They only read. They run only when you press Run checks.

![Health checks in Case home, dark](screenshots/P1/p1-health-dark.png)
![Health checks in Case home, light](screenshots/P1/p1-health-light.png)

The demo has no SQL Server kept and has run no checks, so these pictures show the empty state: "No SQL Server is kept yet" and "No checks have been run". Pictures with results arrive with the health-check phase.

## Export evidence

Export builds a file of the findings in the window you are looking at. You see a preview before anything is saved.

![Export evidence, dark](screenshots/P1/p1-export-dark.png)
![Export evidence, light](screenshots/P1/p1-export-light.png)

## Close and Reopen

Close puts a case away without losing anything. A closed case can be read, but nothing can be added to it: no files, no theories, no checks. Press "Close this case" on Case home; the line under it says that a closed case is erased after 30 days unless you reopen it. Case home then says "This case is closed. You can read it, but nothing can be added." and the story shows "Case closed".

Closing is not final. Press "Reopen this case" on Case home, in the same place, and the case is open again. Reopen:

- changes nothing but the state: the case is open again and what you may add to it is back;
- never starts anything by itself. Sampling and checks start only when you press them;
- writes "Case reopened" into the story.

A closed case is still erased 30 days after it was closed, unless you reopen it.

The MongoDB link and the filters the case had are not part of Reopen. They are saved with the case as you work, and Unravis puts them back whenever you open the case, closed or not. While the case is closed they cannot be changed, so nothing new is saved; once you reopen it, saving carries on.

The first picture is Case home with the Close button. The second is a closed case with its buttons turned off. The third is the same case with the Reopen button. The pictures are made by \`tools/screens/run-screens.ps1 -Update\`.

![Close this case, on Case home, light](screenshots/P2/p2-close-light.png)
![A closed case, read only, light, narrow](screenshots/P2/p2-closed-readonly-light-narrow.png)
![A closed case with the Reopen button, dark, narrow](screenshots/P2/p2-reopen-dark-narrow.png)

Pressing Reopen twice quickly sends one request. The second press does nothing while the first is running.

## Needs another try

When you create a case and some steps do not go through (an environment list that was not saved, a source that was not tagged, a file that could not be read), the case is still made. What did not go through is kept in the case, in a list called Needs another try. It stays after you close Unravis, and it travels inside a case file.

Each item says what failed, in one of four ways. They are different on purpose:

| Label | What it means | Try again does |
|---|---|---|
| Environments not saved | The environment names were not saved. | Saves them again. |
| Source not saved | A log source was not tagged. | Tags it again. |
| Not added to analysis | A database was connected but not added as an audit source. | Nothing here. The line says to add it again from Connections. |
| Import failed | A file could not be read. | Opens the file picker, because the file has to be chosen again. |

You can also Remove an item from the list. On a closed case the list says "This case is closed. Reopen it to try again." and shows no buttons. The list never keeps passwords or text from your files.

The list sits above Analysis, and Case home counts the items in the header ("Needs another try").

![Needs another try list, light](screenshots/P2/p2-retry-list-light.png)

## Two tabs

You can have the same case open in two browser tabs. Every case action checks what the page believes the case is (open, closed) against what it is now, and only one action runs on a case at a time.

If another tab changed the case first, the page changes nothing and says: "This case changed in another tab." with a Reload button. Press Reload to see the case as it is now. Until you do, Reopen and the retry buttons on that page are turned off. In the Import page's case list the same refusal says the list now shows how the case is, because the list has already refreshed. This is the 409 answer with the message id M2. It is different from the two older answers: 423 means the master key is locked, and 409 "untrusted" means the case was not opened because its folder was not here when the key was set up.

Examples: you close a case in tab A, and then add a file in tab B. Tab B is told the case is closed. You press Reopen in two tabs: the first reopens, the second sees M2.

A second tab reopens the case, then the first tab presses Reopen. The tool puts the case back as it was afterwards.

![Changed in another tab, light](screenshots/P2/p2-changed-elsewhere-light.png)
![Changed in another tab, dark, narrow](screenshots/P2/p2-changed-elsewhere-dark-narrow.png)

## Archive

Archive saves the whole case in one file you can keep, copy or move. You do not need to close the case first. Press "Archive this case" on Case home, choose a folder, and press "Archive the case".

- The folder must be a drive path you can write to. A network drive, a relative path, a short 8.3 name and a folder inside Unravis's own folders are refused. Unravis's own folders are the cases folder, the folder that holds it, and the folder with the master key file, saved connections and history.
- The file is sealed with the master key of this computer. Without a master key you type a passphrase of at least 12 characters. Keep it: without it the file cannot be opened.
- Closing the drawer while the file is written does not stop the archive. Case home says "This case is being archived." with a percent and a "Show progress" button, and updates by itself when the archive is done.
- While the file is written the case is marked "Archiving". It can be cancelled ("Cancel archiving"); the case is then back as it was.
- When the file is written, Unravis reads it back to check it, and only then marks the case "Archived". An archived case is read-only. It moves to the Archived list on the start screen, and the working copy is kept.
- A case file Unravis finished but could not commit (for example Cancel at the last moment) is never deleted. It is listed under "Case files left over" in the health checks. See Troubleshooting.

The pictures show the archive drawer on an open case.

![Archive drawer, light](screenshots/P3/p3-archive-light.png)
![Archive drawer, dark, narrow](screenshots/P3/p3-archive-dark-narrow.png)

## Check the case file

"Check the case file" confirms that the case file can be restored. Unravis restores it to a temporary store (the \`.verify\` folder under the case root), compares it with the case, and removes the temporary store. The check does not change the case or the file. It can be cancelled. A passed check counts for one hour and only for that exact file: a file that changed since has to be checked again. A passed check is never trusted on its own to free space (see below).

If the file is missing or does not match, the check fails with "The case file did not pass the check. The working copy was kept."

## Free the space

Free removes the working copy of an archived case to get its space back. The case file stays and becomes the only copy. It has three stages:

1. Check the case file. This is the check above. Free cannot go on without a pass.
2. Confirm. The page shows the file that will be the only copy and warns that it can only be opened with the key it was made with. Type the case code.
3. Freeing. Just before anything is erased, and while no one else can change the case, Unravis checks the record and reads the case file again. If the file was deleted, moved, cut short, replaced, or archived again since the check, Free stops with "The case file did not pass the check. The working copy was kept." and the check has to be made again. Then a "being freed" flag stops new readers while the working copy goes. If something stops in the middle, Unravis finishes or undoes it the next time it starts; the case file is never touched.

Free and Restore as a new case need the master key of this computer to be set up and unlocked. If there is no master key yet, the drawer says "This needs the master key of this computer. Set a master key first." with a "Set a master key" button, before the check starts. Nothing is changed. Restore in place does not need the key.

Before a master key is reset ("Start over with a new master key"), the page says how many freed archived cases are sealed with the old key and that they can no longer be opened after the reset.

A freed case is not "Missing". An archived case page is read-only: the analysis and Reopen are not offered, and the page says to restore first. A freed case stays in the Archived list, labelled "Space freed", and can be restored as a new case.

The pictures show the first stage. The demo has no master key, so it shows the "Set a master key" message instead of the check.

![Free the space, stage 1, dark](screenshots/P3/p3-free-1-dark.png)
![Free the space, stage 1, light](screenshots/P3/p3-free-1-light.png)

## Restore

There are two ways back.

- Restore (in place) puts the case back in the working list. It is only offered while the working copy was kept, and nothing is read from the case file. The case ends Closed: Reopen it to add data.
- Restore from the case file as a new case reads the file and makes a new case with a new code. The archived case and the file are not changed. If the file was sealed with a typed passphrase, type it. A file sealed with the master key needs the same master key. The form on the start screen takes either a master key or a passphrase. A file that can only be opened with a different key says so, and the way out: use Restore from a case file with the master key or passphrase it was made with.

A case file made before this version still restores with "Restore from a case file" on the start screen.

The pictures show restoring in place, then restoring as a new case. The demo has no master key, so the second shows the "Set a master key" message.

![Restore in place, light](screenshots/P3/p3-restore-in-place-light.png)
![Restore as a new case, dark](screenshots/P3/p3-restore-as-new-dark.png)

## The Archived list

The start screen shows "Archived cases (N)" under the working cases. The list is paged 50 at a time with "Show more archived cases". Each row shows the short case code ("Code 3f9a27c1"), so a case restored twice from one file can be told apart. Each row says "Archived", whether the working copy is kept or the space is freed, and "Key ending xxxx". A row whose working copy has disappeared reads "Working copy missing" and offers no Open. Rows offer Open, Restore and, under More, "Restore from the case file as a new case", "Free the space" and Erase.

The first picture is the archived list. The second is Case home of an archived case.

![Archived list, light](screenshots/P3/p3-archived-list-light.png)
![An archived case, light, narrow](screenshots/P3/p3-archived-home-light-narrow.png)

## History

Case home keeps a history of the case files made and the restores: "Case files made earlier", with the file name, the folder and "Key ending xxxx". The ending is the last four characters of the key check value, so two files made with different keys can be told apart without showing the key. The story lists "Case archived", "Space freed" and "Restored as a new case" with their times.

## Case key (optional)

A case can have its own key. It is off by default, and the demo never asks for one. A case without its own key opens as before: with the PC key if you set one, or with nothing if you chose Not now.

You can add a key when you create the case: on the name step, tick "Protect this case with its own key", then type the key twice. Next stays off until the two match and the key is at least 12 characters. You can also add, change or remove it later, from the "Case key" block on Case home.

What the key does:

- It seals this case only. It is separate from your Windows sign-in and from the PC key. Neither of them opens a case that has its own key.
- Unravis shows the last four characters of a check code as "Key ending xxxx", so you can tell two keys apart. The key itself is never shown, never written to the log and never saved in a case file. It is not in the address bar either.
- A case with a key opens on one page: one field and one Open case button. A wrong key changes nothing and says so. After five wrong keys in a row Unravis makes you wait: one second, then twice as long each time, up to one minute. The Open case button is held for that time. The wait covers the whole case, not one browser tab.
- The case list shows a locked case by its short code ("Case k7m2qx4a") with its key ending. Its title is not read until the case is open.
- Master Lock in the top bar locks the case keys as well. After you unlock the PC key, a keyed case still asks for its own key.

Change and Remove both ask for the current key. A key that is lost cannot be recovered and there is no reset. The case, and any case file made from it, stay shut. The only way to free the space is Erase.

If you reset a damaged PC key, Unravis tells you first how many cases it will leave alone. Cases with their own key are never changed or counted by that reset, because the PC key does not seal them.

An archive of a case with its own key is sealed with that key, not with the PC key, and shows that key's "Key ending xxxx". The case key has to be open to archive the case. The file opens anywhere with the case key alone, and the PC key does not open it. A freed case with its own key stays locked until you enter its key; Restore as a new case then reads the file. If the key was changed after the archive, Verify, Free and Restore say "This file can only be opened with the key it was made with."; type the key the file was made with. The reset warning counts only the freed archives sealed with the PC key, never the ones sealed with a case key.

The first picture is the name step with the key fields. The second is the page that opens a locked case. The demo's keyed case is "Payroll run discrepancy, 14 October", and the picture types its demo key into the field without pressing the button.

![Create a case with its own key, light](screenshots/P4/p4-case-key-create-light.png)
![Open a case that has its own key, dark, narrow](screenshots/P4/p4-case-key-unlock-dark-narrow.png)

## Erase a case

Erase removes a case from this computer for good. It is on Case home ("Erase this case"), and on the key page and the untrusted page when a case cannot be opened. It is not offered while an archive of the case is running: cancel the archive first.

What Erase does:

- You type the short case code, for example k7m2qx4a. The button stays off until the code matches.
- It removes the working copy, notes, suspects and checklist from this computer. An import or recording for that case stops.
- A case file you saved is not touched.
- It cannot be undone.

Erase first writes an "Erasing" mark. Once the mark is there, the erase is committed: if Unravis stops half way, for example the PC loses power, the next start finishes it. Nothing is half erased and left open. While it runs, the case answers "This case is being erased."

If another tab still has the case open, Erase waits up to 30 seconds for that tab to let go. If the tab does not, you see "The case is in use. Close its other tabs, then try again." and nothing is removed. Press Erase again after you close it.

What is left: one line on the case list, "Erased case q2w7exak", with the time. It holds only the case code and the time, no title and no file name. Press Clear to remove the line. Clear never touches anything else.

The first picture is the dialog when it opens. The second is the same dialog with the code typed and the Erase button on. The third is the case list with two Erased lines. The fourth is a legacy case that an older version made without a seal. Unravis will not open it, because it cannot tell whether it was changed. You can restore a case file you made yourself, or erase it.

![Erase dialog, light](screenshots/P4/p4-erase-1-light.png)
![Erase dialog with the code typed, dark](screenshots/P4/p4-erase-2-dark.png)
![The case list with Erased lines, light](screenshots/P4/p4-erased-home-light.png)
![A legacy case that cannot be opened, light, narrow](screenshots/P4/p4-untrusted-home-light-narrow.png)

## Command line and AI tools

| On screen | Command | AI tool |
|---|---|---|
| The case list and one case | \`unravis cases list\`, \`unravis cases show\` | \`cases_list\`, \`cases_show\` |
| Tracing paper and its lanes | \`unravis cases lanes\`, \`unravis cases tracing\`, \`unravis cases timeline\` | \`cases_lanes\`, \`cases_timeline\` |
| Suspects | \`unravis cases suspects\` | \`cases_timeline\` |
| Resource panel | \`unravis cases resource\` | \`cases_resource\` |
| The checklist and the written theories | \`unravis cases show CASE --section checklist --section theories\` | \`cases_show\` with those sections |
| The shared findings ledger (theories saved for reuse) | \`unravis ledger list\`, \`ledger add\`, \`set\`, \`remove\` (\`--case\` for one case) | \`ledger_list\`, \`ledger_draft\` (drafts only) |
| Case theories and checklist | \`unravis cases theories\`, \`cases checklist list\`, \`add\`, \`set\`, \`remove\` | \`cases_show\`, \`ledger_draft\` (drafts only) |
| Case environments and sampler | \`unravis cases environments get\`, \`set\`, \`cases sampler get\`, \`set\`, \`clear\` | \`cases_show\`, \`cases_plan\` (plans only) |
| Saved health results and file check state | \`unravis cases health\`, \`unravis cases verify\` | \`cases_health\` |

The checklist and theories hold text you typed, so they come back only when you name them; secrets in them are masked and the records behind a theory are only counted.

These only read. Creating a case, adding files, changing theories and running a check are done in the app. A command that reads one case takes its id from \`unravis cases list\`. The AI tools for cases are for an AI tool you run yourself on this PC. An AI host that was given limited access cannot use them.
`,Se=`# Connect an AI tool

Unravis can let an AI tool, such as Claude or Codex, look at your audit data for you. The AI only reads. It cannot change a source, a case or a database, and it never sees a password or a key. This page shows the three ways to connect one, how to switch each on, and what to do when it does not work.

## Which way should I use?

| Way | What it is | Use it when |
|---|---|---|
| MCP | A small helper the AI tool starts by itself. It gives the tool 13 read-only tools, such as "list my sources" and "compare two periods". | You chat with an AI tool and want it to investigate a slowdown. This is the usual choice. |
| Command line | The \`unravis\` command in a terminal. Every command can print JSON with \`-o json\`. | You, a script, or an AI tool that can run commands want an answer you can save or check. |
| Code mode | You (or an AI) write one short script. It asks many questions in one go and returns one answer. | A job needs many reads put together, for example every slow API of one day. It is off until you switch it on. |

All three use the same tools, so they give the same answers. Everything below is read-only. The only commands that change anything are \`unravis app start\`, \`unravis app stop\` and \`unravis code run\`.

## What every way needs

- Unravis is running for your Windows user. It can run with no window: \`unravis app start --headless\`.
- At least one source is connected in the app (see [Sources](sources.md)).
- You never paste a token, a key or a password into a chat or a config. None is needed. The helper and the command line find the running app by themselves.

## Find the program

Setup puts two programs on your PC. Pick the right one.

| Program | Where it is | What it is for |
|---|---|---|
| \`unravis.exe\` in the install folder | \`%LOCALAPPDATA%\\Programs\\Unravis\` (Just for me) or \`C:\\Program Files\\Unravis\` (For everyone on this PC) | The app. The AI tool starts it with \`--mcp\` as its helper. Use this one in MCP settings. |
| \`unravis.exe\` in the \`bin\` folder of the install | \`<install folder>\\bin\` | The command line. Setup adds this folder to your PATH. Open a new terminal after setup. |

In the blocks below, \`<INSTALL FOLDER>\` means the folder you chose in setup. Replace it with the real path. Use forward slashes (\`C:/Program Files/Unravis/unravis.exe\`) in JSON and TOML files, so you do not have to double the backslashes.

## 1. MCP

There is nothing to switch on in Unravis. Keep it running, then tell your AI tool where the helper is. The helper is \`unravis.exe --mcp\`. It talks to the tool over standard input and output.

A long comparison can take up to five minutes, so give the tool a timeout of at least 310 seconds.

**Claude Code**

\`\`\`
claude mcp add --transport stdio --scope user unravis -- "<INSTALL FOLDER>\\unravis.exe" --mcp
\`\`\`

To also set the timeout, put this in a \`.mcp.json\` file instead:

\`\`\`json
{
  "mcpServers": {
    "unravis": {
      "type": "stdio",
      "command": "<INSTALL FOLDER>/unravis.exe",
      "args": ["--mcp"],
      "timeout": 310000
    }
  }
}
\`\`\`

**Claude Desktop** (file \`%APPDATA%\\Claude\\claude_desktop_config.json\`; restart Claude Desktop after saving)

\`\`\`json
{
  "mcpServers": {
    "unravis": {
      "command": "<INSTALL FOLDER>/unravis.exe",
      "args": ["--mcp"]
    }
  }
}
\`\`\`

**Cursor** (file \`%USERPROFILE%\\.cursor\\mcp.json\`, or \`.cursor\\mcp.json\` inside one project)

\`\`\`json
{
  "mcpServers": {
    "unravis": {
      "command": "<INSTALL FOLDER>/unravis.exe",
      "args": ["--mcp"]
    }
  }
}
\`\`\`

**Codex** (file \`%USERPROFILE%\\.codex\\config.toml\`, or \`.codex\\config.toml\` in a trusted project)

\`\`\`toml
[mcp_servers.unravis]
command = "<INSTALL FOLDER>/unravis.exe"
args = ["--mcp"]
startup_timeout_sec = 10
tool_timeout_sec = 310
\`\`\`

User ids, user agents and IP addresses read \`hidden-1\`, \`hidden-2\` and so on. To let the AI see the real values, add \`"--mcp-allow-identifiers"\` to \`args\`. Do that only if you need it.

An AI tool that you did not start yourself on this PC gets only what you approve in **AI access** in the app. The Blackbox tools are only for a tool you run yourself on this PC.

## 2. The command line

Nothing to switch on. Open a terminal and run:

\`\`\`
unravis doctor
unravis sources list
unravis capabilities
\`\`\`

- \`unravis doctor\` checks the command line and its link to the running app.
- \`unravis sources list\` lists your sources (it needs the app).
- \`unravis capabilities\` prints what an AI tool can use, in plain text. Add \`-o json\` for the full list.
- \`unravis help --json\` prints every command with its options, for a tool to read.
- Add \`-o json\` to any command to get data. \`unravis schema\` describes each operation.

If the app is not running, \`unravis app start --headless\` starts it with no window.

## 3. Code mode

Code mode runs a short script in a safe runner that is closed off from the rest of your PC. It cannot reach the internet or your files. The script calls the same tools as \`await unravis.<tool>(input)\` and returns one value.

Turn it on:

1. In the app, open **Code mode** (click the badge at the top, or open its settings).
2. Step 2, "Switch on": choose **Switch code mode on**.
3. Step 5, "Command line": open a window for 1 to 60 minutes. The window is kept in memory only. It shuts by itself, when you switch code mode off, and every time Unravis starts.
4. Open a case in the app. A run is recorded in the open case.
5. In a terminal:

\`\`\`
unravis code types
echo "const r = await unravis.audit_list_sources(); return r.error ?? r.sources;" | unravis code run -
\`\`\`

\`unravis code types\` prints the names and shapes a script can use. A script is at most 256 KiB, makes at most 50 tool calls, and may run 1 to 120 seconds (\`--timeout-ms\`). Today, scripts run from the command line. Over MCP they run only for an AI host that holds its own approval in **AI access**.

## Try it

Ask your AI tool:

> Use the Unravis tools. Read the guide, then list my sources and tell me their names.

You should see the tool call \`audit_get_guide\`, then \`audit_list_sources\`, and an answer that names your sources. With the demo (\`unravis.exe --demo\`) the answer names two sources, Demo West and Demo East. The AI should not show you any key or token. If it does not see the tools, use the list below.

To check the same thing without an AI, run \`unravis sources list\` in a terminal. It prints the same sources.

## When something does not work

| What you see | What to do |
|---|---|
| "Unravis is not running" (from MCP or the command line) | Start Unravis, or run \`unravis app start --headless\`. Then try again. The helper looks for the app on every call, so no restart of the AI tool is needed. |
| The AI tool does not list the Unravis tools | The path is wrong or points to the wrong program. Use \`unravis.exe\` in the install folder (not the one in \`bin\`), with the argument \`--mcp\`. Check the quotes around a path with spaces. Save the config and restart the AI tool. |
| "Start the dashboard, then retry" | The app is closed. Start it. |
| A token is asked for | You should not need one. Take any \`--port\` and any token out of the config, and let the helper find the app. Never paste a token into a chat. |
| The port is busy | Leave out \`--port\` when you start Unravis, and Windows picks a free one. The helper finds it by itself. |
| The AI says there are no sources | Connect a source in the app first (see [Sources](sources.md)), then ask for the list again. |
| "No case is open to record this run in" (\`no_case\`) | Open a case in the app, or name an open case with \`--case ID\`. Only code mode needs a case. |
| "Code mode is switched off, so nothing was run" (\`code_mode_off\`) | Code mode is off. Turn it on in the app's Code mode settings. |
| "The command line is not allowed to run scripts right now" (\`cli_closed\`) | The command line window ran out. In the app, open Code mode and allow the command line for a while. |
| A comparison takes a very long time | It can take up to five minutes. Give the AI tool a timeout of at least 310 seconds, and ask it to run one comparison at a time. |
| Anything else | Run \`unravis doctor\`, then see [Troubleshooting](troubleshooting.md). |

For what the AI can and cannot read, see [Security](security.md).

## A list the AI can read

An AI tool does not need this page. It can read one short list of every tool, command and code mode function, with arguments, examples and limits:

- Over MCP: call \`audit_get_guide\`. The answer ends with the list.
- In a terminal: \`unravis capabilities\` (text) or \`unravis capabilities -o json\` (full detail).
- The same text is in the file \`docs/llms.txt\` of the Unravis project.

The list is made from the real tools every time the app is built, so it always matches this version.
`,Ce=`# Getting started

## What you need

- Windows 10 or 11, or Windows Server 2019 or later.
- A web browser. Unravis opens its screens in your own browser, on your own computer. Nothing is sent to the internet unless you press Check for updates.

## Start Unravis

Run \`unravis.exe\`. Your browser opens on the Unravis start page. Unravis listens only on your own computer (the loopback address), on a port that Windows picks for you.

If you would rather open the page yourself, start it with \`--no-browser\`:

\`\`\`
unravis.exe --no-browser
\`\`\`

Unravis then prints a one-time link in its window. Paste the link into your browser. The link works once and expires after 10 minutes. To open Unravis again, restart it.

Other options:

| Option | What it does |
|---|---|
| \`--demo\` | Runs with made-up sample data, so you can look around without any logs or servers. |
| \`--port 8080\` | Uses a port you choose. Without it, Windows picks a free one. |
| \`--version\` | Prints the version and stops. |

An older copy of the program, \`api-audit-explorer.exe\`, still starts the same Unravis.

## Check the version

\`\`\`
unravis.exe --version
\`\`\`

The line shows the version, the commit it was built from and the build date, for example \`Unravis v1.0.0 (commit 065fbfd, built 2026-10-27)\`. A build that was not made from a release shows a short commit name in place of the version number. Quote this line when you ask for help.

## Times and time zones

Every time on screen uses the 24-hour clock and the zone chosen under **Times in** at the top of the page. London is the default. You can pick Dublin, UTC, India, Australia (Sydney) or the zone of this computer instead. The times you type in a window, for example when you read the host from a Blackbox or start tracing, are in the same zone. Unravis still reads and keeps every time in UTC, so changing the zone never changes your data. The choice is remembered in this browser.

## Try the demo

\`\`\`
unravis.exe --demo
\`\`\`

The demo shows a quiet 15 minutes of sample traffic from two sample sources. The time at the top reads "Data reference time", because the sample data stands still at one moment.

![The Unravis start page in the demo, dark](screenshots/P1/p1-home-dark.png)
![The Unravis start page in the demo, light](screenshots/P1/p1-home-light.png)

The same page on a narrow window, such as a small laptop or a phone-sized browser. The header folds some buttons into a More menu.

![The start page on a narrow window, dark](screenshots/P1/p1-home-dark-narrow.png)
![The start page on a narrow window, light](screenshots/P1/p1-home-light-narrow.png)

## The Glossary

Press Glossary in the header for plain-words meanings of the terms Unravis uses. Turn on Explain simply to see short hints beside the figures.

![The Glossary, dark](screenshots/P1/p1-glossary-dark.png)
![The Glossary, light](screenshots/P1/p1-glossary-light.png)

## Help inside Unravis

The Glossary button in the header opens Help. Help holds the glossary and the same pages as this guide. Press Open the user guide in Help to read them. The pictures are left out in the app. Each picture shows a short line of text instead.

## Command line and AI tools

The words on the screens are in the Glossary. \`unravis glossary p95\` prints the same words, and an AI tool you run yourself on this PC reads them with \`glossary_get\`. \`unravis app status\` says whether the app runs, and \`unravis version\` says which version this is.
`,V=`# Guided analysis

The guided analysis walks a slowdown through eleven steps, Step 0 to Step 10. It reads data you already have, turns it into plain facts, reads signals off the facts, and then checks a catalog of suspects against the signals. It never names what is to blame. It says what fits the data, what does not, and what could not be tested.

This page describes the method first, then the screens that show it (see [The screens](#the-screens)). The screens live in the case: open a case, then choose **Open guided analysis**. Each screen is shown in dark and light.

## How the engine thinks

The engine works in three layers, always in this order.

1. **Facts.** Numbers computed from the data with no judgment: the middle and the slow end of the times, the minute the slowdown started, how the time splits, how many calls arrived, and which changes sit near the start.
2. **Signals.** Each signal reads facts and answers yes, no or unknown. A signal says "no" only when the data was read and showed nothing. When the data is missing or too thin, the answer is unknown.
3. **Evaluation.** Each suspect names the signals it needs and the signals that normally go with it. The result is one of four words.

| Word | Meaning |
| --- | --- |
| Consistent | The signals it needs read yes, and none that normally go with it read no. |
| Partly consistent | The main signal reads yes, but one that normally goes with it reads no or unknown. |
| Contradicted | A signal it needs read no on data that was actually read. |
| Cannot test yet | A signal it needs is unknown, as the data is missing. |

Unknown never counts as no. Missing data never contradicts a suspect.

### Readiness words per step

Every step shows one readiness word.

| Word | Meaning |
| --- | --- |
| Ready | The step ran on all the data it needs. |
| Partly ready | The step ran on some of the data. What was not read is listed. |
| Cannot test yet | A source the step needs is missing. The step does not pass. |
| Failed | The step could not run on what it was given: a window with no later end, two windows that overlap, or an audit source that could not be read. |

A step with missing data never shows a pass. In this first version only the audit and the IIS logs are read, so Step 1 stays Partly ready at best, and Steps 7, 8 and 9 say Cannot test yet until their own data is imported.

### Suspect colours

| Colour | Meaning |
| --- | --- |
| Red | The most likely suspect. It is red only when its tier moved clearly first. Data-quality suspects never compete for red. |
| Orange | Likely. It fits the data, or it moved together with others. |
| Green | Ruled out by the data we have. This is not a claim about data we do not have. |
| Grey | Not sure, not testable, or does not apply. Grey is never a pass. |

Each suspect also shows the cheapest next check that would tell it apart from its neighbours. Suspects about the host, MongoDB and SQL Server stay grey until their own data is imported.

### Names that never change

Every number the engine compares against sits in one table of named thresholds. The table has a version, and the version travels with every result, so an answer can always be read against the rules it was made under. Changing a threshold means changing the version; a test fails otherwise. The current version is 2026-11-03.

The values that matter most:

- A change is meaningful only when it is at least 30 in 100 **and** at least 100 milliseconds. Both must hold.
- The slowdown starts at the first minute whose slow end stays above twice the reference for five minutes in a row. A minute needs at least five calls to count.
- A group needs 20 calls before its P95 is shown and 100 before its P99 is shown.
- Clocks on different hosts may differ by up to 1 second, so onsets less than a minute and a second apart are not put in order.
- A gap of 2 minutes or less in the data is a warning and the step runs on the minutes that exist. A longer gap makes those minutes Cannot test yet. Missing minutes are never counted as zero.

## When a comparison is greyed out

A comparison shows grey instead of a number when the data is too thin to trust it.

- A rate is compared only if the reference window has at least 60 events and the incident window at least 20.
- A reference P95 is compared only if the reference has at least 100 events.
- The reference events must be spread over the window. If nearly all fall in one or two minutes, the comparison is greyed out. At very low traffic (under one event per minute on average) this spread check is skipped.
- Rates are counted over minutes that have data on both sides. Minutes with missing data are left out, not counted as zero.
- P95 values come from a histogram and are within about 10 in 100 of the exact value.

## Step 0. Frame

> **In a nutshell:** A slow period only means something next to a normal one. Pick the slow stretch and a normal stretch from before it, and we compare the two.

You choose the slow window, the normal window and, if you like, one route. Everything is read in UTC. A window whose end is not after its start, or two windows that overlap, make the step Failed. If the normal window sits after the slow window, or holds fewer than 20 calls, the step is Partly ready and says why.

## Step 1. Trust data

> **In a nutshell:** Before reading any number we check that the data can be trusted: clocks agree, no call is cut off, and nothing is missing.

The engine counts calls that end before they start, or that last longer than six hours, as clock anomalies. They are left out and counted. It looks for gaps: minutes with no calls where the normal window would have had at least five a minute. It compares the number of audit calls with the number of IIS requests to see whether the audit missed part of the traffic. With only the audit, Step 1 never reads Ready; it says what it could and could not check.

## Step 2. Shape

> **In a nutshell:** We find when things first got slower, whether it was a sudden jump, a slow climb or a repeating pattern, and how many routes moved.

The start is the first minute whose slow end stays above twice the reference for five minutes in a row. The shape is periodic when at least three slow bursts start a whole number of 15 or 60 minutes apart; otherwise it is a step when the slow end was at or below one and a half times the reference in the two minutes before the start, and a ramp when it was already building. The scope is one route, a few routes (up to three), many routes or everything (at least four routes in five).

If the audit shows no clear start but the time outside the app does, the start is taken from the outside time and the step says so.

## Step 3. Time split

> **In a nutshell:** Each call's time is split into audit set-up, the work itself and time outside the app. The part that grew most shows where to look first.

A call's recorded time is audit set-up (A) plus the action (C). Payload capture (P) comes after and is outside it. Time outside the app (O) is the IIS time taken, minus the recorded time, minus P. Each part's growth is shown as a share of the extra time. A part is dominant when it holds at least half of the extra time and has risen by a meaningful amount.

O needs the IIS logs. Without them O is Cannot test yet; it is never shown as zero. The IIS logs are matched to audit calls by their end time within 3 seconds and the same route, one to one. If fewer than half of the audit calls find a match, O is not shown. O is also not shown when the matched pairs do not line up at one steady clock difference between the two hosts, as they may then be different calls on the same route. A steady difference of more than 1 second is shown as a note on Step 1.

## Step 4. Load

> **In a nutshell:** We set the number of calls arriving against how long each one takes, to see whether a pool or a limit could have filled up.

Calls in flight equal the arrival rate times the time each call spends. The audit covers a slice of the traffic, so the engine uses a planning arrival rate of 40 calls a second and shows the measured audit rate next to it. If you enter a pool limit, the engine reports whether the calls in flight reached 95 in 100 of it, and whether the top stayed flat for at least three minutes within 5 in 100 of one level. A flat top is a sign that something filled up; it does not say what.

## Step 5. Changes

> **In a nutshell:** We place the changes you listed next to the start of the slowdown. A change counts only if it came just before the start, not if it merely overlapped.

A listed change leads the start when it sits within 30 minutes before it and not after it. An empty list entered on purpose reads "No change listed". A list you did not enter reads "Cannot test yet". The list is typed by hand, so the step always says so. Your release labels are shown exactly as you typed them.

## Step 6. App tier

> **In a nutshell:** We check the app's own queues and pools, using what the audit and the IIS logs can show. What they cannot show is marked as not tested.

The audit and the IIS logs can show retried calls (the same client calling the same route again within 10 seconds; a rise counts at 30 in 100 more, with at least 5 retried calls and at least 2 in every 100 calls retried), server errors and their order against the start, and whether outside time grew. Thread counts, queue lengths and pool counters are not in this data; the suspects that need them are listed as not tested.

## Step 7. SQL

> **In a nutshell:** We check SQL Server against its own data: waits, blocking and plans. Until that data is imported, this step says Cannot test yet.

This step reads one day of a SQL Server with four fixed read-only checks: server start and thread pool, the error log, Query Store, and Agent jobs and backups. A check that cannot run says Cannot test yet and lists what is missing. With no SQL Server read in the case, the whole step says Cannot test yet and lists what to add. See [Sources](sources.md).

## Step 8. Mongo

> **In a nutshell:** We check MongoDB against its own data: slow operations, cache and disk. Until that data is imported, this step says Cannot test yet.

The step reads the slow operations the profiler recorded and when they began. Other Mongo questions are not read yet and are listed as Cannot test yet. Even with MongoDB data, this step stays at Partly ready in the first release.

## Step 9. Host

> **In a nutshell:** We check the host against its own counters: CPU, memory, disk and network. Until that data is imported, this step says Cannot test yet.

This step reads the CPU, memory, disk and network counters of a Blackbox. With no Blackbox in the case it says Cannot test yet. Even with host data, this step stays at Partly ready in the first release.

## Step 10. Origin

> **In a nutshell:** We line up when each tier first moved. The earliest is the origin and the others followed or amplified it. If they moved together, we say there is no clear origin.

Each tier that can be dated gets a start minute: the arrival rate, audit set-up, the action, outside time, and the SQL, Mongo and host lanes when the case holds their data. The engine then reads them in order:

- One tier clearly first (more than a minute and a second ahead of the others): that tier is the origin, the others are victims or amplifiers.
- Tiers within a minute and a second of each other: they moved together, and the engine says there is no clear origin.
- Only one tier could be dated: it is named the origin only if every other tier was read in every slow minute and held flat. If any tier could not be read, the answer is not enough data.
- No tier could be dated: no origin is named.

How sure the engine is shows as one word: None, Low, Medium or High. None means there is no answer. Low means the audit alone, or no clear origin. Medium means the audit and the IIS logs. High means the audit, the IIS logs and at least one other tier's own data. A clock anomaly or a long gap lowers it one step. There is no score and no percentage.

The step also lists the sources used, the sources missing, the suspects that could not be tested, and one check that would overturn the answer.

## The Operation table

Open **Where is it?** after a comparison, open the list of all API groups, and press **Operation** in its table view. The Operation table has one row per operation and request type. Its columns are Events, Δ traffic, Δ P95, Δ 4xx, Δ 5xx and Δ completion: each change is against the reference period. Press a column heading to sort by it (press again to turn the order round); hover over a heading to read what the column means.

Each heading's tooltip also names the same list outside the window: from a command line, \`unravis audit operations --result-id ID --sort p95\` (or \`events\`, \`traffic\`, \`client\`, \`server\`, \`completion\`), where ID is what \`unravis audit compare\` prints; for an AI client, the tool \`audit_get_operations\` with the same sort.

## The screens

Open a case and choose **Open guided analysis**. The page has a left rail with Steps 0 to 10, a tab row (Steps, Checklist, After the fix, Nearby activity, Export) and one **Run the steps** button. The windows are typed in UTC. A run only reads: it cannot change a case or a source.

Every step page has the same frame: the step name, a status sticker, an **In a nutshell** sentence, the reasons for any step that could not be fully tested, the body, and Previous step and Next step.

Status words are fixed. After a run they are Ready, Partly ready, Cannot test yet or Failed. Before a run a step reads Waiting, during a run Running, and both are hatched, never green. These two and the **Out of date, rerun** line are the only words beyond the four. They say a step has no answer to show yet, or that the answer is old, and never that anything passed. A run that fails before any answer arrives reads Failed on every step. When the windows, sources or lists change after a run, each step after Step 0 says **Out of date, rerun**. The numbers on screen stay those of the earlier run until you run again.

The rail rows are buttons (outlined). The status next to each row is a sticker: information, not a button. There is one primary button on a screen. On the Steps tab it is **Run the steps** until an answer is on screen, then **Run again** (outlined) takes over.

You can jump to any step without running first. It then shows the last run, or says to run the steps first.

Use **Previous step**, **Next step** and the step list to move between steps. The browser's Back button does not step back through them, and Reload does not return to the same step. Steps and cases have no address of their own in this release.

### Step 0 screen

![Step 0, the question, dark](screenshots/P6/p6-step-0-dark.png)
![Step 0, the question, light](screenshots/P6/p6-step-0-light.png)

The question: an incident window and a normal reference window, both in UTC, an optional API to focus on, an optional SqlClient pool limit, and a list of changes (up to 50, each with a time and a label). Quick picks (Last hour, Today, Yesterday) fill the incident window and a normal period of the same length just before it. After a run the page shows the onset Unravis found and how many calls the run used. When no onset is found, the page says that is a finding, not an error, and offers **Carry on without an onset**.

A change needs a time and a name. Changes you type are used in Step 5 only when **I have listed every change I know of** is ticked.

Windows that overlap, run backwards or are longer than 7 days are explained in a sentence and the run button waits.

### Step 1 screen

![Step 1, trust the data, dark](screenshots/P6/p6-step-1-dark.png)
![Step 1, trust the data, light](screenshots/P6/p6-step-1-light.png)

Trust the data: cards for the incident and reference windows (calls, how many had no start time or no end time), one row per source with its status, and the gaps found in the minutes. If a window has too few calls, the page says so and offers to widen the incident window.

### Step 2 screen

![Step 2, shape, dark](screenshots/P6/p6-step-2-dark.png)
![Step 2, shape, light](screenshots/P6/p6-step-2-light.png)

Shape: the minute-by-minute line of the slow end, the onset, the shape of the slowdown in a word and a table of APIs ranked by the biggest rise. A rise counts only when it passes both marks, 30 percent and 100 ms. When nothing moved, the page says what the two marks were.

### Step 3 screen

![Step 3, time split, dark](screenshots/P6/p6-step-3-dark.png)
![Step 3, time split, light](screenshots/P6/p6-step-3-light.png)

Time split: the parts A, C, P and O drawn as bars on one scale. Only parts that could be tested are drawn. Part O needs an IIS file, and when it is missing the page names it as Cannot test yet.

### Step 4 screen

![Step 4, load, dark](screenshots/P6/p6-step-4-dark.png)
![Step 4, load, light](screenshots/P6/p6-step-4-light.png)

Load: four measures for both windows (calls a second, time in system, calls in flight on average, calls in flight at the peak), each with No data when it could not be measured, and the pool answer when a limit was entered.

### Step 5 screen

![Step 5, changes, dark](screenshots/P6/p6-step-5-dark.png)
![Step 5, changes, light](screenshots/P6/p6-step-5-light.png)

Changes: each change you listed with its time in UTC, its label and how it sits against the onset, and the suspects of that group. Changes are only compared when you list them in Step 0.

### Step 6 to Step 9 screens

![Step 6, application, dark](screenshots/P6/p6-step-6-dark.png)
![Step 6, application, light](screenshots/P6/p6-step-6-light.png)
![Step 7, SQL Server, dark](screenshots/P6/p6-step-7-dark.png)
![Step 7, SQL Server, light](screenshots/P6/p6-step-7-light.png)
![Step 8, MongoDB, dark](screenshots/P6/p6-step-8-dark.png)
![Step 8, MongoDB, light](screenshots/P6/p6-step-8-light.png)
![Step 9, host, dark](screenshots/P6/p6-step-9-dark.png)
![Step 9, host, light](screenshots/P6/p6-step-9-light.png)

One page per tier: application, SQL Server, MongoDB and host. Each page shows the findings the engine made for the tier and a card for every suspect of the tier. The SQL, Mongo and Host pages say Cannot test yet until the case holds that source, and offer **Add data**. A suspect that could not be tested is grey and never counts as ruled out.

### Step 10 screen

![Step 10, origin and suspects, dark](screenshots/P6/p6-step-10-dark.png)
![Step 10, origin and suspects, light](screenshots/P6/p6-step-10-light.png)
![Step 10, origin and suspects, dark, narrow](screenshots/P6/p6-step-10-dark-narrow.png)
![Step 10, origin and suspects, light, narrow](screenshots/P6/p6-step-10-light-narrow.png)
![Step 10 when no origin is clear, dark](screenshots/P6/p6-no-clear-origin-dark.png)
![Step 10 when no origin is clear, light](screenshots/P6/p6-no-clear-origin-light.png)

Origin and suspects. The page shows, in order:

1. **What moved first**: the origin and victim table (tier, when it first moved in UTC, what moved, role). When two tiers moved together the page says **No clear origin** and lists them without calling one first.
2. **Colours**: red most likely, orange likely, green ruled out, grey not sure. Grey is never a pass. The green card reads "Ruled out by the data we have", so a ruling-out is never worded as stronger than the data behind it.
3. **Suspects**: each ranked suspect as a card with its colour word, why it fits, the evidence kind (observed on its own data or inferred), the check that would overturn it, and **Add this check** to the checklist. Grey suspects follow, then the ones ruled out (collapsed).
4. **The cheapest check** to make next.
5. **How sure we are**: None, Low, Medium or High, the sources used and missing, and the one check that would overturn the answer.

Unravis does not name a culprit.

### Nearby activity screen

This panel has no screen of its own: it is captured inside the Tools screens.

Pick a moment in UTC and a span of 0 to 120 minutes either side. The audit lane lists the calls of the window (the first 100 at most) as bars, banded by their time: under 1 second, 1 to 2 seconds, over 2 seconds. These bands are not the suspect colours. A call with no time is shown as No time, never as fast. The SQL Server, MongoDB and Host lanes read Cannot test yet. The page never shows a user, an address or a URL. Nearby activity is not included in the report.

### Checklist screen

![The Checklist tab, dark](screenshots/P6/p6-checklist-dark.png)
![The Checklist tab, light](screenshots/P6/p6-checklist-light.png)
![The Checklist tab, dark, narrow](screenshots/P6/p6-checklist-dark-narrow.png)
![The Checklist tab, light, narrow](screenshots/P6/p6-checklist-light-narrow.png)

Four lists: Need to do, Working on, What we learned and Ruled out. A counter shows how many items are open and how many are done. You can add an item (up to 300 characters, 500 items in all), move it to another list, or delete it. **Add suggested checks from Step 10** adds each suggested check once. On a closed case the lists can be read but not changed.

### After the fix screens

![After the fix, before a later day is picked, dark](screenshots/P6/p6-after-fix-1-dark.png)
![After the fix, before a later day is picked, light](screenshots/P6/p6-after-fix-1-light.png)
![After the fix, with a later day compared, dark](screenshots/P6/p6-after-fix-2-dark.png)
![After the fix, with a later day compared, light](screenshots/P6/p6-after-fix-2-light.png)

Pick a later day. Unravis compares the same hours on that day with the incident window you ran, using the incident as the normal period. The page shows the earlier day, the later day and the change for the slow end, the middle, the mean and the load. The verdict is one of Fixed, Better (not fixed), Unchanged, Worse, Partly there, No data for that day or The days are not alike.

- Fixed needs a known normal range and a slow end back inside it.
- A fall that is still above normal is Better, not Fixed.
- A day with missing minutes is Partly there. Missing minutes are not counted as zero.
- If the two days are not alike (the calls differ by more than 50 percent, or the API mix moved by more than 0.3, or the later day has less than 0.8 of the minutes) the page warns and never says Fixed. **Pick a more alike day** and **Compare one route only** are offered.

**Record result** writes one line (300 characters at most) under What we learned. Nothing is recorded without a click.

### Export screens

![The Export tab, dark](screenshots/P6/p6-export-1-dark.png)
![The Export tab, light](screenshots/P6/p6-export-1-light.png)
![The report preview after a run, dark](screenshots/P6/p6-export-2-dark.png)
![The report preview after a run, light](screenshots/P6/p6-export-2-light.png)

The report is made from the run on screen. The server reads the case data again to build it, so a large case can take a moment. Tick what to include: the headline figures, the suspects, the checklist and the sources. **Download report (HTML)** is the one primary button. **Download data (CSV)** has the numbers only. **Preview** shows the report in a sandboxed frame before you save.

- The file never contains a request payload, a user id, a connection detail or a password.
- The CSV starts with a byte-order mark so a spreadsheet reads it as UTF-8, and any cell that starts with =, +, - or @ is written as text so it cannot run as a formula.
- The file is saved only when its checksum matches what was built. If it does not, nothing is saved and the page says so.
- A report made from a run that is out of date, or from a read that was cut short (there were too many audit calls, or a source stopped sending calls before the end), lists a warning on the page and at the top of the saved file, and the download button says it saves the report with those warnings. Some calls are then not in the figures, so shorten the windows (or check that source) and run again for a whole report.
- An empty case still exports, with a note that nothing was analysed.

## What the engine does not do yet

- It does not read SQL Server, MongoDB or host data. Those lanes stay Cannot test yet.
- It does not compare against the same weekday and hour of earlier weeks; the normal window is the one you pick.
- It does not read shared stalls, error surges or near-saturation signals.
`,we=`# Unravis user guide

Unravis helps you find out what went wrong in production. It reads your audit logs and, when you allow it, the health of your SQL Server and MongoDB. It only reads. It never changes your systems.

| Page | What it covers |
|---|---|
| [Getting started](getting-started.md) | Start Unravis, open it, check the version, try the demo |
| [Cases](cases.md) | Keep one investigation together: files, theories, health checks |
| [Sources](sources.md) | Connect SQL Server and MongoDB, add log files, and copy logs from a server |
| [Analysis screens](analysis.md) | Compare periods, and the commands and AI tools for each screen |
| [Blackbox](blackbox.md) | Always-on recording of what the servers were doing |
| [Connect an AI tool](connect-ai.md) | Let an AI tool read your audit data: MCP, the command line and code mode |
| [Install](install.md) | The one-file installer |
| [Upgrade and uninstall](upgrade-and-uninstall.md) | Move to a new version, or remove Unravis |
| [Troubleshooting](troubleshooting.md) | Common problems and what to do |
| [Logs](logs.md) | Where the app's log lives, what it records, what it never records, and how to send it |
| [Security](security.md) | What Unravis reads, what it keeps, and what it never does |
| [Screenshots](screenshots.md) | How the pictures in these pages are made (for contributors) |

The same pages are in the app, under Help.
`,Te=`# Install

Unravis comes as one file, \`unravis-setup.exe\`. It checks the PC, asks a few questions, and puts Unravis on it. If any step fails, setup puts back everything it changed, so nothing is left half done. To move to a new version, repair, or remove Unravis, see [Upgrade and uninstall](upgrade-and-uninstall.md).

Setup never asks for a password, never connects to a database, and holds no secrets. The programs inside it are listed in a manifest with their SHA-256, and setup refuses to run if one was changed after the build.

> NOT RUN: needs a clean VM. The real Windows parts (registry, services, firewall, the Windows approval prompt, shortcuts, folder permissions) were built behind interfaces and tested with fakes on a development PC. They have not yet run on a real install.

## Checks

Setup opens its window in Microsoft Edge or Google Chrome, in a plain app window. The first screen lists the checks it made, each with a sticker: **Ready**, **Partly ready** or **Failed**. A check that needs a look is listed first. The checks that are ready are folded into one line, such as "All 7 checks are ready"; open it to see each one.

![Install Unravis, checks all ready, dark](screenshots/P11/p11-welcome-dark.png)
![Install Unravis, checks all ready, light](screenshots/P11/p11-welcome-light.png)

| Check | What it looks at |
|---|---|
| Windows | Windows 10 version 1809 or later, or Windows Server 2019 or later, 64-bit. |
| Setup program | The programs inside setup match their manifest. |
| Other setup | No other Unravis setup is running. |
| Setup lock | Shown only when it fails: setup could not take its one-at-a-time lock, for a reason other than another setup running. It says "Setup could not check whether another Unravis setup is running". Restart the PC, then run setup again. |
| Earlier install | Whether Unravis is already on this PC. If it is, setup upgrades or repairs it instead. |
| Unravis open | Whether Unravis is running. Setup can close your own Unravis for you and open it again afterwards. If it is open for another person on this PC, this check fails with "Unravis is open for another person on this PC": setup never closes someone else's Unravis, so ask them to close it or sign out. |
| Blackbox service | Only when you place a Blackbox: no Blackbox is installed on this PC yet. |
| Browser | Microsoft Edge or Google Chrome, which Unravis opens in. |
| Setup window | Whether WebView2 is installed. Without it the window opens in the browser. Nothing to do. |
| Space for the program | At least 100 MB free on the drive of the program folder. |
| Space for the recordings | Only with a Blackbox: at least 1 GB free on the drive of the recordings folder. |
| Blackbox port | Only with a Blackbox: the port is free. |
| Recordings folder | Only with a Blackbox: the folder can be used. Recordings already in it are kept. |
| Administrator approval | Whether the install needs it, and whether this account can give it. |
| Restart | A restart Windows is waiting for. Setup can go on. |
| Earlier setup | An earlier setup that did not finish. Setup puts back what it changed before it starts. |
| Shared data folder | For everyone on this PC: \`C:\\ProgramData\\Unravis\` is free, or was made by an earlier setup. |
| Program folder | A new install does not go into a folder that already holds somebody's files; the line names them. A folder that holds only Unravis files (a program, the setup record, the working folder of a setup that was cut off) is fine, and setup goes on over it. When this check fails, the row has **Choose another folder** (opens Options, where you type one) and **Open this folder** (shows it in Explorer). Setup never changes or deletes those files. For everyone on this PC, an existing folder is only used when an earlier Unravis setup made it, or when it is empty and only administrators own it. A folder that is a link to another place is refused, for this folder and for the data folders. |
| Read key file | Only with a Blackbox and a read key file in silent mode: the file does not exist yet. Setup never replaces a file. |

A **Failed** check stops the install and says what to do. Fix it, then press **Check again**. A **Partly ready** check does not stop anything.

![A failed check: not enough space, dark](screenshots/P11/p11-preflight-fail-dark.png)
![A failed check: not enough space, light](screenshots/P11/p11-preflight-fail-light.png)

## Options

- **Just for me** installs into \`%LOCALAPPDATA%\\Programs\\Unravis\`. It needs no administrator approval, unless you also place a Blackbox.
- **For everyone on this PC** installs into \`C:\\Program Files\\Unravis\`. It also makes the shared data folder \`C:\\ProgramData\\Unravis\`, records it under \`HKLM\\SOFTWARE\\Unravis\` (with, for a signed build, a note of which \`unravis\` program the AI reader may use), and sets up the key keeper service (\`UnravisKeeper\`) that holds saved connections for everyone. This needs administrator approval.
- **Folder.** You can type another folder. Spaces and letters such as é are fine. There is no Browse button. A name cannot end with a dot or a space, because Windows would drop it. Short names such as \`PROGRA~1\` are read as the real folder before anything is checked. For everyone on this PC the folder cannot be inside a person's profile (such as \`C:\\Users\\Ana\`).
- **Start Unravis when I sign in** is ticked by default. When it is on, Windows starts Unravis at each sign-in in the tray, with no browser window. The tray menu item **Start at sign-in** turns it on or off later. Setup does not start Unravis by itself; see [After install](#after-install).
- **Close Unravis for me** appears only when Unravis is open. It is ticked by default. When Unravis is not open the option is not shown.
- **Also place a Blackbox recorder on this PC** installs the Blackbox service (\`UnravisBlackbox\`) in \`C:\\Program Files\\Unravis Blackbox\`. It uses a subset of the Place a Blackbox wizard's settings (the wizard words them a little differently and also has the interval, what to record and **Listens on**): **Name**, **Folder**, **Keep (days)**, **Max (GB)**, **Keep free (%)** and **Port**. See [Unravis Blackbox](blackbox.md).
- **Allow other PCs to read it (firewall rule)** is shown under the Blackbox choices. It adds a Windows firewall rule, \`Unravis Blackbox (TCP <port>)\`, open only to the addresses you list in **Addresses**. Without it no rule is added.

![Where and how, with the Blackbox ticked, dark](screenshots/P11/p11-options-dark.png)
![Where and how, with the Blackbox ticked, light](screenshots/P11/p11-options-light.png)

## Approval

When an install needs administrator approval, setup shows a screen headed **Windows will ask for admin approval** before Windows asks. It says why, for example installing for everyone on this PC or placing the Blackbox, and lists what it **Will change** and what it **Will not change**. Press **Continue** and choose Yes in the Windows prompt. If you choose No there, nothing is changed, setup says so, and **Continue** asks again. When no approval is needed, the step rail shows **Not needed** for Approval.

![Windows will ask for admin approval, dark](screenshots/P11/p11-uac-explain-dark.png)
![Windows will ask for admin approval, light](screenshots/P11/p11-uac-explain-light.png)

## Progress

Each step has its own row: **Waiting**, **Running**, **Done** or **Failed**. The steps for an install are:

1. Close Unravis (only if it is open)
2. Make the program folder
3. Copy the program files
4. Make the shared data folder, record it, and set up the key keeper service (only for everyone on this PC)
5. Set up the Blackbox recorder (only if ticked)
6. Open the Blackbox port to the listed PCs (only if asked)
7. Add the Start menu shortcut
8. Add Unravis to Installed apps
9. Save the setup choices
10. Check that Unravis starts

Every change is written to a journal before it is made. **Cancel** stops the run and puts back everything it changed. Rows then show **Put back**.

![Installing, step by step, dark](screenshots/P11/p11-progress-dark.png)
![Installing, step by step, light](screenshots/P11/p11-progress-light.png)

## Done

When you placed a Blackbox, the Done screen shows its read key **once**. Unravis on another PC needs this key to read this Blackbox. Press **Copy** and keep it somewhere safe: **Close** and **Open Unravis** stay off until you have copied it. The key is never written to the log.

![Unravis is installed, with the read key, dark](screenshots/P11/p11-done-dark.png)
![Unravis is installed, with the read key, light](screenshots/P11/p11-done-light.png)

## After install

Setup does not start Unravis by itself. Press **Open Unravis** on the Done screen to start it. That start opens a browser tab, and the Unravis icon appears in the notification area of the taskbar. Unravis keeps running there until you choose **Quit Unravis** from the tray menu. Closing the browser tab does not quit it.

The tray menu has four items: **Open Unravis**, **Open log folder**, **Start at sign-in** (shown only for an installed copy, ticked while it is on) and **Quit Unravis**. If the icon is not visible, see [I do not see the Unravis icon](troubleshooting.md#i-do-not-see-the-unravis-icon).

Setup adds these shortcuts for the Windows account that runs it:

| Shortcut | Where | What it does |
|---|---|---|
| Unravis | Desktop (only when the account has a Desktop folder) | Opens Unravis. A Desktop shortcut that already exists and points to another program is left alone. |
| Unravis | Start menu | Opens Unravis. |
| Quit Unravis | Start menu, next to Unravis | Asks the running Unravis to quit. |
| Unravis | Startup folder (only when the sign-in box is ticked) | Starts Unravis in the tray at sign-in, with no browser window. |

### Clean-machine check

> NOT RUN: needs a clean VM. None of these steps has run on a clean machine yet. Each one stays unverified until \`docs/background-run-acceptance.md\` records it as done. That file comes with the acceptance run and does not exist yet.

1. NOT RUN: Install with the sign-in box ticked (the default). Expect the four shortcuts above and, after **Open Unravis**, the icon in the notification area.
2. NOT RUN: Close the browser tab. Expect Unravis to keep running with its icon in the tray.
3. NOT RUN: Sign out and sign in again. Expect the icon in the tray and no browser window.
4. NOT RUN: Start Unravis from the Start menu while it is running. Expect a new browser tab in the running copy and no second icon.
5. NOT RUN: Choose **Quit Unravis** from the tray menu. Expect the icon to go and no \`unravis.exe\` process left in Task Manager.

## When it fails

If a step fails, setup stops, puts back every step before it in reverse order, and says which step failed and what to do. The heading says whether everything was put back. If something could not be put back, it is listed by name with its path, and the log has the details. After a failed install, **Back to Options** lets you change a choice, for example the port, and run again. After a failed upgrade or repair, **Try again** runs it again (it is off when something could not be put back: read the log first).

A failed install leaves no new shortcut behind. The shortcuts are part of the same run, so a failed run puts them back with everything else.

![Install did not finish, everything put back, dark](screenshots/P11/p11-failed-rolled-back-dark.png)
![Install did not finish, everything put back, light](screenshots/P11/p11-failed-rolled-back-light.png)

## Silent install

For scripted installs, put the choices in a file and run:

\`\`\`
unravis-setup.exe --silent --config setup.json [--log C:\\path\\setup.log]
\`\`\`

\`\`\`json
{
  "scope": "machine",
  "location": "C:\\\\Program Files\\\\Unravis",
  "startAtSignIn": true,
  "blackbox": { "name": "web-01", "folder": "D:\\\\UnravisBlackbox", "keepDays": 7, "maxGB": 2, "minFreePercent": 10, "port": 7788 },
  "firewall": { "remoteAddresses": ["10.0.0.5", "10.0.1.0/24"] },
  "readKeyFile": "C:\\\\Users\\\\ana\\\\Documents\\\\web-01-read-key.txt"
}
\`\`\`

- \`scope\` is required: \`"user"\` or \`"machine"\`. \`location\` is optional.
- \`blackbox\` and \`firewall\` are optional. \`firewall\` needs \`blackbox\`.
- \`readKeyFile\` is required when a Blackbox is placed. The read key is written there once, readable only by you. The file must not exist yet: setup never replaces a file, and it makes the new file with its permissions already set. Silent mode shows it nowhere else.
- \`releases\` (optional, default false) also installs the read-only Unravis Releases window (Start menu entry "Unravis Releases"). The same switch on the command line is \`--with-releases\`. Once installed it is kept up to date by updates.
- \`startAtSignIn\` defaults to true. \`openWhenDone\` is accepted but ignored: silent mode never opens a window.
- Keys are case sensitive. An unknown key, a wrong type, a second JSON value or a file over 64 KB stops setup with a sentence that names the problem, before it changes anything. A Notepad UTF-8 mark at the start is fine.
- A key set to \`null\` counts as left out, as if it were not in the file. For \`scope\` that gives the same sentence as a missing \`scope\`.

Silent mode never closes a running Unravis. If it is open, the check fails and setup stops.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | Done. |
| 1 | A check failed. Nothing was changed. |
| 2 | The command line or setup.json is wrong. Nothing was changed. |
| 3 | The Windows approval was refused. Nothing was changed. |
| 4 | A step failed, or the run was cancelled, and everything was put back. |
| 5 | Anything else, including items that could not be put back or removed. Read the log. |

## The log

Every run writes a log to \`%LOCALAPPDATA%\\Unravis\\setup-logs\\setup-YYYYMMDD-HHMMSS.log\`, or to the path given with \`--log\`. The part that runs with administrator approval writes its own log next to it, with \`-admin\` at the end of the name. The Done and failure screens show the path. The log holds steps, paths and errors. It never holds the read key or any password.

## Other command-line options

| Option | What it does |
|---|---|
| \`--upgrade\`, \`--repair\`, \`--uninstall\` | Start in that mode. See [Upgrade and uninstall](upgrade-and-uninstall.md). |
| \`--allow-downgrade\` | Allow an upgrade to an older version. |
| \`--no-browser\` | Print the window's address instead of opening it. |
| \`--version\` | Print the version and exit. |

Running setup a second time while Unravis is installed does not install it twice. It offers to upgrade, or to repair when it is the same version.

## Command line and AI tools

The installer has no AI tool. After install, \`unravis version\` and \`unravis doctor\` check the result from a command prompt.
`,H=`# Logs

Unravis keeps a plain-text log of what it did and what went wrong, so a
problem can be traced afterwards, so when a read failed, you can see which
source, which stage and why, without re-running anything.

The log lives in the app's own data folder, in a \`logs\` subfolder
(\`unravis.log\`, with up to five rotated copies kept beside it as
\`unravis.1.log\` … \`unravis.5.log\`). The **Help** section of the app shows the
exact folder and a button that copies its path.

## What is logged

- Each start: the app version, the operating system, the port and the data
  folder, and whether the dashboard opened in the browser or a link was
  printed.
- Each request the app answers, as one line: a short request id, the route
  (never the full address), the status and how long it took. The same id is
  shown in error entries, so a problem in the app can be matched to the exact
  line.
- The journey: a source added or removed, an import started and finished
  (counts only), a case created, opened, archived, restored or erased, a
  guided analysis started and finished, an export started and finished, a
  settings change, a lock and unlock.
- Every error the app or this page shows, with a short class (for example
  \`source_unreachable\` or \`validation\`) and a cleaned-up message.
- Per source during an investigation: when the read started and finished,
  how long it took, how much came back, and, when it failed, the reason,
  including which time budget ran out.

## What is never logged

- Passwords, the one-time session token, case keys and connection strings.
  Error messages are passed through a filter that replaces anything looking
  like a credential, a \`password=\`-style value, a bearer token or a long
  base64 secret before it can reach the file, and file paths under your
  profile are written as \`%USERPROFILE%\`.
- Request and response bodies, audit rows and payloads, and anything typed
  into a field. The page reports screens by name and actions by name, never
  ids, searches or field contents.

## Sending the log

Open **Help** in the app, find **Support logs**, and copy the folder path.
Send the newest \`unravis.log\` to your contact; it contains no passwords or
case data.

## Command line and AI tools

\`unravis logs list\`, \`unravis logs tail\` and \`unravis logs search\` read the logs, as the AI tools \`logs_list\`, \`logs_tail\` and \`logs_search\` do. Secrets are scrubbed, and the text is marked untrusted. An AI host with limited access cannot use these tools. They are for an AI tool you run yourself on this PC.
`,U=`# Manual tools

The manual tools are the same facts as the guided steps, one tool at a time, in any order. Use them when you already know what you want to look at, or when you want to try a window before you run all eleven steps.

## Two ways of working

Open a case, choose **Open guided analysis**, then open **Case actions** and choose **Switch to Manual tools**. The same menu switches back to **Guided analysis**. The choice is remembered for each case in this browser.

Switching never loses anything. Your notes, the checklist, the saved views and the last run are kept. A closed case can switch too, because switching only changes what is shown.

## The tools

![The tools page, dark](screenshots/P6/p6-tools-1-dark.png)
![The tools page, light](screenshots/P6/p6-tools-1-light.png)
![The Slowest APIs tool after a run, dark](screenshots/P6/p6-tools-2-dark.png)
![The Slowest APIs tool after a run, light](screenshots/P6/p6-tools-2-light.png)
![The SQL blocking and waits tool, Cannot test yet, dark](screenshots/P6/p6-tools-3-dark.png)
![The SQL blocking and waits tool, Cannot test yet, light](screenshots/P6/p6-tools-3-light.png)

The tools page is a grid of cards. Each card has the tool name, one line about it, the sources it reads and a status sticker, and one outlined button to open it. There are thirteen tools.

| Tool | Reads | Same as |
| --- | --- | --- |
| Response time over time | Audit | Step 2 |
| Slowest APIs | Audit | |
| Slowest calls | Audit | |
| Time split A C P O | Audit and IIS | Step 3 |
| Calls in flight | Audit | Step 4 |
| Nearby activity | Audit, IIS, SQL Server, MongoDB, Host | |
| Changes timeline | Audit and your change list | Step 5 |
| SQL blocking and waits | SQL Server | Step 7 |
| MongoDB health | MongoDB | Step 8 |
| Host CPU, memory and disk | Blackbox | Step 9 |
| SQL host disk, memory and network | Blackbox on the SQL host | Step 9 |
| After the fix | Audit | |
| Suspect summary | Audit and any other source in the case | Step 10 |

A tool that shows a step takes the status word of that step from the last run. A tool that has not run yet reads Waiting.

### A tool whose source is missing

A tool never shows an empty chart and never says it passed. When a source it needs is not in the case, its card reads **Cannot test yet** and the tool page says which source is missing and offers **Add by location**. That button opens the same drawer as the case home. The time split runs on audit alone and says what IIS would add.

### Inside a tool

Each tool opens with a **Back to tools** button, the incident and reference windows (folded away when you open a tool with the windows already set; they stay open while you work), the **Run the steps** bar, the tool itself, a place to write a note, saved views, and **Run Guided analysis instead**. The note is added to the checklist under What we learned.

**Slowest APIs** lists every API of the last run, ranked by its slow end in the incident window. Two filters narrow it: the fewest calls an API must have, and part of its name. An API with too few calls to have a slow end goes last, never first. **Slowest calls** lists the individual calls that took longest in a window. It shows the API, the start and the time of each call, and nothing about who sent it.

## Saved views

A saved view keeps a name, a tool, the two windows, the API focus and the tool's own filters. It does not keep a result, a request body, a URL or any secret. Opening a view puts the windows and filters back and opens the tool. It does not run anything.

- A name is plain text of up to 60 characters.
- A case holds up to 200 views. At the limit the page says so and asks you to delete one.
- On a closed case views can be opened but not saved or deleted.
- A damaged view opens with whatever is good in it.

## Export

The export is the last tab of the guided analysis and is described with the other screens in [Guided analysis](guided-analysis.md#export-screens). It works from either way of working.
`,Ee='# Screenshots (for contributors)\n\nThe pictures in these pages are made by a script, so they match the program. They live in `docs/user/screenshots/<phase>/`, one file for each screen and theme, for example `p1-home-dark.png`.\n\n## What you need\n\n- Node.js 22.\n- A built `dist\\unravis.exe`. Build it with `.\\build.ps1`.\n- The tools, once: in `tools\\screens`, run `npm ci`, then `npx playwright install chromium`.\n\n## Take the pictures\n\nFrom the main folder of the project:\n\n```\n.\\tools\\screens\\run-screens.ps1\n```\n\nThis starts the demo with a fixed clock and a set of made-up cases, in a temporary folder that is deleted afterwards. It opens every screen listed in `tools\\screens\\screens.json` and compares it with the saved picture. Any difference fails the run, and the differences are saved in `tools\\screens\\test-results`.\n\n| Option | What it does |\n|---|---|\n| `-Update` | Writes new pictures instead of comparing. |\n| `-Only p1-home,p1-glossary` | Runs only the screens you name. |\n| `-Port 8081` | Uses a fixed port instead of one Windows picks. |\n\n## Which computer makes the saved pictures\n\nPictures differ a little between computers, because of fonts and graphics drivers. The reference is the Windows runner used by the continuous check (`.github\\workflows\\ci.yml`). Use `-Update` on your own computer to look at the result, not to commit, unless the team agreed that your computer is the reference.\n\nThe first saved pictures were made on a developer computer, so until pictures from the runner are committed the continuous check only warns when a screenshot differs. To get the runner\'s own pictures: in GitHub, open Actions, then CI, then Run workflow, and tick "Regenerate screenshot baselines". The run takes new pictures on the runner and keeps them as the artifact `screenshot-baselines`. Unzip it over `docs\\user\\screenshots` in a clone and commit it. It includes `RUNNER-BASELINES.txt`; once that file is committed, a difference fails the check.\n\n## Add a screen\n\nAdd an entry to `tools\\screens\\screens.json`:\n\n- `id`: the name, starting with the phase, for example `p2-close`.\n- `phase`: the folder, for example `P2`.\n- `doc`: the page in `docs\\user` that shows it.\n- `narrow`: `true` to also take a narrow picture.\n- `steps`: what to do, in order: `goto`, `click`, `fill`, `waitFor`, `scrollTo` or `theme`. A step may add `"when": "narrow"` or `"wide"`.\n\nThen link the pictures from the page, using the id in the file name. Run the screens with `-Update`, then check the docs:\n\n```\nnode tools\\screens\\docs-check.mjs\n```\n\nThe check fails if an image link points to a missing file, if a screen is not mentioned in its page, or if a page shows a screen that is no longer captured.\n\n## The contract screens are written against\n\nLater phases write their screen steps against exactly this, so it does not change without a decision.\n\n### Demo settings\n\n`run-screens.ps1` sets these for the demo it starts. Both count only with `--demo`; without it they are ignored with a line in the log.\n\n| Variable | Value | What it does |\n|---|---|---|\n| `UNRAVIS_DEMO_NOW` | `2026-10-20T09:00:00Z` | The demo clock stands still at this time. It is written in three places that must agree: `run-screens.ps1`, the default in `capture.spec.ts`, and the plan (decision B8). A value that is not a time stops the start. |\n| `UNRAVIS_DEMO_CASES` | `1` | Seeds the capture-only cases below. It needs `AUDIT_CONFIG_DIR` to point at an empty folder (no real cases, no master key), and the start refuses otherwise. Plain `--demo` writes nothing. |\n\n### The seeded cases\n\nScreens click these by their title, for example `role=button[name="Open case Checkout slowdown, 17 October"]`.\n\n| Title | ID starts with | State |\n|---|---|---|\n| Checkout slowdown, 17 October | `demoopen` | Open, one import |\n| Night batch overrun, 10 October | `democlosed` | Closed 4 days before the demo time |\n| Report export timeouts, 18 October | `demofailed` | Open, one import and one file the importer refused |\n| Case from another folder | `demountrusted` | Shown as untrusted (the legacy check refuses it) |\n\nEach ID is the name padded with `a` to 26 characters. A case made during a capture run (a screen that presses "Create case") gets `demonew` followed by a counter: the first is `demonewaaa...`, then `demonewbaa...`. They are the same on every run and never repeat one already in the folder.\n\n### Narrow and wide\n\nThe header folds into a "More" menu below 1100 px. A step may add `"when": "narrow"` or `"when": "wide"` to run only on that side, so one screen can reach the same page both ways. The wide pictures are 1440 by 900 and the narrow ones 390 by 844.\n\n### Exit codes of `run-screens.ps1`\n\n| Code | Meaning |\n|---|---|\n| 0 | Every screen matched (or was written, with `-Update`). |\n| 1 | The capture failed or a picture differed. |\n| 2 | `dist\\unravis.exe` is missing, or the tools are not installed. |\n| 3 | The demo did not start. The log is printed. |\n| 4 | Another screenshot run is going on this computer. |\n\n### Adding a seeded state\n\nSeeded cases are made by the `steps` list in `demoSeeder.seed` (`cmd\\audit-explorer\\demo_cases.go`). To add a state, add an entry there with a fixed ID from `demoCaseID`, a title, an age before the demo time, and a `fill` function that imports or changes the case. The first eight characters of every ID must differ from the others (evidence IDs carry only those), and `TestDemoCaseIDsAreValidAndDistinguishedByTheirFirstEightCharacters` checks it. Add the ID to `demoCaseIDs`, and a line to `TestDemoCasesSeedFourCasesWithFixedIDsTitlesAndTimes`.\n',De=`# Security

## What Unravis never does

- It never changes your SQL Server, your MongoDB or your logs. It only reads.
- It never sends anything over the internet by itself. It listens on your own computer only. The one time it contacts the internet is when you press Check for updates (see [Upgrade and uninstall](upgrade-and-uninstall.md)).
- It never shows a saved password in the screens, in its log or in a case file. On a PC set up for everyone, it does not even hold one: the key keeper does (see below).

## How you open it

Each start gives one one-time link. The link works once. When Unravis opens your browser itself, the link expires after 2 minutes. A link that Unravis prints in its window for you to paste (when you start with \`--no-browser\`) expires after 10 minutes. After that, your browser holds a session for this run only.

## Keys: the PC key and a case key

Unravis can seal what it keeps on this computer with up to two kinds of key. Both are optional. The demo never asks for either.

- The PC key, which the screens call the master key. One key for all cases that do not have their own. You set it from the start screen ("Protect your cases with a master key") and type it once each time Unravis starts. If you choose Not now, those cases are sealed by your Windows sign-in only.
- A case key. One key for one case. It is separate from the PC key and from your Windows sign-in. Neither opens it.

How they are made and kept:

- A key is turned into a sealing key with Argon2id, a slow method built to make guessing hard. The key itself is never saved. Unravis keeps a short check code so it can tell a right key from a wrong one, and shows only the last four characters of it ("Key ending xxxx").
- The key is never written to the log, never shown in the screens, never put in an address and never saved in a case file.
- A wrong key changes nothing. After five wrong tries in a row, Unravis makes you wait: one second, then doubling, up to one minute.
- Master Lock in the top bar locks the PC key and every case key at once.
- There is no recovery. If you lose a case key, no one, including us, can open that case. Erase is the only way to free it. Use a key you can keep, for example in your password manager.
- Resetting a damaged PC key never touches a case that has its own key.

## Erase

Erase removes a case from this computer. You type the short case code first. It writes an Erasing mark before it removes anything, so a stop part way is finished on the next start. It leaves only a line with the case code and the time. A case file you saved is not touched. See "Erase a case" in the Cases page.

## Saved passwords on a PC set up for everyone (the key keeper)

When the installer sets Unravis up for everyone on a PC, it makes the shared data folder \`C:\\ProgramData\\Unravis\` and the Unravis Key Keeper service. From then on Unravis keeps its cases there, sealed for this PC, and it no longer keeps saved passwords itself.

- The key keeper holds every saved SQL Server password, every saved MongoDB link that has a password, and every Blackbox read key. It keeps them in its own folder (\`C:\\ProgramData\\Unravis\\keeper\`), sealed with Windows data protection for the keeper's own service account, so no person's sign-in opens them.
- When you type a Redis or MongoDB login for a Blackbox, the keeper holds it briefly for the Blackbox helper to fetch once, then forgets it. The Blackbox itself then keeps a sealed SQL, Redis or MongoDB login on the server it records, sealed for that PC and never shown.
- Unravis asks the keeper to do a fixed job by name: test this saved connection, run the fixed SQL Server or MongoDB checks with it, read these Blackbox files with this read key, save or forget this connection. The keeper does the job and sends back only the result. There is no request that hands a password or a read key back, and the keeper refuses any request it does not know.
- Unravis and the keeper talk over a pipe on this PC only (\`\\\\.\\pipe\\UnravisKeeper\`). The pipe refuses callers from the network. Before it sends anything, Unravis checks that the pipe is served from the services session and is owned by a Windows service account, so a program in someone's desktop session cannot pretend to be the keeper and collect a password you type.
- The keeper writes one line per request to its own log (\`audit.log\` in its folder): when, which Windows account, which job, which saved connection by its id, and how it went. It never writes a password, a key, an address or a query window. The log is rotated at 4 MB, and eight older files are kept. The same refusal repeated many times is written once with a count, and each line is written before the answer goes back, so a flood of requests from one account cannot push older lines out of the log quickly. A request the keeper will not run (one it does not understand, from another version, or for a job it does not know) counts against a limit of 30 a minute per account, and only a short, cleaned form of its name (letters, digits, dot, underscore and dash, at most 32 characters, with a \`~\` added when it was cut) is written.
- The keeper limits how often one Windows account may ask for each kind of job in a minute (for example 30 connections to a server a minute). Past the limit it answers "too many requests" and does nothing. One Windows session may hold only half of the keeper's open connections, so one person cannot keep everyone else waiting. Connections whose session cannot be told share one such half between them.
- A password you type for this session only is still allowed. It is used for that one check and is not saved.
- In this setup, Show and Copy for a saved Blackbox read key are refused with a plain message: the key stays in the keeper.
- For a signed build, the installer also records which \`unravis\` program the AI reader may use (its place, its fingerprint and who signed it), and the keeper answers the AI reader only if it is that program. A build that is not signed gets no such record, so the AI reader is refused, and the installer says so.
- If the keeper is not running, the connections page says so and nothing that needs a saved password runs. Connections that need no password still work.
- Saved connections you made before the PC was set up for everyone stay in your own folder until you move them. The connections page offers the move. Your old files are removed only when you press Remove old copies and confirm, and only once every one of them is in the keeper under its own name. If someone else on this PC had already saved the same connection, the keeper keeps theirs, and the page asks you to confirm again before your old copies go.
- The keeper opens an audit source from a saved MongoDB link itself, with the password it stores, and reads the audit log for it. The Unravis process never holds a keeper-held MongoDB password, not even for a moment: Unravis asks for named, read-only reads (the analysis, a page of requests, one record, one payload, the timeline) and gets back only the answers. There is no request that runs a query you write, and none that returns a password. Before an answer or an error goes back, the keeper checks it for the stored password (as typed and as written inside JSON): an answer that holds it is refused, and an error has it cut out.
- Audit reads have their own limit of 600 a minute per Windows account, apart from the other jobs. The keeper's log writes them once a minute per account, job and outcome with a count, so a busy analysis cannot flood the log.
- The keeper keeps the audit sources of each running Unravis apart: a running Unravis can read only the sources it opened (two browser tabs of the same Unravis are one Unravis and share them). Sources of an Unravis that has not asked for anything in 8 hours are closed. At most 16 running Unravis programs, and 4 per Windows account, may have sources open in the keeper at once. Audit reads share a part of the keeper's connections (6 at once, 4 running), so a burst of them cannot lock out the other jobs; a read the keeper has no room for is answered "busy, try again". One read stops after at most 90 seconds, and the keeper does not send an answer larger than 64 MiB.
- The keeper runs the MongoDB checks, and opens audit sources, only for a saved link that signs in with a user name and password and names no certificate or key file on this PC. Any other saved MongoDB link is refused by the keeper with a plain message, so the keeper's service account is never used to reach MongoDB in a way a person could not.
- Cases you made before the PC was set up for everyone stay in your own Windows folder, sealed for you alone. Unravis in this setup does not open, show or move them, and it does not delete them. The start screen says how many there are.

### What the key keeper does not protect against

- An administrator of this PC, or a program running as SYSTEM, can stop or replace the keeper, run code as its service account, and read every saved password. The keeper protects saved passwords from the other people who sign in to this PC, not from its administrators.
- Cases, the host map, the erased lines and the ledger in the shared folder are sealed for this PC, so any account on the PC could unseal them. The folder's permissions are the only thing that keeps one person out of another's cases. For that reason Unravis uses the shared folder only when it is the very folder the installer made:
  - The installer writes a record under \`HKEY_LOCAL_MACHINE\\SOFTWARE\\Unravis\` that names the folder and the file IDs of the folder and of its \`cases\` folder. Only an administrator can write there, and Unravis and the keeper only read it. A folder that was moved or renamed into place, copied, or replaced has another ID or another path, and is not used. With no record there is no shared mode. The record itself must be owned by SYSTEM, Administrators or TrustedInstaller and must not let anyone else change it.
  - The folder and its \`cases\` folder must also be owned by SYSTEM, Administrators or TrustedInstaller, must not be a link to somewhere else, and must not let anyone else change their permissions, take them over, or delete or replace what is in them.
  - When any of this fails, Unravis keeps your files in your own folder instead and writes why in its log, and the keeper does not start.
- The installer must set exactly these permissions, or shared mode never turns on. On \`C:\\ProgramData\\Unravis\`: owner Administrators; SYSTEM, Administrators and the keeper's service account full control; Users read and add files and folders on the folder itself; Users modify only through entries that apply to what is inside (inherit only). On \`cases\`: the same, with inheritance from the parent turned off (a protected list), so the parent's modify entry does not arrive as a plain entry on \`cases\` itself, which the check refuses because modify includes delete. On \`keeper\`: SYSTEM, Administrators and the keeper's service account only.
- Every person on the PC can use, save again and forget any saved connection in the keeper. The keeper keeps the passwords from being read, not from being used.
- Files in the shared folder are locked machine-wide while one person writes them, so two people signed in at once take turns. Someone who takes that lock first, or makes it before Unravis does, can stop the others writing shared files (the host map, the ledger, adding or erasing a case) while they are signed in. They cannot read or change anything through it.

## A PC set up only for you

When the key keeper is not in use on this PC (a PC set up only for you), you can still type a Mongo or Redis login for a Blackbox. Unravis hands that login to the Blackbox helper over a one-time private channel: a pipe with a random name that only your own account, the PC's administrators and the system may open, and that Unravis opens just before it asks Windows for the permission prompt. The helper that Windows starts connects to it, shows that it is the program Unravis just started, and takes the login once; the pipe is closed straight away. The password is never put on a command line, in an environment variable, in a file, in a log or in your saved connections, and Unravis does not keep it. (The Mongo user name is kept in the Blackbox setup record, as before.) The Blackbox keeps its own sealed copy, sealed for this PC and never shown.

Unravis writes one line to its log for each hand-over: when, whether it was Mongo or Redis, and how it ended. The line never holds the login.

While you type the login, other programs running as you could read it, in the same way they could read your saved connections. This setup does not protect against them.

## AI tools and Blackbox recordings

An AI tool you run yourself on this PC (over the stdio server) can read your Blackbox recordings with three read-only tools: status, measurements and events. They cannot change a Blackbox (the first time a recorder is read, the app may note the recorder's own name in the saved list, as it does when you open it yourself), and they never return a read key, a folder, a network address or a recorder log line. An AI host you gave limited access in AI access cannot use them at all; there is no setting that gives them to a host.
`,Oe=`# Sources

A source is where Unravis reads from: an audit log, a SQL Server or a MongoDB. Unravis only reads from a source.

## The Sources drawer

Press the sources button in the header to see the sources Unravis knows and to choose which ones to include in the analysis.

![The Sources drawer, dark](screenshots/P1/p1-connections-dark.png)
![The Sources drawer, light](screenshots/P1/p1-connections-light.png)

The demo uses sample sources and does not let you add real ones, so the pictures above show the drawer with adding blocked. Pictures with a connected source arrive with the connection phase.

## SQL Server, MongoDB, grants and the profiler guide

A case can read a SQL Server and a MongoDB server on top of its audit logs. They answer two questions the logs cannot: did the database slow down, and when did it start. Unravis only reads. It never changes a server, never runs a grant for you and never switches a profiler on.

The case page has a section called Sources and connections. It holds seven tabs: Connections, Sources, Read SQL Server, Read MongoDB, Add data, Add another day and Combinations.

Pictures for this page come from the screenshot tool (see \`screenshots.md\`). Each screen below has a dark and a light picture. They were made on a developer PC and are replaced when the reference runner regenerates the baselines.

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
- The keeper closes the sources of an Unravis that has not asked for anything in 8 hours, and when it restarts. It keeps sources open for at most 16 running Unravis programs at once, 4 per Windows account. Past that it answers that it is full (\`keeper-full\`), and you close another Unravis or wait.
- One analysis reads either sources the keeper opened or sources your Unravis opened, not both (\`keeper-mixed\`). Only the timeline across sources takes both at once. The limit of 8 sources counts both kinds together.
- The keeper opens sources with the normal limits. A broad scan, which \`--allow-broad-scans\` allows in your own Unravis, is refused for a source the keeper opened. A source opened from a saved link always uses these default limits. When a message says to raise a limit (for example \`--allow-broad-scans\` or \`--docs-examined-budget\`), that flag changes nothing for such a source. To scan wider, type the password so your own Unravis opens the source.
- The keeper reads for every Unravis on the PC, so it keeps a share of its connections for other work and answers a read it has no room for with "busy, try again" (\`keeper-audit-busy\`, 503). Wait a few seconds and ask again. A read the keeper runs for a source stops after at most 90 seconds, or sooner when the page stops waiting, and an answer larger than 64 MiB is refused as over a limit.
- Error codes: \`keeper-stopped\` (503, the keeper is not running), \`keeper-source-gone\` (404, the keeper closed the source), \`keeper-mixed\` (400), \`keeper-full\` (503), \`keeper-audit-busy\` (503, the keeper has no room for another read right now).

The demo shows these two states only for the pictures (\`#keeper=saved\` and \`#keeper=stopped\`). It never runs a keeper.

#### Giving an audit source a stable name

An audit source normally gets a random id. A caller of the sources API can instead choose one, such as \`norfolk-live\`, by sending it as \`id\` when it adds the source. There is no screen or command-line flag for this yet, so the name is set through the API only.

- A name is lowercase letters, digits and hyphens, 3 to 48 characters. It cannot start or end with a hyphen or hold two hyphens in a row. Words Unravis uses itself (\`schema\`, \`fields\`, \`coverage\`, \`stats\`, \`sources\`, \`all\`, \`none\`, \`new\`, \`default\`, \`local\`, \`demo\` and a few more, and anything starting \`demo-\`) are refused, and so is a name that looks like a random id (32 letters and digits from 0-9 and a-f). A bad name answers 400 \`source-name-invalid\` with these rules.
- A name must be unique. One already used by another source answers 409 \`source-name-taken\`: "Name already used by another source. Choose a different name."
- A name saved on one connection's link is also refused for a different collection or connection, even when the first source is not open right now (for example after a restart that could not reach it). The 409 \`source-name-taken\` message then says which saved connection holds the name. Opening the same collection again under its own name is allowed. If two saved links already hold one name (saved before this rule), the older one keeps it.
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

The same scripts are available without the window. \`unravis connections grant-script sql\` prints the SQL Server script (add \`--sql-version 2019\` for 2019 or earlier, and \`--login\` and \`--database\` to fill in the names); \`mongo\` and \`mongo-profiler\` print the MongoDB roles script and the profiler guide. \`unravis connections access-check NAME\` runs Check access on a saved SQL Server connection and says which rights the login has and which it is missing. It signs in with the login the app saved, so you never type a password there. An AI client has the same two as the MCP tools \`connections_grant_script\` and \`connections_check_access\`, and Code mode as \`unravis.connections_grant_script\` and \`unravis.connections_check_access\`.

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

\`list\` shows each remembered server (key, label, MongoDB version, driver path, when it was seen) and any change that waits. \`accept\` takes the key that \`list\` shows. Accepting with the command does the same as Accept and open in the app; add the source again afterwards. \`unravis sources list\` shows the MongoDB line of each source too (column MONGODB), with the same-driver notice under the table. Accepting is your decision: an AI client can list the versions (the MCP tool \`audit_get_mongo_versions\`, read only) but cannot accept a change.

Known limit in this build: the driver the 3.4 path uses needs MongoDB 3.6 or later, so a real MongoDB 3.4 server cannot be read yet (tested against real MongoDB 3.4, 4.2, 4.4, 6.0, 7.0 and 8.0 servers). Check connection, \`unravis sources mongo-versions list\` and the MCP tool all say that the server runs MongoDB 3.4 and that Unravis reads MongoDB 4.4 or newer. A way to read MongoDB 3.4 again is planned (BL-1239).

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

From a command line: \`unravis servers list\`, \`servers browse\`, \`servers plan\` (what a copy would take), \`servers test --id ID\` (check the connection and the folders), \`servers config-history --id ID\` (the recorder settings changes), \`servers pull --yes\` to copy and \`servers pull-status\` to follow it. An AI client can list, browse, plan and check (\`servers_list\`, \`servers_browse\`, \`servers_plan\`, \`servers_check\`, \`servers_config_history\`) but cannot start a copy.

## Command line and AI tools

| On screen | Command | AI tool |
|---|---|---|
| The connected sources | \`unravis sources list\` | \`audit_list_sources\` |
| Source detail and coverage | \`unravis sources show\`, \`unravis sources coverage\` | \`audit_get_source_coverage\` |
| Find on this PC | \`unravis sources scan\` | \`discover_scan\` |
| Host map | \`unravis hosts list\` | \`hosts_list\` |
| MongoDB version notice | \`unravis sources mongo-versions list\` | \`audit_get_mongo_versions\` |

A new connection with a password, or a file you pick, is made in the app. \`unravis sources import-list\` can save many sources that use connections already saved (a dry run unless \`--yes\`), and no AI tool can do that. Accepting a new MongoDB version is your own decision: \`unravis sources mongo-versions accept\` has no AI tool.

Of the tools above, an AI host with limited access can use only \`audit_list_sources\`.
`,W=`# Troubleshooting

## The browser did not open

Start Unravis with \`--no-browser\`, then paste the one-time link from its window into your browser.

## The link says it has expired or was already used

The link works once. A link that Unravis opens in your browser for you expires after 2 minutes. A link printed in the window for you to paste (started with \`--no-browser\`) expires after 10 minutes. Restart Unravis to get a new one.

## Unravis will not start on my port

Leave out \`--port\` and Windows picks a free port for you.

## Health checks say they need a real server

In the demo, the health checks are off, because the demo has no SQL Server or MongoDB. Connect a real source to use them.

## Which version do I have?

Run \`unravis.exe --version\`.

## Free the space says to set a master key

Free and Restore as a new case work only with the master key of this computer. If no master key exists, the drawer says so and nothing is changed. Press "Set a master key", then come back. If the master key is locked, unlock it first.

## The archive folder is refused

Archive refuses a folder inside Unravis's own folders: the cases folder, the folder that holds it, and the folder with the master key file, saved connections and history. Choose a folder somewhere else, such as a documents or backup folder on a local drive.

## "This file can only be opened with the key it was made with"

The case file was sealed with a key that is not the one in use now. On the start screen use Restore from a case file, and type the master key of the computer it was saved on, or the passphrase typed when the file was made.

## Files left behind after an archive or restore

Case files that an archive or a restore finished but did not commit are called left-over files. They appear under "Case files left over" in the health checks of the case. Unravis lists the name, the folder, when it was made and its size. It never deletes, moves or adopts one. Keep it, move it, or delete it yourself in File Explorer.

A temporary folder from a check (\`.verify\`) that could not be removed is reported as "Cleanup pending" and is removed the next time Unravis starts.

If an archive was stopped by a crash or a power cut, start Unravis again. The case comes back as it was; a half-written \`.part\` file is not a case file and can be deleted.

## I do not see the Unravis icon

> NOT RUN: the tray steps in this section have not been run on a clean machine (see the clean-machine check in [Install](install.md)).

Windows 11 can put a new tray icon in the hidden-icons area. Click the up arrow (^) at the right end of the taskbar and look there. To keep the icon visible, drag it out of that area onto the taskbar. If the icon is not there at all, Unravis is not running: start it from the Start menu.

## Starting Unravis again does nothing

Unravis runs one copy per Windows account, so a second start does not open a second copy. It asks the running copy to open a new browser tab. If no tab appears, look at the tray icon: Unravis is running there. If the message is "Unravis is already running but could not be reached. Quit it from the tray icon or Task Manager and start it again.", the running copy is not answering. Quit it from the tray icon, or end the \`unravis.exe\` process in Task Manager, then start Unravis again.

## Unravis says it is running under another account

The message is "Unravis is already running under another Windows account or as administrator. Quit it there, then start Unravis again." A copy under another Windows account, or one started with **Run as administrator**, cannot be reached from your account. Sign in as the account that runs it and quit Unravis from its tray icon, or from Task Manager there, then start it again.

## Unravis could not start

A message box titled "Unravis could not start" appears when Unravis fails to start and there is no usable console to show the error on. The box gives the reason and says where the details are. By default the log folder is \`%LOCALAPPDATA%\\Unravis\\logs\`; while Unravis is running, the tray item **Open log folder** opens it. If the box says the port is already in use, see [Unravis will not start on my port](#unravis-will-not-start-on-my-port).

## Turn start at sign-in off

- Click **Start at sign-in** in the tray menu to remove its tick. The item is there only in an installed copy.
- If the tray shows "Could not change start at sign-in", a \`Unravis.lnk\` in your Startup folder points to another program, and Unravis does not change it. Delete that file yourself, then use the tray item again. The Startup folder is \`%APPDATA%\\Microsoft\\Windows\\Start Menu\\Programs\\Startup\`.

## Quit Unravis from a script

\`unravis.exe --quit\` asks the running copy of your account to quit, the same as **Quit Unravis** in the tray. It prints nothing when it works. When Unravis is not running it says "Unravis is not running." and exits with code 0. When it cannot ask, for example because Unravis runs under another account or as administrator, it says so and exits with code 1. \`--quit\` cannot be combined with other options. The **Quit Unravis** entry in the Start menu runs the same command; when Unravis is not running it shows the same text in a box.

## Unravis does not run as administrator

A copy started with **Run as administrator** is refused with "Unravis does not run as administrator. Start it from the Start menu or a normal window." This keeps an administrator copy from locking out a normal start. Start Unravis from the Start menu or from a normal window.

## What shows up in logs and security tools

Opening a tab starts \`rundll32.exe url.dll,FileProtocolHandler <link>\`, by its full path under Windows. The one-time link is therefore on that command line, where process-creation auditing (event 4688, Sysmon or an EDR product) can record it. The link works once and only for 2 minutes. A browser-open failure message never shows it.

## A copy from a server is slow or looks stuck

On **Servers > Copy to your PC**, files come at the pace the server's connection allows. Until Unravis has measured a speed, the time chip says **Estimating time**; then it shows about how many minutes are left. **Slow connection, still working** means data is still arriving: wait, nothing restarts and the files already copied are kept (the **?** beside the note says the same). After 3 minutes with no data the status says **Copy may be stuck**. Press **Resume the copy**: files already copied are kept and only the unfinished file starts again. A file Unravis cannot read as plain text, such as a SQL Server ERRORLOG, shows **Leave it out**, so the rest of the copy can finish. From the command line, \`unravis servers pull-status\` gives the same time words on its progress line (about N min left, estimating time, or copy may be stuck after 3 minutes with no data), and shows such a file with the note that it is not plain text; leave it out by running \`unravis servers pull\` again with \`--resume <job>\` and a \`--pattern\` that names only the other files.

## Command line and AI tools

Start with \`unravis diag status\` (AI tool \`diag_status\`): one page that says whether the app runs and what went wrong lately. \`unravis diag bundle\` (\`diag_bundle\`) puts the newest scrubbed log lines in one document. \`unravis doctor\` checks the command line and whether it can reach the running app. \`unravis blackbox doctor\` checks what the recorder needs on this PC. An AI host with limited access cannot use these tools. They are for an AI tool you run yourself on this PC.
`,G=`# Upgrade and uninstall

The same \`unravis-setup.exe\` upgrades, repairs and removes Unravis. Run a newer setup over an installed Unravis and it upgrades it. Run the same version again and it repairs it. To remove Unravis, use **Installed apps** in Windows Settings, or run \`unravis-setup.exe --uninstall\`. For a first install, see [Install](install.md).

> NOT RUN: needs a clean VM. Upgrade, repair and uninstall were tested with fakes for the registry, services, firewall and the Windows approval prompt. They have not yet run against a real install.

## Checking for a newer version

To see which version you have, and whether a newer one exists, open the Updates panel. Click the version label in the top bar (for example **rc.79**). On a narrow window, click **More**, then **Updates**. The panel opens on the right.

Press **Check for updates** to ask the update server at any time. Unravis also asks by itself, every 30 minutes by default. To change how often, or to switch it off, use **Automatic updates** in the same panel.

The check reads a small signed file from github.com (\`abhinavjp/unravis\`, release \`update-feed\`). Unravis ignores the answer unless the signature is valid.

You can see three answers:

- **Unravis is up to date.** Nothing to do. It may add that a newer version is on hold, and say why.
- **An update is available.** A button lets you update. The steps after **Update now** are in [Update step by step](#update-step-by-step) below.
- **Could not check.** This shows when you are offline. Check your connection and try again later.

If you install by hand with the installer, check it against \`SHA256SUMS.txt\` from the same release before you run it. It upgrades in place.

## Update step by step

The pictures below were taken from a real update from rc.79 to rc.81 on Windows, using the clicks described here.

1. **Open the Updates panel.** Click the version label in the top bar, for example **rc.79**.

   ![The top bar of Unravis with the version label rc.79, light](update-guide-images/update-1-version-label-light.png)

   On a narrow window the label is inside **More**. Click **More**, then **Updates**.

   ![The More menu on a narrow window, with Updates in the list, light](update-guide-images/update-8-narrow-more-menu-light.png)

2. **Look at the panel.** **This version** shows the version you have, the channel and when Unravis last asked. Under **Automatic updates** are two switches. **Check for updates by itself** lets Unravis ask on its own. **Install updates by itself** lets Unravis also install an update when nobody is using the app, and reopen. Leave **Install updates by itself** off if you want to choose the moment.

   ![The Updates panel on a wide window, light](update-guide-images/update-2-updates-panel-light.png)

   ![The Updates panel on a narrow window, up to date, light](update-guide-images/update-9-narrow-updates-light.png)

3. **Press Check for updates.** If a newer version exists, the panel says **Version rc.81 is ready to install**, and a bar at the top of the page says the same. Both have an **Update now** button.

   ![The Updates panel with Version rc.81 is ready to install, light](update-guide-images/update-3-update-available-light.png)

4. **Press Update now.** A window asks **Update to rc.81?** It shows the move from rc.79 to rc.81 and says that Unravis closes and reopens by itself in about a minute, that your cases and settings stay as they are, and that Unravis goes back to the old version on its own if the new one does not start. **Read the release notes** opens the notes first. **Later** closes the window and changes nothing. Press **Update now** in this window to go on.

   ![The confirmation window Update to rc.81, light](update-guide-images/update-4-confirm-light.png)

5. **Wait.** A window shows four steps: downloading the update, checking its signature, installing, and reopening Unravis. Keep Unravis open. **Hide** closes the window while the update goes on, and **Show details** in the panel brings it back. If an update does not install, Unravis goes back to the version you had, nothing is lost, and the panel offers **Try again**.

   ![The window Installing rc.81 with its four steps, light](update-guide-images/update-5-installing-light.png)

6. **Unravis reopens.** The version label now shows the new version, and a line at the top says **Updated to 0.1.0-rc.81.** Press **OK** to close it.

   ![Unravis after the update, with the version label rc.81 and the line Updated to 0.1.0-rc.81, light](update-guide-images/update-6-updated-light.png)

7. **Read what changed.** In the Updates panel press **See what's new** under **Release notes**. The window shows short headlines and highlights, with **Scroll for more** when a slide has more text. Use **See earlier versions** or **See the full list** to move from the tour to the list, then **Open Update history** for older releases. **Got it** closes the window.

   ![The What's new window for rc.81, light](update-guide-images/update-7-whats-new-light.png)

Installing an update keeps your cases and saved connections.

## Upgrade

The heading names both versions, for example **Upgrade Unravis 0.9.2 to 1.0.0**. The checks are the same as for an install. There is no Options step: the upgrade keeps the choices of the first install (scope, folder, Blackbox, firewall rule), which setup saved in \`setup-state.json\` in the program folder. If Unravis is open, setup asks it to quit and closes it if it is still running (see [Upgrade while Unravis is open](#upgrade-while-unravis-is-open)). When the upgrade is done, press **Open Unravis** on the Done screen to start the new version.

![Upgrade Unravis 0.9.2 to 1.0.0, dark](screenshots/P11/p11-upgrade-dark.png)
![Upgrade Unravis 0.9.2 to 1.0.0, light](screenshots/P11/p11-upgrade-light.png)

What an upgrade does:

- Stops the key keeper and Blackbox services, if they are installed, and starts them again with the new programs.
- Copies the new program files. The old ones go into a backup folder, \`.setup-backup-<time>\` in the program folder, until the new Unravis has started once. Then the backup is removed. If any step fails, the old files come back from it.
- Replaces the Blackbox program and keeps its settings, with a copy in \`blackbox.json.bak\` next to them.
- Rewrites the Start menu and Quit Unravis shortcuts, and the Desktop shortcut unless it points to another program.
- Keeps the sign-in setting you chose from the tray. Setup reads it from the Startup shortcut, not from a checkbox. If the setting is on and the shortcut is an older one without \`--background\`, the shortcut is rewritten.

What an upgrade never touches:

- Your cases and saved connections, in your own folder or in the shared folder \`C:\\ProgramData\\Unravis\`.
- The sealed files: saved passwords and the Blackbox read key. They are sealed with Windows data protection for one account. Setup never changes which account the keeper service runs as, because a different account could never open them again.
- The Blackbox recordings.

**Going back to an older version** is refused unless you run setup with \`--allow-downgrade\`. There is no button for it. An older Unravis may not read cases saved by a newer one.

## Upgrade while Unravis is open

Setup first asks the running Unravis to quit, as **Quit Unravis** in the tray does. It waits up to 5 seconds. Anything from the program folder still running after that is ended. Setup asks you first: the **Close Unravis for me** box appears only while Unravis is open, is ticked by default, and must stay ticked. With it unticked, the upgrade stops before it changes anything.

A graceful quit reaches your copy only when the setup window and its administrator part run as the same Windows account. If an administrator from another account approves the Windows prompt, setup ends the program instead. Before it ends a process, setup checks the program path, so it never ends a process that is not the installed program.

If Unravis is open for another person on this PC, setup closes nothing and the check fails.

## Repair

Repair puts back the program files, shortcuts, Installed apps entry, services and folder permissions, as the first install made them. It touches no data. Use it when Unravis does not start or a shortcut is gone. Run the same version of setup again, or run \`unravis-setup.exe --repair\`. Repair rewrites the Desktop, Start menu and Quit Unravis shortcuts. It rewrites the sign-in shortcut only when that shortcut is already there: repair takes the sign-in setting from it, so a removed sign-in shortcut stays off.

![Repair Unravis 1.0.0, dark](screenshots/P11/p11-repair-dark.png)
![Repair Unravis 1.0.0, light](screenshots/P11/p11-repair-light.png)

## Uninstall

Always removed: the program files, the shortcuts and the Installed apps entry. The shortcuts are the Desktop Unravis shortcut, the Start menu entries Unravis and Quit Unravis, and the sign-in shortcut in your Startup folder. Each one is removed only when it points to this installation. For an install for everyone on this PC, the key keeper service too. With a Blackbox, the Blackbox service and its firewall rule too.

Your data stays unless you tick it:

- **Also delete my cases and saved connections** (just for me), or **Also delete the cases and saved connections of everyone on this PC** (for everyone). Ticking it asks you to type \`DELETE\` to confirm. **Remove and delete data** stays off until you do (the button is red and has that name while a box is ticked; with nothing ticked it says **Remove**). The screen shows the folder and its size.
- **Also delete the Blackbox recordings.** Ticking it asks you to type the Blackbox's name exactly.

The approval screen repeats what you ticked before Windows asks. Deleted data is deleted for good, not moved to the Recycle Bin. This cannot be undone. Copy anything you want to keep first.

![Remove Unravis, with the shared data ticked, dark](screenshots/P11/p11-uninstall-dark.png)
![Remove Unravis, with the shared data ticked, light](screenshots/P11/p11-uninstall-light.png)

What is never removed:

- The shared data of everyone on this PC, unless you tick it and type \`DELETE\`. Without that, the shared folder and its record in the registry stay, so a later install finds every case as it was.
- Cases from before the install for everyone, in your own folder \`%LOCALAPPDATA%\\APIAuditExplorer\`. An uninstall for everyone never removes them.
- Files you added to the program folder yourself.

The Done screen lists what was kept and where. If something could not be removed, it is listed under **Left behind** with its path, and setup exits with code 5.

## Shortcuts and start at sign-in

Install, upgrade and repair write the shortcuts for the Windows account that runs setup. Uninstall removes them. A shortcut is replaced or removed only when it points to this installation's program. A link that points to another program is kept and listed under **Left behind**.

- The tray item **Start at sign-in** changes the Startup shortcut only when that shortcut is Unravis's own. A \`Unravis.lnk\` in your Startup folder that points to another program is not changed by the tray item; delete it yourself if you want to use the tray item.
- The sign-in shortcuts that other Windows accounts created from the tray stay behind after uninstall and point to a program that is gone; they do nothing harmful, and each account can delete \`Unravis.lnk\` from its own Startup folder.
- A failed install leaves none of the new shortcuts behind. They are written as part of the run, and a failed run puts them back with everything else.

## Silent upgrade, repair and uninstall

\`\`\`
unravis-setup.exe --silent --upgrade --config setup.json
unravis-setup.exe --silent --repair
unravis-setup.exe --silent --uninstall [--config setup.json]
\`\`\`

An upgrade or repair always keeps the choices of the first install, whatever the config file says, so its config file can be just \`{}\`. A silent upgrade or repair never closes a running Unravis: close it first.

A silent uninstall without a config file keeps all data. To delete data, the config file must say so with an explicit \`true\`:

\`\`\`json
{ "uninstall": { "deleteCases": true, "deleteRecordings": false } }
\`\`\`

A key that is left out or set to \`null\` counts as \`false\` and keeps that data, and \`"uninstall": null\` is the same as no \`uninstall\` object. Write \`true\` and \`false\` without quotes: anything else, for example \`"true"\` in quotes, stops setup with a sentence that names the key. An \`uninstall\` object in a config file for an install is refused. The exit codes and the log are the same as for an install (see [Install](install.md)).

## Command line and AI tools

\`unravis update status\` and \`unravis update check\` say whether a newer version exists, as the AI tool \`update_status\` does (only for an AI tool you run yourself on this PC). None of them downloads or installs anything. Upgrade and uninstall are done with the installer or the app.
`;function K(e){return e.trim().toLowerCase().replace(/[^\p{L}\p{N} -]/gu,``).replace(/ /g,`-`)}var ke=e=>e===void 0||/\s/.test(e),Ae=e=>e!==void 0&&/[\p{L}\p{N}]/u.test(e);function q(e,t){if(!t)return;let n=e[e.length-1];n&&n.t===`text`?n.text+=t:e.push({t:`text`,text:t})}function J(e,t){let n=0;for(;e[t+n]==="`";)n++;return n}function Y(e,t){let n=J(e,t),r=t+n;for(;r<e.length;){if(e[r]!=="`"){r++;continue}let t=J(e,r);if(t===n)return r+t;r+=t}return-1}function je(e,t){let n=0;for(let r=t;r<e.length;r++){let t=e[r];if(t==="`"){let t=Y(e,r);t>0&&(r=t-1)}else if(t===`[`)n++;else if(t===`]`&&(n--,n===0))return r}return-1}function Me(e,t){if(e[t]!==`(`)return null;let n=0;for(let r=t;r<e.length;r++){let i=e[r];if(i===`(`)n++;else if(i===`)`&&(n--,n===0))return{dest:e.slice(t+1,r).trim().split(/\s+/)[0]??``,end:r+1}}return null}function Ne(e,t,n){for(let r=t;r<e.length;r++){let i=e[r];if(i==="`"){let t=Y(e,r);t>0&&(r=t-1)}else if(n===`**`){if(e.startsWith(`**`,r)&&r>t&&!ke(e[r-1]))return r}else if(n===`*`&&i===`*`&&e[r+1]===`*`)r++;else if(i===n&&!(r===t||ke(e[r-1]))&&!Ae(e[r+1]))return r}return-1}function X(e){let t=[],n=0;for(;n<e.length;){let r=e[n];if(r==="`"){let r=J(e,n),i=Y(e,n);i<0?(q(t,e.slice(n,n+r)),n+=r):(t.push({t:`code`,text:e.slice(n+r,i-r)}),n=i)}else if(r===`!`&&e[n+1]===`[`){let r=je(e,n+1),i=r>0?Me(e,r+1):null;r>0&&i?(t.push({t:`image`,alt:e.slice(n+2,r),src:i.dest}),n=i.end):(q(t,`!`),n++)}else if(r===`[`){let r=je(e,n),i=r>0?Me(e,r+1):null;r>0&&i?(t.push({t:`link`,href:i.dest,children:X(e.slice(n+1,r))}),n=i.end):(q(t,`[`),n++)}else if(r===`*`&&e[n+1]===`*`){let r=ke(e[n+2])?-1:Ne(e,n+2,`**`);r>0?(t.push({t:`strong`,children:X(e.slice(n+2,r))}),n=r+2):(q(t,`**`),n+=2)}else{if((r===`*`||r===`_`)&&!Ae(e[n-1])&&!ke(e[n+1])&&e[n+1]!==r){let i=Ne(e,n+1,r);if(i>0){t.push({t:`em`,children:X(e.slice(n+1,i))}),n=i+1;continue}}q(t,r),n++}}return t}function Pe(e){return e.map(e=>{switch(e.t){case`text`:case`code`:return e.text;case`image`:return e.alt;default:return Pe(e.children)}}).join(``)}var Z=/^\s{0,3}(`{3,})\s*([^`\s]*)[^`]*$/,Fe=/^\s{0,3}(#{1,4})\s+(.*?)\s*$/,Q=/^\s{0,3}>/,Ie=/^(\s*)([-*]|\d+\.)(?:\s+(.*))?$/,Le=/^:?-+:?$/,$=e=>e.length-e.trimStart().length,Re=e=>/\d/.test(e);function ze(e){let t=e.trim();t.startsWith(`|`)&&(t=t.slice(1)),t.endsWith(`|`)&&!t.endsWith(`\\|`)&&(t=t.slice(0,-1));let n=[],r=``;for(let e=0;e<t.length;e++)t[e]===`\\`&&t[e+1]===`|`?(r+=`|`,e++):t[e]===`|`?(n.push(r),r=``):r+=t[e];return n.push(r),n.map(e=>e.trim())}function Be(e,t){let n=e[t],r=e[t+1];if(n===void 0||r===void 0||!n.includes(`|`)||!r.includes(`-`))return!1;let i=ze(r);return i.every(e=>Le.test(e))?i.length===ze(n).length:!1}var Ve=e=>Ie.test(e);function He(e,t){let n=e[t];return Z.test(n)||Fe.test(n)||Q.test(n)||Ve(n)||Be(e,t)}function Ue(e,t,n){let r=Ie.exec(e[t]),i=r[1].length,a=Re(r[2]),o=[],s=t;for(;s<e.length;){let t=Ie.exec(e[s]);if(!t)break;let r=$(e[s]);if(r<i||r>=i+2||Re(t[2])!==a)break;let c=r+t[2].length+1,l=[],u=s+1;for(;u<e.length;){let t=e[u];if(t.trim()===``){let t=u;for(;t<e.length&&e[t].trim()===``;)t++;if(t<e.length&&$(e[t])>=i+2){for(;u<t;u++)l.push(``);continue}break}if($(t)>=i+2)l.push(t),u++;else{if(Ve(t)||l.length>0&&l[l.length-1].trim()===``||He(e,u))break;l.push(t),u++}}let d=l.map(e=>e.slice(Math.min($(e),c))),f=0;for(;f<d.length&&d[f].trim()!==``&&!He(d,f);)f++;let p=[(t[3]??``).trim(),...d.slice(0,f).map(e=>e.trim())].filter(e=>e!==``).join(` `);o.push({children:X(p),sub:We(d.slice(f),n)});let m=u;for(;m<e.length&&e[m].trim()===``;)m++;let h=m<e.length?Ie.exec(e[m]):null,g=h?$(e[m]):-1,_=h!==null&&g>=i&&g<i+2&&Re(h[2])===a;if(s=_?m:u,!_)break}return{block:{t:`list`,ordered:a,items:o},next:s}}function We(e,t){let n=[],r=0;for(;r<e.length;){let i=e[r];if(i.trim()===``){r++;continue}let a=Z.exec(i);if(a){let t=RegExp("^\\s{0,3}`{"+a[1].length+`,}\\s*$`),i=[],o=r+1;for(;o<e.length&&!t.test(e[o]);)i.push(e[o]),o++;n.push({t:`code`,lang:a[2],text:i.join(`
`)}),r=o<e.length?o+1:o;continue}let o=Fe.exec(i);if(o){let e=X(o[2]),i=K(Pe(e)),a=i;if(t.has(a)){let e=1;for(;t.has(i+`-`+e);)e++;a=i+`-`+e}t.set(a,0),n.push({t:`heading`,level:o[1].length,id:a,children:e}),r++;continue}if(Q.test(i)){let i=[],a=r;for(;a<e.length&&Q.test(e[a]);)i.push(e[a].replace(/^\s{0,3}> ?/,``)),a++;n.push({t:`quote`,blocks:We(i,t)}),r=a;continue}if(Be(e,r)){let t=ze(e[r]),i=[],a=r+2;for(;a<e.length&&e[a].trim()!==``&&e[a].includes(`|`);){let n=ze(e[a]);for(;n.length<t.length;)n.push(``);i.push(n.slice(0,t.length).map(X)),a++}n.push({t:`table`,head:t.map(X),rows:i}),r=a;continue}if(Ve(i)){let{block:i,next:a}=Ue(e,r,t);n.push(i),r=a;continue}let s=[i.trim()],c=r+1;for(;c<e.length&&e[c].trim()!==``&&!He(e,c);)s.push(e[c].trim()),c++;n.push({t:`p`,children:X(s.join(` `))}),r=c}return n}function Ge(e){try{return We(String(e??``).replace(/\r\n?/g,`
`).split(`
`),new Map)}catch{return[]}}var Ke=[`index`,`getting-started`,`install`,`cases`,`sources`,`analysis`,`blackbox`,`connect-ai`,`upgrade-and-uninstall`,`troubleshooting`,`security`,`logs`],qe={kind:`none`};function Je(e,t){if(typeof e!=`string`||e===``||/[\\\u0000- \u007f]/.test(e)||e.startsWith(`//`))return qe;if(e.startsWith(`#`))return e.length>1?{kind:`anchor`,anchor:e.slice(1)}:qe;if(/^https:\/\/[^/?#]/i.test(e))return{kind:`external`,href:e};if(/^[a-z][a-z0-9+.-]*:/i.test(e))return qe;let n=e.indexOf(`#`),r=n<0?e:e.slice(0,n),i=n<0?``:e.slice(n+1),a=/^(?:\.\/)?([^/?]+)\.md$/.exec(r);if(!a)return qe;let o=a[1];return t.includes(o)?{kind:`page`,slug:o,anchor:i}:qe}function Ye(e,t){for(let t of String(e??``).replace(/\r\n?/g,`
`).split(`
`)){let e=/^#[ \t]+(.*?)\s*$/.exec(t);if(e&&e[1]!==``)return e[1]}return t.charAt(0).toUpperCase()+t.slice(1)}var Xe=Object.assign({"../../../../docs/user/analysis.md":ye,"../../../../docs/user/blackbox.md":be,"../../../../docs/user/cases.md":xe,"../../../../docs/user/connect-ai.md":Se,"../../../../docs/user/getting-started.md":Ce,"../../../../docs/user/guided-analysis.md":V,"../../../../docs/user/index.md":we,"../../../../docs/user/install.md":Te,"../../../../docs/user/logs.md":H,"../../../../docs/user/manual-tools.md":U,"../../../../docs/user/screenshots.md":Ee,"../../../../docs/user/security.md":De,"../../../../docs/user/sources.md":Oe,"../../../../docs/user/troubleshooting.md":W,"../../../../docs/user/upgrade-and-uninstall.md":G}),Ze=new Map;for(let[e,t]of Object.entries(Xe)){let n=(e.split(`/`).pop()??``).replace(/\.md$/,``);Ze.set(n,t)}var Qe=Ke.filter(e=>Ze.has(e)).map(e=>{let t=Ze.get(e);return{slug:e,title:Ye(t,e),blocks:Ge(t)}}),$e=Qe.map(e=>e.slug);function et(e){return Qe.find(t=>t.slug===e)}var tt=b(`<code class="svelte-1xuxl1p"> </code>`),nt=b(`<strong><!></strong>`),rt=b(`<em><!></em>`),it=b(`<span class="guide-image svelte-1xuxl1p"> </span>`),at=b(`<button type="button" class="guide-link svelte-1xuxl1p"><!></button>`),ot=b(`<a target="_blank" rel="noopener noreferrer"><!></a>`),st=b(`<p class="guide-image svelte-1xuxl1p"> </p>`),ct=b(`<p class="svelte-1xuxl1p"><!></p>`),lt=b(`<li class="svelte-1xuxl1p"><!><!></li>`),ut=b(`<pre class="svelte-1xuxl1p"><code class="svelte-1xuxl1p"> </code></pre>`),dt=b(`<blockquote class="svelte-1xuxl1p"><!></blockquote>`),ft=b(`<th scope="col" class="svelte-1xuxl1p"><!></th>`),pt=b(`<td class="svelte-1xuxl1p"><!></td>`),mt=b(`<tr></tr>`),ht=b(`<div class="guide-table svelte-1xuxl1p"><table class="svelte-1xuxl1p"><thead><tr></tr></thead><tbody></tbody></table></div>`),gt=b(`<li class="svelte-1xuxl1p"><button type="button" class="guide-nav-button svelte-1xuxl1p"> </button></li>`),_t=b(`<p class="guide-missing svelte-1xuxl1p"> </p>`),vt=b(`<div class="help-guide svelte-1xuxl1p"><nav><ul class="guide-nav svelte-1xuxl1p"></ul></nav> <div class="guide-body svelte-1xuxl1p" data-testid="guide-body"><!></div></div>`);function yt(e,t){ie(t,!0);let n=(e,r=R)=>{var i=o(),c=N(i);m(c,17,r,a,(e,r)=>{var i=o(),a=N(i),c=e=>{var t=u();I(()=>B(t,C(r).text)),x(e,t)},d=e=>{var t=tt(),n=F(t,!0);I(()=>B(n,C(r).text)),x(e,t)},f=e=>{var t=nt(),i=T(t);n(i,()=>C(r).children),z(t),x(e,t)},p=e=>{var t=rt(),i=T(t);n(i,()=>C(r).children),z(t),x(e,t)},m=e=>{var t=it(),n=F(t);I(()=>B(n,`${l.guideImage??``}${C(r).alt??``}`)),x(e,t)},h=e=>{let i=j(()=>Je(C(r).href,$e));var a=o(),c=N(a),l=e=>{var t=at(),a=T(t);n(a,()=>C(r).children),z(t),s(`click`,t,()=>S(C(i).slug,C(i).anchor)),x(e,t)},u=e=>{var a=at(),o=T(a);n(o,()=>C(r).children),z(a),s(`click`,a,()=>void b(t.slug,C(i).anchor)),x(e,a)},d=e=>{var t=ot(),a=T(t);n(a,()=>C(r).children),z(t),I(()=>y(t,`href`,C(i).href)),x(e,t)},f=e=>{n(e,()=>C(r).children)};v(c,e=>{C(i).kind===`page`?e(l):C(i).kind===`anchor`?e(u,1):C(i).kind===`external`?e(d,2):e(f,-1)}),x(e,a)};v(a,e=>{C(r).t===`text`?e(c):C(r).t===`code`?e(d,1):C(r).t===`strong`?e(f,2):C(r).t===`em`?e(p,3):C(r).t===`image`?e(m,4):C(r).t===`link`&&e(h,5)}),x(e,i)}),x(e,i)},r=(e,i=R)=>{var s=o(),u=N(s);m(u,17,i,a,(e,i)=>{var s=o(),u=N(s),d=e=>{var r=o(),a=N(r);f(a,()=>`h`+Math.min(6,C(i).level+2),!1,(e,r)=>{E(e,()=>({class:`guide-heading`,id:`help-`+t.slug+`-`+C(i).id,tabindex:`-1`}),void 0,void 0,void 0,`svelte-1xuxl1p`),n(r,()=>C(i).children)}),x(e,r)},h=e=>{var t=o(),r=N(t),a=e=>{var t=st(),n=F(t);I(()=>B(n,`${l.guideImage??``}${C(i).children[0].alt??``}`)),x(e,t)},s=e=>{var t=ct(),r=T(t);n(r,()=>C(i).children),z(t),x(e,t)};v(r,e=>{C(i).children.length===1&&C(i).children[0].t===`image`?e(a):e(s,-1)}),x(e,t)},_=e=>{var t=o(),s=N(t);f(s,()=>C(i).ordered?`ol`:`ul`,!1,(e,t)=>{le(e,0,`svelte-1xuxl1p`);var s=o(),c=N(s);m(c,17,()=>C(i).items,a,(e,t)=>{var i=lt(),a=T(i);n(a,()=>C(t).children);var o=D(a),s=e=>{r(e,()=>C(t).sub)};v(o,e=>{C(t).sub.length&&e(s)}),z(i),x(e,i)}),x(t,s)}),x(e,t)},y=e=>{var t=ut(),n=T(t),r=F(n,!0);z(t),I(()=>B(r,C(i).text)),x(e,t)},b=e=>{var t=dt(),n=T(t);r(n,()=>C(i).blocks),z(t),x(e,t)},S=e=>{var t=ht(),r=T(t),o=T(r),s=T(o);m(s,21,()=>C(i).head,a,(e,t)=>{var r=ft(),i=T(r);n(i,()=>C(t)),z(r),x(e,r)}),z(s),z(o);var l=D(o);m(l,21,()=>C(i).rows,a,(e,t)=>{var r=mt();m(r,21,()=>C(t),a,(e,t)=>{var r=pt(),i=T(r);n(i,()=>C(t)),z(r),x(e,r)}),z(r),x(e,r)}),z(l),z(r),z(t),ce(t,(e,t)=>g?.(e,t),()=>C(p).get(C(i))??C(c)?.title??``),x(e,t)};v(u,e=>{C(i).t===`heading`?e(d):C(i).t===`p`?e(h,1):C(i).t===`list`?e(_,2):C(i).t===`code`?e(y,3):C(i).t===`quote`?e(b,4):C(i).t===`table`&&e(S,5)}),x(e,s)}),x(e,s)},i=O(void 0),c=j(()=>et(t.slug));function d(e){return e.map(e=>e.t===`text`||e.t===`code`?e.text:e.t===`image`?e.alt:d(e.children)).join(``)}let p=j(()=>{let e=new Map,t=C(c)?.title??``,n=r=>{for(let i of r)if(i.t===`heading`)t=d(i.children).trim()||t;else if(i.t===`table`)e.set(i,`Table: `+t);else if(i.t===`list`)for(let e of i.items)n(e.sub);else i.t===`quote`&&n(i.blocks)};return n(C(c)?.blocks??[]),e});function g(e,t){let n=t,r=()=>{e.scrollWidth>e.clientWidth?(e.setAttribute(`role`,`region`),e.setAttribute(`aria-label`,n),e.setAttribute(`tabindex`,`0`)):(e.removeAttribute(`role`),e.removeAttribute(`aria-label`),e.removeAttribute(`tabindex`))};r();let i=typeof ResizeObserver>`u`?null:new ResizeObserver(r);return i?.observe(e),e.firstElementChild&&i?.observe(e.firstElementChild),{update(e){n=e,r()},destroy(){i?.disconnect()}}}function _(e){for(let t=e.parentElement;t;t=t.parentElement){let e=getComputedStyle(t).overflowY;if((e===`auto`||e===`scroll`)&&t.scrollHeight>t.clientHeight)return t}return null}async function b(e,t){if(await h(),!C(i))return;let n=t?document.getElementById(`help-`+e+`-`+t):null;if(n&&C(i).contains(n)){n.scrollIntoView({block:`start`}),n.focus({preventScroll:!0});return}let r=_(C(i));r&&(r.scrollTop=0),C(i).querySelector(`.guide-heading`)?.focus({preventScroll:!0})}ue(()=>{b(t.slug,t.anchor)});function S(e,n){e===t.slug?b(t.slug,n):t.onNavigate(e,n)}var ee=vt(),te=T(ee),w=T(te);m(w,21,()=>Qe,e=>e.slug,(e,n)=>{var r=gt(),i=T(r),a=F(i,!0);z(r),I(()=>{y(i,`data-testid`,`guide-nav-`+C(n).slug),y(i,`aria-current`,C(n).slug===t.slug?`page`:void 0),B(a,C(n).title)}),s(`click`,i,()=>S(C(n).slug,``)),x(e,r)}),z(w),z(te);var k=D(te,2),A=T(k),ne=e=>{r(e,()=>C(c).blocks)},re=e=>{var t=_t(),n=F(t,!0);I(()=>B(n,l.guideMissing)),x(e,t)};v(A,e=>{C(c)?e(ne):e(re,-1)}),z(k),z(ee),se(ee,e=>L(i,e),()=>C(i)),I(()=>y(te,`aria-label`,l.guideContents)),x(e,ee),oe()}P([`click`]);var bt=b(`<div class="guide-top svelte-13zp13k"><button type="button" class="update-button svelte-13zp13k" data-testid="guide-back"> </button></div> <!>`,1),xt=b(`<li> </li>`),St=b(`<dd class="glossary-alias svelte-13zp13k"><span class="svelte-13zp13k">Also called</span> </dd>`),Ct=b(`<div tabindex="-1"><dt class="svelte-13zp13k"> </dt> <dd class="glossary-hint svelte-13zp13k"> </dd> <dd class="svelte-13zp13k"> </dd> <dd class="glossary-not svelte-13zp13k"><span class="svelte-13zp13k">What it does not mean</span> </dd> <!></div>`),wt=b(`<p class="build-line svelte-13zp13k" data-testid="build-line"> </p>`),Tt=b(`<span class="log-copied svelte-13zp13k" role="status">Copied</span>`),Et=b(`<p class="log-path svelte-13zp13k" data-testid="log-folder-path"> </p> <button type="button" class="update-button svelte-13zp13k" data-testid="copy-log-folder">Copy folder path</button><!>`,1),Dt=b(`<option> </option>`),Ot=b(`<p class="update-note svelte-13zp13k" role="alert" data-testid="update-settings-note"> </p>`),kt=b(`<p class="updates-checked svelte-13zp13k" data-testid="update-checked"> </p>`),At=b(`<label class="updates-auto svelte-13zp13k"><input type="checkbox" data-testid="update-auto" class="svelte-13zp13k"/> Check automatically</label> <label class="updates-auto svelte-13zp13k"><input type="checkbox" data-testid="update-apply-auto" class="svelte-13zp13k"/> Install by itself when I am not using it (only when Windows needs no approval for it)</label> <label class="updates-every svelte-13zp13k" for="update-every">How often</label> <select id="update-every" data-testid="update-every" class="svelte-13zp13k"></select> <!> <!>`,1),jt=b(`<p class="update-note svelte-13zp13k" data-testid="update-check-result" data-state="failed"> </p>`),Mt=b(` <a data-testid="update-check-link" target="_blank" rel="noopener noreferrer">Open the release page</a>`,1),Nt=b(`<p class="update-note svelte-13zp13k" data-testid="update-check-result"> <!></p>`),Pt=b(`<section class="help-start svelte-13zp13k" aria-labelledby="help-start-title"><h3 id="help-start-title" class="svelte-13zp13k"> </h3> <p class="svelte-13zp13k"> </p> <ol class="svelte-13zp13k"></ol> <button type="button" class="update-button guide-open svelte-13zp13k" data-testid="guide-open"> </button> <p class="help-jumps svelte-13zp13k" data-testid="help-jumps">Also in this panel: <button type="button" class="link-button svelte-13zp13k" data-testid="jump-updates">Updates</button> and <button type="button" class="link-button svelte-13zp13k" data-testid="jump-logs">Support logs</button>.</p></section> <h3 class="glossary-heading svelte-13zp13k"> </h3> <div class="glossary-search svelte-13zp13k"><label for="glossary-filter" class="svelte-13zp13k">Search terms</label> <input id="glossary-filter" type="search" autocomplete="off" spellcheck="false" aria-describedby="glossary-count" class="svelte-13zp13k"/> <span id="glossary-count" class="glossary-count svelte-13zp13k" role="status" aria-live="polite"> </span></div> <dl class="glossary-list svelte-13zp13k"></dl> <!> <section class="support-logs svelte-13zp13k" aria-labelledby="support-logs-title"><h3 id="support-logs-title" tabindex="-1" class="svelte-13zp13k">Support logs</h3> <p class="svelte-13zp13k">Unravis keeps a log of what it did and what went wrong, so a problem can be traced afterwards.</p> <!> <p class="svelte-13zp13k">Send the newest unravis.log to your contact; it contains no passwords or case data.</p></section> <section class="updates svelte-13zp13k" aria-labelledby="updates-title"><h3 id="updates-title" tabindex="-1" class="svelte-13zp13k">Updates</h3> <p class="svelte-13zp13k">Unravis looks for a new version on its own and tells you here. With the second box ticked it also installs it by itself, but only when you are not using it, and then starts again. Otherwise you press Apply.</p> <!> <div class="update-check svelte-13zp13k"><button type="button" class="update-button svelte-13zp13k" data-testid="update-check-button"> </button> <div role="status" aria-live="polite"><!></div></div></section>`,1);function Ft(a,u){ie(u,!0);let f=re(u,`focusTerm`,3,null),b=O(``),E=O(void 0),ce=O(void 0),P=O(null),R=O(void 0);function ye(e){let t=C(E)?.querySelector(`#`+e);t?.scrollIntoView({block:`start`}),t?.focus({preventScroll:!0})}async function be(){L(P,null),await h(),C(R)?.focus()}let xe=j(()=>_(C(b))),Se=j(()=>de(C(xe).length,C(b))),Ce=O(``);k(()=>{_e.version().then(e=>{L(Ce,ve(e),!0)}).catch(()=>{L(Ce,``)})});let V=O(null),we=O(!1);k(()=>{_e.logsInfo().then(e=>{e&&e.dir&&L(V,{dir:e.dir},!0)}).catch(()=>{L(V,null)})});async function Te(){if(C(V))try{await navigator.clipboard.writeText(C(V).dir),L(we,!0)}catch{L(we,!1)}}let H=O(!1),U=O(null),Ee=O(``),De=O(0),Oe=()=>({status:`unreachable`,current:``,latest:``,url:``}),W=j(()=>he.reply),G=j(()=>C(W)?.auto??!0),K=j(()=>C(W)?.intervalMinutes??30),ke=j(()=>c.some(e=>e.minutes===C(K))?c:[...c,{minutes:C(K),label:S(C(K))}]),Ae=j(()=>C(W)?.applyAuto??!0),q=j(()=>!!C(W)&&C(W).status!==`dev`),J=O(``);async function Y(e,t,n,r){L(J,``);try{let n=await _e.updateSettings(e,t,r);n&&typeof n.status==`string`&&ae(n)}catch{L(J,`Could not save this choice. It was not changed.`),n(),await M()}}k(()=>{M()});async function je(){if(!C(H)){L(H,!0),L(U,null),L(Ee,``);try{let e=await _e.updateCheck(fe());L(U,e&&typeof e.status==`string`?e:Oe(),!0),(C(U).status!==`unreachable`||C(U).current)&&ae({...C(U),auto:C(U).auto??C(G),intervalMinutes:C(U).intervalMinutes??C(K)})}catch(e){L(Ee,g(e),!0)}finally{L(H,!1)}L(De,C(De)+1),await h(),document.querySelector(`[data-testid=update-check-result]`)?.scrollIntoView({block:`nearest`})}}k(()=>{f()&&w(f())||C(ce)?.focus()}),ue(()=>{let e=f();e&&w(e)&&(L(b,``),h().then(()=>{let t=C(E)?.querySelector(`#glossary-`+CSS.escape(e));t&&(t.scrollIntoView({block:`start`}),t.focus({preventScroll:!0}))}))}),p(a,{class:`glossary-drawer`,get title(){return A.title},titleId:`glossary-title`,closeLabel:`Close help and glossary`,focusable:`button:not(:disabled), input:not(:disabled), [href], [tabindex]:not([tabindex="-1"])`,get onClose(){return u.onClose},get element(){return C(E)},set element(e){L(E,e,!0)},children:(a,c)=>{var u=o(),p=N(u),h=e=>{var t=bt(),n=N(t),r=T(n),i=F(r,!0);z(n),yt(D(n,2),{get slug(){return C(P).slug},get anchor(){return C(P).anchor},onNavigate:(e,t)=>{L(P,{slug:e,anchor:t},!0)},onBack:be}),I(()=>B(i,l.guideBack)),s(`click`,r,be),x(e,t)},g=a=>{var c=Pt(),u=N(c),p=T(u),h=F(p,!0),g=D(p,2),_=F(g,!0),S=D(g,2);m(S,20,()=>t,e=>e,(e,t)=>{var n=xt(),r=F(n,!0);I(()=>B(r,t)),x(e,n)}),z(S);var w=D(S,2),E=F(w,!0);se(w,e=>L(R,e),()=>C(R));var O=D(w,2),k=D(T(O)),re=D(k,2);pe(),z(O),z(u);var ie=D(u,2),ae=F(ie,!0),oe=D(ie,2),M=D(T(oe),2);me(M),se(M,e=>L(ce,e),()=>C(ce));var ue=D(M,2),de=F(ue,!0);z(oe);var fe=D(oe,2);m(fe,21,()=>C(xe),e=>e.id,(e,t)=>{var n=Ct();let r;var i=T(n),a=F(i,!0),o=D(i,2),s=F(o,!0),c=D(o,2),l=F(c,!0),u=D(c,2),d=D(T(u),1,!0);z(u);var p=D(u,2),m=e=>{var n=St(),r=D(T(n),1,!0);z(n),I(e=>B(r,e),[()=>C(t).aliases.join(`, `)]),x(e,n)};v(p,e=>{C(t).aliases?.length&&e(m)}),z(n),I(()=>{r=le(n,1,`glossary-entry svelte-13zp13k`,null,r,{"glossary-focused":C(t).id===f()}),y(n,`id`,`glossary-`+C(t).id),B(a,C(t).term),B(s,C(t).hint),B(l,C(t).definition),B(d,C(t).notMeaning)}),x(e,n)}),z(fe);var he=D(fe,2),_e=e=>{var t=wt(),n=F(t,!0);I(()=>B(n,C(Ce))),x(e,t)};v(he,e=>{C(Ce)&&e(_e)});var ve=D(he,2),be=D(T(ve),4),Oe=e=>{var t=Et(),n=N(t),r=F(n,!0),i=D(n,2),a=D(i),o=e=>{var t=Tt();x(e,t)};v(a,e=>{C(we)&&e(o)}),I(()=>B(r,C(V).dir)),s(`click`,i,Te),x(e,t)};v(be,e=>{C(V)&&e(Oe)}),pe(2),z(ve);var Me=D(ve,2),Ne=D(T(Me),4),X=e=>{var t=At(),a=N(t),o=T(a);me(o),pe(),z(a);var c=D(a,2),l=T(c);me(l),pe(),z(c);var u=D(c,4);m(u,21,()=>C(ke),e=>e.minutes,(e,t)=>{var n=Dt(),r=F(n,!0),i={};I(()=>{B(r,C(t).label),i!==(i=C(t).minutes)&&(n.value=(n.__value=i)??``)}),x(e,n)}),z(u);var d;i(u);var f=D(u,2),p=e=>{var t=Ot(),n=F(t,!0);I(()=>B(n,C(J))),x(e,t)};v(f,e=>{C(J)&&e(p)});var h=D(f,2),g=e=>{var t=kt(),n=F(t,!0);I(e=>B(n,e),[()=>ee(C(W).checkedAt)]),x(e,t)};v(h,e=>{C(W)&&C(W).checkedAt&&e(g)}),I(()=>{n(o,C(G)),n(l,C(Ae)),l.disabled=!C(G),u.disabled=!C(G),d!==(d=C(K))&&(u.value=(u.__value=d)??``,r(u,d))}),s(`change`,o,e=>{let t=e.currentTarget;Y(t.checked,C(K),()=>{t.checked=C(G)})}),s(`change`,l,e=>{let t=e.currentTarget;Y(C(G),C(K),()=>{t.checked=C(Ae)},t.checked)}),s(`change`,u,e=>{let t=e.currentTarget;Y(C(G),Number(t.value),()=>{t.value=String(C(K))})}),x(e,t)};v(Ne,e=>{C(q)&&e(X)});var Pe=D(Ne,2),Z=T(Pe),Fe=F(Z,!0),Q=D(Z,2),Ie=T(Q),Le=e=>{var t=o(),n=N(t);d(n,()=>C(De),e=>{var t=jt(),n=F(t,!0);I(()=>B(n,C(Ee))),x(e,t)}),x(e,t)},$=t=>{var n=o(),r=N(n);d(r,()=>C(De),t=>{var n=Nt(),r=T(n,!0),i=D(r),a=e=>{var t=Mt(),n=N(t,!0);n.nodeValue=` `;var r=D(n);I(()=>y(r,`href`,C(U).url)),x(e,t)},o=j(()=>C(U).status===`available`&&C(U).url&&te(C(U).url));v(i,e=>{C(o)&&e(a)}),z(n),I((e,t)=>{y(n,`data-state`,e),B(r,t)},[()=>ne(C(U)),()=>e(C(U))]),x(t,n)}),x(t,n)};v(Ie,e=>{C(Ee)?e(Le):C(U)&&e($,1)}),z(Q),z(Pe),z(Me),I(()=>{B(h,A.startHeading),B(_,A.startIntro),B(E,l.guideButton),B(ae,A.termsHeading),B(de,C(Se)),y(Z,`aria-disabled`,C(H)),B(Fe,C(H)?`Checking...`:`Check for updates`),y(Q,`aria-busy`,C(H))}),s(`click`,w,()=>{L(P,{slug:`index`,anchor:``},!0)}),s(`click`,k,()=>ye(`updates-title`)),s(`click`,re,()=>ye(`support-logs-title`)),ge(M,()=>C(b),e=>L(b,e)),s(`click`,Z,je),x(a,c)};v(p,e=>{C(P)?e(h):e(g,-1)}),x(a,u)},$$slots:{default:!0}}),oe()}P([`click`,`change`]);export{Ft as default};