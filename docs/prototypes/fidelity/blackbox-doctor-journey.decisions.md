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

## Not asked, so not approved

- DEV-5 (second part) and LIM-2: the first wizard draft asked whether install, switch-on and apply-settings keep copy-only steps. That question was dropped because his standing order of 11 Dec 2026 20:57 UTC ("Wherever a command needs to be executed, the application should offer to execute it on the user's behalf after obtaining their consent and Windows approval where required") already decides it: the fixes were built (update-recorder, apply-settings, enable-sql, repair-service, repair-sql-service; hub jobs 107094 to 107097). What still differs, and has had no answer from him: the prototype's read-only status step ("Read the recorder status", Run it) is not a step in the built screen because the screen re-checks itself; the SQL grant, `sql-fetch-cert` and `remove-sql` stay copy-only on purpose (the grant is the owner's; the certificate fetch would change what TLS trusts; remove deletes a service); installing the recorder is done from the This PC page, not from the check. These stay `approved: false` until he answers.

## Documented exception (QD): how this build was made

The pipeline (`docs/prototypes/PIPELINE.md`, "All implementation work is done by hub jobs") says implementation goes through hub jobs and is recorded in the screen's packets ledger. For this build only, the fixes that made the gate clean at 1876 of 1876 states (header, counters, pop-up width, consent bar, outcome order, grant step, timeout screen, SQL step wording, sign-in starting on Windows authentication, about 25 differences) were made by Sonnet helper agents inside the working session, not by hub jobs. He accepted that as a one-off. The Windows-approved fixes added afterwards (update-recorder, apply-settings, enable-sql, repair-service, repair-sql-service, the review fixes and the gate simulator update) were made by hub jobs 107094, 107095, 107096, 107097 and 107098 and read in full before being applied. From now on all implementation goes through hub jobs; helper agents are used for review and gate runs only.

## Per-pair verdicts (QE)

`blackbox-doctor-journey.verdicts.json` holds one verdict per distinct screen or state, written after opening the screenshot pair: identical renders share the verdict of the pair that was looked at. The gate's own automatic comparison still covers every state.
