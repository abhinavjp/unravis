# Triage, design revision 3, review round 1

Three fresh reviewers: goldfish (`-r3a-goldfish.md`), first-time user (`-r3a-first-time.md`), clumsy user (`-r3a-clumsy.md`). The files are condensed from each reviewer's reply. The goldfish file lists the two blockers and the majors. One in, one out: each fix replaces or removes text.

## Fixed

| # | Finding (who) | Fix |
|---|---|---|
| H1 | Closed card shows green "Recording" next to red "1 to fix" and never names the problem (goldfish blocker, first-time) | The closed card's chip names the thing: "SQL Server needs you" (or "Recorder stopped"). The count chip goes. |
| H2 | Heading says "Everything works" after Start SQL while Redis and MongoDB read "Not set up" and Gaps shows 682 old gaps (goldfish blocker) | "Everything works" only in the made-up all-good state. With real data and nothing to fix the heading is "Nothing needs you now". |
| H3 | "Proposal, waiting for the owner's OK" on every "How much to record" panel, still there after Save (all three) | The chip leaves the panels. The panel shows only "Now: ...". The proposal wording moves to the yellow bar note. Not shown on Not set up, Refused or No answer cards. |
| H4 | "Next" without copying marks "Step 1 done: you have the script" (clumsy, goldfish, first-time) | One button "Copy and next" replaces "Copy script" plus "Next". Step 2 has a "Show the script" link and Back on step 2 goes to step 1. |
| H5 | "Copy script" and "Copy command" say nothing; "Copy admin note" says "Copied" (first-time, clumsy) | Every copy button shows "Copied." next to itself. |
| H6 | Redis and MongoDB password step: "I did it, check again" on a form, second "Change the sign-in" button does the same, wrong value empties the fields (all three) | One button "Save and check" on the password step; "Change the sign-in" removed from that card; a wrong password keeps the login name and the address. "I did it, check again" stays on step 2 (admin command). |
| H7 | Esc during "Checking..." drops the answer; overview stays stale (clumsy) | The check result updates the shared state even if the pop-up screen changed. The overview and card always show the newest state. |
| H8 | "Past gap" and "Warning level: Fixed: 3 missed readings" (goldfish, first-time, clumsy) | Chip "Old gaps"; the warning line becomes "A gap is 3 missed readings in a row." |
| H9 | SQL, Redis, MongoDB "Light" and "Normal" both read "Standard" (goldfish, first-time) | On those cards the choices are Normal and Detailed, plus Custom. The Recorder card keeps Light/Normal/Detailed with the arithmetic cost ("3 times the disk" for 5 s, a quarter for 60 s). No invented megabyte figures. |
| H10 | Disk step points to a control that is not there (goldfish) | The Disk card's "How much to record" has "Keep for ... days" and "Size cap" in Custom, named in the step. |
| H11 | Admin note panel stays after Fixed or after the problem changes, describes the old problem; "Create the login first" text contradicts its placeholder (goldfish, first-time) | The note is rebuilt or cleared when the problem changes. The password line reads "Choose a long password, then type the same one into Unravis." |
| H12 | Stopped recorder shows red "Stopped" plus a green tick and "Saves a reading every 15 seconds" (clumsy, goldfish) | No tick on a stop; the table row reads "Reads every 15 seconds when running". |
| H13 | "Service still not running" repeats the same advice (first-time) | Second failure: "Still not running. Check that PowerShell was opened as administrator." |
| H14 | MongoDB "No answer" does not show what was tried (goldfish) | The card shows the address and port that were checked. |
| H15 | "Test only" result sits at the bottom of the form (goldfish) | The result appears directly under the buttons and scrolls into view. |
| H16 | Focus lost during "Checking..." (clumsy) | The button stays focusable (aria-disabled), focus stays on it, then moves to the result line. |
| H17 | "x" named "Close this Blackbox" sounds like stopping it (clumsy) | Labelled "Close". |
| H18 | "Standard detail." looks like leftover text (clumsy) | "Reads the basic health numbers." |
| H19 | Yellow bar takes 40 percent of a phone screen (goldfish, clumsy) | Collapsed behind one "Prototype controls" button at 390. |
| H20 | "login", "SSMS" unexplained (first-time, goldfish) | "?" explains: "A login is the name and password the recorder uses to sign in to SQL Server." The admin note names which version line to run. |
| H21 | After saving Redis the SQL "1 thing needs you" banner disappears though SQL is still off (goldfish) | Banner recomputed from state; builder verifies. |

## Rejected

| Finding (who) | Reason |
|---|---|
| "Every 15 s. Read 2 min ago" shown as healthy (first-time, goldfish) | The snapshot has no read time; the time is a stand-in named in the yellow bar. The real build uses the real last reading. |
| Another server looks the same as This PC (goldfish) | One real machine in the snapshot; the real build reads the other server. "View only" is shown. |
| Clicks ignored in the first 0.4 s (first-time, clumsy) | Guard against double-click landing on the next screen (round 2 ruling). |
| "None" problem state still says 1 thing needs you (clumsy) | The real snapshot has SQL switched off. That is true data. |
| Typed text kept after Esc or click outside with no sign (clumsy) | Round 2 ruling: drafts are kept so nothing is lost. |
| Script pasted into the masked password box accepted (clumsy) | A normal password field. |
| Browser Back leaves the page (clumsy) | A standalone file has no routes; the real app handles it. |
| "?" is 32 px on desktop (clumsy) | 44 px at 390 where it matters; desktop is pointer driven. |
| Redis "Step 1" with no "of N" (goldfish) | Step 2 appears only if needed. |
| Explain Tailscale, snapshot, program version (first-time) | Not part of this change; the "?" covers snapshot. |
| Disk "press Start recording" not found on the service-stopped Recorder (first-time) | The service-stopped card has its own fix; the Start button exists on the disk-stopped card. Builder verifies. |
| No MB per day for Detailed (first-time) | Would be invented data; arithmetic shown instead (H9). |
