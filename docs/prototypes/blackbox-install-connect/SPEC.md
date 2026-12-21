# Spec v1: Place a Blackbox, connect your data sources (BL-AUD-009)

Version: v1. Date: 2026-12-21. Status: **draft, awaiting owner approval**. When approved this file, `index.html` and `screens/` are the definitive UX specification; the build must match them (see Acceptance). Any deviation needs the owner's approval first.
Facts behind every field: [BASELINE.md](BASELINE.md). Reviews: `docs/prototypes/reviews/blackbox-install-connect-*`. Decisions: `docs/research/bl-aud-009-decisions.json`.

## 1. Scope and place in the app

The existing Place a Blackbox pop-up (WizardDialog) gains one step, **Connect**, as step 3 (after Name and Where, before Record). Nothing the old wizard did is removed. Redis keeps its existing step. The SQL What to record choice (Standard, Everything, Deep) becomes the Record step of this journey. The same Connect form is the one the status screen pop-ups reuse, so words and flags match everywhere.

## 2. Flags and what each does (all shown, none silently dropped)

| Source | Field or flag | Where in the screen | Rule |
|---|---|---|---|
| SQL | server (host or host\instance) | Server name | required; looks-remote warning when On this PC |
| SQL | port | Port, this PC only | 1 to 65535; hidden for another server (port goes in the name, host,port) |
| SQL | Windows sign-in | Windows sign-in | only on this PC; shows the service account NT SERVICE\UnravisBlackboxSql; no password |
| SQL | SQL login (user, password) | SQL login | required for another server; test blocked while empty; password sealed at Install |
| SQL | encryption | line "Always encrypted." | not changeable; Encrypt=false in a string is listed under Not allowed |
| SQL | certificate check | More options | trusted certificates, one pinned certificate file, or CA file plus the name on the certificate (exclusive) |
| SQL | trust certificate | More options | shown only for SQL login on this PC; ticked when a string asks for it on this PC; blocked with a reason otherwise |
| SQL | database | none | recording is server-wide; a Database= in a string is listed under Not used |
| Mongo | address | Address (host:port) | required; another computer needs the accept tick before a test |
| Mongo | sign-in database | Sign-in database | default admin, marked (default) when a string had none |
| Mongo | user, password | User name, Password | SCRAM only; password never copied from a string |
| Mongo | encryption | Encryption | off, this PC's certificates, only my CA file (path box), certificate not checked (warning box) |
| Mongo | remote accept | box in the warning | the exact address is kept |
| Mongo | test-only | Test connection | a test saves nothing; says so |
| Both | scope | What is recorded? | SQL and Mongo: whole server, no table or document data |

Pasted strings: the **Read / Not used / Not allowed** readout stays above the filled boxes. Not allowed means a security-relevant setting the product refuses (Encrypt=false, TrustServerCertificate where it does not apply, a Windows sign-in for another server, other Mongo sign-in methods). Not used means harmless or out of scope (Database, replicaSet, extra hosts, timeouts). A password inside a string is never copied.

## 3. States and interactions (each has a screenshot)

- `screens/01-connect-sql-start.png`
- `screens/02-sql-paste-read-not-used-not-allowed.png`
- `screens/03-sql-testing.png`
- `screens/04-sql-certificate-error.png`
- `screens/05-sql-certificate-options.png`
- `screens/06-sql-wrong-login.png`
- `screens/07-sql-unreachable.png`
- `screens/08-sql-works.png`
- `screens/09-sql-another-server.png`
- `screens/10-mongo-paste-read-not-used.png`
- `screens/11-mongo-remote-needs-accept.png`
- `screens/12-mongo-works.png`
- `screens/12b-next-warning.png`
- `screens/13-record-standard.png`
- `screens/14-review.png`
- `screens/15-install-no-admin.png`
- `screens/16-install-done.png`

Interaction list (the build must do all of these):
1. Switch On this PC / On another server: port hides, Windows sign-in is disabled, warning appears, trust row hides.
2. Switch Type the details / Paste a connection string (SQL and Mongo). A bad string gives a plain message and marks the box.
3. Read it into the boxes: fills the boxes, switches to Type the details, moves focus to Password, shows the readout.
4. Test connection: button disabled and text "Testing the connection…" for the duration; then Works, login refused, cannot reach, or certificate. Empty required fields mark the box and say what to type.
5. Certificate failure: "Show the certificate options" opens More options and focuses the certificate choice (SQL), or focuses Encryption (Mongo).
6. Next with SQL untested: first press shows a warning, second press continues (routine decision R1).
7. Record: three cards, Standard selected; load line changes.
8. Review: lists SQL and Mongo (server, login type, sign-in database, encryption) and the three install steps; Install shows "Installing…", then Done (button becomes Open the Blackbox charts) or the administrator-rights error (button stays Install).
9. Esc closes any open help tip. Every ? help opens and closes.

## 4. Copy table (single source: the C object in index.html; this table is generated from it)

| Key | Exact text |
|---|---|
| `railTitle` | Place a Blackbox |
| `connectTitle` | Connect your data sources |
| `connectLead` | SQL Server first. The others are optional. |
| `first` | Start here |
| `optional` | Optional |
| `notConnected` | Not connected |
| `notTested` | Not tested |
| `connected` | Connected |
| `wHere` | On this PC |
| `wFar` | On another server |
| `typeIt` | Type the details |
| `pasteIt` | Paste a connection string |
| `pasteLabel` | Connection string |
| `readIt` | Read it into the boxes |
| `sqlPh` | Server=your-server,1433;User Id=your-user;Password=...   (example, not real) |
| `mongoPh` | mongodb://your-user:...@your-host:27017/?authSource=admin   (example, not real) |
| `serverLabel` | Server name |
| `serverPh` | your-server or your-server\instance |
| `portLabel` | Port (this PC only, 1 to 65535) |
| `portPh` | 1433 |
| `authWin` | Windows sign-in |
| `authSql` | SQL login |
| `winNoteHere` | Signs in as NT SERVICE\UnravisBlackboxSql. No password. |
| `winNoteFar` | Another server needs a SQL login. The Windows sign-in works only on this PC. |
| `userLabel` | User name |
| `userPh` | your-user |
| `pwLabel` | Password |
| `pwPh` | Type it here. It is never shown. |
| `tlsAlways` | Always encrypted. |
| `more` | More options |
| `certMode` | How to check the server certificate |
| `cm0` | Use this PC’s trusted certificates |
| `cm1` | Match one certificate file (PEM) |
| `cm2` | Use my company’s CA file (PEM) |
| `pemLabel` | Path of the PEM file on this PC |
| `pemPh` | C:\certs\server.pem |
| `hostCertLabel` | Name on the certificate (CA file only) |
| `hostCertPh` | your-server.example.com |
| `trustHere` | Do not check the certificate. Only for a server on this PC, with a SQL login. |
| `trustOff` |  |
| `certExclusive` | Use a certificate file, never a key file. A single certificate and a CA file cannot be combined. |
| `remoteSql` | This server is another computer. The login is sent over the network, so its certificate must be trusted by this PC. |
| `scopeHead` | What is recorded? |
| `scopeSql` | Health numbers and database names for the whole server. No table data. The database you sign in to does not limit this. |
| `scopeMongo` | Server health, database names and profiler counts for the whole server. No documents. The sign-in database only says where the user was created. There is no per-database choice. |
| `test` | Test connection |
| `mtest` | Test connection |
| `testNote` | A test saves nothing. |
| `tipSql` | A test saves nothing. Install seals the password to this PC. It is never shown and never in the settings file or logs. |
| `testing` | Testing the connection… |
| `okSql` | Connected. Nothing was saved. |
| `okMongo` | Connected. 4 databases found. Nothing was saved. |
| `pwTitle` | The login was refused |
| `pwSql` | Check the user name and password. |
| `pwWin` | Ask your IT person to allow the recorder’s Windows account on SQL Server. |
| `needLogin` | Type the user name and the password. |
| `looksFar` | This name looks like another computer. Choose On another server. |
| `notYet` | SQL Server is not connected yet. Press Next again to go on without it, or test it first. |
| `sqlFailed` | Failed |
| `moreHosts` | Other hosts are not used: the recorder reads one address. |
| `mechNo` | Only a user name and password (SCRAM) work. Other sign-in methods are not supported. |
| `emptyAddr` | The address is empty. Type host:port. |
| `defaultTag` | (default) |
| `certHint` | Open Encryption below and pick how to check the certificate. |
| `showMCert` | Show the encryption choice |
| `pwMongo` | Check the user name, the password and the sign-in database. |
| `downTitle` | Cannot reach the server |
| `down` | Check the name, the port and that the server is on. Then test again. |
| `certTitle` | The certificate is not trusted |
| `cert` | This PC does not trust the server’s certificate. Nothing was read. |
| `showCert` | Show the certificate options |
| `needServer` | Type the server name first. |
| `needAddr` | Type the address first. |
| `needAccept` | This address is another computer. Tick “I accept” above first. |
| `badString` | This is not a connection string. Example: Server=your-server;User Id=your-user |
| `badUri` | This is not a mongodb:// address. Example: mongodb://your-host:27017 |
| `srvNo` | mongodb+srv:// is not supported. Type the host and port yourself. |
| `readHead` | Read: |
| `ignoredHead` | Not used: |
| `blockedHead` | Not allowed: |
| `pwNever` | Password: never copied. Type it below. |
| `dbIgnored` | Database: the recorder reads the whole server. |
| `encNo` | Encrypt=false: the connection is always encrypted. |
| `sspiFar` | Windows sign-in: not possible for another server. Use a SQL login. |
| `trustTicked` | trust certificate (ticked in More options, it skips the certificate check) |
| `trustBlocked` | TrustServerCertificate: only for a SQL login on this PC. |
| `mAddrLabel` | Address (host:port) |
| `mAddrPh` | localhost:27017 |
| `mAuthLabel` | Sign-in database |
| `mAuthPh` | admin |
| `mEncLabel` | Encryption |
| `me0` | Off (no TLS) |
| `me1` | On, trust this PC’s certificates |
| `me2` | On, trust only my CA file |
| `me3` | On, certificate not checked (advanced) |
| `mCaLabel` | Path of the CA file (PEM) on this PC |
| `mCaPh` | C:\certs\ca.pem |
| `mInsecure` | The certificate is not checked. Anyone on the network could pretend to be this server. Use it only on a network you trust. |
| `mRemote` | This address is another computer. Unravis will keep using exactly this address. |
| `mAccept` | I accept. Use this address. |
| `redisNote` | Redis keeps its own step later in this wizard. Nothing changes there. |
| `nextRecord` | Next: what to record |
| `back` | Back |
| `nextReview` | Next: review |
| `recTitle` | What should SQL Server record? |
| `recLead` | You can change this later. |
| `pStd` | Standard |
| `recommended` | Recommended |
| `pStdD` | The usual health numbers. Light load. |
| `pAll` | Everything |
| `pAllD` | Every counter and check. Can be felt on a busy server. |
| `pDeep` | Deep |
| `pDeepD` | Everything, plus heavier checks. |
| `loadStd` | Load on the server: light |
| `loadAll` | Load on the server: heavier |
| `loadDeep` | Load on the server: heaviest |
| `tipLoad` | Counters are numbers Windows keeps. Checks are questions the recorder asks. Load is the extra work on the server. |
| `revTitle` | Review, then install |
| `f1h` | 1. Install |
| `f1` | Adds the SQL recorder service on this PC, if it is not there. |
| `revMongo` | MongoDB:  |
| `revNone` | not set up |
| `openCharts` | Open the Blackbox charts |
| `finished` | Finished |
| `stepsDone` | Sample only: nothing was changed. |
| `f2h` | 2. Save the login |
| `f2Win` | Windows sign-in: nothing to save. |
| `f2Sql` | The SQL login is sealed to this PC. It is never shown. |
| `f3h` | 3. Start |
| `f3` | Recording starts. The first numbers arrive in about a minute. |
| `uac` | Windows asks once for administrator rights. Install needs them. |
| `install` | Install |
| `installing` | Installing… |
| `instOk` | Installed. Sample only: nothing was changed. |
| `instAdminTitle` | Administrator rights are needed |
| `instAdmin` | Windows did not allow the change. Nothing was installed. Press Install and choose Yes. |

Style rules for all wording: short sentences, one idea each, active voice, no idioms, the same word for the same thing (sign-in, server, address, certificate, test). Setting names stay exact where an owner must match them in another tool (Encrypt=false, TrustServerCertificate, authSource, replicaSet).

## 5. Routine decisions resolved here (not asked)

- R1: Next without a passing SQL test is allowed after one warning (not a hard block), so a first-time install on a PC where SQL is not ready yet is not stuck. The owner said no Skip button; this keeps one Next.
- R2: SQL shows "Always encrypted." because the code has no off switch (BASELINE section 2). The earlier Encrypt dropdown is removed.
- R3: Database is not a SQL field; Database= in a string is reported as Not used with the reason.
- R4: Several Mongo hosts: the first host is used and the rest are listed as Not used, so a replica set string is never rejected without a reason.
- R5: mongodb+srv and other Mongo sign-in methods are refused with a plain reason.
- R6: Redis keeps its own existing step; this spec does not change it.
- R7: Mongo has no recording choices beyond whole-server scope (BASELINE section 3).
- R8: The sample result bar is prototype-only and is not part of the build.

## 6. Linked decisions

Answered 2026-12-21: paste-string = B (and typed path as an equal choice); sql-default = Standard. Open: see `docs/research/bl-aud-009-decisions.json`.

## 7. Acceptance (the build must pass all of this before the owner sees it)

Visual: Playwright at 1440x900 renders each state in section 3 from the built app; `node tools/prototypes/fidelity.mjs` shows no FAIL against `index.html`; one fresh reviewer compares the two screenshot sets (container, widgets, layout, state).
Behavioural (Playwright, built app): every interaction in section 3; the pasted-string cases in the table below produce exactly these readouts; the password box is empty after every paste; a failed test saves nothing; the Review lists Mongo when Mongo tested OK.
Words: every string in section 4 appears exactly, character for character; no string is added without a spec change.
Security: no secret appears in the DOM, URL, logs or screenshots; a string with Encrypt=false is refused; TrustServerCertificate on another server is refused; certificate-not-checked Mongo shows the warning.
Reachability: the Connect step is reached by clicks from Place a Blackbox (UX pipeline step 11).

Paste cases:
| Input | Expected readout |
|---|---|
| `Server=db01.corp.local,14330;Database=Sales;User Id=svc;Password=x;Encrypt=false;TrustServerCertificate=true;ApplicationIntent=ReadOnly` | Read: server db01.corp.local,14330, SQL login svc. Not used: password, Database, applicationintent. Not allowed: Encrypt=false, TrustServerCertificate (another server) |
| `Server=localhost\SQL01;Integrated Security=SSPI` | Read: server localhost\SQL01, Windows sign-in |
| `mongodb://bob:pw@h1:27017,h2:27017/?replicaSet=rs0&authSource=admin&tls=true&authMechanism=MONGODB-X509` | Read: address h1:27017, sign-in database admin, user bob, encryption on. Not used: other hosts, password, replicaSet. Not allowed: authMechanism |
| `mongodb://u:pw@db2.corp.local:27017/app?tls=true&tlsAllowInvalidCertificates=true` | encryption set to certificate not checked, warning box shown |
| `mongodb://` | The address is empty. Type host:port. |
