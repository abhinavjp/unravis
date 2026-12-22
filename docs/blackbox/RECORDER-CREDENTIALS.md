# Recorder credentials (Redis and Mongo)

Status: design note, 2026-11-30; section 9 added 2026-11-30 (reuse of the case wizards and the SQL pattern, asked for by the owner). Asked for by the owner ("is there no option to connect to Mongo and Redis in the Blackbox?"). Nothing in this note is built yet except the Redis recorder side (section 2). Needs: the owner's read of the open questions (section 8), then one Opus review of the sealed path (the coordinator is told before it starts), then the prototype (section 7), then the build slices.

## 1. The rule

A credential the recorder needs belongs to **the recorder on that server**. It is set **once per server** and never per case. A case that uses a Blackbox holds only a `blackbox` source tag and the read key; it never asks for, holds or borrows a SQL, Mongo or Redis connection (PR 529 closes the last place that did). SQL needs no stored credential at all: the recorder signs in as its own Windows login (`NT SERVICE\UnravisBlackboxSql`) with the generated grant script. Redis and Mongo Community have no Windows login, so they are the two places where a secret must exist.

Hard limits, the same for both:
- The secret is **sealed at rest on that server** with the machine key, in a locked folder under the Blackbox folder (access list: SYSTEM and Administrators only). Be plain about what the seal is: a machine-key seal can be opened by any account on that machine, so the **folder access list is the control**, not the seal. (`sqllogin.go` uses the same machine key for saved logins; the comment in `platform_windows.go` that says saved passwords are never sealed this way is out of date and is fixed in the build.) It is not in `blackbox.json`, a pack, a bundle, a log line, an audit entry, an API answer, a case file, the case's saved connections, or this repo.
- It is read **only by the recorder process** while collecting. No route and no command returns it.
- It reaches the recorder side by **one of three paths, never an argument, an environment variable that is kept, a log line or a file the person writes**: (a) the key keeper handover (a handover id plus the keeper pipe, as `setup-sql --login-handover` does today); (b) standard input of the one command, when the person runs it on the server; (c) a short-lived, hash-bound file written by Unravis and deleted after use (the `--login-file --login-sha256` precedent). The SQL grant check used a child-process environment only because nothing was stored; that is the exception, not the rule. Path (a) is the default (Q1).
- The account is **read-only** and its rights are written down (section 3 and 5) with the text to remove them.
- Every failure is a fixed reason and a fixed sentence. The secret, a path and the cause never appear in them.
- The recorder collects metrics and plan facts only. No Redis values, no Mongo documents.

## 2. Redis: what exists and what is missing

Exists (recorder side, built and tested):
- `internal/bbredis/password.go`: `SavePassword`, `LoadPassword`, `RemovePassword` over `password.sealed` in the locked `<folder>\redis` folder (machine-key seal through `sealedfile.Protector`).
- `cmd/unravis-blackbox/redispassword.go`: `set-redis-password` and `clear-redis-password`. Password on standard input, tested against the Redis on this PC before saving, sent only when Redis asks for one **and** the process that accepted this very connection (its row in the IPv4 or IPv6 TCP table) is a Windows service or runs under a service account, is at least as old as that socket and started before the dial (`bbredis.ListenerCheck`), fixed reasons for every failure (`redis-password-invalid`, `redis-unreachable`, `redis-password-refused`, `redis-password-save`, `redis-no-password`, `redis-not-trusted`).
- The Redis collector uses the sealed password when it exists.

Missing (BL-698 says so too):
1. A **server route and panel box** to hand the password to `set-redis-password`. The panel's elevated-run helper (`Elev.Run(ctx, exe, args, elevated)`) has no standard input, so this slice uses the key keeper handover (open question Q1). The recorder's own HTTP server answers only GET and HEAD, so there is no existing channel into the running recorder: the secret goes to the command, which seals it; the recorder then reads the sealed file.
2. A **remote path** for a server this PC does not run (UK-01). **Not available yet and not built until it can be done safely:** `tools/remote/Invoke-RemoteSalt.ps1` builds a command string that travels as arguments to the Salt master and sits in its job cache and our audit `-Command` field, and it has no standard-input path. A secret sent that way would be written down on the master. Until the Servers tool gains a stdin or handover channel (its own design note), the person runs `set-redis-password` / `set-mongo-credentials` on the server.
3. The panel's **Redis section reads the recorder's real state** (no password needed, password saved and working, password refused, Redis not reachable), in the same shape as the SQL section (PR 528): state words, plus "Check again". No "remove" button that forgets a secret the person cannot see; "Clear" maps to `clear-redis-password`.

## 3. Mongo: what to build

There is no Mongo collector (BL-797, owner go given in the 08:21Z relay). Spec in `docs/blackbox/MONGO-COLLECTOR.md` (next note). Credential side:

- **Account**: one user on the server's `admin` database, created by the person once, read-only. Preferred least-privilege role: a custom role with only the actions the four collector commands use (`serverStatus`, `replSetGetStatus`, `inprog` for current operations, and `find` on `system.profile` for any database). `getLog`, `top`, `connPoolStats` and `listDatabases` are left out until a group needs them; `getLog` in particular can return slow-query text with filter values. Fallback if a custom role is refused by policy: the built-in `clusterMonitor`. Never `root`, `dbAdmin`, `readWrite` or any role that can read user collections. The exact action list is verified on the Sable sandbox record before it is written into the generated script.
- **Generated script**, like the SQL grant: the app shows a `mongosh` script (create role, create user with a placeholder for the password the person types into mongosh themselves) plus the revoke text. The app never generates or sees the password for creation; the person chooses it, then types it once into the Blackbox panel.
- **Storage**: `password.sealed` style file in a locked `<folder>\mongo` folder holding user, authentication database, host, port and the sealed password (`internal/bbmongo`, same shape as `bbredis/password.go`). **Mongo TLS** is now set by `--mongo-tls` (see the TLS line below); there is still no certificate pin. A CA certificate (public, never a private key) may be stored in the sealed credential. Not verified on a live host. Per-user service instances (service types 0x40 and 0x80) run under the user's own token and are not trusted. Known and accepted: a socket handed to another process and a later reuse of the owner PID by a service (a theoretical race that needs the attacker to win a PID reuse).
- **Command**: `set-mongo-credentials` and `clear-mongo-credentials`, standard input for the password, test connect before saving, trust check of the listener before the password is sent, fixed reasons (same set as Redis plus `mongo-auth-refused`, `mongo-role-too-wide`). `mongo-role-too-wide` refuses an account whose privileges are not on an allow-list of resource/action pairs (it reads them with `connectionStatus {showPrivileges: true}`), so a wrong account is never silently used. An allow-list, not a deny-list: a deny-list misses `shutdown`, `killop`, `killAnyCursor`, drops and user or role administration.

**Which address is allowed (BL-1040).** Mongo is no longer limited to this PC. The host may be `localhost`, an IPv4 address or a name. `bbmongo.ThisMachineHost` (resolving a name, 3 second limit) decides whether it is this PC: at least one IPv4 address and EVERY IPv4 address loopback (127.0.0.0/8) or one of this machine's own interface addresses. A name that resolves to both local and remote addresses, or a lookup error, is not this PC. Another server is allowed only after an explicit accept of the exact endpoint: the app answers `mongo-remote-warning` (or `mongo-remote-encryption-needed` for Encryption Off, `mongo-remote-insecure-warning` for Insecure, `mongo-remote-verified-warning` for System or Custom) with a short-lived `acceptToken`, and the same action must be sent again with `acceptRemote: true` and that token (CLI: `--accept-remote`). The token binds the action, address, Encryption setting, CA file path, authentication database and saved link, and expires after 10 minutes or when Unravis restarts. The address cannot be accepted, and is refused with `mongo-address-not-local` even with the accept, when it is an IPv6 literal, an IPv6-only name or a special-use IPv4 address (link-local, unspecified, multicast, limited broadcast; `bbmongo.CanPinHost`); the words say "an IPv6 or special-use address". The connect-time rule is unchanged: the dialer resolves the name, dials a checked literal IPv4 address instead of the name (for another server, the one sealed at acceptance), and refuses with `ErrUntrustedListener` (`mongo-not-trusted`) if the name no longer resolves to it; the this-PC listener-owner check still runs for this PC only. A key keeper ticket that disagrees with the helper's own arguments or version is refused with `mongo-handover-mismatch`. **Redis and SQL Server remain this-PC-only for now.**

Open items for this section:

- Mongo TLS (BL-1040, part 2): four modes, set by `set-mongo-credentials --mongo-tls off|system|custom|insecure` (default `off`) and kept in the sealed credential (`tlsMode`; the old `tls` flag is kept, and an old document with only `tls:true` loads as `system`). `system` uses the MACHINE trust store: the recorder runs as LocalSystem and reads that store, not a user's. `custom` trusts only the CA certificate text stored inside the sealed credential (`caCert`, PEM, at most 64 KiB, certificates only, a private key block is refused); the helper reads `--mongo-ca-file` once, as an administrator, and no file path is kept, so the recorder never reads a file that a non-administrator could replace. `insecure` skips the certificate check but still requires a certificate (an explicit, advanced choice). The name is always checked against the typed host name while the dialer connects to the checked literal IP of this machine; the this-machine rule and the listener-owner check are unchanged. A saved case-wizard connection with its own CA text is not handed over yet (the key keeper's hand-over carries no CA text): it is refused with `mongo-ca-file`; type the connection with a CA file path instead.
- Redis TLS (BL-1040, part 3): the same four modes, set by `set-redis-tls --redis-tls off|system|custom|insecure` or by the same flags on `set-redis-password` (`--redis-ca-file`, `--redis-server-name`; default `off`). It lives in its own additive sealed file `tls.sealed` in the locked redis folder (`{v, mode, caCert, serverName}`, at most 256 KiB, `internal/bbredis/tls.go`), not in `password.sealed`, so a Redis with TLS and no password works and an install that never sets it has no such file (absent file = off). `system` and `custom` need `serverName` (a DNS name or an IP literal, 1 to 253 bytes) because the dial is always the fixed 127.0.0.1 and a certificate is for a name; `custom` trusts only the CA text kept in the file (a private key block is refused; the helper reads `--redis-ca-file` once, as an administrator, and no path is kept); `insecure` skips the check but still requires a certificate. The recorder and the helper use `tls.sealed` when it exists; a file that exists but cannot be read means no connection, never a plain one. Order, unchanged in spirit from section 3: `DialTLS` connects to 127.0.0.1, runs the listener-owner check (`ConnTrustedSince`, bounded by the dial start) on that TCP connection BEFORE any TLS byte, then the handshake; the password is sent only after both, and again only after the owner check on the encrypted connection. Stages have fixed reasons: `redis-tls-needed`, `redis-tls-name`, `redis-tls-untrusted`, `redis-tls-invalid`, `redis-tls-refused`, `redis-ca-file`, `redis-ca-key` (plus `redis-tls-mode` and `redis-tls-save`); `redis-unreachable` stays for no answer. The route `POST /api/blackbox/this-pc/redis/credential` takes optional `tlsMode`, `caCertificatePath` and `serverName` (validated before the keeper is reached) and passes them as helper flags; a saved Redis connection carries no encryption setting, so it sends none and the saved setting stays. Not verified on a live host.

## 4. Where it is configured (once per server, never per case)

| Server | How |
|---|---|
| The PC the app runs on | Blackbox panel, section "Redis" / "Mongo": the person types the password once; the app hands it to the command through the key keeper (Q1); the panel then shows the recorder's own state. |
| A remote server (UK-01) | The person runs `set-redis-password` / `set-mongo-credentials` on the server (standard input). A Servers-tool path waits for a safe secret channel (section 2, missing item 2). |
| A case | Never. A case with a Blackbox source asks for no connection. |

## 5. Footprint and failure behaviour

The sealed file is read on every (re)connect after the server asks for a password (`LoadPassword`); `PasswordModTime` only releases a hold after "needed" or "refused". A password changed while connected is picked up when the connection drops. The connection is held open and reused, one session per collector, closed on stop. The Mongo budget (CPU, memory, bytes per round, command count) goes in the collector spec with a measured before and after. A refused or unreachable credential does not stop the core tier. The group reports it through its own **state word** (the way Redis does in `redis.go`), not through a `throttled` marker: the `throttled` reasons are a closed set (own-cpu, own-heap, own-private, still-running, failing) with no free text. A slow answer is never a failure and never doubles a back-off (LOAD-NOT-DURATION).

## 6. What the Opus review looks at (one pass, announced first)

1. How the secret gets into the elevated process (Q1) and that no copy lands in a process list, log, temp file, crash dump or audit line.
2. The seal: machine key versus user key, the locked-folder ACL set before the file is written, atomic write, file-size cap.
3. The listener trust check before a password is sent (precondition: `docs/BACKLOG.md` SWP-1126-1 says `pidTrusted` trusts any process under Program Files, and `listener_windows.go` has never run on a live host; the check is not sound until that is closed). *2 Dec 2026:* Closed in code by BL-841 follow-up: a listener is trusted only if it runs as SYSTEM, LocalService or NetworkService, or is the process of an active Windows service; the Program Files path rule was removed. Not verified on a live Windows host. The Mongo equivalent: pinned certificate, no downgrade to plain; SCRAM does not send the Mongo password in clear, unlike Redis AUTH.
4. The role-too-wide check cannot be bypassed and cannot leak role contents.
5. No route, pack or bundle can carry the secret out (grep and a test that walks every route's answer for the planted secret).

## 7. Order of work

1. This note (Q1 to Q3 answered or defaulted).
2. Opus review of the sealed path (announced first).
3. Panel prototype: Redis and Mongo sections in the Blackbox panel, standalone HTML, opened in the owner's Chrome with a Desktop shortcut; owner approves; then the real UI.
4. Slice A, Redis end to end: route, panel box, state words, live check on this PC; then the remote path.
5. Mongo collector spec (budget, fields, read-only role), then slice B: `bbmongo`, commands, collector, panel section, live check on the Sable `BG-SRV-UK-01 - sandbox read` Mongo.
6. Every slice: footprint budget, measured before and after, an enforcing test, a fresh review, `docs/BACKLOG.md` ticked only when it works on live data.

## 8. Open questions (defaults in bold; the build starts on the defaults unless the owner changes one)

- **Q1. How the secret reaches the elevated command.** Default: **the key keeper handover that `setup-sql` already uses (handover id plus keeper pipe): the app puts the secret with the keeper, the elevated command fetches it by id and seals it; nothing in argv, environment or a file.** Alternatives: a short-lived hash-bound file (the SQL login precedent), or a new write channel into the recorder (rejected: it changes the recorder's read-only posture). Decided by the Opus review.
- **Q2. Mongo account shape.** Default: **custom minimal role, `clusterMonitor` as fallback.**
- **Q3. Remote servers.** Default: **the person runs the command on the server until the Servers tool has a stdin or handover channel; no secret travels through Salt arguments.**

## 9. Reuse: the case wizards and the SQL pattern (owner question, 2026-11-30)

The owner asked whether the Redis and Mongo steps that already exist when a case is created, or the way SQL gives the recorder its own access, can be reused here. Read in the code (not run):

| Piece | What it does today | Reuse in the Blackbox panel |
|---|---|---|
| Case wizard, Redis (`ReachableCheck.svelte`, `addByAddress`) | Asks for an address only, checks a TCP reply from the app's PC. No user, no password, nothing saved, no grant script. | Nothing to reuse for credentials. Only the plain address wording. |
| Case wizard, Mongo (`MongoClassify.svelte`, `POST /api/connections/test`) | Address, user, password, authentication database, TLS mode and CA file. Tests from the app's PC, holds the connection in memory, optional save sealed to the current Windows user (`internal/history`). | The field set, labels and error words (move the form fields into a shared form component). Not the test route and not the saved list: a test from the app's PC proves nothing about the server's own path, and a saved case connection is the person's, not the recorder's (section 1). |
| Saved-connection picker | Inline in `MongoClassify` and `SqlServerForm` (no shared component). | Not used. A Blackbox never borrows a case's saved connection. |
| SQL service access (`BlackboxSqlCollect.svelte`, `grantScript`, `sql-status`) | The recorder's own Windows login, no stored secret. The app prints a grant script, the person runs it, "Check again" reads the recorder's state. | **The pattern to copy**: state line, "Show the script", Copy, "I ran it", Check again, fixed state words. The component is the template, with the per-database lists swapped for Redis and Mongo states. |
| Case-health grants (`internal/dbhealth/grants.go`, `MongoGrantScript`: `clusterMonitor` on admin plus read on the audit database) | A generated mongosh script for the health lane. | Reuse the wording and the two-step "show script, then check". The Blackbox role is smaller (section 3) and has no read on a user database. |

**Why a password box still exists.** SQL could use a Windows login because SQL Server accepts one. Redis has no Windows login. Mongo Community has no Windows or Kerberos login (those are Enterprise only), and certificate (x509) login needs a private key on the server, which is a secret file as well. So a secret exists for both. The SQL pattern still carries over for everything except that one secret: the script, the read-only account, the state words and "Check again".

### 9.1 The flow (same shape for Redis and Mongo, inside the server's status card)

1. **State line**, read from the recorder (no secret needed): "Redis found on this server. The recorder has no access yet." / "Access works" / "The server refused the password" / "Cannot reach Redis" / "This Redis is too old for a limited user (before version 6): use the Redis password instead".
2. **Step 1, "Make the recorder's own read-only user"**: the app shows a generated script and Copy. Redis: `ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping +info +slowlog|get +latency|latest +client|list` (the exact commands in `internal/bbredis/allow.go`; no `CONFIG`, `KEYS` or `GET`). Mongo: `mongosh` creates the role from section 3 and the user, with a placeholder for the password. The revoke text is shown with it (`ACL DELUSER`, `db.dropUser`, `db.dropRole`). The app never makes or sees the password in the script; the person picks it.
3. **Step 2, "Give the recorder the password"**: one box, typed once, never per case. The panel sends it by the key keeper handover (Q1) to `set-redis-password` / `set-mongo-credentials`, which tests it on the server before sealing it. The box clears at once; nothing shows it again.
4. **Check again** (read-only, like SQL) and **Clear** (maps to `clear-redis-password` / `clear-mongo-credentials`).
5. **A server this PC does not run (UK-01)**: step 1 shows the script for the person to run there, step 2 shows the one command to run on that server (password typed on the server's own standard input). No secret goes through Salt (section 2, item 2).

### 9.2 Changes this needed (Redis user form and Mongo are now built; kept for the reasoning)

- Redis: `Client.Auth` sends `AUTH password` only (default user). It needs `Auth(user, password)` and a stored user name beside the sealed password. Without it the dedicated read-only user cannot be used; a Redis whose default user has the password would still work today. A `redis-status --json` verb and `ThisPc.redis*` fields, the same shape as `sql-status` (`program_sqlstatus.go`, `blackbox_sqlstatus.go`, 8 KB cap, fixed state and reason lists).
- Redis older than 6 (the common Windows builds) has no ACL: the script step says so and only the password box is offered (the default user's `requirepass`).
- Mongo: everything (`internal/bbmongo`, collector, `set/clear-mongo-credentials`, `mongosh` script, `mongo-role-too-wide`, panel section). The role action list is only the four commands' needs (fixed in `MONGO-COLLECTOR.md` section 2, which had listed four extra actions).
- A shared form component for the Mongo fields, used by both the case wizard and the Blackbox section (a small refactor of `MongoClassify`, no behaviour change in the case wizard).

### 9.3 Where it appears, and the tour

Reach path: header Blackbox button -> the server's status card -> section "Redis" or "Mongo" (shown only when the facts show that program on that server). The first-open tour (`Tour.svelte`) gets one optional step, "Connect Redis or Mongo", shown only when such a section is on screen; the "Start the tutorial" button replays it. Beginner copy for every state and button (first-time investigator, no code words).

### 9.4 Questions for the owner (defaults in bold)

- **Q4. A Redis user without a password.** SQL needs no stored secret. For Redis a restricted user with `nopass` would also need none, but then any program on that PC could read the slow log and client list over the loopback connection. Default: **a password** (the owner decides; the script shows one variant, with a password).
- **Q5. Mongo certificate login instead of a password.** Default: **password (SCRAM) first**; certificate login is a later slice.

### 9.5 Same fields as the Case-create wizards (owner ruling, 2026-11-30)

The owner wants Redis and Mongo to look and behave the same when a person adds them to a case and when they connect the recorder. Read in the code: `MongoClassify.svelte` + `wizardSourcesCopy.ts` (Mongo), `ReachableCheck.svelte` (Redis).

| Order | Case wizard Mongo | Case wizard Redis | Connect the recorder, Mongo | Connect the recorder, Redis |
|---|---|---|---|---|
| 1 | Use a saved connection (picker, "(password saved)", "Type a new connection") | none | **Same** | **New, same words and style as Mongo** |
| 2 | Connection address (hint: "For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address.") | Address (hint: "A host name or an address, with a port if it is not the usual one…") | **Same** | **Same** (Address) |
| 3 | Encryption and server trust | none | Same, under "More options" | not used in the screen yet (Redis TLS exists in the backend, the CLI and the route; the web field is a later slice) |
| 4 | Audit log collection | none | Not used (case only) | not used |
| 5 | User name (optional) | none | Same; prefilled with the recorder's read-only user | **New, same style** |
| 6 | Password (optional), placeholder "Kept for this connection" | none | Same label; typed once; carried to the recorder (no retyping) | **New, same style** |
| 7 | Login database (optional) | none | Same, under "More options" | not used |
| 8 | Button "Test and list databases" / "Testing…"; "Connected to: …" | "Check and add" / "Checking…" / "Check again" | **Same words** | "Check" (nothing is added to a case) |

What is only in the recorder flow (new, nothing to reuse): the read-only user script and its "where to run it" lines, the "Give the recorder access" step (seal on this PC, or the one command on another server), the status chips, and the done step that links to where the readings appear. SQL keeps its own pattern ("Turn on with the recorder's Windows login", `blackboxSqlCopy.ts`: `turnOnWindows`, `windowsScriptIntro`, `windowsRan`, `copy`/`copied`) and has no connection fields because the recorder signs in with its own Windows login.

Build note: the Mongo field block moves into one shared form component used by `MongoClassify` and the Connect modal; Redis gets User name and Password in the same component style. Only the test route differs (the case wizard tests from the app's PC; the recorder checks on the server it lives on).

## 10. Redis on another server (BL-1196, owner 2026-12-17)

The recorder is not locked to its own machine: `set-redis-password --redis-address host:port --accept-remote --redis-tls <mode>` saves a Redis on another server, with a security warning.

- Address, pinned IPv4 (off and insecure), encryption, user and password are one sealed document in the locked `redis` folder. `blackbox.json` holds no host, so `config set`, remote change requests, MCP and Code mode cannot redirect the password. A different address needs the password again. `clear-redis-password` removes both.
- A typed password handed over by the app is bound to the address it was typed for; the helper refuses it for any other.
- A plain connection needs `--redis-tls off` typed on purpose. Plain and insecure are flagged by `redis-status` and `doctor`.
- The listener-process trust check applies to this machine's Redis only. The command allowlist is the same for both.
- A server with no password: add `--no-password`.

