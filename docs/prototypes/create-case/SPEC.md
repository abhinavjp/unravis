# Create case: UX specification

Version: v1 (2026-12-21). Status: draft, awaiting owner approval. Prototype: `index.html` (same folder). Screenshots: `screens/` (1440x900, dark). Baseline: `BASELINE.md`. Backlog: BL-AUD-005. Decisions: `docs/research/bl-aud-005-decisions.json` (D1 answered, D2 and D3 open).

Once approved this file and `index.html` are the definitive spec. The release must match them. Any material deviation needs the owner's approval, listed in the PR under "Deviations".

## 1. Container and layout (decided: D1)
- Centred card, max 1040 px, fills the viewport height; the page never scrolls. Stepper (Name, Sources, Review) and the button bar are fixed; only the card body scrolls, with fade shadows. Name step is two columns at 900 px and wider (fields left, case key right).
- Add-by-address forms open as a drawer inside the card, 480 px, below the stepper and above the button bar, so Next and the steps stay visible. Esc closes it.
- Tokens and fonts: `web/src/brand/tokens.css`, IBM Plex (the prototype uses the fallback stack because fonts are not embedded). One solid accent button per screen. Outline = press, sticker = information.

## 2. Improvements over the real app (justified, all listed)
1. Whole flow in one card with a connected step trail (owner D1).
2. Connection string OR boxes for SQL Server, a pasted address for MongoDB and Redis, each with a Read / Not applied readout (new; matches the Blackbox install prototype wording). Nothing is hidden: password, trust-certificate and unsupported options are named.
3. "Not tested" sticker for a database added without a test (real app allowed adding untested; the mark is new).
4. Result heading names a partial result ("Your case is made. 1 of 3 sources was not read."); "Rejected" becomes "Not read".
5. Review row for a database shows sign-in, encryption and what is read (real app shows only the address).
6. Banner "earlier answers" hidden once the case is made; sub-line says what is saved.
7. Heading "Another computer or database".

## 3. States (each has a screenshot)
01 name-empty, 02 name-error, 03 name-filled (de-duplicated chips), 04 name-key (length and mismatch), 05 name-resumed, 06 src-loading, 07 src-found, 08 src-none, 09 src-fail, 10 src-other (SQL form), 11 src-mongo, 12 src-redis, 13 rev-empty, 14 rev-blocked, 15 rev-ready, 16 rev-making, 17 rev-done, 18 rev-fail, 19 leave dialog, 20 sql-read-from-string, 21 sql-testing, 22 sql-connected, 23 mongo-read-from-address, 24 mongo-connected. Still to cover in the build and not in the prototype: saved connections list, MongoDB database tick list with long names, file host/time-zone rows, duplicate-name note, scan stale.

## 4. Interactions
- Name: Enter = Next; blocked Next shows the reason beside it and under the field; error shows after the field is left or Next is pressed.
- Stepper: later steps are disabled until the name is valid and while the case is being made.
- Scan: Scan this computer -> loading -> found/none/unavailable; ready sources are pre-ticked; unticking never needs confirmation.
- Drawer: opens on + MongoDB, + SQL Server, Redis by address, Add files, or Set up the sign-in; Esc or Close closes it; Enter in a text box runs Test (SQL, MongoDB) or Add (Redis); scroll position is kept when the form redraws; "Add to case" adds the row, ticks it and closes.
- Read it into the boxes: parses, fills the boxes, clears values from an earlier paste, shows Read and "Not applied. Check these".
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
| Key toggle | Protect this case with its own key / Off by default. / Only people with the key can open this case. |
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
| SQL remember (shortened) | Off: the password is not kept. On: it is kept on this computer, protected by your Windows account. |
| Mode switch (NEW) | Fill in the boxes / Paste a connection string / Paste an address; Read it into the boxes |
| Readout (NEW) | Read: ... / Not applied. Check these: ... |
| Read errors (NEW) | That does not look like a connection string. Example: Server=db1;User Id=reader;Password=... / That does not look like a mongodb:// address. / mongodb+srv:// addresses are not supported. Use mongodb://host:port, with every host of the replica set. |
| Test results | Connected. 3 databases found. Choose one in the Database list above. / Not connected. Unravis cannot reach this server. Check the name and the port. / Not connected. The server refused this sign-in. Check the user name and the password. / Not connected. This PC does not trust the server's certificate. Fix the certificate, or tick Trust server certificate if you know this server. |
| MongoDB labels (kept) | Connection address; User name (optional); Password (optional); More options; Encryption and server trust (5 options); Login database (optional); Audit log collection; Databases found; API audit logs; Application data |
| MongoDB login hint (NEW) | The database that holds the user, often admin. This is not the database that is recorded. |
| Redis labels (kept) | Server; Port; User name (optional); Password (optional); Name (optional) |
| Review lead | Check what will be made. Nothing is saved until you press the button at the bottom. |
| Notice (NEW) | I know copies of what is read are kept inside the case. / Your original files are never changed or moved. |
| Window | How far back to read the logs of this computer / Only this period is kept. You can add more later. |
| Create | Create case / Create empty case / Creating... |
| Result heading (NEW) | Your case is made. 1 of 3 sources was not read. / The case is saved with what could be read. Fix the red row to add the rest. |
| Result words | Used, Partly used, Not read (was Rejected) |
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
- V4 light and dark both render.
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

## 8. Change log
v1 2026-12-21 first spec from prototype after three fresh reviews (first-time user; operator and error-prone user).
