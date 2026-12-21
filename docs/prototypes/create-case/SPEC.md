# Create case: UX specification

Version: v2.0 (2026-12-21). Status: draft-awaiting-approval. Prototype: `index.html` (same folder). Screenshots: `screens/` (1440x900, dark). Baseline: `BASELINE.md`. Backlog: BL-AUD-005. Decisions: `docs/research/bl-aud-005-decisions.json` (D1, D2, D3 answered 2026-12-21).

Once approved this file and `index.html` are the definitive spec. The release must match them. Any material deviation needs the owner's approval, listed in the PR under "Deviations".

## 1. Container and layout (decided: D1)
- Centred card, max 1040 px, fills the viewport height; the page never scrolls. Stepper (Name, Sources, Review) and the button bar are fixed; only the card body scrolls, with fade shadows. Name step is two columns at 900 px and wider (fields left, case key right).
- Add-by-address forms open as a drawer inside the card, 480 px, below the stepper and above the button bar, so Next and the steps stay visible. Esc closes it.
- Tokens and fonts: `web/src/brand/tokens.css`, IBM Plex (the prototype uses the fallback stack because fonts are not embedded). One solid accent button per screen. Outline = press, sticker = information.

## 1a. Owner answers recorded
- D1 centred, bounded card (21 Dec). D2 unsupported connection options are named as Not applied, as built (21 Dec 14:04Z). D3 ONE Remember password tick on SQL Server, MongoDB and Redis with one wording, default off (21 Dec 14:04Z); encryption method and master key unchanged; passwords are never displayed.

## 1b. D3 is a behaviour change, not only a restyle
**Traced 2026-12-21 (BASELINE, Backend trace).** The unified tick IS safely implementable as the owner specified: SQL Server, Redis and MongoDB stores already take a rememberPassword flag and seal to the Windows account; only the wizard's flag changes (Redis from always true to the tick, MongoDB from always false to the tick). Two consequences the owner did not see when answering: (1) Redis with the tick off no longer keeps the password, so a Redis source added that way cannot reconnect by itself after a restart; (2) a Mongo tick for an address already saved must not overwrite the existing saved record (it would wipe the stored password), so the implementation adds a record or reuses the saved one. Smallest safe variant if the owner dislikes (1): tick default ON for Redis only, off for the other two. Flagged as decision D3b in `docs/research/bl-aud-005-decisions.json`. Until answered, this spec keeps the owner's D3 as written (default off on all three).
How each engine handles the password today (read from code, Go storage not traced): SQL Server has a Remember password tick; on, the password is kept on this computer sealed to the Windows account (`SqlServerForm.svelte:87,171`). MongoDB keeps a typed password in memory only (`MongoClassify.svelte:13`, `lib/wizardConnections.ts`); a connection saved before is Windows-protected and the server supplies its password (`MongoClassify.svelte:21-30`); the draft holds an id, never the password. Redis sends the password in one save call with the address and keeps it with the saved connection, with no choice (`RedisCaseCard.svelte:14,41`).
What the unified tick means: default off for all three. MongoDB and Redis gain a way to keep a password (new storage path, same sealed store as SQL). Redis loses always-keep: with the tick off the password is used for the check only.
Open for the implementation test (its own test plan, before release): (a) existing saved SQL, MongoDB and Redis logins keep working and keep their stored password; (b) a Redis connection saved before shows Remember password ticked, not off; (c) tick off never writes a password anywhere (disk, draft, log, case file); (d) tick on stores it only in the sealed store; no screen or API response ever returns it; (e) master key and encryption unchanged.

## 1c. Fidelity delta: real app (develop) vs prototype
Evidence: `docs/user/screenshots/P1/p1-create-1-dark.png` is dated 28 Oct 2026. It predates BL-173 (21 Nov, one font for the product), so its all-monospace look is stale. Current code uses IBM Plex Sans for the wizard (mono only for paths, figures and tables, `app.css`) and a time-zone select in the header, not a UTC/Local toggle (`TimeZoneToggle.svelte`). The prototype embeds the real IBM Plex files (`web/src/fonts`), the real tokens, real button, input and header sizes (13 px body, 6px 12px buttons, 44 px wizard fields, 56 px header). Not yet verified against a screenshot of the CURRENT build; the acceptance run must produce one and compare (V5).
| Item | Real app | Prototype | Status and reason |
|---|---|---|---|
| Typeface, sizes, colours, radius 2 px | Plex Sans, tokens.css | same files and values | kept |
| Top bar | brand, Blackbox, Servers, MCP, version chip, Explain simply, Glossary, Lock, time zone, theme (`AppHeader.svelte:124-171`); status chip in demo only | same minus version chip and Lock; items are inert | kept; version chip and Lock omitted (state dependent) |
| Page container | wide single column, tab strip, bar under content | centred bounded card, connected step trail | changed: owner D1 |
| Title and Leave the guide | h2 24 px, link-style button | h1 24 px, outlined small button, ? help | changed: outline = press; ? holds the case definition (reviewers did not know the word case) |
| Steps note and help | Nothing is saved until the last step. + Name your case, choose what to look at... + ? | first line kept; second line omitted | changed: first-screen text budget 120 words; second line repeats the step trail |
| Step count | Step 1 of 3: Name | on Name step only | kept (add to all steps in build) |
| Name intro | Pick a name ... problem or the week. A case can cover one or several environments. | first sentence only | changed: budget; second sentence repeats the Environments label |
| Case name hint | real text | real text | kept |
| Environments hint | 3 sentences + extra explain line + ? | one sentence | changed: wall of text in review; long form stays behind ? in the build |
| Environments list | label + chips or empty line | same | kept |
| Own key | checkbox + help, key fields below | same inside a side column; help shortened | changed: layout (D1) and wording: The PC key is separate was unexplained |
| Sources step | scan, groups, chips | same | kept |
| Database forms | boxes only | boxes or string/address, Read and Not applied, Remember password on all three | added: owner answers 21 Dec (D2, D3) |
| Add form container | inline panel in the page | drawer inside the card below the stepper | changed: no page growth (D1) |
| Review | summary, tags, notice, create | same; database rows show sign-in, encryption, scope | added: security settings must be visible before create |
| Result table | Used, Some rows skipped, Rejected | Used, Some rows skipped, Not read | changed: Rejected blamed the user |

## 1d. BASELINE-VERIFIED (2026-12-21)
App commit: develop 7dea3676b (built demo app, dark and light renders, 1440x900), files in `D:/Scratch/proto/real-current/` and branch origin/claude/real-baseline-screens (`docs/prototypes/real-current/`). Compared: rc-create-1-name, rc-create-2-sources, rc-create-3-add-find, rc-create-3-add-mongo(+after-Test), rc-create-3-add-sql, rc-create-4-review (dark). Not compared: light renders (tokens are shared; verify in acceptance), rc-create-3-add-redis, add-files, add-sql-after-Use, add-redis-after-Save, add-mongo-after-Test in pixel detail, the Result/progress screens (no real render exists), the Blackbox tile (not captured).
Corrections this run found in my earlier work: the Sources step layout and wording came from the wrong component (see BASELINE correction); now rebuilt to the real tiles, rail, nutshell and sub-views. The header was wrong (MCP, Lock); now Explain simply, Blackbox, Servers, AI access, Glossary, Times in, theme as rendered.
Remaining differences, each with reason:
| Item | Real | Prototype | Reason |
|---|---|---|---|
| Page container | full-width column, steps as underlined tabs | centred bounded card, connected trail | owner D1 |
| Demo status chip in header ("Demo data - Data reference time") | shown in demo | omitted | demo-only |
| Step note line + ? | Name your case, choose what to look at, then check it all... | omitted | first-screen text budget; repeats the trail |
| Name intro | adds "A case can cover one or several environments." | omitted | budget; the ? beside the title defines a case |
| Environments hint | 3 sentences + explain line + ? | "Such as Live or Test. Use commas." | budget and review finding (wall of text) |
| Name step columns | one column | two columns (fields, key) | fits the bounded card without scrolling (D1) |
| Own-key help | "...The PC key is separate." | "Off. A key locks this case." | PC key never explained to reviewers |
| Sources: drag and drop | works | inert | prototype |
| Blackbox tile | opens BlackboxCard | inert note | not captured, out of this spec |
| Find on this PC | real found list unrendered | grouped rows with status words from WIZ.find | no baseline render of the found list |
| SQL "Add and keep details", Redis "Save connection" | real | all three "Add to case" | one word, owner D3 review |
| Remember password | SQL only, other wording | one tick, one wording on all three | owner D3 |
| MongoDB "More options" | present in code | encryption, collection, login database shown in the main flow | matches the current render |
| Connection string / address readout | absent | added | owner "support both", D2 |
| Result table, progress | no render | built from CreateProgress copy | unverified against a render |
| Fonts | Plex via app | embedded Plex files | standalone file |

## 2. Improvements over the real app (justified, all listed)
1. Whole flow in one card with a connected step trail (owner D1).
2. Connection string OR boxes for SQL Server, a pasted address for MongoDB and Redis, each with a Read / Not applied readout (new; matches the Blackbox install prototype wording). Nothing is hidden: password, trust-certificate and unsupported options are named.
3. "Not tested" sticker for a database added without a test (real app allowed adding untested; the mark is new).
4. Result heading names a partial result ("Your case is made. 1 of 3 sources was not read."); "Rejected" becomes "Not read".
5. Review row for a database shows sign-in, encryption and what is read (real app shows only the address).
6. Banner "earlier answers" hidden once the case is made; sub-line says what is saved.
7. Heading "Another computer or database".

## States
- name-empty - Name step, nothing typed yet
- name-error - Name step, name too short or too long
- name-filled - Name step, valid name, environments listed
- name-key - Name step, own case key turned on
- name-resumed - Name step after leaving and coming back
- src-list - Sources, tiles and empty rail
- src-loading - Find on this PC, looking
- src-found - Find on this PC, found list
- src-none - Find on this PC, found nothing
- src-fail - Find on this PC, could not look
- src-other - SQL Server form
- src-mongo - MongoDB form
- src-redis - Redis form
- src-added - Sources with sources added
- rev-empty - Review with no sources
- rev-ready - Review, ready to create
- rev-blocked - Review, history tick missing
- rev-making - Creating the case
- rev-fail - Creating failed
- rev-done - Case made, one source not read
- leave - Leave the guide dialog

Screenshots for these states are in screens/ (1440x900, dark) and evidence/shots/.

01 name-empty, 02 name-error, 03 name-filled, 04 name-key, 05 name-resumed, 06 src-list, 07 src-added, 08 src-loading, 09 src-found, 10 src-none, 11 src-fail, 12 src-other (SQL form), 13 src-mongo, 14 src-redis, 15 rev-empty, 16 rev-blocked, 17 rev-ready, 18 rev-making, 19 rev-done, 20 rev-fail, 21 leave, 22 sql-read-from-string, 23 sql-testing, 24 sql-connected, 25 mongo-read-from-address, 26 mongo-connected. Not in the prototype: saved MongoDB connections, files form, host and time-zone rows, duplicate-name note, scan stale, Blackbox card.

## 4. Interactions
- Name: Enter = Next; blocked Next shows the reason beside it and under the field; error shows after the field is left or Next is pressed.
- Stepper: later steps are disabled until the name is valid and while the case is being made.
- Scan: Scan this computer -> loading -> found/none/unavailable; ready sources are pre-ticked; unticking never needs confirmation.
- Drawer: opens on + MongoDB, + SQL Server, Redis by address, Add files, or Set up the sign-in; Esc or Close closes it; Enter in a text box runs Test (SQL, MongoDB) or Add (Redis); scroll position is kept when the form redraws; "Add to case" adds the row, ticks it and closes.
- Fill the boxes: parses, fills the boxes, clears values from an earlier paste, shows Read and "Not applied. Check these".
- Prototype test rules (stand-ins for the server): SQL server names db1, sql1, localhost, an IPv4 address (with ,port or \instance) connect; any other name = "Server not found"; password "wrong" = sign-in refused; a name containing "cert" without Trust or with Encrypt not Optional = certificate not trusted. MongoDB hosts mongo1, db1, localhost, h1, IPv4; password "wrong" = refused.
- Create: Back, stepper and Leave are disabled while creating; the result stays until Open the case.

## 4a. What the connection-string readout does
SQL Server: Read = server (host,port or host\instance), authentication (Windows for Integrated Security=SSPI or no user), user name, Encrypt, Database. Not applied = Password (never copied), TrustServerCertificate=True (never copied; tick it yourself), Authentication=Active Directory* (sign-in is NOT changed to Windows; says so), MultiSubnetFailover, ApplicationIntent, Connection Timeout, any other key with a reason.
MongoDB: Read = hosts (one or many), user name, login database (authSource), encryption on/off. Not applied = password, tlsAllowInvalidCertificates (never copied; certificate stays verified), tlsCAFile (tell the user where to choose the file), authMechanism (not supported), database in the path, replicaSet, readPreference, others with a reason. mongodb+srv:// is refused with a message and the box is left as typed.
Redis: Read = server, port, user name. Not applied = password, rediss encryption note.
A setting that affects security is never dropped silently: each is named, with what to do.

## 5. Copy table (single source; wording is the real app's unless marked NEW)
| Where | Text |
|---|---|
| Title | Create a new case |
| Sub-line | Nothing is saved until the last step. |
| Name lead (NEW wording) | A case is one place for your logs and notes about one problem. Pick a name you will recognise later. |
| Case name hint (shortened) | 2 to 80 characters. No passwords or customer names. |
| Environments hint (shortened) | Separate names with commas, such as Production or Client A sandbox. |
| Name blocked | Give the case a name to go on. |
| Key toggle | Protect this case with its own key / Off. A key locks this case. / Only people with the key can open this case. |
| Key rules | At least 12 characters. A lost key cannot be recovered. / The two keys are not the same. |
| Sources lead | Choose the logs and data to look at. You can skip this step and add data after the case is made. |
| This PC note | The scan looks at this computer only. It reads file names and sizes. It opens nothing until the case is made. |
| Scan found (NEW tail) | Found 4 sources in 4 places. The two that are ready are ticked for you. Untick any you do not want. |
| Scan none / fail | No logs were found in the usual places. You can still import files by hand. / The scan is not available right now. |
| Another (NEW heading) | Another computer or database |
| Another note (shortened) | To use another computer, connect by its address or choose files copied from it. |
| Buttons (kept) | + MongoDB, + SQL Server, Redis by address, Add files (prototype labels; real app: Connect to MongoDB, SQL Server by address) |
| Drawer action (NEW, one word everywhere) | Add to case |
| SQL labels (kept) | Server name; Authentication; SQL Server Authentication; Windows Authentication; Encrypt (Mandatory, Optional, Strict); Trust server certificate; User name; Password; Remember password; Database (optional); Connection name (optional); Test and list databases |
| SQL Windows note (NEW) | Uses the Windows account that runs Unravis. There is no user name or password to type. |
| Remember password (D3, same on SQL Server, MongoDB, Redis) | Remember password / Off: the password is not kept. On: it is kept on this computer, protected by your Windows account. It is never shown again. |
| Mode switch (NEW) | Fill in the boxes / Paste a connection string / Paste an address; Fill the boxes |
| Readout (NEW) | Read: ... / Not applied. Check these: ... |
| Read errors (NEW) | That does not look like a connection string. Example: Server=db1;User Id=reader;Password=... / That does not look like a mongodb:// address. / mongodb+srv:// addresses are not supported. Use mongodb://host:port, with every host of the replica set. |
| Test results | Connected. 3 databases found. Choose one in the Database list above. / Not connected. Unravis cannot reach this server. Check the name and the port. / Not connected. The server refused this sign-in. Check the user name and the password. / Not connected. This PC does not trust the server's certificate. Fix the certificate, or tick Trust server certificate if you know this server. |
| MongoDB labels (kept) | Connection address; User name (optional); Password (optional); More options; Encryption and server trust (5 options); Login database (optional); Audit log collection; Databases found; API audit logs; Application data |
| MongoDB and Redis intros (changed, D3) | Use a read-only user. Unravis only reads. / Use a user that can only read. Unravis only reads. |
| MongoDB login hint (NEW) | The database that holds the user, often admin. This is not the database that is recorded. |
| Redis labels (kept) | Server; Port; User name (optional); Password (optional); Name (optional) |
| Review lead | Check what will be made. Nothing is saved until you press the button at the bottom. |
| Notice (NEW) | I understand Unravis keeps a copy of what it reads inside this case. / Your original files are never changed or moved. |
| Window | How much history to read from this computer / Older lines are not copied. You can add more later. You can add more later. |
| Create | Create case / Create empty case / Creating... |
| Result heading (NEW) | Your case is made. 1 of 3 sources was not read. / The case is saved with what could be read. Fix the source marked Not read, then try again. |
| Result words | Used, Some rows skipped, Not read (was Rejected) |
| Failure (NEW wording) | It could not be saved: the case folder could not be written. Nothing was changed. Check the free disk space, then press Create case. |
| Leave dialog | Leave without creating a case? / What you typed here will be thrown away. Nothing has been saved yet. / Keep working / Leave and discard |
Known copy debt left on purpose (existing app, separate copy pass): source status chips, "environment", "timeline" words, password-memory wording differing by engine (D3).

## 6. Routine decisions made (not asked)
Test not required to add (matches Redis behaviour today); trust-certificate never copied from a string (matches the install prototype); password never copied; srv refused rather than guessed; failed tests shown inline; one action word "Add to case"; drawer, not pop-up; Escape closes; first screen text budget 120 words (105 measured).

## 7. Acceptance
Visual (Playwright at 1440x900 and compare to `screens/` with `tools/prototypes/fidelity.mjs`, no FAIL; then one fresh reviewer):
- V1 page height never exceeds the window in any of the 24 states; only the card body scrolls.
- V2 stepper and button bar visible with the drawer open.
- V3 tokens, radius 2 px, one solid accent button per screen, stickers have no outline.
- V4 light and dark both render (screens are dark; light is rendered by the same tokens, verify in the acceptance run).
- V5 (done once in 1d for dark, to repeat per build) a screenshot of the current build next to `screens/03-name-filled.png` shows the same typeface, header, controls and wording except the rows marked changed in 1c.
Behavioural:
- B1 name rules and messages as in section 5; Enter = Next.
- B2 the readout names every parsed key as Read or Not applied; password, TrustServerCertificate and tlsAllowInvalidCertificates are never applied from a string.
- B3 Authentication=Active Directory* does not change the sign-in method and says so.
- B4 multi-host MongoDB addresses read; +srv refused with the stated message.
- B5 Test shows loading, then success or one of the three failures; the typed password is never echoed; Connected message shows hosts only.
- B6 Add is possible untested and marks the row Not tested.
- B7 Esc closes the drawer, Enter runs Test/Add, scroll position kept on redraw.
- B8 all existing flows in BASELINE.md still work (file import, host and zone, notice, create, retry, open case).
- B9 every string equals section 5.
- B10 (D3) Remember password appears on SQL Server (SQL authentication only), MongoDB and Redis; default off; same wording; review row says password kept or not kept. The implementation test in 1b passes, including existing saved logins.

## 8. Change log
v1.2 2026-12-21 verified against develop 7dea3676b; Sources step rebuilt to the real tiles, rail and sub-views; header, MongoDB and SQL form order and Review counts line corrected; 26 screens re-shot; routes recorded, handlers not traced.
v1.1 2026-12-21 D2 and D3 answers recorded; Remember password unified; copy and acceptance updated; screens 10, 11, 12, 20 to 24 re-shot.
v1 2026-12-21 first spec from prototype after three fresh reviews (first-time user; operator and error-prone user).

## 9. v2.0 UX improvement pass (2026-12-21)
Status stays draft-awaiting-approval. Owner bar: powerful for engineers, usable by a 10-year-old unaided. Improve, do not redesign: D1 card, D2 Not applied, D3 one tick (D3b Redis default still OPEN, both variants stay selectable) are unchanged.

### 9a. Before and after (evidence: `evidence/before-after/`, see `BEFORE-AFTER.md`)
| Area | Before (v1.3) | After (v2.0) | Why |
|---|---|---|---|
| Nested scrolling | Review list box scrolled inside the step box | Removed; one contained scroller (step body) only | verify.mjs: 0 nested scrollers in 168 state runs |
| Room for a form at 1280x720 | about 210 px of form visible (reviewer R3) | heading, step count and nutshell hide while a form is open; about 380 px | cramped forms; actions stay visible |
| Form actions | scrolled out of sight | sticky bar inside the form | primary action always reachable |
| Focus | lost to the page after a form opened or closed, Leave dialog did not hold focus | focus moves into the form, returns to the tile, Leave dialog takes and traps focus | keyboard access (R2, R3) |
| Next when blocked | real disabled button, no reason for screen readers | aria-disabled, described by the reason, stays in tab order; pressing it shows the error and focuses the name box | error prevention and recovery |
| Stepper | no aria-current, faded future steps | aria-current=step, no fade | R3 |
| Password in page markup | typed password copied into the value attribute on each redraw | never in markup; set as a property | R2, tested by verify.mjs |
| Long pasted strings | sideways scroll | wrap anywhere, no sideways scroll | R2 |
| Wording | 12 items, see section 5 | simpler words, one meaning per term | R1 |
| Counts line on Review | "N environments, 0 portals, 0 APIs, N shared sources" | "N environments and N sources" | jargon (R1); portals and APIs are zero in this flow |

### 9b. Wording changes (all in section 5 table above)
Footer contradiction fixed; counts line; environment hint; key help; review history label, note and tick; Not read and Some rows skipped; Fill the boxes; Pick a kind below. These depart from the real app's wording (Delta in BASELINE.md lists them) for a stated reason each: contradiction, jargon, wrong tone for non-native readers.

### 9c. Evidence and what is verified
VERIFIED by interaction (Playwright, `evidence/verify.mjs`, output `evidence/results.json`, 168 state runs = 21 states x 4 viewports (1920x1080, 1536x864, 1366x768, 1280x720; the last two are also 125 and 150 percent Windows scaling in CSS pixels) x 2 themes): no page overflow, no nested scroller, Back and Next visible, no clipping, contrast AA on text, every control labelled; journey with an 80-character name, resize mid-flow with data kept, Back keeps the name; 81 characters shows a plain error; keyboard run (tab ring on every control, Enter and Esc, focus into and back out of forms, Leave dialog traps focus, typed password absent from markup, Next aria-disabled).
Three fresh reviewer rounds (first-time user, adversarial, visual and accessibility): `evidence/reviews/`. All blockers and majors fixed or listed below. Round 4 is the automated suite re-run after fixes: 0 failures.
SIMULATED (prototype only, not verified functionality): every connection test result (rules in section 4), scan results, case creation and progress, Blackbox, drag and drop, parsing is client-side only.
NOT verified: Mongo and Redis forms by keyboard only; Windows display scaling in a real Windows browser (emulated by viewport size); real screen reader; light theme against the real app; error messages longer than 300 characters.

### 9d. Open issues carried (not fixed in v2.0, reason)
- "Leave the guide" kept as an outlined button (real app pattern); reviewer R3 wanted a text link. Minor.
- Name step right column floats at tall viewports (key box). Minor.
- Duplicate error sentence in footer and field on the name step (R3 #5): kept, footer is the live status; field error is the alert.
- Two parsed strings with duplicate Server keys keep the last without a warning (R2 #7). Minor, to be built as a Not applied row.
- Primary solid buttons: one per screen except forms, where the form action and Next are both solid (R3 #6). Decision-free; implementation may outline Next while a form is open.

### 9e. Backend requirements (unchanged from BASELINE Backend trace)
POST /api/cases, POST /api/sources, POST /api/connections/test and /remember, /api/sql-connections (+test, access, delete), /api/redis-connections. Handler request and response bodies for create case and add source remain UNVERIFIED (BASELINE Unverified). The unified password tick needs the wizard to send the tick instead of fixed flags (Redis wizardRedisSave.ts:26 always true, Mongo wizardSubmitApi.ts:39 always false) and no Go change; D3b decides the Redis default.

### 9f. Journeys (implement in tools/e2e against the real app)
For each of the 21 states in section 3, at 1920x1080, 1536x864, 1366x768, 1280x720, dark and light: (1) no page scroll; at most one scroller; (2) Back and Next inside the viewport; (3) no text clipped; (4) every control has a label; contrast AA. Journeys: J1 name to review to create with keyboard only; J2 SQL fail then fix then add (wrong host, wrong password, certificate); J3 MongoDB paste address, Fill the boxes, Not applied rows, test, tick databases, add; J4 Redis add with and without Remember password (D3b variant); J5 resize 1920 to 1280 mid-form keeps every typed value; J6 leave dialog: focus in, Tab trapped, Esc returns focus; J7 typed password never appears in DOM markup, review, network body of case create; J8 80 and 81 character names.

Changes existing screen: yes

## Simulated vs Verified
VERIFIED in this prototype by Playwright (tools/prototypes/viewport-run.mjs and evidence/verify.mjs): layout, scrolling, clipping, contrast, focus and keyboard behaviour for every state at 1920x1080, 1536x864, 1366x768 and 1280x720 (125 and 150 percent Windows scaling are those two sizes in CSS pixels, emulated, not run on a Windows display), dark and light; data kept on resize; the typed password never in page markup; Leave dialog focus trap.
SIMULATED (prototype only): every connection test result, the scan, case creation and its progress, the Blackbox tile, drag and drop. Connection-string parsing runs in the page only. Nothing here talks to the Unravis server, so no backend behaviour is verified; see BASELINE.md Backend trace and Unverified.

## Acceptance tests
- name-empty: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- name-error: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- name-filled: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- name-key: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- name-resumed: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- src-list: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- src-loading: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- src-found: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- src-none: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- src-fail: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- src-other: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- src-mongo: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- src-redis: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- src-added: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- rev-empty: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- rev-ready: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- rev-blocked: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- rev-making: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- rev-fail: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- rev-done: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- leave: Playwright, 4 viewports x 2 themes: no sideways page scroll, at most one scroller, primary action and Back visible, text contrast AA, focus ring on first tab stop; plus the wording of section 5 for this state appears exactly.
- Journeys J1 to J8 are listed in section 9f.
