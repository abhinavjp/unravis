# Blackbox flows: one map for create, edit, add later, and cases

Status: a flow map for the prototype `web/prototype/blackbox-flow-real.html`. It describes the app as it is today (read from the code, file names below) and says where the prototype shows something that does not exist yet. Nothing here changes the real screens. The inconsistencies found while mapping are in `docs/ui/blackbox-flow-audit.md` (BACKLOG items BBFLOW-1 to BBFLOW-18, except BBFLOW-15, which is the prototype item itself).

Why this exists: the owner (2026-12-02) asked what the difference is between the two Blackbox pop-ups, why the SQL step looked broken, and for "one consistent end to end flow for black box creation and editing and all scenarios, what is done during case creation too".

## Words used here

| Word | Meaning |
|---|---|
| Blackbox | A small recorder that writes machine health figures (CPU, memory, disk, SQL Server counters, Redis, Mongo) to a folder. Unravis reads the folder. |
| This PC | The Blackbox recorder runs on the computer Unravis runs on. The app can install, start, stop and change settings. Code: `item.thisPc` (`web/src/lib/blackbox.ts`), `ThisPc` in `internal/server/blackbox.go`. |
| Another server | The recorder runs elsewhere. Unravis only reads its folder, share or address. No Start, Stop, Snapshot or settings. Text: `anotherServer` in `blackboxCopy.ts:103`. |
| Database | SQL Server, Redis or MongoDB. Two meanings exist and must not be mixed: a Blackbox collector (what the recorder records about it) and a case data source (what an investigation reads). See "Cases". |

## The paths

| # | Path | Starts at | What it does | Real code |
|---|---|---|---|---|
| P1 | Create a Blackbox for this PC | Blackbox panel > Place a Blackbox > This PC | Wizard: name, where (this PC), what to record, SQL (if found), Redis (if found), watch, keep, folder, review. Installs and starts the recorder. | `blackboxWizard.ts` `steps()` :109, `StepSql.svelte`, `PlaceWizard` |
| P2 | Create a Blackbox on another server | Blackbox panel > Place a Blackbox > another server ("pack") | Same wizard with Where = another server. It builds a package to copy to that server. Unravis does not run it. | `blackboxWizard.ts` `Where = 'pc' or 'pack'` :24 |
| P3 | Add one that already exists | Blackbox panel > Add (BlackboxAdd) | Folder, share or address (+ read key). Name is optional. Appears as a row; this PC if the folder is the local recorder's. | `BlackboxAdd.svelte` |
| P4 | Look at another server through the remote tool | Servers screen | Read-only look at a Salt-managed server. Today it never creates a Blackbox row. | `servers.ts`, `internal/server/servers.go` |
| P5 | Edit later | Blackbox panel > row > status pop-up | This PC only: Apply settings (port and address are locked once set), Type a new read key, Collect SQL data, Redis Connect, Mongo Connect. Another server: nothing to edit except the read key (address kind). | `BlackboxPanel.svelte` :531, :647, :658 |
| P6 | Add a database later (SQL, Redis, Mongo) | Status pop-up > the card > Set it up / Connect | This PC only. SQL = "Collect SQL data" section. Redis and Mongo = a Connect pop-up. Another server: no way (see audit BBFLOW-8). | `blackboxStatus.ts` `techCards` :112 |
| P7 | Start a case that uses a Blackbox or a database | New case > source step > "Blackbox recorder", "SQL Server", "Redis", "MongoDB" tiles | Blackbox tile saves a recorder immediately. The other tiles add case data sources. | `sourcewiz/BlackboxCard.svelte`, `FindOnPc.svelte`, `SourceStep.svelte`, `sourceWizardCopy.ts` |
| P8 | Add later inside an existing case | Case > sources > add a source, or Blackbox panel > row > Use in this case | The case keeps only the Blackbox name (tag `blackbox`). One Blackbox per case. | `BlackboxCaseUse.svelte`, `blackboxCase.ts:6` |

## Rule table: which pop-up shows which card and buttons

The two pop-ups the owner compared are the same screen (`BlackboxPanel.svelte` status view). What differs is `item.thisPc` and what the recorder reports.

| Thing on the pop-up | This PC | Another server | Rule (code) |
|---|---|---|---|
| "This PC" chip next to the name | shown | not shown | `BlackboxPanel.svelte:506` |
| Start, Stop, Snapshot, Update | shown (only the ones that make sense now) | never | `pcControls`, `:587-627` |
| Check again button | shown | shown (the main button) | `:609`, `:625` |
| Apply settings (fields) | shown when the recorder has readable settings | never | `:531`, `thisPc.settings` |
| Type a new read key | address kind, or no key saved | address kind only | `canChangeKey` :413 |
| SQL card | from the service manager plus the recorder's status page | from the recorder's status page only, with "another server" wording | `sqlCard` `blackboxStatus.ts:35-59` |
| Redis card | needs the recorder's Redis settings | never | `redisCard` :62-83 |
| Mongo card | shown when installed | never | `mongoCard` :86 |
| Sites card | needs settings | never | `techCards` :112 |
| Collect SQL data section | shown when the recorder is installed | never | `:658` |
| Use in this case | shown when a case is open | shown | `BlackboxCaseUse.svelte` |
| Remove | "Forget this place" (the folder and recordings are left as they are) | same | `blackboxCopy.ts:143` |

Four states for each database card (SQL, Redis, Mongo):

| State | Chip word today | What the card offers (this PC) | What the card offers (another server) |
|---|---|---|---|
| Set up and working | Recording / on | Nothing to do | Nothing to do |
| Not set up | Not installed / off | "Set it up" opens the setup (SQL section, Redis or Mongo Connect) | Note only (a gap) |
| Failed | Needs access, Password refused, Cannot reach, Needs read rights | The fix text and the Connect pop-up | Note only (a gap) |
| Turned off | off / auto-off | Turn it on | Note only (a gap) |

## Shared building blocks (same wording, buttons, states everywhere)

| Block | Where it appears | One wording | Today |
|---|---|---|---|
| Status pop-up | Blackbox panel row; Servers; case Blackbox use | Name + state sticker + "This PC" chip + next step line | one component |
| Database chips | pop-up cards, side row, review step | SQL Server, Redis, MongoDB (full names) with the same state words | casing and "Mongo" differ (BBFLOW-5, -7) |
| Setup steps | wizard, edit, add later | Same order: Name, Where, Record, SQL, Redis, Mongo, Watch, Keep, Folder, Review | wizard lacks Mongo (BBFLOW-12) |
| Check box ("Check connection") | status pop-up Connections section and each setup step | One sentence, one result word, one button | not built yet (BBCHK-3, deferred); three different button words today (BBFLOW-6) |
| "Set it up" entry | any card whose state is Not set up | One button, opens the same step you would see in the wizard | prototype shows it; the real app has three different entries |
| Edit entry | any set-up database | "Change" opens the same step with values filled in | prototype shows it; real is Apply settings + Connect pop-ups |

## Cases

- Case creation offers a "Blackbox recorder" tile. Choosing it takes a name and a place; "Add this recorder" saves it right away, not when the case is saved (`sourceWizardCopy.ts:10-11`, `BlackboxCard.svelte`). The case then points at it by name.
- A case reads one Blackbox (`blackboxCopy.ts:486`). Case creation does not say so.
- "SQL Server", "Redis", "MongoDB" tiles in case creation add data to investigate. They are not the recorder's collectors. A case can still use a Blackbox that records the same database.
- Add later in an existing case: the Blackbox panel's "Use in this case" button, or the case's Add source flow. The case keeps only the name, never the address, the folder or the read key.

## Prototype versus real

| Shown in the prototype | Real? |
|---|---|
| Pop-up cards and buttons, setup steps, case source step (real Svelte components) | Real code, fixture data |
| Rule table and "Why you see this" lines | Derived from the real rules above, new copy |
| Check connection buttons, the eight scenarios | New (BBCHK-3 deferred); answers use the text of `internal/dbcheck/result.go` |
| One "Connections" list that treats this PC and another server the same | Proposed, not built |
| Setting up Redis or Mongo for another server | Planned only; saved sign-ins for another server do not exist yet |
| SQL step layout (stacked options, figures behind a toggle) | Proposed CSS; the real component is fixed separately |
