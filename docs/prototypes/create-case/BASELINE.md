# Create-case baseline (real app, 2026-12-21)

Source: `develop` at the branch point of claude/proto-bl-aud-005. Paths are under `web/src/`. Verified by reading code, not by running the packaged app. Not traced in this packet: the Go handlers behind each call (only route names were listed), and the live behaviour of discovery on a real PC.

## Where it lives in the shell
- Start screen button `onCreate` -> `Landing.svelte:51`; the wizard is drawn in the main stage, not a pop-up. Header stays (`AppHeader.svelte`: Home, Case home, drawers).
- Master key must be set first (`openKeySetup`, `Landing.svelte`); this journey assumes it is set.
- After "Create case": `openCreated` -> `openCreatedCase(id)` (`appState.svelte.ts:1063`) loads the case and its sources; buttons Open the timeline, Open the case, Add more files (`Landing.svelte:34`, `CreateProgress.svelte`).
- Place a Blackbox is a separate pop-up (`BlackboxPlaceWizard.svelte`, from `BlackboxPanel.svelte`). Create-case reaches databases through the same forms (`SqlServerForm`, `MongoConnectFields`/`MongoClassify`, `RedisCaseCard`); `BlackboxChangeStep.svelte` reuses SQL and Redis steps. A Blackbox records on the server; create-case reads this PC or connects by address. They share form wording but not purpose.

## Steps (CreateWizard.svelte; steps list in lib/wizardFlow.ts)
1. Name (`CreateWizard.svelte`, copy `lib/copy/wizardCopy.ts:12-45`): Case name (2 to 80, `TITLE_PROBLEM_TEXT`: empty, too-short, too-long, bad-characters), Environments (optional, comma list, chips, de-duplicated by lower case, `ENV_FIELD_MAX`), own case key toggle (`lib/copy/caseKeyCopy.ts`: key at least 12, repeat, mismatch, "A lost key cannot be recovered"). Next blocked line beside the button. Enter in the name field goes Next. Draft is kept for reload (never key, password or source). Leave asks first when dirty (`leaveAsk*`). "Start over" asks (`WIZ.guard`).
2. Sources (`wizard/SourceGallery.svelte:89-210`, copy `lib/copy/wizardSourcesCopy.ts`, `discoverCopy.ts`): scan of this PC (loading, nothing found, unavailable + retry, stale, found groups Web server, Windows, App logs, Databases, Live; chips Needs administrator, Large, Ready, Partly ready, Cannot test yet, Failed; gaps list). Buttons: Connect to MongoDB, SQL Server by address, Redis by address, Add files. Chosen list "Your sources" with Remove. Limit 200 sources.
3. Review (`wizard/ReviewStep.svelte:77-169`, `wizardCreateCopy.ts:13-99`): summary (name, environments, key), source rows with tag line and what happens, file pickers for file sources, Computers (host and time zone per file, `HOSTS_TEXT` `wizardCreateCopy.ts:236-246`), window "How far back to read the logs of this computer", notice tick, duplicate-name note, no-audit-source note. Blockers: notice, files, zone, scan stale or busy, hosts picking. Button Create case / Create empty case / Creating.
4. Progress and result (`wizard/CreateProgress.svelte:136-200`): steps Make the case, Save the environment names, Save the source names, imports; table File, Type, Result (Used, Partly used, Rejected, Reading, Waiting), Why; per-row Try again / Leave this file out; Try the failed files again, Remove rejected files; Open the timeline, Open the case, Add more files. Failure texts `failureText(...)` (`wizardCreateCopy.ts:147-170`): unreachable, locked master key, window problems.

## Database forms as they are today
- SQL Server (`SqlServerForm.svelte:119-194`): Server name; Authentication (SQL Server Authentication, Windows Authentication); Encrypt (Mandatory, Optional, Strict); Trust server certificate; User name, Password (SQL auth only); Remember password; Database (optional; list after test, or typed); Connection name; Test and list databases; Add and keep details; saved list "Kept before" with Use and remove. NO connection-string field. NO separate port/instance box (server name takes `host,port` and `host\instance`). Failure line shows the server message.
- MongoDB (`MongoConnectFields.svelte:65-108`, `MongoClassify.svelte`): Connection address (a URI, may carry user and password), User name, Password (show/hide), More options: Encryption and server trust (5 modes + CA file .pem/.crt, 256 KiB, no private keys), Login database (authSource), Audit log collection (default ApiAuditLog); Test and list databases; per database ticks API audit logs / Application data; saved connections. Existing rule: password typed stays in memory, not saved.
- Redis (`RedisCaseCard.svelte`): Server, Port (1 to 65535), User name (Redis 6+), Password, Name; Save connection; "Check and add" flow keeps a failing address on the list, marked (`addrFlagNote`).
- Files (`ImportFilesPanel.svelte`, `FileGuides`, `IisGuide`, `LocateFolder`, `ZoneChoice`): choose files, kind guess, computer and time zone.

## Findings that change the plan
- Real app has no connection-string input anywhere in create-case: the owner's "support both" is NEW functionality, not a restyle. It must be built as read-into-the-boxes (nothing hidden), same as the Blackbox install prototype.
- Adding a failing source is supported today (Redis keeps it marked). So the prototype does not block Add on a failed test.
- Password memory differs by engine today (SQL: Remember tick; MongoDB: memory only; Redis: kept sealed). Flagged as decision D3.
- Unsupported driver options (MongoDB authMechanism, tlsCAFile via string, +srv, replicaSet; SQL Authentication=ActiveDirectory*, MultiSubnetFailover) have no backend support. The prototype lists them as "Not applied" rather than hiding them. Whether to build support is decision D2.

## Reconciled with approved rulings
Brand tokens and "outline = press me, sticker = information" (wireframe ruling 27 Oct); desktop only (9 Dec); standalone HTML (prototype rule); variant A fixed rail is the app shell (kept: header unchanged); D1 (21 Dec): centred card, bounded, no unwanted page scroll. No earlier ruling covers the create-case layout or connection strings; BL-173 (21 Nov) only removed the mono font. Import-popup rulings (5 Nov) concern the import pop-up, not this wizard.

## Correction 2026-12-21 (verified against the current build, develop 7dea3676b)
- The Sources step is NOT `SourceGallery.svelte`. `Landing.svelte:56` renders `sourcewiz/SourceStep.svelte` with copy in `lib/copy/sourceWizardCopy.ts` (`WIZ`). Layout: "In a nutshell" callout; left rail "Your sources" (count, items with Remove, "N sources ready to add"); right "What do you want to add?" with six tiles (Find on this PC "Start here", MongoDB, SQL Server, Redis, Files, Blackbox); hint "Something on another computer? Pick its type above and type the address."; drop zone; footer "Nothing is read until the last button...". A tile opens a sub-view with "Back to the list": Find on this PC (`FindOnPc.svelte`: intro, button "Look on this PC" / "Look again" / "Stop looking", "Found N things. Tick what to add.", groups, "Connect..." for databases, "Add N ticked"), MongoDB (`MongoClassify`), SQL Server (`SqlServerForm`), Redis (`RedisCaseCard`), Files, Blackbox (`BlackboxCard`). Guards: leave form, look again, start over (`WIZ.guard`).
- Earlier text in this file about the scan card, "SOURCES_TEXT" buttons (+ MongoDB etc.) and the "Another computer" section described `SourceGallery.svelte`, which is not on this path. Treat those lines as superseded.
- Real MongoDB form order (render rc-create-3-add-mongo): saved connection select, Connection address, Encryption and server trust (visible, not under More options), Audit log collection, User name, Password, Login database in one row, Test and list databases.
- Real SQL form (render rc-create-3-add-sql): intro, "Kept before" saved list with Use and Remove, Server name, Authentication and Encrypt side by side, Trust server certificate, User name and Password side by side, Remember password, Test and list databases, Database, Connection name.
- Real Review: "What the case holds" with a counts line (N environments, N portals, N APIs, N shared sources), Case name / Environments / Case key list, Sources, the "If something cannot be read..." note, Back and Create button in the step bar.

## Server routes used (read from `internal/server/routes.go`, not exercised)
Create case: `POST /api/cases` (`routes.go:254`). Add sources: `POST /api/sources`, `POST /api/sources/import-list` (`:203,208`). MongoDB test: `POST /api/connections/test` (`server.go:370-405`: 429 "Too many connection tests in the last minute. Wait a minute, then test again."; 400 "Connection testing is unavailable for this repository."; 400 "Could not connect or list databases. Check the URI, credentials, authentication database, and permissions."). MongoDB remember and recent: `POST /api/connections/remember`, `GET /api/connections/recent`, set-aside. SQL: `POST /api/sql-connections/test`, `/access`; saved list `GET/POST /api/sql-connections`, `/{id}`. Redis: `GET/POST /api/redis-connections`, `/{id}`. Discovery: `/api/discover/scans/...`. Case key: `/api/cases/{id}/key...`.
NOT traced (unverified): request and response bodies, status codes and error texts for create case, add sources, SQL test and access, SQL and Redis saved-connection writes; how each handler stores passwords (relevant to D3); behaviour of the packaged Windows build versus the demo build. The acceptance run must trace these before the D3 implementation.

## Baseline verified
Render set: `D:/Scratch/proto/real-current/` (rc-create-1-name, rc-create-2-sources, rc-create-3-add-find, rc-create-3-add-mongo with and without after-Test, rc-create-3-add-sql, rc-create-4-review; dark; also on branch origin/claude/real-baseline-screens). Taken from the built demo app, 1440x900.
Baseline commit: 7dea3676b
Scope: enhancement (keeps the real app's wording, fields, tokens and top bar; the only layout change is the owner-approved centred bounded card, D1).
Real files behind the renders: `web/src/components/wizard/CreateWizard.svelte:1`, `web/src/components/wizard/SqlServerForm.svelte:87`, `web/src/components/wizard/MongoClassify.svelte:13`, `web/src/components/wizard/RedisCaseCard.svelte:14`, `web/src/lib/wizardRedisSave.ts:26`, `web/src/lib/wizardSubmitApi.ts:39`.

## Delta
| Item | Real app | Prototype | Reason |
|---|---|---|---|
| Page container | full-width column, steps as underlined tabs | centred bounded card, connected trail | owner D1 |
| Demo status chip in header | shown in demo | omitted | demo-only |
| Step note line and ? | present | omitted | first-screen text budget, repeats the trail |
| Name intro and environments hint | 3 sentences plus explain line | one short line | budget and reviewer finding (wall of text) |
| Name step columns | one column | two columns (fields, own key) | fits the card with no page scroll (D1) |
| Own-key help | mentions the separate PC key | "Off by default." | PC key not understood by reviewers |
| Drag and drop, Blackbox tile | work | inert in the prototype | prototype only |
| Find on this PC found list | no render exists | grouped rows, wording from WIZ.find | no baseline render of this state |
| SQL "Add and keep details", Redis "Save connection" | separate words | all three "Add to case" | one word, owner D3 review |
| Remember password | SQL only, own wording | one tick, one wording on SQL, MongoDB, Redis, default off | owner D3 (behaviour change, see SPEC 1b and decision D3b) |
| MongoDB More options | encryption, collection, login database under More options in code | shown in the main flow | matches the current render |
| Connection string and address readout, Read / Not applied | absent | added | owner "support both", D2 |
| Result table and progress | no render | built from CreateProgress copy | unverified against a render |
| Fonts | Plex via the app | embedded Plex files | standalone file |

Backend: yes

## Backend trace
Create case and add sources: `internal/server/routes.go:254` (POST /api/cases, handler `internal/server/cases.go:771`), `internal/server/routes.go:203` (POST /api/sources, handler `internal/server/server.go:768`).
Mongo test and remember: `internal/server/routes.go:179` and `:180`; remember handler `internal/server/server.go:450` reads `rememberPassword` (line 459) and calls `history.Remember` (line 491) or the keeper (`internal/keeper/backend.go:527`).
Password storage per engine, today:
- SQL Server: `internal/sqlconn/sqlconn.go:222` keeps the password only if `RememberPassword` is true, SQL login and not blank. File sealed to the Windows account (`internal/sqlconn/sqlconn.go:120`). Re-save with a blank password and weaker encryption is refused (`internal/server/sqlconn.go:42`, error ErrPasswordAgain).
- Redis: backend already honours `RememberPassword` (`internal/redisconn/redisconn.go:159`), same sealed file (`internal/redisconn/redisconn.go:327`). But the wizard always sends it as true when a password is typed (`web/src/lib/wizardRedisSave.ts:26`), so Redis today always keeps the password with no choice.
- MongoDB: backend honours `rememberPassword` (`internal/history/history.go:147`, sealed with `internal/history/platform.go:8`). A password that is not remembered is held in memory for the session (`internal/history/history.go:188`). The wizard always sends `rememberPassword: false` when it names the saved connection for a case (`web/src/lib/wizardSubmitApi.ts:39`) and never overwrites an existing saved record, because saving again would wipe its stored password (`web/src/lib/wizardSubmitApi.ts:23`).
Conclusion: all three stores already seal to the Windows account and already take a rememberPassword flag. A unified tick needs only the wizard to send the tick (Redis: instead of always true; Mongo: instead of always false). No change to encryption method or master key. Existing saved logins keep their stored passwords unchanged; the tick applies only to new saves.

## Unverified
- Go request and response bodies and error codes for POST /api/cases and POST /api/sources were not read or exercised.
- Whether a Mongo save with the tick on, for an address that already has a saved record, replaces that record (and so changes its stored password); `history.Remember` creates a new id at `internal/history/history.go:150`, so this is expected to add a record, not replace one. Needs an implementation test.
- Real renders do not exist for the found list, progress and result, Blackbox tile, Redis form and files form.
- Light theme not compared against the real app.
- Packaged Windows build not compared with the demo build.
