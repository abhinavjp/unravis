# Check this PC (doctor journey): owner decisions on the gate report

Source: nachi, 12 Dec 2026 07:56 UTC, message `cmsg_0154i2a1DFEjyop1DCimMhQM2iwimP6FAjf9ZgrNtwpP7C`, answering the wizard `Unravis-Doctor-Deviations-Wizard.html` (built from `D:\Scratch\wizard\fid\`) for the gate run on the build of branch `claude/bbrel-doctor-fidelity`.
Rule: anything he did not answer is not approved. NOT SURE on questions 1 to 3 means not approved yet; NOT SURE on questions 4 and 5 means go with the recommendation and flag it.

| Id | His answer | What happens | State |
|---|---|---|---|
| DEV-2, DEV-3, DEV-4, DEV-8, DEV-9 (QA wording) | APPROVE ALL FIVE as built | `approved: true` | approved |
| DEV-6 + LIM-3, DEV-7, DEV-10 + DEV-11 (QB behaviour) | APPROVE ALL THREE as built | `approved: true` | approved |
| DEV-1, DEV-12, LIM-1 (QC layout) | APPROVE ALL THREE as built | `approved: true` | approved |
| QD how the fixes were built | A: accept a documented exception for this build. His note: "Do not break the rule again" | see "Documented exception" below | approved, this build only |
| QE how many pictures a person looks at | A: eyes on one pair per distinct screen or state (about 60 distinct screens) | `reviewScopeApproved` for this screen; verdicts are written per distinct screen | approved |

## DEV-5 and LIM-2 (asked afterwards, approved)

They were not in the first wizard. nachi was asked in plain words and answered "Approve" on 12 Dec 2026 12:35 UTC, message `cmsg_0154i2a1DFEjyop1DCimMhQM4Y2CCBJGuYF3YcKB4mzvhP`. What he approved: step titles that use the recorder's own wording ("Let Windows start the service", "Change one recorder setting" is replaced by the prototype's port title); the prototype's read-only "Read the recorder status" step is not a step in the built screen (the screen re-checks itself); in the switched-off-in-Windows case step 1 is itself an "Ask Windows, then run it" step (his order of 11 Dec 2026 20:57 UTC); four steps stay copy-only on purpose: the SQL grant in SSMS (his parked decision), fetching the SQL certificate, removing the SQL service, and installing the recorder (done from the This PC page). The gate does not follow two path families because of this (the copy press under the sc.exe repair step of the disabled case, and the copy press of the install step).

## Documented exception (QD): how this build was made

The pipeline (`docs/prototypes/PIPELINE.md`, "All implementation work is done by hub jobs") says implementation goes through hub jobs and is recorded in the screen's packets ledger. For this build only, the fixes that made the gate clean at 1876 of 1876 states (header, counters, pop-up width, consent bar, outcome order, grant step, timeout screen, SQL step wording, sign-in starting on Windows authentication, about 25 differences) were made by Sonnet helper agents inside the working session, not by hub jobs. He accepted that as a one-off. The Windows-approved fixes added afterwards (update-recorder, apply-settings, enable-sql, repair-service, repair-sql-service, the review fixes and the gate simulator update) were made by hub jobs 107094, 107095, 107096, 107097 and 107098 and read in full before being applied. From now on all implementation goes through hub jobs; helper agents are used for review and gate runs only.

## Per-pair verdicts (QE)

`blackbox-doctor-journey.verdicts.json` holds one verdict per distinct screen or state, written after opening the screenshot pair: identical renders share the verdict of the pair that was looked at. The gate's own automatic comparison still covers every state.

## Four small differences accepted (24 Dec 2026)

Owner card answer "Accept them and merge today", 24 Dec 2026 14:13 UTC, message `cmsg_01VVUHoHEyyvssnDwyqE3iAc8dkUR8jjCeU8e5Qv85nNVq`, on card `cmsg_01VVUHoHEyyvssnDwyqE3iAcRB71Kbf7ZdKz8F5mKrYypn`. It covers exactly these four, recorded as known and filed as BL-1324:

1. After a second "Ask Windows, then run it" on "SQL Server refused the recorder" the built screen stays scrolled down; the prototype returns to the top.
2. Collections screen: icon, fold marker and "How to fix" wording.
3. Spacing offsets of 2 to 6 px ("Try again" on phone, the SQL administrator paragraph in dark, the pop-up header gap, which is shared styling).
4. Phone: the "Run as administrator" pill wraps inside the line, and the pop-up has margins while other recorder pop-ups are full screen.

The gate itself reported none of these as a failure, so `deviations.mjs` is unchanged.

## Another server's admin note, the support bundle and the text left out (25 Dec 2026)

- **Another server (BL-AUD-086).** Abhinav answered "Add the check command", 25 Dec 2026 07:51 UTC, message `cmsg_01DwkXosespyiK2P96Piv7XHJiFEh9xUoYPyXztNwcjZCi`, on the mock-up in `/mnt/project-files/decisions/rounds/bl-aud-086-chat/other-server-note.png`. The existing note for the server admin now ends with "To find out what is wrong, open PowerShell as administrator on <server> and run: unravis-blackbox doctor. It only reads and changes nothing. Please send me what it prints." (the mock-up said "find the cause"; the copy lint refuses causal words, DEV-3). The prototype's separate "The check has to run on <server>" screen is not built.
- **Support bundle.** Built as the prototype draws it (approved 11 Dec): "Still stuck?" after the same result twice, "Ask Windows, then save the bundle", the last 2 hours in one zip, then where the zip is. It replaces the unelevated snapshot the built screen offered, which cannot save anything for a person without administrator rights (BL-1395).
- **Text the build leaves out on purpose.** `docs/requirements/screens.json` lists each line of the prototype the app does not show, with why and the cite: 10 guide-panel controls and simulated output ("not part of the product"), 3 LIM-1 stand-ins, 1 DEV-5 step and the other-server copy line above. `tools/requirements/check.mjs` (S5) fails an entry that is not prototype text or that the app now shows.
