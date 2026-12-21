# Baseline: the real Place a Blackbox wizard and its connection options

> Correction 2026-12-21 (spec v1.1): the real wizard is a centred 680px pop-up with a circle rail and 8 or 9 steps (Name, Where, Record, SQL, Redis, Watch, Keep, Folder, Review), built in WizardDialog.svelte and BlackboxPlaceWizard.svelte. The P9 screenshots (right drawer, 4 steps) are an older wizard. The SQL step has no login; MongoDB has only a note saying it is set up after placing (`mongoLater`, blackboxWhyCopy.ts). See SPEC.md section 0.
>
> Trust certificate: today the code blocks it for any server that is not this PC (login.go `CheckTarget`, `errTrustNotThisPC`, BBC-06). The owner allowed it for another SQL server on 2026-12-21; SPEC.md section 2 lists the Go change.

Date 2026-12-21, from origin/develop. Every row says where it lives. "Not supported" means the code has no such option, so the prototype must not offer it.

## 1. The wizard today

Steps (web/src/lib/blackboxWizard.ts `steps()`, line 98): name, where, record, sql, redis, watch, keep, folder, review. The `sql` and `redis` steps show only on the pack path or when that product was seen on this PC.

| Step | File | What it does |
|---|---|---|
| name | components/blackboxWizard/StepName.svelte | name the Blackbox |
| where | StepWhere.svelte | this PC or a pack for another PC (`Where = 'pc' or 'pack'`) |
| record | StepRecord.svelte | interval and collectors |
| sql | StepSql.svelte (21 lines) | What to record picker (`WizardPick`) and a check (`SetupCheck`). **No server, login or password is typed here.** |
| redis | StepRedis.svelte (32 lines) | same pattern for Redis |
| watch, keep, folder | StepWatch, StepKeep, StepFolder | targets, how long to keep, folder |
| review | StepReview.svelte | summary, Install |
| result | ResultView.svelte | placed, pack ready, failed, partly done |

**Gap this work closes (BL-AUD-009):** there is no MongoDB step at all, and the SQL step cannot take a server or login. Connections live only in separate pop-ups on the status screen: `BlackboxStatusSqlSetup.svelte` (grant script, version choice), `BlackboxMongoConnect.svelte` (Mongo login pop-up, 440 lines), `BlackboxRedisConnect.svelte`, copy in `lib/copy/blackboxConnectionCopy.ts`, `blackboxMongoConnectCopy.ts`, `blackboxChecksCopy.ts`.

## 2. SQL Server: what the Go side really supports

| Item | Fact | Where |
|---|---|---|
| Server | host, or host\instance, optional `lpc:`; remote check `ThisPCServer` | internal/bbsql/conn.go 70-135 |
| Port | local server only, 1 to 65535, never with an instance (a named instance finds its port through SQL Browser); a remote server keeps the port in its own name (`host,port`) | conn.go 144-150, `validatePort` 227 |
| Sign-in | Windows sign-in (service account) or a stored SQL login. A SQL login is required for a server on another machine | conn.go 162-164 |
| Windows identity | the SQL service `UnravisBlackboxSql` runs under its own virtual account, shown as `NT SERVICE\UnravisBlackboxSql`; the owner runs a grant in SSMS; the Blackbox never runs it | cmd/unravis-blackbox/helptext.go 40-46 |
| Encryption | **always on** (`q.Set("encrypt","true")`). There is no encrypt-off or optional mode for SQL | conn.go 297 |
| TrustServerCertificate | honoured only with a SQL login and no trust anchor; an explicit owner choice; written to the audit log | conn.go 165-170 |
| Certificate pin | `ServerCertificate` = absolute PEM path, byte-pinned | conn.go 151-155 |
| CA chain | `Certificate` = CA PEM path plus `HostNameInCertificate`; exclusive with the pin | conn.go 156-161, 173-176 |
| Database name | **no field**. Recording is server-wide | ConnConfig has none |
| ApplicationIntent, MultiSubnetFailover, timeouts | not supported | ConnConfig |
| Commands | `install-sql` (service stopped, prints grant), `enable-sql`, `set-sql-login` (stdin JSON server, user, password, trustServerCertificate), `setup-sql` (install if needed, save login, start: one elevated call), `clear-sql-login`, `remove-sql`, `sql-fetch-cert`, `sql-revoke-script`, `sql-status` | helptext.go 19-85 |
| Secrets | login sealed (DPAPI) in the locked SQL folder; never in settings, packs, logs; a failed test saves nothing | BL-548 |
| App routes | `POST /api/blackbox/this-pc/sql/setup`, `/sql/login/clear`; keeper op `sql.loginfile` | BL-549 |

## 3. MongoDB: what the Go side really supports

| Item | Fact | Where |
|---|---|---|
| Address | `host:port`, no user or password inside | helptext.go 149, bbmongo/address.go |
| Sign-in (auth) database | `--auth-db`, default `admin` (`DefaultAuthDB`). It says where the user lives, not what is recorded | credential.go 39-40, 72, client.go 102-111 |
| Identity | the typed user and password (SCRAM), sealed; no X.509 or other mechanism | credential.go, set-mongo-credentials |
| Encryption | `--mongo-tls` off (default) / system / custom / insecure | credential.go 30-33 |
| CA file | PEM, only with `custom`, read by an administrator action and kept in the sealed login | helptext.go 160-163 |
| Remote server | `--accept-remote` accepts the warning and pins that exact address; off and insecure also pin the IPv4 address; for a remote server `--mongo-tls off` must be typed on purpose | helptext.go 150-155 |
| Test only | `--test-only` tests the login without saving | helptext.go 156 |
| Recording scope | whole server: `serverStatus`-type health, `listDatabases` with `nameOnly`, and a profiler entry **count** per database (no documents). Allow-listed commands only. No per-collection or per-database choice | bbmongo/client.go 170-185, privileges.go 20-24, 268; allow.go |
| Not supported | `mongodb+srv`, several hosts, replicaSet, directConnection, readPreference, other auth mechanisms, a default database | credential.go (one address) |

## 4. Wording baseline (existing, reused)

`blackboxConnectionCopy.ts`: "Trust server certificate (this PC only)", "Encryption", "Off (this server does not use TLS)", "On, checked with this PC's trust list", "On, with my company's certificate file (CA file)", "On, without checking the certificate (advanced)", "Use the CA file (ca.pem), never the server's key file", "This choice is written to the audit log." `blackboxChecksCopy.ts` has the counters/checks/load gloss and the `certificate`, `tls`, `permission_missing` outcomes.

**Correction found by this baseline:** an earlier prototype showed an Encrypt dropdown (Mandatory/Optional/Strict) for SQL. The SQL connection has no such setting. `blackboxConnectionCopy.ts` line 37 belongs to the saved-connection check, not to the recorder login. Spec v1 shows "Always encrypted" for SQL.

## 5. Approved rulings and owner answers that bind this spec

- Desktop only; one standalone HTML file; beginner-friendly plain copy; Unravis brand tokens (web/src/brand/tokens.css); outline = press me, sticker = information, solid accent only for the one primary action (memory: unravis-brand-reference, wireframe-owner-rulings-oct27, ui-copy-beginner-friendly).
- Import-popup rulings (import-popup-decisions-nov5): one popup flow, plain steps, nothing silent.
- Owner 2026-11-23 (BL-AUD-009): connection strings are the highest priority inside the install wizard; collect-everything for SQL shown as an install flow.
- Owner 2026-12-21: both typed and pasted paths, first class and switchable; a password is never copied from a string; SQL default is Standard with Everything one click away.
- Server field is never locked (2026-12-17, Redis ruling): warn, do not lock.
- A panel opened by a button has a visible close and closes on Esc (known confusion 2026-12-17).

## 6. Supported versus not

Supported and shown: server, local port, Windows or SQL login, always-on encryption, certificate pin or CA plus certificate name, trust-certificate (SQL login, this PC), Mongo address, sign-in database, user, password, four TLS modes, CA file, remote accept, test-only, profile Standard/Everything/Deep.
Not supported and therefore never offered: SQL database name, encrypt off, ApplicationIntent and similar, Mongo +srv, several hosts, replica set, X.509, per-database or per-collection scope.
