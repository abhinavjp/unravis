# Blackbox "Open status": judgments on ten written-down differences

Date: 2026-12-06. Judge: Opus (read-only review). Inputs: `tools/prototypes/gates/blackbox-status/deviations.mjs`, `web/prototype/blackbox-status-PROTOTYPE.html`, the built Svelte/TS files, `internal/blackbox`, `internal/dbcheck`, `internal/server`, and the captured gate run `D:\Scratch\gate-out\run31\report.json`.

Decision key: **A** = the prototype is right, change the app. **B** = the app is right, change the prototype. **C** = both change.

| id | decision | one sentence for nachi | size | recorder change |
|---|---|---|---|---|
| DEV-3 | C | The app really opens the folder, so the prototype should say "Opened." in green. After a snapshot the app should name the folder it opened, not the .json file. | S | no |
| DEV-4 | B | The prototype forgets to update "0 of 1" while you type a counter, and the app gets it right. | S | no |
| DEV-9 | C | The app shows the real, safe-to-run-twice script nachi asked for. It also has a small bug: on the 2019 tab it still tells you to change a line that is already changed. | S | no (see judgment call 1) |
| DEV-10 | C | After you type over a saved Redis connection, the prototype's words ("The saved password is not used") are the true ones, so the app should show them. The prototype must stop flipping back on its next repaint. | S | no |
| DEV-11 | B | The app is right: until a new MongoDB connection is saved, nothing was tried at its address, so the screen must keep naming the address the recorder reads now. | S | no |
| DEV-13 | C | Boxes that grow because a line wraps are fine. The rule is too wide, though: it also hides width changes, and one of those (an SQL hint) has no wording change behind it. | S | no |
| DEV-14 | B | The prototype has a 1-pixel overflow at phone width, and the app's 358 px column is correct. | S | no |
| DEV-15 | C | Keep the server's real sentence, but put the prototype's "Still not fixed" or "New problem" in front of it. Also fix a live-data bug: when the login is missing, the app says "The sign-in works", which is false. | S | no |
| DEV-16 | C | Same as DEV-10, for MongoDB. | S | no |
| DEV-17 | B | The app is right to start the step again with only "Copy script". The prototype offers "Next" while its own header says step 1 is not done. | S | no |

## Judgment calls for nachi (only these two)

1. **Which login the SQL script grants to (DEV-9).** The script always grants to `NT SERVICE\UnravisBlackboxSql`, the recorder's own Windows login. If the recorder was set up with a saved SQL login, that is the wrong account, and the app cannot tell which one is in use (DEV-6: the method is kept in a locked file). There are two options:
   - (a) App only, S: add one line under the script, "If the recorder signs in with a SQL login, give these same rights to that login instead."
   - (b) Recorder change, M, needs your go: the recorder reports its sign-in method (never the password), and the app writes the right login into the script.

   Recommendation: (a) now, and (b) on the backlog.
2. **DEV-10 and DEV-16 go against the builder's note.** The builder argued that the prototype was simply stale. In fact, the prototype's text at that moment is the true one, and its later repaint is the bug. I decided C (the app takes the prototype's words). If you prefer the app's current wording, the decision becomes B. It is a close call, and the difference is one hint line.

---

## DEV-3: Open the folder (C, S)

- **Plain:** The prototype cannot open folders, so it shows a grey "Prototype only" line. The app really opens the folder.
- **Evidence:**
  - Prototype `blackbox-status-PROTOTYPE.html:1500`: `setMsg('idle', 'Prototype only.', ...)`.
  - Built `web/src/lib/blackboxStatusRun.svelte.ts:247-250` shows a good tone with "Opened." on success, and a bad tone with the reason on failure.
  - Captured text: proto `"Prototype only. In the real app this opens D:\UnravisBlackbox in File Explorer."`, built `"Opened. D:\UnravisBlackbox"`.
  - After a snapshot the built screen says `"Opened. D:\UnravisBlackbox\snapshots\status-2026-12-03-1616.json"`. The server, though, opens the parent folder of a file (`internal/server/open_folder.go:149-155`), so the line names a file that was not opened.
- **Change:**
  - Prototype line 1500: `setMsg('good', 'Opened.', SNAP.folder, ...)` (for `r-open`, use the snapshot's folder).
  - App, `blackboxStatusRun.svelte.ts:249`: for `r-open`, show the parent folder (`path.slice(0, path.lastIndexOf('\\'))`) as the text. Keep the file path in "Copy path".

## DEV-4: Extra Windows counters count (B, S)

- **Plain:** The prototype's own rule (line 547, M6) counts the row once a line is typed, but its input handler never repaints the count.
- **Evidence:**
  - Proto `:565` computes `.cnt` only at render.
  - Proto `:663-664` stores the typed text and calls `pEdited` without repainting.
  - Captured: proto `"... 0 of 1"`, built `"... 1 of 1"`, with counters typed.
- **Change:** In the prototype's `p-counters` input branch (line 664), also set the counters row's `.cnt` text to `rowLive(...) ? 1 : 0` + `' of 1'`. No app change.

## DEV-9: SQL access script (C, S)

- **Plain:** The app shows the real script from the recorder: it creates the login only when it is missing, then grants. nachi asked for exactly that in Round 3, item 5 (`docs/ui/blackbox-status-feedback.md`, "IF NOT EXISTS style guard ... no error when run twice"). The prototype's 3-line script for "blackbox_reader" is made up.
- **Evidence:**
  - `internal/blackbox/sqlgrant_text.go:6-12`, the single wording shared with the recorder (BBFLOW-8).
  - Captured built text: `IF NOT EXISTS ... CREATE LOGIN [NT SERVICE\UnravisBlackboxSql] FROM WINDOWS ...`.
- **App bug:**
  - `web/src/lib/blackboxStatusGuide.ts:27` removes lines matching `/^-- SQL Server 2019 or older/`, but the recorder text says "2019 **and** older". The comment line is never removed.
  - Captured on the "SQL Server 2019 or older" tab, built: `GRANT VIEW SERVER STATE ...` followed by `"-- SQL Server 2019 and older: use VIEW SERVER STATE instead."`. That tells a beginner to change a line that is already changed. On the 2022 tab, the same comment sits in the middle of the grants, although the version picker already handles it.
- **Change:**
  - App, `blackboxStatusGuide.ts:27`: change the regex to `/^-- SQL Server 2019 (or|and) older/`.
  - Prototype: replace `SQL_SCRIPTS.perm`/`.nologin` and the 2019 variant with the text of `SQLGrantScript` (version picker swaps `VIEW SERVER PERFORMANCE STATE` and drops the comment line). Prototype `nologin` script must also stop creating a SQL login with a password: on this PC the recorder signs in with its Windows login.
  - Gate: one captured state is outside the scope of this note. In `who: other` "Copy a note for the server admin", the prototype has 1 scroll area and the built screen has 0. That follows from DEV-7 and DEV-12 (no SQL problem on another server, so no script in the note). Scope DEV-9 to `state.fixture?.who === 'pc'`.
- **Note:** The built admin note line ("- SQL Server: The login cannot read the health numbers." followed by the script) is fine, because the script's first comment already says "Run in SSMS as an admin".
- **See judgment call 1** for which login the script grants to.

## DEV-10: Redis password after typing over a saved connection (C, S)

- **Plain:** Once you edit a saved connection, it becomes a new connection, and the app drops its saved password. Whether the new one needs a password is unknown. So the true words are "Password (optional)" with "The saved password is not used. Type one if it is needed." Those are exactly what the prototype shows.
- **Why the built screen is wrong here:**
  - `web/src/components/BlackboxStatusDbChange.svelte:16-18`: `refusedHere = refused && !draft.pick`. Typing clears `pick`, so the hint goes back to "Redis refused the saved password. Type the new password." That refusal is about the recorder's current connection, not about what is now typed. The component's own comment at line 15 says the refusal "is no longer about what is typed".
  - `pwHint` ignores `draft.fresh`. The SQL form already uses the "not used" hint (`BlackboxStatusSqlSetup.svelte:29`, `T.notUsed` in `blackboxConnectionCopy.ts:26`), so Redis and MongoDB are also inconsistent with the SQL card.
- **Prototype bug:**
  - Line 1113 writes the right hint in place.
  - On the next full repaint, `pwRefused` (line 1057, `!ui.fm[id].pick`) flips back to the refused label and hint.
- **Change:**
  - App, `BlackboxStatusDbChange.svelte`: `refusedHere = refused && !draft.pick && !draft.fresh`. When `draft.fresh`, the hint is `T.notUsed`. Label then follows to "Password (optional)".
  - Prototype `:1057`: `pwRefused` also requires `!ui.fm[id].fresh`, and `pwFld` shows the line 1113 sentence when `f.fresh`.
  - The second case ("Test" with no password while the saved password is refused) is equivalent on both sides. The app asks before sending, and the prototype pretends to test. Keep the app's behaviour.

## DEV-11: MongoDB opening line after picking a saved connection (B, S)

- **Plain:** "Nothing answered at mongo01:27017" claims a test that never happened. The recorder still reads localhost:27017 until the form is saved, and that is what the app says.
- **Evidence:**
  - Proto `dbWhere` (around line 1048) uses `hostOf(ui.fm.mongo.uri)`, the draft.
  - Built `web/src/lib/blackboxAreas.ts:79` uses `'localhost:' + port` from the recorder settings.
  - Captured: proto `"Nothing answered at mongo01:27017. ..."`, built `"Nothing answered at localhost:27017. ..."`.
- **Change:** In the prototype, build the opening line from the saved (current) MongoDB address, not `ui.fm.mongo.uri`. No app change. The second line in that state ("The saved password is used" versus "Type it again") belongs to DEV-2.

## DEV-13: box sizes after a wording change (C, S, gate only)

- **Plain:** A longer or shorter line that wraps changes height. That is a fair knock-on.
- **Problems with the rule as written:**
  - It matches any `size: WxH`, so it also passes width changes.
  - Its `after` list includes DEV-15 and DEV-16, but its note names only DEV-2, 5, 6 and 7.
- **Evidence (scan of all 814 states):**
  - Most width changes do follow wording: chips "Not known from here" are wider than "Not set up", the shorter headline on another server, and the buttons in the DEV-17 state.
  - One does not. On "SQL Server > Check connection > What is recorded" (sqlperm, real), `p.hint` goes from 552 to 614 px at 1440, and from 270 to 332 at 390, while `details.wz-figs` shrinks by 20 px and the visible text is the same on both sides.
  - The same hint therefore sits in a different box: in the prototype it is inside the indented "What is recorded" fold, and in the built screen it is outside it. That is a real layout difference, not a wrap.
- **Change:**
  - Gate (`deviations.mjs`): DEV-13 covers height-only differences (proto width equals built width). Update the note to name DEV-15 and DEV-16.
  - App: move that hint inside the `wz-figs` fold, as the prototype has it (check the screenshot pair first).

## DEV-14: 359 px forms at 390 px (B, S)

- **Plain:** The prototype's Redis and MongoDB forms are 1 px wider than the page column, and the app is correct.
- **Evidence:**
  - Proto CSS `:160-161`: `.fields` and `.fld` are grid items with the default `min-width: auto`. The saved-connection `<select>` with its long option ("This PC (Memurai) (password saved)") forces 359 px.
  - Built: 358 px. Captured: `div.fields[0] size: 359x590` versus `358x610`.
- **Change:** Prototype CSS: `.fields { grid-template-columns: minmax(0, 1fr); } .fld { min-width: 0; }`. No app change.

## DEV-15: why a check failed (C, S)

- **Plain:** The server's sentence is the honest one, but the prototype's "Still" and "New problem" framing tells a beginner that the check they just asked for ran and what changed. The app knows both reason codes, so it can say that too.
- **Evidence:**
  - Captured (outcome "same"): proto `"Still not allowed to read the numbers the recorder reads."`, built `"The sign-in works, but this login is missing a right ..."`.
  - Built renders it with only a red icon (`BlackboxStatusGuide.svelte:24`). Nothing in the words says the re-check happened.
- **Live-data bug (app Go, not the recorder):**
  - `internal/dbcheck/map.go:35-37` maps every recorder `needs-grant` state to `permission_missing` ("The sign-in works, but ..."). The recorder uses `needs-grant` for a refused login too (`internal/blackbox/sqlwords.go:83-85`, reason `login`), and for a stopped SQL service (`:62-66`).
  - In both cases "The sign-in works" is false on live data.
- **Gate note:**
  - The captured "No login" plus "user name or password is wrong" pair comes from the test stub (`tools/prototypes/gates/blackbox-status/built-fixtures.mjs:47-49, 164-171`: `login_refused` with `sqlReason: 'login'`). The live path cannot produce that pair: this-PC checks go through `FromRecorderSQL`, which never returns `login_refused`.
  - On live data the "No login" card is probably unreachable: `sqlwords.go` sets `ShowGrant` for reason `login`, so `blackboxAreas.ts:93` `notFound` stays false.
- **Change:**
  - App:
    1. `map.go`: for `needs-grant`, return `ReasonWindowsAuth` when reason is `login`. Use `ReasonNotSetUp` (or a new "service stopped" sentence) when the service is stopped. Only reason `rights`, `query` or an empty reason gives `permission_missing`.
    2. In the guide, put a lead in front of `still`: "Still not fixed." when the new reason code equals the one the card had, and "New problem:" when it differs. Wording goes in `blackboxGuideCopy.ts`.
  - Prototype: replace its canned sentences with the matching server sentence, keeping its "Still" and "New problem" leads.
  - Gate stub: make the SQL "other" outcome return what live data can return (`windows_auth`).

## DEV-16: MongoDB password after typing over a saved connection (C, S)

Same finding and the same fix as DEV-10 (one component, `BlackboxStatusDbChange.svelte`, serves both). The MongoDB label becomes "Password (optional)" with "The saved password is not used. Type one if it is needed." when `draft.fresh`. The prototype's `pwRefused` gets the same `!fresh` guard.

## DEV-17: "Next" after a new problem (B, S)

- **Plain:** When the re-check finds a different problem, the step starts again. The prototype keeps the old "copied" tick, so it offers "Next" while its header says "Step 1 of 2" and not "done". The app shows only "Copy script" (primary) and "Change the whole connection", which is one clear action for a beginner.
- **Evidence:**
  - Built `web/src/lib/blackboxStatusGuide.ts:44-46`: Next appears only once `copied` is set.
  - Captured: the proto has `Next`, the built screen does not, and both headers read "Step 1 of 2".
- **Change:** Prototype: when the check answer changes the guide kind, reset `copied` (set it to undefined) for step 1. No app change.
- **Note:** In the app the "No access" and "No login" scripts are the same text, so copying again repeats identical text. That is harmless. As DEV-15 notes, this state may not occur on live data.

## Resolved by the updates (6 Dec 2026)
Gate run 40 (full, 1905 s) shows no state that differs for DEV-4, DEV-11 and DEV-17, so their entries were removed from the deviation list. The opened "More about this recorder" fold is covered by DEV-1 as a whole (the app keeps its existing recorder panel, the prototype draws the tools as inert buttons). The saved-connection alias of DEV-16 was dropped because the app now keeps the same "Password (optional)" label as the prototype.
