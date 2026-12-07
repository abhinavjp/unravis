# Triage, round 1: Blackbox "Open status" prototype

Three fresh reviewers: goldfish (`-r1-goldfish.md`), first-time user (`-r1-first-time.md`), clumsy user (`-r1-clumsy.md`). One in, one out: each fix removes or replaces text rather than adding to it.

## Fixed

| # | Finding (who) | Fix |
|---|---|---|
| F1 | Check connection wipes the typed fields (clumsy blocker, first-time, goldfish) | Check keeps every field; the result line replaces the old one. |
| F2 | Start / Save / Stop change nothing; "In the real app ..." and "(simulated)" text (all three) | Each action changes visible state: Start turns the SQL card to Recording, Save shows "Saved" with the current sign-in, Stop turns the recorder badge and card to Stopped and offers "Start recording". The "real app" and "(simulated)" wording is removed. |
| F3 | Empty or swapped fields accepted (clumsy, goldfish) | Validate: empty field gets a red hint under it and the action does not run. |
| F4 | Stale result lines pile up (all) | One result line per screen, replaced each time. |
| F5 | "Start it" opens a form with three equal buttons and no current sign-in (all) | Rename to "Set up SQL". Show "Now: <method>" at the top. Primary action is one button; "Check connection" is secondary. SQL when running shows the current sign-in and a "Change" entry like Redis and Mongo. |
| F6 | Another server: Time zone offers "Change" (first-time) | Hidden; the read-only reason is shown on the card. |
| F7 | Another server note: text unseen, two labels (all) | One label, "Copy a note for the server admin". The note text is shown in the pop-up after copying. |
| F8 | Backdrop click does nothing; Esc closes everything; no focus trap; focus lost (all) | Backdrop closes. Esc closes only the open help or cancels only the stop-confirm, then goes back one level, then closes. Focus is trapped and returns to the row. |
| F9 | "Needs a right" / "Fix the right" is jargon with no fix (all) | "Not allowed to read health data" and "Give the login access". The screen shows the one grant line the server admin runs, with a copy button. |
| F10 | Disk "See what to do" shows facts only (all) | The detail now says what to do: free space, move the folder or lower the cap. Below the stop limit the headline says "Recording has stopped". |
| F11 | Redis/Mongo "Fix it" loses the problem; Check message contradicts the card; Mongo offers sign-in for an address problem (all) | The problem sentence stays on top. Labels per problem ("Change the sign-in" for Redis, "Change the address" for Mongo). The check result matches the card. |
| F12 | Headline starts "Recording." when something is wrong (goldfish, first-time) | Headline states the worst problem first: "1 thing needs you", "Recording has stopped". |
| F13 | Gaps card has no verdict; 21.6 hours looks serious (goldfish, first-time) | Sub-line "Longest 21.6 hours with no readings"; amber state chip when over the threshold. |
| F14 | "Info" aria label; "Not set up" repeated three times (goldfish, first-time, clumsy) | Info label removed. "Not set up" shown once per card. |
| F15 | Tiles look static (goldfish, first-time) | Chevron on every tile that opens. |
| F16 | Buttons at the fold; "?" 24 px (first-time, clumsy) | Sticky footer for the action row; "?" and "×" at least 32 px at 390 px. Enter submits. |
| F17 | Dead "Opens ..." lines for Change / Set up / Open folder (goldfish) | Each opens a small real panel in the prototype or states which existing app dialog it opens. |
| F18 | Disk figures disagree (goldfish) | Disk card says "63% free on D:"; Files card says "100 MB of 2 GB, kept 7 days" with the first reading date. |
| F19 | Yellow prototype bar is a wall of text (goldfish) | Cut to one line plus a "?" for the details. |
| F20 | "Last reading" absolute only (first-time, goldfish) | Show "x min ago" on top of the date, computed from the snapshot time. |

## Rejected

| Finding (who) | Reason |
|---|---|
| Browser Back leaves the page (clumsy #3) | Prototype is a standalone file; the real app opens a modal and has its own history handling. |
| Typed values lost on radio switch (clumsy #2, partial) | Kept per method inside the pop-up now (part of F1); a warning dialog is not added. |
| "Recording" shown beside "SQL Stopped" (first-time) | True and stated plainly: the recorder records, one part is off. Headline wording changed (F12). |
| "Another server" shows this PC's computer and drive (goldfish #12) | The snapshot is one machine's data; the prototype labels it. The real build reads the other server. Header says so. |
| "Blackbox" and "web" unexplained (goldfish) | Page names owned by the app, not this screen. |
| Explain UTC and "case" in more detail (goldfish #19) | Adds text; "?" help already covers them. Wording shortened instead. |

Round 2 needed: yes (a blocker and more than three majors).
