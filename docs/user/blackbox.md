# Unravis Blackbox

The Blackbox is a small program that sits on a server and keeps a flight recorder of it. When an incident happens, Unravis reads the recording and shows what the server was doing at that minute. The recorder only reads the server. It writes only its own folders (the recordings, snapshots and, with the SQL service, its own SQL folder) and, at install, its own Windows service and program folder.

## Place

Open **Blackbox** in the header, on any screen. The list shows every Blackbox Unravis knows, each with a sticker for its state, how it is reached, the last sample and how often it samples. The Blackbox is not part of a case: it records all the time, before any incident.

![The Blackbox list, dark](screenshots/P9/p9-blackbox-list-dark.png)
![The Blackbox list, light](screenshots/P9/p9-blackbox-list-light.png)

**Place a Blackbox** starts a four-part wizard. Nothing is saved until the last part.

1. **Name.** Letters, numbers and dashes, up to 63 characters. Keep it the same as the server name so cases find it.

![Place a Blackbox, part 1 of 4, dark](screenshots/P9/p9-wizard-1-dark.png)
![Place a Blackbox, part 1 of 4, light](screenshots/P9/p9-wizard-1-light.png)

2. **Where.** On this PC, Unravis installs the recorder as a Windows service (Windows asks for administrator approval). On another server, Unravis builds a zip, the pack, that you copy there. The pack holds the recorder program, `blackbox.json` and a README. It holds no passwords and no data. If a Blackbox is already installed on this PC, the first choice is off.

![Place a Blackbox, part 2 of 4, dark](screenshots/P9/p9-wizard-2-dark.png)
![Place a Blackbox, part 2 of 4, light](screenshots/P9/p9-wizard-2-light.png)

3. **Settings.** The sampling interval (5, 15, 30 or 60 seconds), what to record, how long to keep it, the size limit, the free disk to keep, the folder, the port and the address it listens on. The defaults match the table in What it records. The listen address stays `127.0.0.1` unless you change it (decision A53).

![Place a Blackbox, part 3 of 4, dark](screenshots/P9/p9-wizard-3-dark.png)
![Place a Blackbox, part 3 of 4, light](screenshots/P9/p9-wizard-3-light.png)

4. **Review.** One screen with every choice. **Install and start here** or **Download the pack** is the only button that changes anything.

![Place a Blackbox, part 4 of 4, dark](screenshots/P9/p9-wizard-4-dark.png)
![Place a Blackbox, part 4 of 4, light](screenshots/P9/p9-wizard-4-light.png)

**On this PC.** Install runs the recorder's own `install` through a small helper that Windows asks you to approve. Unravis makes the read key itself and seals it on this PC with Windows data protection the moment it exists. It is shown again only when you press **Show** or **Copy** on that Blackbox's status screen, and only for the Blackbox on this PC: the row stays masked until then, is hidden again after 30 seconds, and the key is never written to a log, a case file or a stored answer. A key you typed for another server is never shown back. If the install fails, it is undone and nothing is left half done. The page then offers **Start**, **Stop**, **Apply settings** (restarts the service with new settings), **Snapshot now** (copies the recordings into one folder) and **Remove**. Remove keeps the recordings unless you tick **Delete the recordings too**, which needs the exact Blackbox name typed.

**While the recorder restarts.** When you change a setting, update the recorder, start or stop it, change the level of detail or save a login, Unravis restarts the recorder for you, and Windows may ask for your OK first. During that time the status says **Applying your change** and "The recorder is restarting. This usually takes under a minute." (or "Waiting for your OK in the Windows permission window."). It is not shown as an error, and the sources keep their last known readings. Only if the recorder has not answered 90 seconds after the restart does the real **Recorder Unreachable** card appear, with what to check: that the Blackbox service is running (Services, Unravis Blackbox), then press **Check** again. When the recorder answers again the status goes back to normal and says "Restarted. Recording again." once. The same state is in `unravis blackbox status`, in the AI tool and in Code Mode (a `restarting` field with the start time and the reason); `unravis-blackbox status` shows it when the Unravis app is running on this PC and is the one restarting the recorder. A Blackbox on another server is never shown as restarting.

**On another server.** The pack is a zip named `unravis-blackbox-<name>.zip`. Copy it to the server, unzip it, and run `unravis-blackbox.exe install` as an administrator (see Install). The name comes from the pack's `blackbox.json`, so you do not need to type it. The install prints the read key once on that server; copy it then, and use it in Add. For a Blackbox on another server Unravis offers script steps only. It never stops, starts or removes anything there.

## Add

**Add one by folder, share or address** adds a Blackbox that already exists. Type one of:

- a folder on this PC, for example `D:\UnravisBlackbox`;
- a network share, for example `\\web-b\UnravisBlackbox`;
- an address and port, for example `web-b:7788`.

Unravis does not scan the network. It only goes where you point it. Only an address needs a read key. A folder or a share needs none, so the field is not shown. The key is sent once to be tried, then sealed with Windows data protection and kept on this PC. It is never put in a case file or an export, and it is not shown again. A wrong or old key can be replaced with **Type a new read key**.

Add checks the place first and reports one of the states below. Adding the same Blackbox twice, by the same place or by the same server name and recorder name, is refused with a note that it is already in the list. Redirects are never followed. If a share drops while it is being read, the Blackbox shows **Unreachable**. **Check again** reads it afresh.

**Scan this PC** looks for a Blackbox installed on this PC. If it finds one that is not in the list, it offers **Add it to the list**.

## States

Every Blackbox is in one of nine live states, plus **Pulled copy** (below the table). The sticker carries the word, and the readiness word is what a case step says: **Ready**, **Partly ready** or **Cannot test yet**. A sticker is never colour alone.

| State | Readiness | What it means and what to do |
| --- | --- | --- |
| Running | Ready | Nothing to do. It is recording. |
| Running late | Partly ready | No sample for more than three intervals. On the server, open Services, find UnravisBlackbox and restart it. |
| Stopped | Partly ready | Start it again. On this PC press Start. On another server use Services. For another server the app says: Start it from Services on that server. Unravis does not start another server. |
| Disk low | Partly ready | Free space on that drive, or lower the size limit. Recording resumes by itself. For a Blackbox read by address, the sticker shows Disk low when the drive has less than 10% free, whatever `minFreePercent` is set to; for a folder or share it comes from the recorder's own pause event. If it is still recording, the app says: Free space on that drive, or lower the size limit, before it pauses. |
| Clock differs | Partly ready | Fix the clock on that server. Until then, events less than a second apart are not put in order. |
| Not found | Cannot test yet | Check the folder, share or address, then check again. |
| Unreachable | Cannot test yet | Check that the server is on and that Unravis can reach and read it, then check again. For an address the app says: Check that the server is on. Check that Listens on is the server address, not 127.0.0.1. Check that the port is open to this PC. Then check again. |
| Incomplete | Partly ready | Some recording files could not be read to the end. Press Check again. If it stays, copy the files again. The recording has gaps. A gap of up to 2 minutes only warns. A longer gap makes the minutes inside it "Cannot test yet". |
| Not placed | Cannot test yet | Place a Blackbox before you need it. Until then host steps say "Cannot test yet". |

**Pulled copy** (Partly ready) is a snapshot taken from a server and saved here. It is not a recorder that is running now, so it shows its last sample time and nothing is expected to update. Stopped is Partly ready because the recordings are kept and can still be read. Clock differs means the server clock and this PC differ by more than a second. Not found means the folder, share or address does not exist. Unreachable means nothing answered, the key was refused, or the share dropped. Not placed is a this-PC entry whose service is gone; place a Blackbox again, or forget the place.

![State Running, web-a, dark](screenshots/P9/p9-state-running-dark.png)
![State Running, web-a, light](screenshots/P9/p9-state-running-light.png)

The Blackbox on this PC also shows its read key, masked. **Show** reveals it for 30 seconds and **Hide** puts it away at once. **Copy** puts it on the clipboard without showing it. (Not with the key keeper: there Show and Copy are refused; see [Security](security.md).) This is for giving the key to another PC's Unravis. The demo key in the picture is made up.

![The read key of web-a shown, dark](screenshots/P9/p9-read-key-dark.png)
![The read key of web-a shown, light](screenshots/P9/p9-read-key-light.png)

![State Running late, web-b, dark](screenshots/P9/p9-state-running-late-dark.png)
![State Running late, web-b, light](screenshots/P9/p9-state-running-late-light.png)

![State Stopped, web-old, dark](screenshots/P9/p9-state-stopped-dark.png)
![State Stopped, web-old, light](screenshots/P9/p9-state-stopped-light.png)

![State Disk low, web-c, dark](screenshots/P9/p9-state-disk-low-dark.png)
![State Disk low, web-c, light](screenshots/P9/p9-state-disk-low-light.png)

![State Clock differs, web-d, dark](screenshots/P9/p9-state-clock-differs-dark.png)
![State Clock differs, web-d, light](screenshots/P9/p9-state-clock-differs-light.png)

![State Not found, old-box, dark](screenshots/P9/p9-state-not-found-dark.png)
![State Not found, old-box, light](screenshots/P9/p9-state-not-found-light.png)

![State Unreachable, web-e, dark](screenshots/P9/p9-state-unreachable-dark.png)
![State Unreachable, web-e, light](screenshots/P9/p9-state-unreachable-light.png)

![State Incomplete, web-f, dark](screenshots/P9/p9-state-incomplete-dark.png)
![State Incomplete, web-f, light](screenshots/P9/p9-state-incomplete-light.png)

![State Not placed, web-g, dark](screenshots/P9/p9-state-not-placed-dark.png)
![State Not placed, web-g, light](screenshots/P9/p9-state-not-placed-light.png)

**Clock differs** is only checked for an address, where the server reports its own clock. **Disk low** for a folder or share comes from the recorder's own pause and resume events in the manifest. A recording in a newer format than Unravis knows, a refused key and a throttled address all show as **Unreachable**, with the reason in the detail line.

## SQL Server: deeper checks in the charts

If the Blackbox's SQL service is on (an administrator runs `unravis-blackbox install-sql`, runs the printed grant in SSMS, then runs `enable-sql`), **Open charts** also lists a group called **SQL Server: deeper checks**. It draws what the service read from the local SQL Server: requests running at once and how many were blocked, the time requests spent in each wait type, tasks waiting for a processor, queries waiting for memory, tempdb use, the time a read or write to a database file took, and the state of availability-group databases. Running backups, restores and database consistency checks (DBCC) are counted in the requests figure. These are numbers only: no query text, login, program or database name is recorded or shown, unless an administrator turns on the deep profile with query text. A database is shown by its number.

What the SQL service collects is set by `sql.profile` in `blackbox.json`: `standard` (the default, the original checks), `everything` (more checks) or `deep`. `sql.extras` adds single checks by name. `sql.queryText` is off by default and counts only with the `deep` profile; then the service also keeps the text of the heaviest statements, with literals and credentials removed.

`sql.queryStore` is off by default and works with every profile. An administrator turns it on with `unravis-blackbox config set sql.queryStore on`. The service then reads, one database at a time, the 20 plans with the longest runs of the last hour from each user database that has Query Store on: run and processor times, how often each ran, whether the plan is forced and how many plans the query had. A database, plan and query are numbers; no text and no database name is kept. The recorder's login needs a user in each database it should read (`unravis-blackbox grant` prints the lines), and nothing more: a database where it has more rights is left out and says so. Databases with auto-close on are never opened. Read it with `unravis blackbox series --group sqlDmv.queryStore`.

To see where SQL recording stands, an administrator runs `unravis-blackbox sql-status`. It says in plain words whether the SQL service is not installed, needs the grant, is working or is turned off, and gives the one next step. It never connects to SQL and starts nothing. After a failed connect it also says why in one word: connect, tls, login, timeout, query or other. This is the first thing to run on a server you have not seen before. `setup-sql` is the one-call path Unravis itself uses: it installs the SQL service if needed, saves the login (or uses Windows sign-in) and starts it.

For a named SQL instance, or a port that is not the default, set `probe.instance` or `probe.port` (not both; the SQL Server must be on this PC). The same settings can be changed with `config set`.

The service's folder can only be opened by administrators, so Unravis reads these files through the Blackbox's own address, with the same read key as the rest. A Blackbox added as a folder or share shows a note instead of the lines. A line is left out for a moment where the service took no reading (for example the first minute after it starts, when waits have nothing to be compared with); it is never drawn as 0.

### A SQL login instead of Windows sign-in

By default the SQL service signs in to the local SQL Server with its own Windows account. If it must use a SQL login instead, or the SQL Server is on another machine, an administrator runs `unravis-blackbox set-sql-login --login-stdin` and gives it `{"server":"...","user":"...","password":"..."}`. The safer way to deal with a certificate that cannot be checked is to pin it: run `unravis-blackbox sql-fetch-cert` (this PC only, administrator only; it reads the server's public certificate and saves it, with no login), then `unravis-blackbox config set probe.serverCertificate fetched`. Add `"trustServerCertificate":true` only if the certificate still cannot be checked. Before it sends anything (the first packet, the certificate exchange, the login or the password), the SQL service and `sql-fetch-cert` check that the program that answered on this PC's SQL port is a Windows service or runs under a service account, the same check as for Redis and MongoDB. Any other program (for example one a user started while SQL Server was stopped) is sent nothing: the SQL service reports `listener-not-trusted` and tries again later, and `sql-fetch-cert` stops with `fetch-not-trusted` and saves no certificate. A SQL Server that runs in a container or as a program someone started by hand is refused the same way. The check is made on the connection itself (the process that accepted it, found in the IPv4 and IPv6 connection tables), not on whoever listens on the port, and a connection that the table does not show is refused. A server typed as `::1` is still refused before any connection (use `.` or `localhost`); when `localhost` leads to the IPv6 loopback address, that connection is checked by the same rule. `sql-fetch-cert` still waits for a slow server, but stops with `fetch-timeout` when the server sends nothing at all for a minute. The login is saved sealed inside the service's own folder. It is not in the settings file, the logs, a pack or a case, and Unravis never shows it. `clear-sql-login` deletes it. `unravis-blackbox remove-sql --confirm-name NAME` (the Blackbox name) removes the SQL service and prints a revoke script that you run yourself in SSMS; the Blackbox never runs it. The same limits apply: the login may only read performance data, and the service does not record while it has more rights than read-only.

When SQL Server shows **No access** for a recorder that signs in with a SQL login, the script on the card, in the step-by-step guide and in the note for the administrator grants the two read rights to that SQL login (for example `[blackbox_reader]`), not to the recorder's Windows account, and creates nothing, because the login already exists. The login name is written as one bracketed SQL name with any `]` doubled, so no name can add SQL of its own. A name that cannot be written that way (empty, starting with a space, longer than SQL Server's 128-unit limit, or with a semicolon, `--`, `/*`, `*/`, a character that does not print, or a look-alike of SQL punctuation such as a fullwidth bracket) is not written at all: the card then shows the Windows-account script and the line that says to give the same rights to the SQL login. The same grant comes from `unravis blackbox fix-script sql --login NAME` and from the MCP tool `blackbox_get_fix_script` with `login`.

From a command line, `unravis blackbox status` says how the recorder signs in to SQL Server ("SQL Server sign-in: the SQL login blackbox_reader"), and the SQL card's command is `unravis blackbox fix-script sql --login blackbox_reader`, so the script it prints is the same grant. An AI client reads `sqlSignIn` and `sqlLogin` in the recorder block of `blackbox_get_status` and passes the login to `blackbox_get_fix_script`.

## IIS request logs in the charts

When the recorder reads the IIS logs of a web server, the charts show one card for each website, the busiest first, in the group **IIS request logs** (open the charts from the server's row in the Blackbox list). A card has strips for requests, failed requests (4xx and 5xx), server error codes, slow requests, response time, reading the log, and the part of the log not read yet. The line under the card name says, in plain words, whether requests failed or were slow in the window.

- **Pick lines.** In the side list, the group **IIS request logs** has one entry per website. Tick a line to add it to that site's card. **More lines** under a card adds the exact error codes, the slow requests or the reading health. **Only slow-or-failing lines** shows requests, 5xx failures, the 95th percentile time and requests over 5 seconds for the busiest site.
- **Gaps are not zeros.** A break in a line means the log was not read then (the recorder was off, or the log could not be opened); a 0 means it was read and nothing happened.
- **Sites that are not read.** IIS logs are read only for sites with logging on and a daily W3C log file. When the recorder says why some sites were left out (log not daily, logging off, one central log for all sites), the card list ends with that sentence, counted by reason, and **How to turn logging on**; when every site was left out, the sentence shows in place of the cards. A recorder that does not write the reason yet shows no sentence. A site whose log folder is a link or junction (or a mount folder) is not read either: nothing behind the link is listed or read, and its card shows **Not readable** (the reason on the card does not name the link yet). Point IIS at the real folder to read it again.
- **Switched off.** When the IIS lines stop while the recorder carries on, the charts say that reading the IIS logs was switched off. On this PC, **Open What to record** goes to the recorder's own What to record, where the row **IIS request logs (numbers only)** turns the reading on or off. Only numbers are kept: no address, page name or user name.
- **AI helpers.** The same numbers come from `unravis blackbox series --group iisLog`, the MCP tool `blackbox_get_series` and `unravis.blackbox_get_series` in Code mode. The group's own lines `iisLog.leftOutNotDaily`, `iisLog.leftOutOff` and `iisLog.leftOutCentral` count the sites left out and why.
- **Which route is slow.** Off until you switch it on with `unravis-blackbox config set web.iisroutes on` on that server. The recorder then also splits the counts by route: a method and a pattern such as `/api/payslips/{id}`. The rule is strict, so that a name can never be kept: a part of the address is shown only when it is made of words from the program's own short list of technical words; the first part only when it is a known root such as `api` (anything else there is `{app}`, because it is often a client's folder); and directly after a collection such as `employees` or `clients`, or at any place that has once held a number, a name or a code, only an action such as `search` or `export`. Everything else is `{id}`. Many of your product's own words are therefore hidden at first, and several routes are counted together as `/api/{id}/{id}`. To see them by name, write your routes under `iisRouteTemplates` in `blackbox.json` (see Settings); a request that matches one is recorded under exactly the text you wrote, so write no name, number or client into a template. **Disk:** the split makes every sample larger. A busy web server with 8 sites writes about 110 MB more a day (about 470 MB a day in all for that group at the worst case tried), so with the default limit of `maxGB` the recording reaches back fewer days than before; raise `maxGB` or expect a shorter history. Rank the routes by slow time, errors or requests with `unravis blackbox iis-routes`, the MCP tool `blackbox_get_iis_routes` or Code mode. On the server itself, with no app running, `unravis ops blackbox --iis-routes` gives the same ranking from the recording files (also through Salt: `unravis.blackbox iis_routes=True`). There is no chart for it yet.

## Waiting requests per pool in the charts

On a web server, the charts also show **Waiting requests per pool**: the busiest five app pools (a pool is a group of websites that run together, each with its own queue) on four strips: requests waiting, the oldest waiting request, requests turned away and requests arriving. The line at the top says in plain words which pool had requests waiting and when, or which pool shows requests turned away and when that was first seen in the window.

- **Usually 0.** Any waiting means a website is slower than it should be. Websites in one pool share one queue, so Unravis cannot tell which of them was slow.
- **More than five pools.** **Choose pools** picks up to six to draw; **Show all as thin lines** draws the others faintly behind them. **Show only queueing pools** draws only the pools that had waiting requests.
- **Lines at 0** fold to one row (for example "Nothing waited"); **Show chart** opens them. The oldest waiting request has no value while nothing is waiting, so when the pools drawn never had a request waiting, its strip says "No line here: nothing was waiting." instead of drawing 0.
- **Numbers** under a strip gives the last, average, lowest and highest value of each pool and the counter's Windows name.
- The second card, **Waiting inside the website engine (ASP.NET)**, holds the three machine-wide lines. Only look there if the first card shows waiting requests.
- The units of the oldest waiting request and of requests turned away are as the series answer gives them; they are not yet checked on a live server. The text says "count not confirmed yet" where it cannot tell how many requests were turned away. Requests arriving are per second.
- When the answer carries fewer lines than were recorded, the card says some are not listed.
- The same lines come from `unravis blackbox series --group http`, the MCP tool `blackbox_get_series` and `unravis.blackbox_get_series` in Code mode.

## Redis and MongoDB on the server

The recorder can collect Redis figures, slow command names, latency spikes and client counts from this PC. It can also collect MongoDB connections, operations, memory, queues and active operations. Give each a read-only user. For MongoDB on this PC, enter `localhost`, this machine's own name (for example `uk-01-mongo.brainpayroll.co.uk`) or its own IP address, with the port.

- `unravis-blackbox redis-status` and `unravis-blackbox mongo-status` say in plain words where each stands and the one next step. When a read-only user is the next step, they print the script for it (for `redis-cli` or `mongosh`) that you run yourself. For Redis the script creates a user named `unravis-bb` that can only run the read commands the recorder needs. They never connect and never read the login.
- `set-redis-password` and `set-mongo-credentials` test the login against the server and save it sealed for this PC. MongoDB requires `--mongo-address HOST:PORT` and accepts `--auth-db NAME`. Use `--test-only` to run the same MongoDB check and keep nothing. `--accept-wide` accepts a MongoDB user with more than read-only rights. `clear-redis-password` and `clear-mongo-credentials` remove the saved login.
  At the console you can use `-a` for the Mongo address, `-t` for the TLS mode, `-c` for the CA file and `-n` for the Redis certificate name, and with no credential source the commands prompt for the Mongo user and password or the Redis password, with the password hidden as you type.
- **MongoDB on another server.** Test only and Start recording each require acceptance of the warning. For `set-mongo-credentials`, pass `--accept-remote`. The CLI returns `mongo-address-not-local` when acceptance is missing or the address is a prohibited special-use address. The dialog API returns an `acceptToken` with its warning. The confirmation sends that token with `acceptRemote: true` for the same action, address, Encryption setting, CA file path, authentication database and saved link. The token expires after 10 minutes or when Unravis restarts.

  > This address is another server. A Blackbox records the machine it runs on, so readings from here describe this PC, not that server. Install the Blackbox on that server to record it.

  Choose an Encryption setting for a remote endpoint. To allow an unencrypted SCRAM exchange, explicitly type `--mongo-tls off` at the CLI or send `"tlsMode":"off"` to the dialog API, including when using a saved link that connects without TLS. With Insecure, the certificate is unchecked, so Unravis cannot tell whether it reached the right server. With System or Custom, the certificate is checked. The Blackbox service keeps connecting to the accepted endpoint over the network.

  The recorder's LocalSystem account makes a direct IPv4 connection to the accepted host and port. System and Custom bind the endpoint with the certificate. Off and Insecure also seal the IPv4 address selected at acceptance. If the name stops resolving to that IP, or the login was saved under the earlier rules without an IP, review the endpoint and accept it again. IPv6 literals, link-local, unspecified, multicast and limited broadcast addresses cannot be pinned. The status shows **Another server (accepted)** and the endpoint.

  Saving a remote pin records the source, host and Encryption mode in the administrator audit history. If the audit write fails, the login stays saved and the CLI prints a warning to stderr. Its JSON and the dialog API return `remoteAuditRecorded: false`, and the API includes an `auditWarning` for the dialog. Tests and local saves do not write a remote acceptance entry.
- **MongoDB encryption (TLS).** `set-mongo-credentials` takes `--mongo-tls off|system|custom|insecure` (default `off`: a plain connection, nothing changes for an existing login) and `--mongo-ca-file PATH`:
  - `off`: no TLS. A Mongo that requires TLS closes this connection; the answer is `mongo-tls-needed` ("This Mongo may require an encrypted connection (TLS). Set Encryption to On ...").
  - `system`: TLS, trusting the certificates this machine trusts (the Windows machine store, which is what the recorder reads: it runs as LocalSystem).
  - `custom`: TLS, trusting only the CA certificate file you give with `--mongo-ca-file` (a full path, PEM text, certificates only: a file with a private key is refused). The system store is not added. The command reads the file (an administrator action) and keeps its text inside the sealed login. The file must be an ordinary file on a local disk of this machine. Refused with `mongo-ca-file` ("The CA file could not be read or is not a certificate. It must be an ordinary file on a local disk of this machine ..."): a file on a network share (also through a mapped drive, or through a folder link that leads to a share), a file that is itself a link, and a file Windows keeps as a reparse point, such as a OneDrive online-only file or a deduplicated file. A folder link earlier in the path that leads to a local folder is accepted. Copy it to a local folder such as `C:\certs` and give that path.
  - `insecure`: TLS, but the certificate is **not checked**. Use it only on a network you trust.

  With `system` or `custom`, type the name on the certificate in `--mongo-address`. The answers include `mongo-tls-name` (the name does not match), `mongo-tls-untrusted` (the issuer is not trusted), `mongo-tls-invalid` (“The certificate is expired or not valid yet. Nothing was saved.”), and `mongo-tls-refused` (Mongo did not take an encrypted connection). `mongo-unreachable` means there was no answer. `login-handover` means the password was not handed over in time or was already used: type it again and press Save. `mongo-handover-mismatch` means the Blackbox and Unravis disagree about this connection's settings or versions (address, Encryption, CA file path, authentication database or ticket version): “The Blackbox and Unravis disagree about this connection's settings or versions. Update both to the same version, then try again. Nothing was saved.”
- **The uk-01 case.** Mongo 7.0 with `net.tls.mode: requireTLS`, a certificate for the server's host name and a private CA, `bindIp` 0.0.0.0:

  ```
  unravis-blackbox set-mongo-credentials --mongo-address uk-01-mongo.brainpayroll.co.uk:27017 --mongo-tls custom --mongo-ca-file "C:\path\ca.pem" --credential-stdin
  ```

  (or `--secret-handover ID --keeper-pipe NAME` instead of `--credential-stdin`; add `--auth-db NAME` and `--accept-wide` as needed). The user and password are read from standard input as JSON `{"user":"...","password":"..."}`, never from an argument.
- **Redis encryption (TLS).** A Redis that listens only on a TLS port (`tls-port 6379`, `port 0`) closes a plain connection. `set-redis-password` and the new `set-redis-tls` take `--redis-tls off|system|custom|insecure` (default `off`: a plain connection, nothing changes for an existing install), `--redis-ca-file PATH` (only with `custom`) and `--redis-server-name NAME`:
  - `off`: no TLS. A Redis that requires TLS closes this connection; the answer is `redis-tls-needed` ("Redis closed the connection before it answered. This Redis may require an encrypted connection (TLS). Set Encryption to On ...").
  - `system`: TLS, trusting the certificates this machine trusts (the Windows machine store, which is what the recorder reads: it runs as LocalSystem). Needs `--redis-server-name`.
  - `custom`: TLS, trusting only the CA certificate file you give with `--redis-ca-file` (a full path, PEM text, certificates only: a file with a private key is refused). The system store is not added. The command reads the file (an administrator action) and keeps its text inside the sealed setting. The file must be an ordinary file on a local disk of this machine. Refused with `redis-ca-file` ("The CA file could not be read or is not a certificate. It must be an ordinary file on a local disk of this machine ..."): a file on a network share (also through a mapped drive, or through a folder link that leads to a share), a file that is itself a link, and a file Windows keeps as a reparse point, such as a OneDrive online-only file or a deduplicated file. A folder link earlier in the path that leads to a local folder is accepted. Copy it to a local folder such as `C:\certs` and give that path. Needs `--redis-server-name`.
  - `insecure`: TLS, but the certificate is **not checked** (a certificate must still be sent). Use it only on a network you trust.

  The connection is always to this machine (127.0.0.1); the Blackbox has no host option for Redis. A certificate is for a name, not for 127.0.0.1, so `--redis-server-name` is the name that is on the certificate (the server's own name, not `localhost`); it is only the name the certificate is checked against. The answers are fixed: `redis-tls-name` (the name does not match), `redis-tls-untrusted` (the issuer is not trusted; give the CA file), `redis-tls-invalid` (expired or not valid yet), `redis-tls-refused` (this Redis did not take an encrypted connection; set Encryption to Off), `redis-ca-file` and `redis-ca-key` (the CA file could not be read, or it holds a private key), `redis-tls-mode` (the flags do not fit together). `redis-unreachable` still only means no answer at all.

  The setting is kept sealed, in its own file (`tls.sealed`) in the locked `redis` folder next to `password.sealed`, so a Redis with TLS and **no password** works too. No file means off. The order never changes: the connection to 127.0.0.1, then the check of which program answers on the port, then the TLS handshake (which checks the certificate, unless `insecure`), and only then, if Redis asks for it, the password. A password is never sent to a program that failed the first check, and never over a connection whose certificate failed (`insecure` is the one choice that skips that check).
- `set-redis-tls --redis-tls MODE ...` saves only the encryption setting (no password), after one PING test that sends no password (`--skip-test` saves without it). `set-redis-tls --clear` (or `--redis-tls off`) removes the setting. `set-redis-password` with the same flags saves both in one step; without `--redis-tls` it leaves the saved setting as it is and uses it for its test; `--redis-tls off` removes it.
- **The uk-01 case (Redis).** Redis with `tls-port 6379`, `port 0`, a certificate for the server's host name and a private CA:

  ```
  unravis-blackbox set-redis-password --redis-tls custom --redis-ca-file "C:\path\ca.pem" --redis-server-name uk-01-redis.brainpayroll.co.uk
  unravis-blackbox set-redis-tls --redis-tls custom --redis-ca-file "C:\path\ca.pem" --redis-server-name uk-01-redis.brainpayroll.co.uk
  ```

  The first reads the password from standard input (or `--credential-stdin` JSON, or `--secret-handover ID --keeper-pipe NAME`) and saves it with the setting; the second is for a TLS Redis that asks for no password. Not verified on a live server yet.
- The login is never printed, and it is not in `blackbox.json`, a pack or a case. These commands need an administrator. Unravis can hand a typed password to these commands through the key keeper, which holds it only until the command fetches it once.

## Check a database's connection

Open the Blackbox panel (Blackbox in the header, or More > Blackbox on a narrow window), then More under a recorder. A recorder is the small program that watches a server's databases. Under Connections, Check connection signs in to SQL Server, Redis or MongoDB once and only reads; Check all three does the three one after the other. When all three are set up and pass, the summary says "All three work. Nothing to fix." A database with nothing saved says Not set up, and What was checked says that nothing was tried. When this PC was asked and has no recorder, the panel says so; you can still check the databases of a recorder on another server.

Each database has a badge: **Works** when the check signed in and read, **Login refused** when the user name or password was refused, **Cannot reach** when the server did not answer, **Failed** for any other problem (the line under it says which), **Not set up** when nothing is saved, and **Not checked yet** before the first check. From a command line, `unravis blackbox check sql` (or `redis`, `mongo`; add `--connection NAME` for a saved connection) checks one database and its Result line says the same words (Works, Not set up, Login refused, Cannot reach or Failed), with the short reason code after a failure. An AI client uses `blackbox_check_connection`.

## Connect MongoDB: a user that can do more than read

When the MongoDB user you test has any right beyond reading, the Connect pop-up says: "This MongoDB user can do more than read. The recorder should have its own read-only user." The recorder still only reads. Make the read-only user with the script in step 2, or tick I accept this to go on with that user. In the Blackbox tutorial, Skip tour saves it as seen; press Esc to close the tour and see it later.

## What happened in a recording

Open charts, then **What happened**, to see the timeline of the time range you are looking at: crash dumps, restarts of the recorder, Windows events, and time with no recording.

- **Restart marks.** Each mark on the Restarts lane starts with **Restart at** and the time, then says what kind of start it was. A start after a clean stop is called **Clean stop and restart**: the earlier run stopped cleanly and there is nothing for you to do.
- **Held back.** When the recorder held back a reading, the list under the timeline says **Held back:** and which reading, with the reason. A reading this copy of Unravis does not know is called **Reading held back**, still with the reason. If the recorder's note cannot be read at all, the line also says that this copy of Unravis cannot show which reading was held back, or why.
- **Windows events.** The list gives each event's ID. Look up event IDs in Event Viewer on the recorded PC.
- **Windows services.** Under the timeline, the Windows services card draws one bar per watched Windows service, with its state written in it: running, stopped, starting, stopping, pausing, paused, resuming or not installed. A small diamond above a bar marks a change (select it for the time, in your time zone and in UTC); a teal turn arrow marks a restart; a change that left a state and came back to it between two readings, with no restart counted, says so; marks too close together become one with a count, which offers to zoom in. A hatched empty band is time with no reading, never a stop, and "could not be read" means the recorder was refused. The status line at the top says what matters most (a service stopped now, stopped and back, restarted many times, paused, or all kept running), with the stop code Windows kept and a **?** that says what it means. **Only changed services** in the tool row (on a phone, at the top of the card's part of the screen) hides the services that did not change. Under the bars, notes name the added services not found on this server and the ones left out because more than 16 matched; **All changes** lists the changes as a table: at most the newest 100 of the range. When there were more, a note says so, the counts say "at least", and zooming in to a shorter range lists the older ones. When none of the watched services is installed on the server and none was added, the card says so ("None of the watched services is installed on this server."); "Not recorded on this server" means the recorder there is older or the recording is turned off. To watch another service, run `unravis-blackbox config set services.watch add <name>` on the server. From a command line, `unravis blackbox series --group services` and `unravis blackbox events` (its Service changes table) read the same; AI tools use `blackbox_get_series` with group `services` and `blackbox_get_events`.
- **Recording health.** The table under the timeline gives the Blackbox state, the samples in this range, the time with no recording and the recording files.

The network lines are called **Network data in** and **Network data out**, with the Perfmon counter name in brackets (Bytes Received/sec, Bytes Sent/sec).

From a command line, `unravis blackbox events --host NAME --start T --end T` lists the markers with a MEANING column that gives each the title What happened gives it, such as Clean stop and restart, Held back with the reading (by its id, as `unravis blackbox series` names it) and its reason, or a reading read less often by design. An AI client gets the same facts from `blackbox_get_events` (each marker's `restart`, `heldReason`, `group` and `everySeconds`); the recorder's own note text is never shown.

## Use in a case

Step 9, Host and network, asks one question: was the web server or the SQL server short of CPU, memory or disk? A case that names a Blackbox as a source reads it once, for the incident window and the reference window. The case keeps only the Blackbox name. It never keeps the address, the folder or the read key.

To use one, open the case, open **Blackbox** in the header, open the Blackbox and press **Use in this case**. A case reads one Blackbox, so press **Stop using it in this case** before choosing another. Stopping only takes the name out of the case. The Blackbox and its recordings are as they were.

![Step 9 read from web-a, dark](screenshots/P9/p9-step-9-dark.png)
![Step 9 read from web-a, light](screenshots/P9/p9-step-9-light.png)

The panel can also run the same read by hand: open a Blackbox, open **Step 9: choose the windows to read**, type the two windows and press **Read the host for these windows**. This is how the pictures here were made. In this release the host data gives CPU, memory, disk and network. Checks that need the database or the process list stay **Cannot test yet**, so Step 9 is at most **Partly ready**.

### Gaps

A recording can have holes: the PC was busy, the service was restarted, the share dropped. Missing minutes are never counted as zero.

- A gap of **2 minutes or less** only warns. The check runs on the minutes that exist.
- A gap of **more than 2 minutes** is not tested. Those minutes say **Cannot test yet**, and the warning lists each one with its start, end and which window it falls in.

Where the long gap falls matters. A gap of more than 2 minutes in the incident window hides minutes of the very window being judged, so the host step cannot be read as flat and says Cannot test yet. The same gap in the reference window only means the usual level is known from fewer readings, so the answer is weaker and reads Partly ready rather than Cannot test yet.

![A gap longer than 2 minutes in the reference window of web-b, dark](screenshots/P9/p9-gap-warning-dark.png)
![A gap longer than 2 minutes in the reference window of web-b, light](screenshots/P9/p9-gap-warning-light.png)

If the Blackbox is removed from this PC while a case uses it, the entry stays and shows Not placed. The case says the Blackbox could not be read, and Step 9 is not Ready. If the entry is also forgotten, the case says the Blackbox is no longer in the list. The case itself is not changed. Reading never changes the Blackbox.

Screenshots in this page are made on a developer PC. The CI runner is the reference renderer, so they are replaced on the next CI run.

## About the recorder

The sections below describe the recorder program itself.

## What it records

At every sample (`intervalSeconds`, 15 by default) it writes one line. Most sources run at every sample; a few run less often (for example the server facts and the file paths once an hour, and the free space of every drive once a minute). The `collectors` setting can change how often a source runs.

- CPU use of the whole machine, available memory, committed memory, disk queue length and network bytes in and out.
- Free space of every fixed drive (up to 16, by drive letter), as a percent and in bytes.
- The busiest processes: name, process id, start time, CPU seconds, CPU percent, working set, private bytes, handles and threads.
- Process starts and exits (`procStarts`, `procExits`): how many processes started and how many ended since the previous process read, from the same process list (nothing more is read). The first read after the recorder starts is marked `procBaseline` and has no counts. A process that starts and ends between two reads is not seen. With the process scope `all` (`record.processScope`) it also writes `procStartNames`, the image names of up to 10 started processes (the file name only, never a path, command line or user), and `procStartNamesMore`, how many other names were left out. With any other scope (top 10 is the default) only the counts are written, so the name of a short-lived program such as an admin tool or installer is not recorded. With `record.processes` off none of this is recorded.
- A catalogue of the `*.log` files found in `logPaths` (path, size, last write time). It does not open, copy or read the content of those files.
- Web and network: HTTP queues, IIS, ASP.NET, TCP connections and resets, and the processes holding the most TCP sockets (process id, how many sockets, and how many of them are waiting or established; never a name or an address).
- Runtime and programs: .NET memory and threads, CPU, memory and IO of the programs you watch (`targets`), and selected Windows events. When a recording is read into a case, each watched program is shown by a label of that case, such as `pool-1a2b3c4d` or `service-1a2b3c4d`, never by its app pool or service name. The same program keeps its label in that case. If the case cannot make such a label, the program figures are left out and the import says so.
- Server facts: versions, services, certificate end dates, the crash dump list, the places of logs and settings files (path, size, time, never content), boot time and network link speeds, and VM counters on a virtual machine.
- SQL Server on the same PC: host counters and the SQL ERRORLOG, apart from the deeper checks above. If you saved a list of SQL counters in the picker (`sql.hostCounters`), only the counters on that list are read. The picker shows thirteen; eleven more (cancels, logins, log and tempdb space, memory targets and others) are read only when you add their names to the list. `unravis-blackbox config show` names the ones your list leaves out.
- Redis and MongoDB, when you set them up. A remote MongoDB requires explicit acceptance for its exact address. Both need a read-only login.
- Extra Windows counters and extra paths that you add yourself in `counters` and `paths`.

Run `unravis-blackbox config show` to see every source with its id, what it reads and whether it is on.

It does not record request bodies, passwords, environment variables or command lines.

Recordings are plain text, one JSON line per sample, one file per hour: `bb-YYYYMMDD-HH.ndjson`. A `manifest.json` next to them lists the files and is rewritten atomically. If two samples are more than three intervals apart, the manifest records a gap, with its cause when the recorder knows it (for example `disk-low`), so the case screens show "no data" instead of a flat line.

Settings are in `blackbox.json`. Before install it sits next to the program in the unpacked zip; install keeps the live copy in `%ProgramFiles%\Unravis Blackbox`, next to the installed program (see Install):

| Setting | Default | Meaning |
| --- | --- | --- |
| `name` | computer name | The name shown in Unravis and in the service description |
| `folder` | `D:\UnravisBlackbox` (`C:\UnravisBlackbox` with no D: drive) | Where recordings go |
| `intervalSeconds` | 15 | Seconds between samples |
| `keepDays` | 7 | Delete recordings older than this |
| `maxGB` | 2 | Delete the oldest recordings above this size |
| `minFreePercent` | 10 | Delete the oldest recordings when the drive has less free space |
| `port` | 7788 | Status page port |
| `bind` | `127.0.0.1` | Address the status page listens on. Loopback means only this computer can reach it (decision A53) |
| `record.processes` | true | Record the busiest processes |
| `record.logsCatalogue` | true | Record the log file catalogue |
| `record.copyLogsOnSnapshot` | false | Include log files in a snapshot |
| `logPaths` | IIS log folder | Folders searched for log files |
| `probe` | empty | How the SQL service reaches the local SQL Server: `port` or `instance` (not both), and a certificate to trust (`serverCertificate`, or `certificate` with `hostNameInCertificate`) |
| `sql` | standard set | `profile` (`standard`, `everything`, `deep`), `extras`, `queryText` |
| `targets` | none | Up to 32 app pools or Windows services (`kind` `appPool` or `service`, and `name`) to record in detail |
| `collectors` | every source every sample | Switch single sources on or off and set how often each runs. Two are off until switched on: `proc.netcore`, and `web.iisroutes`, which splits the IIS request counts by route (read it with `unravis blackbox iis-routes`; it uses more disk, so the history gets shorter) |
| `iisRouteTemplates` | none | Only with `web.iisroutes`. Your own route names, for example `["/api/payslips/{id}/lines", "/api/bacs/{id}"]`. Each starts with `/`, has 1 to 8 parts of letters, digits, `.`, `_` and `-` (at least one letter) or a placeholder such as `{id}` that stands for any one part; no query, no `%`, no spaces, no empty part; at most 64 entries of at most 120 characters. A wrong entry refuses the whole file and names the entry. Letter case does not matter; the first matching entry wins. The names are yours: never write a person, a client or a number into one. Another PC that reads the recording shows these routes by name only when its own `blackbox.json` lists the same entries |
| `counters` | none | `extra`: more Windows performance counters to record |
| `paths` | none | `extra`: more files or folders to report (path, size and time only) |
| `redis` | standard set, port 6379 | What is read from Redis on this PC |
| `mongo` | standard set, port 27017 | What is read from MongoDB on this PC |
| `autoUpdate` | install | `mode`: `install`, `notify` or `off` (no network call), and `intervalMinutes` |

This table lists the settings of the file. `unravis-blackbox config show` prints the settings in force.

## Install

Copy `unravis-blackbox.exe`, `blackbox.json` and `README.txt` to the server. Open PowerShell as administrator in that folder and run:

```
.\unravis-blackbox.exe install
```

Without `--name`, the name is the one in the pack's `blackbox.json`, or the computer name when there is no pack. Add `--name web-b` to choose a name, `--folder E:\Rec` to choose the folder, `--port 7790` for another port, `--bind 10.0.0.5` (or `0.0.0.0`) to let other computers reach the status page; see Status page below. Add `--json` for one line of machine-readable output. A success has `"ok":true` and the fields `readKey`, `service`, `folder`, `port`, `name`, `exePath` and `configPath`; a failure is `{"ok":false,"reason":"port-busy","message":"..."}` with one of the reasons listed below.

It does these things, in this order:

1. Checks the install can work: administrator rights, no Blackbox installed yet, port free, folder writable with at least 1 GB free, and that antivirus has not quarantined the program.
2. Makes the recordings folder and the program folder `%ProgramFiles%\Unravis Blackbox`, and restricts both so only administrators and the system can change them (ordinary users can still read the recordings folder). The service runs as the system account, so it never runs the program from the unpacked zip, where other users might be able to replace it: install copies `unravis-blackbox.exe` into the program folder, and keeps `blackbox.json` and the fingerprint of the read key there too.
3. Creates the `UnravisBlackbox` Windows service from that copy (automatic start, restarts itself after a crash).
4. Starts the service and opens its status page once to check that it answers.

The read key is printed once:

```
Installed. The UnravisBlackbox service is running.
Folder: D:\UnravisBlackbox
Program and settings: C:\Program Files\Unravis Blackbox
Status port: 7788

Read key (shown once, copy it now):
  ubk-...

Only a fingerprint of the key is kept on this server.
```

Copy the key now. Unravis asks for it in Add. If you lose it, remove and install again to get a new one.

If something fails, the install says why and undoes everything it started, so a second try starts clean. The reasons, as the install reports them:

| Reason | Meaning | What to do |
| --- | --- | --- |
| `no-admin` | Not run as administrator | Open PowerShell as administrator |
| `service-exists` | A Blackbox is already installed | Use `apply` to change settings, or `remove` first |
| `port-busy` | Another program uses the port | Choose another with `--port` |
| `folder` | The folder is read-only or has under 1 GB free | Choose another with `--folder` |
| `antivirus` | The program file was removed or changed during install | Allow `unravis-blackbox.exe` in the antivirus, then retry |
| `other` | Something else went wrong | Read the message |

Other commands:

| Command | What it does |
| --- | --- |
| `start` / `stop` | Start or stop recording. Recordings are kept |
| `apply` | Check `blackbox.json`, then restart with the new settings. A broken file is refused and nothing is stopped |
| `snapshot` | Copy the recordings (and, if set, the log files) to `<folder>\snapshots\<name>-YYYY-MM-DD-HHMM` |
| `run` | Record in this window instead of as a service. Ctrl+C stops it |
| `version` | Print the version |
| `update` | Replace the installed program with this one and restart the service if it was running. Settings, key and recordings are kept; the old program is kept as `.old` |
| `bundle` | One zip for one question: the recordings of the last `--since` (default 2h, up to 7d), the settings, the newest server facts and a list of every file with its SHA-256, in `<folder>\snapshots`. `--out` names it |
| `config set`, `config show`, `config validate`, `config history`, `config rollback` | Change one source or setting (checked, applied, watched for a minute and rolled back by itself if the recorder is not healthy), print the settings in force, check a file, list the last 20 changes, or put back the settings from before the last change |
| `sql-status`, `sql-fetch-cert`, `setup-sql`, `set-sql-login`, `clear-sql-login`, `remove-sql` | The SQL service; see SQL Server above |
| `redis-status`, `set-redis-password`, `clear-redis-password`, `set-redis-tls`, `mongo-status`, `set-mongo-credentials`, `clear-mongo-credentials` | Redis and MongoDB; see above |
| `vm-probe` | Read-only: list which VMware counters this host has and what they read |
| `diag-probe` | A read-only test: ask one running .NET process (`--pid`) for 20 seconds of runtime counters, then stop |

Every command also accepts `--config FILE` (the `blackbox.json` to use), `--key-file FILE` (the read key fingerprint) and `--json` (one line of machine-readable output).

## Remove

```
.\unravis-blackbox.exe remove
```

stops and removes the service, deletes the stored fingerprint of the read key and the installed copy of the program (when it is not the one running the command; if you run `remove` from the program folder, `unravis-blackbox.exe` stays and can be deleted by hand). The recordings stay. The installed `blackbox.json` (and its `.bak`) is deleted with the program copy; a copy next to an unpacked zip stays.

After an install, run `apply`, `remove` and the other commands from the program folder, or from the unpacked zip: they use the installed `blackbox.json` when there is one.

To delete the recordings too, type the Blackbox name so a slip cannot do it:

```
.\unravis-blackbox.exe remove --delete-recordings --confirm-name web-b
```

This deletes only the files the Blackbox made (recordings, `manifest.json`, leftovers and the `snapshots` folder). It removes the folder itself only if nothing else is in it.

## Housekeeping

The Blackbox cleans up after itself and this cannot be turned off, so it cannot fill the drive. At start and then about once a minute it deletes the oldest recordings when any of these is true:

- A recording is older than `keepDays`.
- All recordings together are over `maxGB`.
- The drive has less than `minFreePercent` free.

The file being written is never deleted. If Windows will not let a file go (a reader has it open), the Blackbox skips it, carries on with the next file and the other limits, notes it in the manifest, and tries again at the next pass; a recording that is paused for a full drive stays paused until the drive really has room. Age deletes at most 6 files per pass, and skips the pass right after the clock jumps forward, so a wrong clock cannot erase the history in one go. Snapshots are not touched by housekeeping: delete them yourself when you have what you need.

If the drive is still low after everything older has gone, recording pauses, the status page shows state `disk-low`, and recording resumes by itself once there is room. The pause shows up as a gap with cause `disk-low`.

## Status page

The recorder runs a small read-only web server on `port`. It answers only GET and HEAD. Every answer needs the read key in the `X-Blackbox-Key` header, except the plain `/` line, which answers without a key from this PC only (from elsewhere it is 404). The key is never accepted in the address. An address that sends too many wrong keys in a minute is turned away for a while, and at most 8 requests are served at the same time.

| Path | Answers |
| --- | --- |
| `/status` | State, counts and free space (below) |
| `/manifest` | The manifest of recordings |
| `/files` | The list of recording files |
| `/files/<name>` | One recording file |
| `/diag` | The recent text of the recorder's own diagnostics log |
| `/sources` | Where the logs of this server are (paths and counts only) |
| `/sql/files/<name>` | One file of the SQL service, read through this address because its folder is administrators only |

States: `running`, `running-late` (the newest sample is more than three intervals old, for example under heavy load), `disk-low` and `stopped`.

Every answer carries the Blackbox clock in `time`, so Unravis can show a clock difference between the server and the PC reading it.

The page listens on this computer only (`127.0.0.1`) until you opt in. To let Unravis read it from another PC, do both: set `bind` to the server address (or `0.0.0.0`) in `blackbox.json` and run `apply` (or install with `--bind`), and add a Windows Firewall rule for the port that allows only the addresses you type. Without both steps nothing on the network can reach it.

Captured `/status` answer from a foreground run of `unravis-blackbox run`, 30 seconds at the default 15 second interval (`p8-status-json`; the computer name and version are replaced):

```json
{"format":1,"time":"2026-10-27T20:38:08.6343162Z","name":"web-b","version":"0.1.0","host":"SERVER01","state":"running","run":"16f9a0caf978","intervalSeconds":15,"started":"2026-10-27T20:37:30.7575331Z","firstSample":"2026-10-27T20:37:30.757Z","lastSample":"2026-10-27T20:38:00.757Z","samples":3,"files":1,"bytes":9890,"gaps":0,"freePercent":35.62075395669758,"minFreePercent":10,"keepDays":7,"maxGB":2,"manifestOK":true,"writeOK":true,"probe":{"enabled":false}}
```

A wrong or missing key gets HTTP 401:

```json
{"error":"the read key is missing or wrong","format":1,"time":"2026-10-27T20:38:08.6715332Z"}
```

## Command line and AI tools

| On screen | Command | AI tool |
|---|---|---|
| Open status | `unravis blackbox status` | `blackbox_get_status` |
| Charts and events | `unravis blackbox series`, `unravis blackbox events`, `unravis blackbox facts` | `blackbox_get_series`, `blackbox_get_events`, `blackbox_get_facts` |
| Suspects and Diagnostics | `unravis blackbox suspects`, `unravis blackbox diagnostics` | `blackbox_get_suspects`, `blackbox_get_diagnostics` |
| Host card (incident against a normal window) | `unravis blackbox host-reading` | `blackbox_get_host_reading` |
| Coverage and history | `unravis blackbox coverage`, `unravis blackbox history` | `blackbox_get_coverage`, `blackbox_get_history` |
| Checks and fix steps | `unravis blackbox doctor`, `unravis blackbox check`, `unravis blackbox fix-script` | `blackbox_doctor`, `blackbox_check_connection`, `blackbox_get_fix_script` |
| What is recorded and disks | `unravis blackbox record get`, `unravis blackbox disks get` | `blackbox_get_record`, `blackbox_get_disks` |

**A note for another server's admin.** Unravis cannot check or change another server. When a Blackbox there needs help, its status offers **Copy a note for the server admin**. The note names the server and what is wrong, and asks the admin to run `unravis-blackbox doctor` in PowerShell as administrator on that server and send back what it prints. The check only reads and changes nothing. The note holds no password.

**Save a bundle for support** is in Check this PC once three checks in a row find the same problem, unless the recorder is not installed, its settings cannot be read or its recordings folder is missing (the bundle needs all three). Windows asks for your approval each time, then the recorder saves the last 2 hours of its own notes into one zip in the recordings folder, under `snapshots`, and the screen shows where. Send support the zip and the `.manifest.json` file beside it, which lets them check that the zip arrived whole. It changes no settings. It needs administrator approval because the recordings folder and the recorder's settings can be changed only by administrators. There is no command or AI tool for it, because a person has to be at the Windows approval prompt. A server admin can run `unravis-blackbox bundle --since 2h` in an administrator window on that server instead.

**Take a snapshot** on this PC's recorder asks Windows for your approval each time, because the recordings folder can only be changed by administrators. If you say no, nothing is changed. From a terminal, run `unravis-blackbox snapshot` in PowerShell as administrator. MCP and Code mode cannot take a snapshot.

`unravis blackbox record set` and `unravis blackbox disks plan` only say what a change would do. Make the change in the app. Add `--help` to a command to see what it needs. An AI host with limited access cannot use these tools. They are for an AI tool you run yourself on this PC.
