# Recorder connect: triage of goldfish round 3 (the redesign)

Review: `recorder-connect-r3.md` (fresh Sonnet via `claude -p`, 30 Nov 2026 about 19:40 UTC). This was the last round (cap of 2 reached).

| # | Finding | Decision |
|---|---|---|
| 1 | Card offers only "Connect Redis", Mongo hidden in Open status | Fixed: the card shows one button per program that needs action ("Connect Redis", "Connect Mongo"). |
| 2 | Greyed "Next" with no reason | Fixed: a one-line reason sits above it ("Next unlocks after a successful check. Press Check first", or "tick I accept this"). |
| 3 | Prefilled address and user look like they were typed by someone | Fixed: both hints now say they are suggestions and how to change them. |
| 4 | "Refused" wording blames the user, action far away | Fixed: a first-time state says "no read-only user yet, that is normal" (separate from a real refusal); both name the button below. |
| 5 | Step 2 needs outside knowledge; password "(optional)" in step 1 | Partly fixed: step 2 has its own "Choose a password for the new user" field, filled into the script and the copy; the confusing "replace CHOOSE_A_PASSWORD from step 1" note is gone; a failed test with no password says so. Not done: a button that runs the script for the user. The recorder must not hold admin rights; SQL works the same way (script, then test). |
| 6 | No "tested just now" signal | Fixed: every result ends "Tested at HH:MM UTC". |
| 7 | Setting Redis to Works changes the card silently | Fixed: the card shows a green "Redis: recording" chip. |
| 8 | "Last reading" times differ | Fixed: the card, the status list and step 4 all say "UTC, 30 Nov"; step 4 now says "First reading". |
| 9 | Three-claim paragraph | Fixed: one line on the card; the rest sits under "What else can change?". |
| 10 | Redis and Mongo never described | Fixed: step 1 opens with one plain line ("Redis is a database program. The recorder is Unravis's part that writes down readings from it."). Rest of the jargon is set by the shell (Glossary) and was not touched. |
| 11 | "Add one by folder, share or address" dead | Rejected: existing shell stub, marked `data-stub`, not part of this slice. |
| 12 | Header items unreachable behind the panel | Rejected: the panel is a modal, by design; header items are the existing shell. |
| 13 | Three "Start the tutorial" buttons, auto bubble | Rejected: owner rule (14:07 UTC): one replay button per screen, bubble only on the first visit. The reviewer saw the first visit. |
| 14 | "Step 9" block inside the status window | Rejected: existing status screen, already ruled on earlier. Not part of this change. |
| 15 | Status numbers without a "normal" | Rejected: existing status screen; separate item. |
| 16 | Step 4 old-version warning has no action | Fixed: now says what it means and how to switch later. |
| 17 | Result and Check hidden behind footer | Fixed: scroll margin above the footer; checked at 1440 and 390 (result and Check button both above the footer). |

New checks: `chk-r3.js` (20 checks, both widths); the old script (804) updated for the new wording and passes.
