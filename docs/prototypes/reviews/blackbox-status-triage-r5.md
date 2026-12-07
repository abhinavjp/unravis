# Triage, round 1, whole-connection build (4 Dec 2026)

Reviews: `blackbox-status-r5-goldfish.md` (22), `-r5-clumsy.md` (11), `-r5-newbie.md` (12). Reviewers were fresh Sonnet, read-only. Fixed = changed in the prototype. Rejected = one-line reason. "G", "C", "N" = goldfish, clumsy, newbie finding numbers.

## Fixed

| Finding | Fix |
|---|---|
| G4 (blocker) Redis whole form, empty password "Passed" while the card says refused | Redis and MongoDB in the refused state: a blank password with the refused saved connection (or none picked) is rejected with "Redis still refuses the saved password. Type the new password." Picking a different saved connection still passes. |
| G1, N1, N2 hint is plain text, wrong place, contradicts the card | One shared hint line sits right under the failed fix text, only where an address can be wrong (no login, refused, no answer). It is not shown on rights failures or on later steps. Redis wording: "This could also be the wrong port. Redis is read on this PC, so only the port can change." Redis whole form adds "If your Redis runs on another server, install Unravis on that server." |
| G3, C10, N3 three equal buttons, link-styled whole button | "Change the whole connection" is an outlined button next to the one recommended primary. |
| G9, C8 saved but still No access, yet "Next: choose what to record" and Done | The banner after save has three variants: Fixed, Saved, and "Saved, but still no access" with no Done promise. |
| C2, C4 typed password lost opening the whole form | Typed guided-fix user and password carry into the whole form. |
| C7 junk server names and addresses saved as "Connection works" | SQL server and MongoDB address are checked for shape before the check runs. |
| C9, N5 localhost shown on an Another-server card; no way to switch on | Another-server cards name the server, never localhost. No-answer text adds "Ask whoever runs it to start it." |
| C10, G5, N4 "Save" label vs "Save and check" result, ambiguous "Change connection" beside Done | Whole forms read "Save and check". The recorded step shows the shared whole-connection button and Done. After a good check it lands on "what is recorded" with Done. |
| C11 whole forms lack the address hint | Added where an address can be wrong (see G1). |
| N12 Save and check below the fold on Redis refused at 390 | Checked at 390 below. |

## Rejected

| Finding | Reason |
|---|---|
| G2 status cards show only a small arrow | Status cards are intentionally tap targets (card opens the detail); a separate banner link would duplicate the card. |
| G6 Copy-a-note appears only after a failed test | Intended: nothing to ask the admin before a failure; the note carries the real error. |
| G7 Done reacts after about 1 s | Done is synchronous. The lag is the tool's 400 ms click guard, not the prototype. |
| G8 empty-password message far from Save | Error sits under its field and the field is focused and scrolled into view. |
| G10 Copy a note only copies | By design; no server-admin messaging exists and a new agent is out of scope. |
| G11 service-not-running has no fix button | The guided fix lives in the card. Reviewer did not open it. |
| G12 two chips side by side | Distinct states of two collectors. |
| G13, G14, G17, N7, N8, N9, N10, N11 jargon | Pre-existing terms, each explained in context or behind help in earlier runs. Not part of this change. |
| G15 SQL whole form too long | The form is the same one as first-time setup. Not changed here. |
| G16 Step 1 vs Step 1 of 2 | Existing guide numbering, not touched. |
| G18 After Mongo Save Sign-in shows "No password" | Correct: the whole connection replaces the old login. |
| G19 Redis "Same problem" change is small text | Existing pattern across all guides. |
| G20, G21 prototype controls | Prototype-only controls, not part of the product. |
| G22 Redis Not set up has no button | Setup lives in the guide. Not changed here. |
| C1 Another-server cards have no targeted fix | The recorder is not on that server, so no connection can be changed from here. Cards stay view-only with "Copy a note for the server admin". |
| C3 drafts kept for some fields only after Back | Draft rules are pre-existing and tested in earlier runs. |
| C5 made-up buttons replace the open form | Prototype-only. |
| C6 pick then edit resets dropdown | Intended: the pick no longer matches. |
| N6 "Check connection" not described | Pre-existing label and tooltip. |

## Honest limits

Redis stays read-only on this PC (only the port can change). Recorder, disk, files and time zone cards have no connection and keep their own fix. Nothing here is verified on live data. CLI, MCP and Code Mode twins are real-build items (BBCK-7, 8, 10, 11).
