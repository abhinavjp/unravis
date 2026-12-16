# Computer flows audit (2 Dec 2026)

Owner question (nachi, 2 Dec 2026): "It's not consistent while creating and updating or adding later too. Can we check that too. And create Playwright automation for all screens missing. And then review the flows of the same thing at different places."

Trigger: in the case "Sandbox", the Add files Check step could not save the computer `BG-SRV-UK-01` and only said "The computer could not be saved. Try again.". No time zone could be given for a Redis log. The same "computer" (a host: name, time zone, role) is made or changed in several places that do not behave the same way.

This audit is read-only on the code. It changes no app file. Fixes wait until PR A (branch `claude/sbx-a-import-zone-host`) is merged, because PR A is changing `web/src/lib/wizardHosts.svelte.ts`, `web/src/lib/copy/zoneChoiceCopy.ts`, `FixCard.svelte`, `CheckStep.svelte`, the Result-step re-detect and the hosts save error handling. Every fix item below is in `docs/BACKLOG.md` as "needs fix after PR A merges".

What was run: the new specs `tools/e2e/specs/computer-flows.spec.ts` and `tools/e2e/specs/screen-gaps.spec.ts` against the DEMO build. That is demo-only evidence. Nothing here was checked against a live server with the owner's data, so nothing is ticked in the backlog.

## 1. What a "computer" is on the server

`hosts.json` holds a list of hosts. It is read and written whole by `GET /api/hosts` and `PUT /api/hosts` (`internal/server`, `internal/hosts`). There is no patch call and no ETag.

| Rule | Server value |
|---|---|
| Name (`label`) | `^[A-Za-z0-9][A-Za-z0-9._-]*$`, at most 253 bytes. Hyphen, dot, digit and capital letters are fine. |
| Taken | Case-insensitive, across all names and all aliases. |
| Role | `iis`, `sql`, `mongo`, `app` (or empty). |
| Time zone | An IANA name or a Windows zone name. `local` and names with spaces or backslashes are refused. |
| Failure answers | 400 `invalid-hosts` (names the field and the rule), 400 `host-name-taken` (two entries claim one name; names the two by number), 500 `hosts-not-saved`, 503 `hosts-readonly`, 413 over 64 KB, 415 not JSON. |
| A file that is read in the computer's own clock | A Redis log (and other host-clock kinds) needs the host's zone; without it the file is kept with `tz-unlabelled`. |

## 2. Every place a computer is made, changed, picked or asked for

Short names: **saveHost** is `lib/wizardHosts.svelte.ts` (one queue per tab: read the list fresh, check "taken", write the whole list plus one new entry). **confirmHost** is `lib/discover.ts`.

| # | Place (screen path) | Code | Fields | Checks on the page | Time zone | Error text | Name already exists | What is sent | Words used |
|---|---|---|---|---|---|---|---|---|---|
| P1 | New case wizard, Files step, "Add a computer..." | `wizardHosts.svelte.ts` `saveHost`, `ZoneChoice`-style form | name, zone | `labelProblem` (case-insensitive, letters/digits/dot/hyphen, length) | text box with a list of zones; checked by `Intl` (rejects Windows zone names) | "The computer could not be saved. Try again." for every failure except locked | Shows "taken" message | whole list through the per-tab queue | computer |
| P2 | New case wizard, Check, `ZoneChoice` (a file with no zone) | `ZoneChoice.svelte`, `saveHostZone` | zone only (name chosen from a list) | zone via `Intl` | free text plus list, no default; offered only when the zone is empty | generic | taken is shown as an error | whole list; `saveHostZone` matches the name **case-sensitively** | "time zone", "the computer" |
| P3 | New case wizard, Create progress, "Add all N computers and try again" | `CreateProgress.svelte` `addAll` | none (name from the file) | none | none (saved with no zone) | **ignores the result of each save**; the retry then fails again with no reason | skipped silently | whole list per computer | computer |
| P4 | New case wizard, Create progress, fix button "Add X as a computer, then read FILE again" | `CreateProgress.svelte`, `ComputerFix.svelte` | name (zone only when the file kind needs one) | `hostNeed(kind)` only | optional text; for a host-clock kind it is required | generic | treated as success when no zone is needed | whole list | computer |
| P5 | Add files popup (Import popup), Check step, fix card | `FixCard.svelte` (PR A is editing it) | name, zone | `labelProblem` | a **select of 11 common zones, default UTC** (`COMMON_ZONES`) | generic ("The computer could not be saved. Try again.") | success when no zone is needed | whole list | "computer" |
| P6 | Add files popup, Check step, "Add all N servers" and Undo | `popupState.svelte.ts` `addAllServers`, `addComputer` | none | none | **saved with no zone** | each failure is reported with `addFailReason` (a different text from the wizard) | skipped | whole list per computer | "servers" |
| P7 | Add files popup / wizard, Redis log | `fileKinds.ts` `hostNeed` = `none` for Redis | name only is offered | none | **no zone is asked**, though the file is in the computer's own clock | generic or file stays unlabelled | n/a | n/a | n/a |
| P8 | Sources list, row details, "Times in" | `SourceEdit.svelte`, `saveHostZone` | zone only | `Intl` | free text with a list, no default | generic | n/a (edit) | whole list; name matched **case-sensitively** | "time zone" |
| P9 | Discover / connect scan result, `confirmHost` | `lib/discover.ts` | name, scan's zone, aliases | duplicate check **case-sensitive**; **bypasses the queue** | the scan's zone is sent unchecked; aliases are sent unchecked | generic | duplicate shown | whole list | host / computer |
| P10 | Case creation submit | `wizardSubmit.ts`, `wizardSubmitApi.ts`, `wizardCreate.svelte.ts` | computers attached to files | `saveHosts` skips a taken name silently | whatever was stored | generic | silent | whole list | computer |
| P11 | Servers panel (remote connect) | `Servers*` panel | host name, user | form checks only | n/a | the panel's own text | n/a | a different API (`/api/servers`) | server |
| P12 | A place to list, rename, remove a computer or fix a wrong zone | does not exist | | | | | | | |

Two rows are not "places" but explain the rest: the client check of the zone (`zoneNameProblem`) uses the browser's `Intl.DateTimeFormat`, so it rejects Windows zone names that the server accepts. The server is stricter about the name list than the page: aliases count as taken names on the server.

## 3. Inconsistencies, ranked by harm to a person

1. **The reason is thrown away.** The server says which field and which rule failed (400) or that it could not write the file (500). Every place on the page shows only "The computer could not be saved. Try again." (only a locked file gets its own words). The person retries the same thing forever. This is the "BG-SRV-UK-01" report. PR A fixes the Add files path only. Test: HOSTFLOW-09a/09b (fixme).
2. **A Redis log cannot be given a time zone.** The file is written in the computer's own clock, the page asks for a name but no zone (`hostNeed` is `none`), and the server then keeps the file as `tz-unlabelled`. The file is stuck. Test: HOSTFLOW-07a passes (it asks for a name, "Add" stays off until it has one); HOSTFLOW-07b and 07c are fixme.
3. **The page and the server disagree on what a time zone is.** The page rejects Windows zone names that the server accepts; `confirmHost` sends the scan's zone without any check. Test: HOSTFLOW-08b (fixme), HOSTFLOW-01 (server accepts).
4. **No way to see, rename, remove or correct a computer.** Zones can be fixed only from the Sources row and from the empty-zone fix. A wrong zone on a computer that has one, a typo in a name, or a computer made by mistake can only be changed by editing the file or calling the API. Test: none can exist yet.
5. **Lost update (fixed by BL-CF-05).** The list used to be saved whole with no version check, so two tabs, or the page and a scan, overwrote each other. The save now carries the revision of the snapshot it read: the server refuses a save without one (428) or with any other (412 `hosts-stale`) and keeps the newer list, and the page re-reads and re-applies what the person meant instead of replaying an old list. Test: HOSTFLOW-01 (the API refuses a save made from an older list and keeps the newer one), HOSTFLOW-10 (a second tab saves in between), HOSTFLOW-11 (a wizard save and a page save interleave).
6. **"Add all" hides failures in the wizard** (`CreateProgress.addAll` ignores each result) while the popup reports each one (`addAllServers`, `addFailReason`). The same button gives different feedback.
7. **A name that is taken is handled four ways.** Success when no zone is needed (P4, P5), an error (P2), a generic failure (P8), a silent skip (P3, P10). Test: HOSTFLOW-03 (taken name in three letter cases).
8. **Case rules differ.** `labelProblem`, `listedLabel` and the server are case-insensitive. `saveHostZone`, `hostProblem` and `confirmHost` are case-sensitive, so `bg-srv-uk-01` and `BG-SRV-UK-01` are one computer for the server and two for some screens.
9. **The zone field looks different in each place.** A select that defaults to UTC (P5), a free-text box with no default (P1, P2, P4, P8), nothing at all (P3, P6, P10). A computer made in P5 is silently "UTC"; one made in P3 or P6 has no zone.
10. **Names for the same thing.** computer, server, host, PC, machine, place. "Add all 2 servers" in the popup against "Add all 2 computers and try again" in the wizard; `this-pc` shows as "This PC". A first-time investigator cannot tell these are the same list.

Smaller ones, also in the backlog: `confirmHost` skips the per-tab queue (P9); an alias that collides with a name is not checked on the page; `ComputerFix` can save a computer with no role and no zone.

## 4. What the new specs prove (demo only)

`tools/e2e/specs/computer-flows.spec.ts` (HOSTFLOW-01 to 09):

- the server accepts hyphen, dot, digit and capital names and a Windows zone, refuses bad ones with a reason, and a refused list changes nothing;
- the New case wizard "Add a computer..." and the Add files popup fix card each add a computer with a hyphen, a dot, a digit and a capital name;
- a taken name in three letter cases, and two adds in a row keep both;
- the result-table fix button adds the computer and reads the file again, with a blocked then unblocked save;
- "Add all 2 servers" and Undo;
- a Redis log asks for a name and keeps "Add" off until it has one;
- the Sources list changes a zone twice, keeps the role, and refuses a zone the page cannot place with words.

Marked `test.fixme` (they assert the behaviour the owner wants; each was run once without `fixme` and failed for the right reason): HOSTFLOW-07b and 07c (Redis log needs a zone in the popup and in the wizard), HOSTFLOW-08b (Windows zone judged the same by page and server), HOSTFLOW-09a and 09b for a 400 and a 500 (the server's reason is shown). They can be switched on after PR A merges, one by one, as each fix lands.

## 5. Screens with no automation

Before this PR (no spec in `tools/e2e/specs`, no entry in `tools/screens/screens.json`, `tools/uiaudit/extra-screens.json` or its specs that opens it and checks what it does): nine.

1. Servers panel
2. Updates panel
3. What's new window
4. Code mode window
5. Failure panel (All operations, Failures tab)
6. Call inspector
7. Blackbox Diagnostics
8. Code badge
9. The Lite, Releases and setup screens (checked for layout only, no functional spec; counted as one)

Now covered by `tools/e2e/specs/screen-gaps.spec.ts`: SCRGAP-01 Servers, SCRGAP-02 Updates, SCRGAP-03 What's new, SCRGAP-04 Code mode, SCRGAP-05 Failure panel. After this PR: four are still without a functional spec (Call inspector, Blackbox Diagnostics, Code badge, Lite/Releases/setup). A Computers editor does not exist (P12), so there is nothing to automate yet.

Servers panel note: in the demo build the panel says it is not available (503 from `/api/servers`), so SCRGAP-01 checks that plain message and that nothing is sent when the form is empty. The connect path itself needs a real remote and is not verified.

## 6. What is left for after PR A merges

Each is a BACKLOG item with an id starting `BL-CF-` (computer flow) or `BL-SG-` (screen gap):

- one shared "add a computer" component and one save function (single queue, one place for names, aliases, case, zone);
- show the server's reason everywhere (then switch on HOSTFLOW-09a/09b);
- a zone for Redis and the other host-clock kinds in the popup and the wizard (then HOSTFLOW-07b/07c);
- one zone check shared with the server (then HOSTFLOW-08b);
- a Computers screen to see, rename, remove and fix a zone, with a version check so two tabs cannot overwrite each other;
- one set of words;
- more specs for the four screens still not covered.

## 7. What is verified where

| Claim | Verified how |
|---|---|
| Server contract (names, zone, 400 reasons, refused list changes nothing, a stale list is refused) | Playwright against the DEMO build (HOSTFLOW-01). Not run against a live server. |
| Page behaviour per place | Playwright against the DEMO build. |
| The inconsistencies in section 3 | Read from the code, and for items 1, 2, 3 shown by a test. Item 5 is fixed and its tests are named there. Items 4, 6 to 10 are from reading the code only. |
| The Sandbox case on the owner's server | Not reproduced here. |
