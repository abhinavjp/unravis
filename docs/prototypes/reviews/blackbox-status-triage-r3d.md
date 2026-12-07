# Triage, review round 3d (extra pass on the changed screens)

Sources: `-r3d-goldfish.md`, `-r3d-clumsy.md`. One fix pass, then done. No further full round without nachi.

| # | Finding (who) | Fix |
|---|---|---|
| M1 | Stray "false" on SQL, Redis, Mongo cards (both) | Remove it. |
| M2 | Save and "Not saved yet" far away; footer offers Stop recorder (both, major) | A sticky bar at the bottom of every What to record panel: "Not saved yet" with Save and Discard whenever something changed. |
| M3 | Back, Esc, x drop unsaved changes silently (clumsy, major) | With unsaved changes, Back, Esc and x ask "Save your changes?" with Save, Discard, Keep editing. Overrides the round 2 "keep drafts" ruling for these panels only. |
| M4 | Locked rows look untickable, reason only on hover; "Pick the figures one by one" not true (goldfish) | Every locked row shows the visible word "always on". Custom text: "Tick the groups you want." |
| M5 | Cost never stated; SQL helper line never changes (both, major) | A cost line that follows the choice, using arithmetic only: How often "Every 5 s keeps 3 times as much as every 15 s. Every 60 s keeps a quarter." SQL: Standard "Reads the 13 figures below.", Everything "Adds more safe figures. The app does not list them yet.", Deep "Adds heavier checks and uses more of the server." No invented numbers. |
| M6 | Extra Windows counters counts as recorded while empty; error far from Save (goldfish) | Counts 0 until a line is typed; the error sits under the box. |
| M7 | "Included" heading above unticked rows (goldfish) | Heading becomes "Choose what to record". |
| M8 | Reset leaves How often and Log folders changed; Log folders edit not counted (clumsy) | Reset restores everything the starting point sets, including How often and Log folders; Log folders counts as a change. |
| M9 | Edited saved connection keeps old name and fields (clumsy, major) | Editing the server, user or address clears Connection name, Remember password and the saved-password note, and shows "This is now a new connection." |
| M10 | Blank password says "Connection works."; card says "Saved on this PC" with no password (both) | Result says "Connected without a password." only when no user name was given; with a user name and no password: "You gave a user name but no password. Add the password or clear the user name." The card says "No password" when none. |
| M11 | Mongo encryption has no hint (goldfish) | Hint: "Choose On unless your MongoDB uses its own certificate. Ask whoever runs it." |
| M12 | Redis first-argument option stays on with Slow commands off (clumsy) | Disabled with the note "Needs slow commands." |
| M13 | "Save anyway" vs "Save" (clumsy) | Footer shows "Save (still no access)" with one hint line, and drops the extra "Save anyway". |
| M14 | "Found on this PC" shown for Another server (goldfish) | "Found on this server" when remote; the Recorder card says "View only here. Open it on that server to change what is recorded." |
| M15 | Two date formats (clumsy) | One format "3 Dec, 16:14" everywhere. |
| M16 | Success line vanishes after 5 s (goldfish) | Stays until the next action. |
| M17 | Test only looks like a link (goldfish) | Outlined button. |

## Rejected

| Finding | Reason |
|---|---|
| Clicks ignored in first 300 ms (clumsy F10) | Double-click guard, round 2 ruling. |
| Esc does nothing (goldfish F18) | Esc steps back one level; the clumsy reviewer saw that. |
| SQL has no Custom (clumsy F3) | The real SQL step has no Custom either. |
| "Remember password" hint is long (goldfish F19) | Real SQL wizard wording. |
| About 20 tab stops, 12 "What is recorded" links (both) | Same pattern as the Place Blackbox wizard, collapsed by default; M2 puts Save in reach. |
| Also watching / Program version / Old gaps jargon | Earlier rulings. |
| Mongo trust choice not checked by Test only (goldfish F11) | Stand-in; M11 hint only. |
| Saved connection names do not show the server (goldfish F10) | The real picker shows the label only. |
| Dialog returns to the list after setup (clumsy F11) | Earlier ruling, list shows the new state. |
