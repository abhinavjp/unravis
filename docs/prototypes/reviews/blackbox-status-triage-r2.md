# Triage, round 2: Blackbox "Open status" prototype

Three NEW fresh reviewers: goldfish (`-r2-goldfish.md`), first-time user (`-r2-first-time.md`), clumsy user (`-r2-clumsy.md`). Round 1 blockers are gone: no reviewer reported a blocker; all three finished every task at least "Partly". This is the last round (no third without asking). One in, one out: each fix replaces or removes text rather than adding to it.

## Fixed

| # | Finding (who) | Fix |
|---|---|---|
| G1 | The card behind the pop-up stays at "1 to fix" and "Last reading" after SQL starts or the recorder stops (all three, majors) | The closed card is rendered from the same state as the list: chip "All fine" / "N to fix" / "Stopped", and a green "Recording" or red "Stopped" word. Updates when the pop-up changes anything. |
| G2 | Check connection says "Passed" for garbage and keeps "Passed" after the fields change (all three, majors) | The result line clears on any edit. The stand-in check fails for values containing "wrong", "bad", "nosuch", swapped-looking values (spaces in the server name) and over-long values. The "?" in the yellow bar says the check is simulated. The Windows-login pass names what it tested. |
| G3 | Typed text lost on Back, Esc, backdrop click (clumsy majors) | Drafts for each form are kept in memory until Start or Save succeeds, and restored on reopening, so any way of leaving loses nothing. |
| G4 | "Everything works" beside an amber "Long gap" with no meaning or next step (goldfish, first-time) | A gap that is in the past is not a warning: neutral chip "Past gap". Gaps detail gets one line: "Usually the recorder was off or the PC was asleep. Nothing to do unless you need that time." |
| G5 | After Start the button turns into "Save sign-in", no finish (goldfish, first-time) | After success the footer shows one button, "Done", which returns to the list. "Save sign-in" shows only when the recorder is already on and the sign-in changed. |
| G6 | Recorder "Stopped" sits in THE REST while the headline says "Recording has stopped" (clumsy) | A stopped recorder is listed under NEEDS YOU. The duplicate "Stopped by you / Stopped. The recorder is not recording" lines become one. |
| G7 | Redis/Mongo "Saved" is not reflected on the card; empty Redis password refused (clumsy, goldfish, first-time) | After Save the card shows "Saved, not tested yet". Redis password may be empty; hint "Leave empty if Redis has no password." |
| G8 | Disk "See what to do" mentions a size cap and keep time with no control (first-time) | The line is cut unless the real app has a control for it (builder checks `BlackboxPanel.svelte`); the remaining steps are free space, move folder, then Start recording. |
| G9 | "Open the folder" takes two clicks (goldfish, first-time) | "Open the folder" opens the folder directly; "Copy the path" is the second button. |
| G10 | No "view only" sign on Another server before opening a tile (goldfish) | A "View only" chip next to the pill. The Disk button reads "Details" like the rest. |
| G11 | The copied note is far from the button (goldfish) | The note appears directly under the button. |
| G12 | Double-click lands the second click on the next screen (clumsy) | Clicks within 400 ms after a screen change are ignored. |
| G13 | Focus lost after Start/Save/Stop/Start recording; "×" last in tab order; no dialog role (clumsy) | Focus moves to the result line or the new primary button. "×" first in the DOM. `role="dialog"`, `aria-modal`, labelled by the title. |
| G14 | "?", "×" below 44 px at 390 px (clumsy) | 44 px targets at 390 px. |
| G15 | Pills ("Blackbox", "web") look clickable (goldfish) | Pills drawn flat, no hover. |
| G16 | "Take a snapshot" unexplained; snapshot message differs by state (first-time, clumsy) | One hint line under the button: "Saves the current state to a file." Same message in every state, with the path. |
| G17 | "Last reading (2 min ago)" frozen while stopped (first-time) | When stopped, the "(2 min ago)" part is dropped and the row reads "Stopped by you". |
| G18 | Raw GRANT line with no meaning (goldfish, first-time) | One plain sentence replaces "Ask the server admin to run this line once": "This lets the login read the server's status numbers. It cannot change data." |
| G19 | Time zone save does not refresh the tile (goldfish) | Tile updates at once. |
| G20 | First-screen card does not say the recorder works (goldfish task 1) | Part of G1: the card shows "Recording" and the count together. |

## Rejected

| Finding (who) | Reason |
|---|---|
| Another server shows the same computer, folder and drive as This PC (goldfish, first-time) | The snapshot is one real machine; inventing a second would be fake data. The real build reads the other server. Already named in the yellow bar. G10 adds "View only". |
| Disk shows 8% free in Many problems against 63% in Real (goldfish) | Many problems is a labelled synthetic state. |
| Files "First reading 26 Nov" against "kept 7 days" disagree (first-time) | Real data from the snapshot; the first reading is older than the keep setting because cleanup runs later. |
| Explain "Blackbox", "web", "Tailscale", "program version", "UTC" in place (all) | Product and page names owned by the app, not this screen; the "?" covers the rest. Adding text breaks the budget. |
| "Many problems": SQL button below the fold at 1280x900 (first-time) | The panel scrolls and has a sticky footer; four problems cannot fit. Card padding trimmed only. |
| SQL stop button missing on the SQL card (clumsy) | Out of scope: stopping SQL alone is not in the brief. Logged in `docs/ui/blackbox-status-feedback.md` as a question for nachi. |
| "Last reading 2 min ago" against a 15 s interval looks broken (clumsy) | The time is computed from an assumed read time and is labelled in the yellow bar "?". The real snapshot has no read time. |

Round 3: not run. Remaining findings are minor or are limits of a standalone prototype.
