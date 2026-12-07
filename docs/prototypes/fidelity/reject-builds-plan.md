# Rejected deviations: plan to make the app match the prototype

Date: 6 Dec 2026. Planner: Opus (read only, nothing built or run except read-only checks of this PC listed in section 0).
Covers FID-9 (DEV-2, DEV-5, DEV-6, LIM-6), FID-10 (DEV-8, LIM-5), FID-13 (LIM-1). Prototype: `web/prototype/blackbox-status-PROTOTYPE.html`.

## 0. What this PC can verify today (read-only checks, 6 Dec)

- `UnravisKeeper` service: **not installed** (`sc query UnravisKeeper` gives 1060). Every keeper hand-over (Redis or Mongo password to the recorder, a saved SQL login to `setup-sql`) answers 503 "needs keeper" here. The Redis *connection list* (`internal/redisconn`) works without the keeper (per-user sealed file).
- Nothing listens on 127.0.0.1:6379, 27017 or 1433. No Memurai, Redis or Mongo service was found.
- `UnravisBlackbox` runs as LocalSystem. `UnravisBlackboxSql` is installed and **stopped**.
- `D:\UnravisBlackbox` grants Users read. `D:\UnravisBlackbox\sql` gives this user "Access is denied". So an unelevated program cannot read anything in the SQL folder.

So: every live step below starts with a precondition check, and the steps marked **blocked** stay unverified until the keeper and Memurai/SQL are running.
Precondition check (PowerShell): `Get-Service UnravisKeeper,UnravisBlackbox,UnravisBlackboxSql,*memurai*,*redis*,*mongo* -ErrorAction SilentlyContinue; Test-NetConnection 127.0.0.1 -Port 6379; Test-NetConnection 127.0.0.1 -Port 1433`.

### A probable live bug found on the way (needed by FID-9)

The app reads the SQL state with an unelevated `unravis-blackbox sql-status --json` (`internal/blackbox/program_sqlstatus.go: askStatusVerb`, `internal/server/blackbox_sqlstatus.go: fillSQL`).
- That verb calls `blackbox.ReadSQLStatus` (`internal/blackbox/server.go: readSQLStatus`), which opens `<folder>\sql\status.json`.
- The folder is locked to SYSTEM, Administrators and the SQL service, so an unelevated read fails and the function returns "off".
- `DescribeSQL` (`internal/blackbox/sqlwords.go`) then answers "waiting" for a running service.

What this breaks:
- The "Recording" card itself is probably fine. It comes from the item's `/status` `sql` block, which the LocalSystem recorder reads (`web/src/lib/blackboxAreas.ts: areaCards`, via `techCards`).
- What breaks is `pc.sqlState` and `pc.sqlReason` while the service runs. A running-but-denied reader never shows "No access", and the reason word (`login`, `rights`) never reaches the app.

It is not proved, because the SQL service is stopped here. W1 fixes it in the same change, and W1's live step proves it.

---

## 1. FID-9: Mongo saved password, SQL login name and SQL sign-in method

### What is true today

| Prototype shows | App today | Why (file:function) |
|---|---|---|
| Mongo: "Saved password kept" and "The saved password is used" when a saved Mongo connection is picked | "Type it again to check the connection" | The limit is in the **app server, not the recorder**. Redis: `internal/server/blackbox_redisaccess.go: readRedisCredential` resolves `savedId` on the server and hands the secret to the keeper. Mongo: `bbMongoCredentialReq` (`blackbox_mongoaccess.go`) has no saved id. The web side follows it: `web/src/lib/blackboxDbChangeWords.ts` (Mongo always `T.retypePassword`) and `blackboxStatusConnection.ts: testConnection` / `saveConnection` (Mongo always sends the typed password). The recorder already takes a Mongo login from the keeper (`cmd/unravis-blackbox/mongopassword.go`). |
| Mongo: change the address and keep the password | Refused with "Type it again" (`saveConnection`, branch `partial === 'address' && pc.mongoHasCredential`) | Correct, and the prototype agrees. The sealed Mongo credential holds its address (`internal/bbmongo/credential.go`, by design: the password can never go to another host). The prototype's `CLRPICK` (line 1046) lists `m-uri`, `m-usr`, `m-auth`, so editing them drops "saved password" there too. No recorder change is needed. |
| SQL whole-connection form after a login was saved: server and login filled in, "Saved password kept" | Empty form, no saved-password words | The login is sealed in `<folder>\sql\login` (`internal/bbsql/loginstore.go: SaveLogin`). Only the SQL service (`cmd/unravis-blackbox/sqlrunner.go: sqlConnFor`) and admins can read it. Nothing reports its server, user or method. |
| SQL "No access": "The login blackbox_reader can sign in but cannot read the health numbers..." | "The login cannot read the health numbers." | Same: the login name is not reported anywhere. |
| SQL card "Windows login." / "Saved SQL login.", screen "the recorder's Windows login" | No method, "Not read" | Same. `setup-sql` returns `loginSaved` only once (`cmd/unravis-blackbox/sqllogin.go: runSetupSQL`), and the app does not keep it. |
| "Passed. Connected as the recorder's Windows login. Read the server version only. Nothing was changed." | "Passed. Connection works." | The this-PC SQL check **connects to nothing**. `internal/server/blackbox_check.go: checkSQLThisPC` reads the recorder's `sql-status` and maps it (`internal/dbcheck/map.go: FromRecorderSQL`). "Connected" and "Read the server version" would both be false. See question Q2. |

### Which channel carries the non-secret facts (decision)

Ruled out:
- **`/status`** is plain HTTP for read-key holders, possibly on another PC. Review C11 allows exactly four SQL fields there (`internal/blackbox/server.go: SQLStatus`).
- **`blackbox.json`** has a strict loader (`config.go`, `DisallowUnknownFields`), so an older recorder would refuse its whole settings file.
- **`<folder>\sql\status.json`** has a strict reader and sits in the locked folder, which unelevated programs cannot read (section 0).
- **The keeper** runs under its own service account (`cmd/unravis-keeper/main.go: realDeps`, `sealedfile.CurrentUser`) and cannot open the recorder's locked folder. Giving it that right would widen the keeper for a display string.

Chosen, following the Mongo precedent M7 (`internal/blackbox/mongostatus.go`: a small public file *beside* the locked folder, closed-set words, flags and times only, **never a user name**):

1. **Recorder sidecar `<folder>\sql-status.json`** (Users can read it, like `mongo-status.json`). The main recorder service writes it. It runs as LocalSystem, so it can read the locked `sql\status.json` and `Lstat` the sealed login. It refreshes once a minute and rewrites only on change or hourly. The elevated `setup-sql`, `set-sql-login`, `clear-sql-login` and `remove-sql` also write it at once, so the app does not wait a minute.
   - Fields: `v`, `state`, `lastOK`, `failures`, `reason`, `code`, `failedAt` (the same closed-set words `sql-status` already prints), `signIn` (`windows` | `sql` | `none`), `loginSavedAt` (modification time of the sealed login, UTC; only with `sql`), `writtenAt`.
   - Never in it: the server name, the login name, the password, a path, error text.
   - The reader is strict (pointer fields, `DisallowUnknownFields`, 4 KiB cap, maximum age), like `readMongoStatus`.
2. **`sql-status --json`** reads the sidecar first, falling back to `ReadSQLStatus` when it is absent, and prints `sql.signIn` and `sql.loginSavedAt`. The app's parse (`bbSQLStatusDoc`) is lenient, so older apps ignore the new fields. This also fixes the probable live bug above.
3. **`setup-sql` answer** adds `loginSavedAt` (a stat after the seal). The app's parse (`internal/blackbox/thispc.go`) is lenient.
4. **The app's own record of what it set up.** A new small per-user sealed file `blackbox-setup.sealed` (`sealedfile.CurrentUser`, in the app's own data folder, never held by the keeper) stores:
   - for SQL: `sqlSignIn` (`windows` or `sql`), `sqlServer`, `sqlLogin`, `sqlSavedID` (the keeper's saved-connection id, if one was used), `sqlLoginSavedAt`;
   - for Mongo: `mongoUser`, `mongoAuthDb`, `mongoSavedAt`.

   It is written after a successful set-up and cleared on "clear login".

   Do **not** add these to `internal/bbsaved`. Its decode is strict (`DisallowUnknownFields`, `bbsaved.go`), so an older app would refuse the whole Blackbox list. In the shared layout the keeper holds that file (`internal/keeper/backend.go`), so a change would also need a keeper version bump.
5. **What the app shows:**
   - Method: always from the recorder (`signIn`). With `windows` the login name is the constant `NT SERVICE\UnravisBlackboxSql`, so nothing is exposed.
   - SQL login name and server: from the app's record, **only** when its `sqlLoginSavedAt` equals the recorder's `loginSavedAt`. If they differ, someone changed it outside this app: the card says "Saved SQL login." with no name, and the form starts empty with "Saved password kept" (the password really is still sealed).
   - Mongo user: the same rule, against a new optional `credentialSavedAt` in `mongo-status.json` (the main recorder already `Lstat`s the credential once a minute, `mongoCredCheckEvery`; `bbmongo.CredentialModTime` exists).

What crosses which boundary:

| Item | Recorder to app | App server to page | Keeper |
|---|---|---|---|
| SQL or Mongo password | never | never | stays in the keeper or the sealed file, as today |
| Sign-in method, saved flag, times | sidecar (local file, closed words) | yes | no change |
| SQL server and login name, Mongo user | never | yes, from the user's own sealed record, after the time match | no change |

**Older recorders (rc.79 and before)** have no sidecar, no `signIn` and no capability word.
- The app shows today's words ("Not read", no name). It does not use its own record there, because nothing can confirm that the record is still true.
- The card offers "Update the recorder to show how it signs in" (the same pattern as `SupportsPerItemChecks`).
- **No too-old gate** is needed, because nothing is refused. No settings key is added, so `DisallowUnknownFields` is not hit.
- New capability word `CapSQLSignInFacts` in `RecorderCapabilities()` (`internal/blackbox/sqlchecks.go`) lets the app tell "old recorder" from "unknown".
- One recorder version bump (the next rc) carries W1.

**Mongo saved-password reuse** is safe in one pass, app side only (W4). The smallest true behaviour equals the prototype:
- A picked saved connection uses its keeper-held password.
- Re-opening the form with the recorder's credential saved shows "Saved password kept".
- Save or Test with nothing changed is a real `checkSaved('mongo')` against the sealed credential.
- Editing the address, user or auth database drops it, as the prototype's `CLRPICK` does.
- TLS is the one gap: `m-tls` is not in `CLRPICK`, but TLS is inside the sealed document. See Q3.

### Two truth traps the work orders must respect

- **DEV-5's sentence** "can sign in but cannot read" is true only for reason `rights` or `query`. For reason `login` the sign-in was refused, and for a stopped service nothing was tried (`sqlwords.go: DescribeSQL` sets `needs-grant` for all three). Gate the sentence on the reason word, never on `needs-grant`, or this repeats the DEV-15 bug in `map.go: FromRecorderSQL`.
- **DEV-6's "Passed" line** cannot say "Connected" or "Read the server version" while `checkSQLThisPC` only reads recorder status (Q2).

### Work orders

**W1. Recorder: SQL sidecar, sign-in facts, Mongo saved-at.** Opus (security: a new file readable by Users, and elevated verbs write it). Size M.
- Goal: the SQL state, reason, sign-in method and login time reach an unelevated reader, with no name or secret.
- Files:
  - new `internal/blackbox/sqlpublic.go`: `SQLPublic` type, `WriteSQLPublic`, `ReadSQLPublic` (copy the `mongostatus.go` write and read rules).
  - The main service loop that writes `mongo-status.json`: add the SQL writer next to it.
  - `cmd/unravis-blackbox/sqllogin.go`: `runSetupSQL`, `runSetSQLLogin`, `runClearSQLLogin`; also `RemoveSQL` in `internal/blackbox/sqlservice.go`.
  - `cmd/unravis-blackbox/main.go` (case `sql-status`) and `statuscmd.go: describeSQLForStatus`: read the sidecar first.
  - `internal/blackbox/sqlchecks.go: RecorderCapabilities`.
  - `internal/blackbox/mongostatus.go`: optional `credentialSavedAt` (pointer field, so an older file still reads).
- Tests:
  - The sidecar never contains the server, login or password (fuzz with a login named like a password).
  - The reader refuses unknown fields, more than 4 KiB, a stale file, an unknown `signIn` word.
  - `sql-status.json` is never listed or served on plain HTTP: `/files/sql-status.json` gives 404 (`ValidFileName` allows only recording names, `server.go: handleFile`), and `/files` does not list it.
  - It is not copied into a pack, a support bundle or a status snapshot (tests over `pack.go`, `bundle.go`, `snapshot.go`).
  - `setup-sql` with Windows sign-in writes `windows` and no time; with a SQL login it writes `sql` and the same time it prints.
  - `clear-sql-login` writes `windows`; `remove-sql` writes `none`.
  - `sql-status` falls back when there is no sidecar.
  - The words lint (`words_lint_test.go`) passes.
  - A footprint test: one `Lstat` a minute, no rewrite without a change (owner rule "footprint negligible").
- Live:
  - After the update, unelevated `unravis-blackbox sql-status --json` shows `signIn` and the real state.
  - `Get-Content D:\UnravisBlackbox\sql-status.json` holds no name.
  - **Blocked** for "Recording" until the SQL service runs.

**W2. App server: carry the facts, keep the set-up record.** Sonnet. Size M. Needs W1 for the recorder fields; the record part can start at once.
- Files:
  - `internal/server/blackbox_sqlstatus.go`: `bbSQLStatusDoc` and `fillSQL` read `signIn` and `loginSavedAt`, checked against closed lists.
  - `internal/server/blackbox.go: bbThisPC`: new fields `SQLSignIn`, `SQLLogin`, `SQLServer`, `SQLSignInFrom` (`recorder` | `app` | ""), `MongoUser`.
  - `internal/blackbox/thispc.go: SQLSetupOutcome` gets `LoginSavedAt`.
  - `internal/server/blackbox_sqlsetup.go`: `bbSQLSetup` writes the record after success, `bbSQLClearLogin` clears it.
  - `blackbox_mongoaccess.go: bbMongoCredential` writes the Mongo record.
  - new `internal/server/blackbox_setuprecord.go`: the per-user sealed record (read, write, clear), with the same sealing as `internal/redisconn`.
- Tests:
  - The name is served only when the times match.
  - A changed time gives no name.
  - An old recorder with no field gives no name and no method, even when a record exists.
  - A demo-mode record is never written.
  - A missing or damaged record file is treated as "no record", never as an error page.
  - No password field anywhere in the this-PC JSON (a test over the marshalled bytes).
- Live: after a Windows-login set-up on this PC, `GET /api/blackbox` (this PC) shows `sqlSignIn: "windows"`. **Blocked** for a SQL login set-up until the keeper is installed, or with a typed login (no keeper needed for typed logins).

**W3. Web: SQL words on card, screen, form and "No access".** Sonnet. Size M. Needs W2.
- Files:
  - `web/src/lib/blackboxAreas.ts` (card line "Windows login. " / "Saved SQL login. ").
  - `web/src/lib/blackboxSql.ts` and `blackboxSqlNames.ts` (method words).
  - `web/src/lib/blackboxStatusConnection.ts` (SQL draft pre-fills server, login and method from `pc`; `savedPassword` is true when the method is `sql`).
  - `BlackboxStatusSqlSetup.svelte`.
  - `web/src/lib/copy/blackboxConnectionCopy.ts`, `blackboxDetailCopy.ts`.
  - `blackboxStatusGuide.ts`: the "No access" sentence names the login only for reason `rights` or `query`.
- Save with the saved password and an unchanged server and login:
  - With `sqlSavedID`: the existing saved-login hand-over (`bbSQLSetup`, mode login with `savedId`). This also covers a trust change.
  - Without it: Save is a `checkSaved('sql')` and changes nothing.
  - Editing server or login drops the saved password (`fresh`), as the prototype does.
- Tests: unit tests in `web/tests/blackbox.status.*.test.cjs` for each of `windows`, `sql`+match, `sql`+mismatch, old recorder+record, old recorder+none, reason `login` (generic sentence) and reason `rights` (named sentence).
- Live: on this PC (Windows login) the card reads "Windows login. Reads the basic health numbers." once SQL runs. **Blocked** until the SQL service runs. The SQL-login path is **blocked** without a SQL login to test with.

**W4. Mongo saved-connection id (app server + web).** Opus review of the route, Sonnet to build. Size S to M. Independent of W1 and W2, except that the user-name pre-fill needs W2.
- Files:
  - `internal/server/blackbox_mongoaccess.go`: `bbMongoCredentialReq.SavedID`; `readMongoCredential` resolves it through the Mongo saved store (`internal/keeper/stores.go: MongoStore.Resolve` in the keeper layout, `internal/history: Service.Resolve` per user).
    - Refuse `savedId` together with a user or password.
    - Refuse before any hand-over: `mongodb+srv://`, a seed list with more than one host, and any host that fails `mongoThisPC`. So a local first host cannot hide a remote second one.
    - Then build the address from that one host and port, and use the existing keeper hand-over.
  - `web/src/lib/blackboxStatusConnection.ts`: `testConnection` sends `savedConnectionId` when picked with no typed password; `saveConnection` sends `savedId`; re-open with `pc.mongoHasCredential` sets `savedPassword`; nothing changed means `checkSaved('mongo')`.
  - `web/src/lib/blackboxDbChangeWords.ts`: Mongo with `savedPassword` uses `T.keptPassword`.
  - `BlackboxStatusDbChange.svelte`: the Mongo password placeholder `T.keepPassword`, as Redis has.
- Tests:
  - A remote saved URI is refused before any hand-over, and so are `mongodb+srv://` and `mongodb://localhost:27017,db2:27017`.
  - `savedId` plus a password gives 400.
  - The answers never hold the password (marshal check).
  - Unit tests for the words.
  - The e2e spec `blackbox-status-redis.spec.ts` gets a Mongo twin.
- Live: **blocked** here (no keeper, no Mongo). When both exist: pick a saved local Mongo connection, the form says "Saved password kept", Save, `mongo-status` shows `ok`.

**W5. "Passed" line after Check connection (SQL, this PC).** Sonnet. Size S. Needs Q2 and W2.
- Files: `web/src/lib/blackboxStatusRun.svelte.ts` (the `kind === 'sql'` words), the copy file, and the prototype line 1342 (if Q2 is B).
- Test: the line names the method from `pc` and the time of `lastOK`.

**W6. Gate and backlog.** Haiku. Size S. Last.
- Remove DEV-2, DEV-5, DEV-6 and LIM-6 from `tools/prototypes/gates/blackbox-status/deviations.mjs`.
- Give `built-fixtures.mjs` the new this-PC fields (SQL login fixture `blackbox_reader`, `loginSavedAt` match).
- Narrow DEV-13 if needed.
- Run the gate slice `--fixture who=pc`.

---

## 2. FID-10: "Text of the heaviest queries" (security review)

### What exactly is recorded and where

- **What:** `bbsql` sampler `bb:qtext` (`internal/bbsql/extras_qtext.go`).
  - Every 5 minutes it takes the text of the top 40 statements by CPU from `sys.dm_exec_query_stats` / `sys.dm_exec_sql_text`.
  - Each text goes through `querytext.Scrub` (`internal/querytext/querytext.go`):
    - a statement with a credential word (password, login, user, secret, token, key, certificate, linked server and more) is withheld whole;
    - comments are dropped;
    - every literal (strings, numbers, hex, quoted identifiers, money) becomes `?`;
    - `secretscrub.Mask` runs as a second net;
    - the input is cut to 64 KiB and the output to the cap (100 to 4,000 characters, default 1,000);
    - an unclosed literal fails closed.
  - A hash is re-sent at most once in 6 hours.
- **What still shows:** table, column, procedure and database names, and the shape of the query. The catalogue sentence says so (`internal/blackbox/items/catalog.json`, item `qtext`).
- **Where it is stored:** `<folder>\sql\bb-sqlq-<hour>.ndjson` (`internal/bbsql/runner.go: TextSamplePath`). This is the locked folder: SYSTEM, Administrators, and the SQL service account.
- **Who can read it:**
  - Server admins can read the file.
  - **Nothing in Unravis reads it.**
    - `/sql/files/` serves only `bb-sql-` names (`internal/blackbox/server.go: handleSQLFile`, `ValidSQLFileName`).
    - No app code reads `q_text` (grep: only `bbsql` itself).
    - The support bundle leaves out SQL service files (`internal/blackbox/bundle.go`).
    - Case files, exports, MCP, Code mode, snapshots and the CLI do not read it.
- **Logs:** the runner logs codes and kinds only (`extras.go`, `r.logf` lines). No statement text.
- **Retention:** the same hourly rotation as the numbers (`runner.go: rotate`, `sampleFileHour` covers both prefixes), so `keepDays`.
  - Unticking stops new text, but old files stay until they age out.
  - Whether `RemoveSQL` deletes the folder is not verified; W9 checks it.
- **Already reachable today:** the Place a Blackbox pop-up, a hand-edited settings file and `apply` can switch it on. The refusal in `internal/server/blackbox_record.go` (the `QueryTextID` loop in the plan step) blocks only the status screen and its CLI/MCP twins.

### A silent no-op found (must be fixed in the build)

`Config.SQLQueryText()` (`internal/blackbox/config.go`) keeps text only with profile `deep`.
- The web patch (`web/src/lib/blackboxChecks.ts`, SQL branch) writes `{ profile: <base>, queryText }` or `{ profile: <base>, checks, queryText }`.
- So text ticked on a Standard or Everything base, or on Custom from those, **shows as ticked and records nothing**.
- The prototype lets `qtext` be ticked on any base, needing only `qhash` (`DEPS`, line 523).
- The server side `internal/blackbox/items/patch.go` never writes `queryText` at all.

### Verdict: **safe with these controls**

1. Allowed for a recorder on **this PC** and for a remote recorder through the same `apply` path. Both already accept the setting.
2. **Consent in the request.** The record route accepts the `qtext` tick only with `confirmQueryText: true`. The page sends it only after the person read the catalogue sentence in a confirm step ("Query text can show what people searched for or typed. Unravis removes values, comments and anything that looks like a password. Table and column names still show.") and pressed "Keep query text".
3. **Size** is one of 500, 1000, 2000, 4000 (prototype `p-size`), checked on the server against `querytext.MinMaxChars` and `MaxMaxChars`.
4. **Profile fix, on the recorder side.**
   - `Config.SQLQueryText()` becomes: on when `queryText` is set and either the profile is Deep or `qhash` is in `SQLEffectiveExtras()`. `sqlrunner.go: sqlQueryTextChars` already requires `qhash`.
   - `configchange.go` (`OpSQLQueryText`) stops refusing a non-Deep profile.
   - The new rc reports capability `CapSQLTextAnyBase`. For a recorder without it, the app refuses a non-Deep base with "Update the recorder first" and writes nothing.
   - Rejected alternative: relabelling the base as Deep. Its only side effect is the text gate (with `checks` present, `SQLEffectiveExtras` and `SQLHostLogs` use the list). But the panel would then read the base back as "Deep" when the person picked Standard, which is a visible untruth.
5. **Audit line:** `h.event("blackbox_query_text", "on"/"off", "size", n)`. Never any text.
6. **Untick wipes old text** (recorder: the SQL service deletes `bb-sqlq-*` at start when text is off), with capability word `CapSQLTextPurge`. With an older recorder the untick words say "Text already kept stays until it is older than N days."
7. **MCP and Code mode** may not switch it on. The CLI may, with `--yes` and the same confirm flag (Q5).
8. **No reader is added in this item.** Showing the text in the app is a separate item that would need its own review (the text would then leave the locked folder).

Residual risk, stated plainly: names of tables, columns and procedures can be sensitive (for example a table per customer). A literal the scrubber misreads would leak only in a rare grammar; it fails closed on unclosed quotes. The exposure stays server admins only.

### Work orders

**W7. Server: lift the refusal with the controls.** Opus. Size M. Needs W9 (the recorder gate). W8 is built alongside it against the same request shape.
- Files:
  - `internal/server/blackbox_record.go` (the plan step that refuses `QueryTextID`; accept it with `confirmQueryText` and `textSize`; the capability check; the audit event).
  - `internal/blackbox/items/patch.go` and `selection.go` (carry `QueryText` and `TextSize`; keep the person's base).
  - The CLI twin `unravis blackbox record set` (`commands.golden`): add `--query-text-size N` and `--confirm-query-text`, with the existing `--yes`.
  - MCP `blackbox_set_record` and Code mode `unravis.blackbox_set_record`: refuse a `qtext` tick with a fixed sentence (Q5).
- Tests:
  - Refused without `confirmQueryText`.
  - Refused with a size outside the list.
  - A non-Deep base is refused for a recorder without `CapSQLTextAnyBase`.
  - Standard plus qhash plus qtext keeps `profile: "standard"` with the checks list, and `Config.SQLQueryText()` on the result is `true, n` (with W9).
  - Untick writes `queryText: false`.
  - The MCP refusal.
  - The event holds no text.

**W8. Web: tickable row, size, consent, wizard fix.** Sonnet. Size S to M. Can run alongside W7, behind the same API.
- Files:
  - `web/src/components/BlackboxStatusRecordRows.svelte` (enable the box, show "Longest text kept per query").
  - `web/src/lib/blackboxChecks.ts` (the SQL patch rule above, used by both the wizard and the status screen).
  - `web/src/lib/copy/blackboxChecksCopy.ts` (drop "This one is changed in the Place a Blackbox pop-up...", add the confirm words and "Query text is now recorded.").
  - `web/src/components/blackboxChecks/CheckPicker.svelte`.
- Tests: unit tests for the patch on each base; an e2e test for tick, confirm, save and untick.
- Live: this PC, SQL service running. Tick, confirm and Save; `blackbox.json` then has `profile: "deep"` and `queryText: true` (read it through `unravis-blackbox status` or the settings screen). After 5 minutes, as admin, a `bb-sqlq-` file exists and holds `?` where values were. **Blocked** until the SQL service runs.

**W9. Recorder: text on any base with qhash; wipe text on untick; check `RemoveSQL`.** Opus (it changes what is collected and deletes files). Size S to M. Part of the same rc as W1.
- Files:
  - `internal/blackbox/config.go: SQLQueryText` and `configchange.go` (`OpSQLQueryText`), as in control 4.
  - `cmd/unravis-blackbox/sqlrunner.go`: at start, `sqlQueryTextChars == 0` means removing `bb-sqlq-*` in the folder, names matched exactly, links never followed (as `SweepSQLLoginFiles` does).
  - `internal/blackbox/sqlservice.go: RemoveSQL`: prove it removes the folder, or add it.
  - `RecorderCapabilities`: `CapSQLTextAnyBase`, `CapSQLTextPurge`.
- Tests:
  - Standard plus checks with `qhash` plus `queryText` gives text on; without `qhash` it stays off.
  - Only `bb-sqlq-<valid hour>.ndjson` is removed; a junction or link is skipped; `bb-sql-` files stay.

**W10. Gate.** Haiku. Size S. Last. Remove DEV-8 and LIM-5; add the confirm step to the gate's form scripts.

---

## 3. FID-13: the case screen "add Redis"

### What is true today

Most of it is **already built** (the BBST-8 line "there is no Redis connection store or API" is stale).
- New case: `web/src/components/Landing.svelte` leads to `sourcewiz/SourceStep.svelte`.
- Existing case: `sources/SourcesHub.svelte` leads to `sourcewiz/AddSourcesFlow.svelte`.
- On the Redis tile both show `wizard/ReachableCheck.svelte` (kind `redis`), which:
  - adds the address to the case (`wizardSources.svelte.ts: addByAddress`, with a reachability check);
  - saves user, password and name to the same Redis list the Blackbox picker uses (`wizardRedisSave.ts: redisSaveInput`, then `api.saveRedisConnection`, then `internal/server/redisconn.go: saveRedisConnection`, then `internal/redisconn`; the password is sealed and never returned);
  - for a local Redis, offers "Use it for recording" (`recorderHandoff.savedRedis`, which `BlackboxPanel.svelte` opens as the Redis whole-connection screen with the saved connection picked).
- `wizard/SourceGallery.svelte` also uses it, but nothing imports `SourceGallery` (dead code).

The real gaps:

| Prototype (`renderCase`, `cwSave`, `cwNext`) | Built |
|---|---|
| "What do you want to add?" tiles; only Redis is live, Mongo and SQL say "Not in this proposal" | Real tiles for every source (Mongo and SQL work) |
| One card: Server, Port, User name (optional), Password (optional), Name (optional), "Save connection" | One address field ("host:port"), then user, password and name; the button is "Check and add" |
| Always saves to the list; says "Saved X. Not tested yet. Next you can use it for recording." | Saves to the list only when a user, password or name was typed; checks that the port answers; says reached or not reached |
| "Use it for recording" for any host | Only for a local host (the recorder reads Redis on this PC only, `blackbox_redisaccess.go`) |
| A gate state | The gate has no built `case` container (`tools/prototypes/gates/blackbox-status/index.mjs: containers.built`), so all case states are LIM-1 |

### Work orders

**W11. Case Redis card to the prototype's shape.** Sonnet. Size M.
- Files: `web/src/components/wizard/ReachableCheck.svelte` (split into a Redis card component `wizard/RedisCaseCard.svelte`, keeping SQL on the address field); `web/src/lib/wizardRedisSave.ts`; `web/src/lib/copy/wizardSourcesCopy.ts` (prototype labels and hints, `cw-*` ids for the gate); delete `wizard/SourceGallery.svelte` (dead).
- Server and Port are separate fields (placeholder 127.0.0.1, port 6379), with the prototype's checks ("Type the server name, with no spaces.", "Type a port from 1 to 65535.", "A user name needs a password...").
- "Save connection" always saves to the list (`rememberPassword` only when a password was typed). It then adds the address to the case and shows the result.
- Keep the reachability result (Q6).
- "Use it for recording" stays local only. For another host it says "The Blackbox reads Redis on this PC only." (Q6).
- Tests: unit tests for `redisSaveInput` (always saves now, validation, same host, port and user updates the same entry as the prototype's `same`); an e2e test for save, then "Use it for recording" opening the Redis screen with the connection picked; a test that the password field is cleared after a save and never appears in a response.
- Live (read-only against the real Memurai):
  1. Precondition check from section 0. **Blocked today**: nothing listens on 6379.
  2. When Memurai runs: new case, Redis tile, Server 127.0.0.1, Port 6379, password if Memurai has one, Name "This PC (Memurai)", then Save connection.
  3. `unravis connections list` shows it (no password).
  4. The case's sources show `127.0.0.1:6379`.
  5. "Use it for recording" opens Blackbox, Redis, with it picked; Check connection gives Passed (a read-only `PING`/`INFO` by the app).
  6. Saving it to the recorder with a password needs the keeper: **blocked** until the keeper is installed. A Memurai with no password works without it.

**W12. Gate: exercise the case screen.** Haiku (Sonnet if the route stubbing is fiddly). Size S. Needs W11.
- Files: `tools/prototypes/gates/blackbox-status/index.mjs` (`containers.built` gets `case`, title `#cwh`, body and footer selectors on the new card); `built-fixtures.mjs` (route to Landing, Redis tile; stub `GET/POST /api/redis-connections` and the source add); remove LIM-1 from `deviations.mjs`.
- Then a DEV, if nachi picks B in Q6, for the tiles and the reach line.

**W13. Parity.** Sonnet. Size S. Alongside W11.
- PR `## Parity` section, using `docs/research/ui-parity-gaps.md` rows 3, 33a and 41:
  - Listing: `unravis connections list` and MCP `connections_list` (built).
  - Saving a Redis connection with a password: **by design** UI only (row 33a: `save` is a refusal, the window owns the credential).
  - Adding the address to a case: a new CLI `unravis cases sources add-address --case <id> --kind redis --address host:port --yes` (no secret).
  - MCP and Code mode: by design no (they do not write to cases).

---

## 4. Dependency graph and order

```
W1 recorder sidecar (Opus) ──► W2 app server facts+record ──► W3 SQL words ──► W6 gate (FID-9)
                                         │                └► W5 "Passed" line (after Q2)
W4 Mongo saved id (Opus review) ─────────┘ (user pre-fill only)   ──► W6
W9 recorder text gate+wipe (Opus) ──► W7 server lift refusal (Opus) ──► W10 gate (FID-10)
                                        W8 web row+patch (built alongside W7) ──┘
W11 case Redis card ──► W12 gate (FID-13)
W13 parity (with W11)
```

Order:
1. Start at once and in parallel: W1 + W9 (one recorder rc), W4, W8, W11 + W13. Then W2, W7, W3, W5, W12.
2. Gate packets last: W6, W10, W12 in one slice run.
3. Live checks run after the rc is installed on this PC with the keeper, Memurai and the SQL service present.
4. Tick FID-9, FID-10 and FID-13 only after the live steps pass.

New backlog items for the parent to add (not added here, read-only):
- the unelevated SQL status read (section 0);
- `SourceGallery.svelte` is dead;
- BBST-8 text is stale;
- DEV-15's `map.go` mapping of `needs-grant` + `login` (already in the judgments).

## 5. Questions for nachi (only real judgment calls)

- **Q1. May the SQL login name sit in a file any Windows user on the server can read?**
  - (a) No, as today's M7 rule says for Mongo. The name comes from this app's own record and shows only when it matches. A login set up outside this app shows "Saved SQL login." with no name.
  - (b) Yes, the sidecar carries it. It then shows for every user and after a reinstall.
  - **Recommend (a).**
- **Q2. The "Passed" line for SQL on this PC.** The check reads the recorder's last result; it does not connect.
  - (A) Make the check real: the SQL service would connect on request. That is a recorder change, size L.
  - (B) Change the prototype's line to the truth: "Passed. The recorder signs in with its Windows login. Its last read worked at 10:42. Nothing was changed."
  - **Recommend (B).**
- **Q3. Mongo TLS with a saved password.** TLS is sealed with the password.
  - (a) Editing TLS also drops "Saved password kept" (the prototype adds `m-tls` to `CLRPICK`).
  - (b) A recorder verb that re-seals with a new TLS setting.
  - **Recommend (a).**
- **Q4. Untick query text: wipe what was kept, or let it age out?** **Recommend wipe (W9).**
- **Q5. Who may switch on query text?** The window and the CLI with `--yes`, but not MCP or Code mode (an AI tool should not start keeping what people typed). **Recommend yes, as stated.**
- **Q6. Case screen differences where the app is truer.**
  - (i) The real tiles for Mongo and SQL.
  - (ii) The "port answered or not" line next to "Not tested yet".
  - (iii) "Use it for recording" only for this PC.
  - **Recommend B (update the prototype) for all three**, and A (change the app) for the card's fields, labels, button and always-save.

## 6. Risk

- **FID-9: medium.** One recorder rc, a new file that Users can read (kept to closed-set words), and a sealed-record match that can only hide a name, never show a wrong one.
  - It also fixes what looks like a real SQL status bug, which changes what the SQL card says on live data. Check that first on this PC.
  - The Mongo part is low risk and app only.
- **FID-10: medium-low.** The text never leaves the locked folder, and nothing new reads it.
  - The real risk is the silent no-op that exists today: people believe text is kept when it is not. Fixing it means text really starts being kept, so the confirm step must ship with it.
- **FID-13: low.** The flow exists; this is reshaping and gate wiring.
  - Live proof waits on Memurai running, and on the keeper for a password-protected Redis.
- **Overall estimate:** 13 packets. Four use Opus: W1, W7 and W9 are built by Opus, and W4 is built by Sonnet with an Opus review. Two to three working days of hub time.
- **Live verification** of the SQL and Mongo paths is blocked on this PC until the keeper is installed and SQL, Mongo and Memurai run.
