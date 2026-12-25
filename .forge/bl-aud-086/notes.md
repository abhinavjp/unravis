# BL-AUD-086: blackbox-doctor-journey prototype coverage

## Goal
The approved prototype docs/prototypes/blackbox-doctor-journey/index.html was 86% present in rc.90. Build what it shows on real data; list
preview-only and example-data strings for nachi (no drift record in nachi's name); raise minPct in docs/requirements/screens.json only to
what was measured.

## Measured baseline (this branch, before any change)
`GOOS=windows go build -o unravis-app-base.exe ./cmd/audit-explorer` (the release builds unravis.exe from cmd/audit-explorer, ReleaseLib.ps1),
then `node tools/requirements/proto-coverage.mjs --exe unravis-app-base.exe docs/prototypes/blackbox-doctor-journey/index.html`:
`86%  138/160`. 22 strings missing.

## The 22 missing strings, sorted
Built here (real data, doctor screen only):
- "It saves this one number in the recorder's settings. It does not touch SQL Server." The port step (unravis-blackbox config set
  probe.port) used the generic "Change one recorder setting" sentence. Now the port step has its own sentence.
- "Could not copy. The text is selected. Copy it by hand." What a screen reader hears when the browser blocks the clipboard on a
  command box or the SQL grant note (the prototype announces it; the built screen only showed the visible line).

Preview controls of the prototype (not features): scenario picker labels "Recorder not installed", "Two problems (real payload)",
"Recorder disabled in Windows", "Settings damaged", "Wide folder rights (warning)"; journey picker "Reach it on purpose (card, status,
footer)", "After a failed action: Collect SQL data", "First run after install", "Remote server unreachable".

Example data: "Msg 102, Level 15, State 1, Line 1 Incorrect syntax. Paste the grant script from the step." (the prototype's pretend SSMS
window); "Address and port: http://127.0.0.1:7788" (stand-in recorder card detail).

Recorder payload, not screen text: "Skipped because this command is not running as administrator." is the recorder's own say text
(internal/blackbox/doctor.go), which lives in unravis-blackbox.exe; the prototype and the built screen both show "Needs administrator
rights, so it was not checked." instead.

Stand-ins already covered by nachi's approved limits in tools/prototypes/gates/blackbox-doctor-journey/deviations.mjs:
- LIM-1 (overview, card detail and shell are stand-ins): "Every 15 s. Last read", "Recorder not placed" (and the example address above).
- DEV-5 (the read-only status step is not a step in the built screen): "It only reads the recorder state. No administrator approval is needed."

Left for the recovery work (fix-run flow and the status pop-up are being changed next to this item):
- Bundle: "Save a bundle for support", "It saves the last 2 hours of the recorder's own notes into one zip. It changes no settings.",
  "It writes one zip into the recordings folder, under snapshots." The prototype runs `unravis-blackbox bundle --since 2h` with Windows
  approval ("Ask Windows, then save the bundle"); the built screen offers the unelevated snapshot instead. The recorder command exists
  (cmd/unravis-blackbox bundle, internal/blackbox/bundle.go); the app has no helper op, fix action or route for it. Adding one means a
  new elevated helper op (internal/blackbox/thispc.go) and a doctor fix action (internal/blackbox/doctor_fix.go, the fix route).
- "The command ran. Open the check to confirm." The prototype tells the person this when a fix finishes after the pop-up was closed.
  The built pop-up stops waiting when it closes (BlackboxStatusDialog cancelWait), so the app never learns that the command ran.
- "Copied. Send the note above to the server admin." The prototype's "check has to run on <server>" screen for another server. The
  copy exists (DOC.remoteTitle/remoteNote) but the built pop-up opens the doctor only for this PC (canDoctor needs thisPc); wiring it
  is in BlackboxStatusDialog.svelte, which open PR 1161 changes.

## Acceptance
- Port step does sentence comes from the prototype (unit test on parseStep).
- Copy failure on a command box and on the grant note announces the prototype sentence in a polite status region; success announces
  "Copied." (source test).
- Coverage measured on a fresh GOOS=windows cross-build on Linux; minPct raised to that value only.

## Failure states
Clipboard blocked (both paths), port unreadable (unchanged), copy lint (new sentence must pass copylint).

## Reuse map
- web/src/lib/blackboxDoctor.ts parseStep: reused; the port step keeps DOC.portTitle and now also takes DOC.portDoes.
- web/src/lib/copy/blackboxDoctorCopy.ts DOC: two sentences added beside the existing copy (portDoes, copyFailed); linted by doctorLintEntries.
- web/src/components/BlackboxDoctorCmd.svelte and BlackboxDoctorGrant.svelte: existing copy fallbacks reused; only an announcement added.
- Nothing new made reusable: no second user.

## Surfaces
- CLI, MCP, Code mode: not applicable: wording of the window only; the recorder's fix lines and the doctor JSON are unchanged.
- Help: not applicable: no new capability. What's New: not applicable (a sentence and a screen-reader line).
- Recorder load: not applicable, no recorder change.

## Measured after the change
Same build steps on 189f9050b: `88%  140/160`. minPct 84 -> 88 (currentPct 88). Remaining 20: 9 preview controls, 2 example data,
1 recorder payload, 3 stand-ins under LIM-1/DEV-5, 5 left for the recovery work or the status pop-up.
Fidelity gate `--enumerate-only --out ...`: not run (needs a Playwright browser: "npx playwright install").

## Kept out of PR 1156 (17 Dec 2026)
The doctor-journey fidelity gate ran on a GitHub runner at d2e1b8013 (run 50030284139): 1873 states, PASS 1620, FAIL 183, MISSING 70.
Every FAIL is the gate's built entry for a healthy recorder (`[data-key="doctor-foot"]`, "Check this PC" in the overview
footer), and every MISSING path presses "Check this PC" from the overview or "Not sure why it stopped? Check this PC" on the
recorder card. develop removed both doors in 14db2ef68 (PR #1030, 15 Dec), with the status prototype, while the doctor-journey
prototype (12 Dec) still has them. So no change to the doctor files can be attested clean on develop as it stands. The item
stays on external2/bl-aud-086; PR 1156 carries develop's doctor files unchanged, so the doctor-journey attestation there holds.
Needs nachi: restore the two doors, or approve a NOT EXERCISED limit for them (and point the gate's healthy entry elsewhere).

## Back on develop (25 Dec 2026)
BL-1177 (7e1a18c2e, b0921d098, 23 Dec) restored both doors, and the doctor-journey attestation on develop passed 1825 of 1825
states on 24 Dec. The blocker above is gone, so the BL-AUD-086 work is put back on top of develop (a revert of 66d69d61b) and the
doctor-journey screen is attested again.
Measured 25 Dec on a fresh GOOS=windows cross-build of this branch: `89%  142/160` (the closed-screen notice added one line).
minPct 88 -> 89. The 18 left: 9 preview controls, 2 example data, 3 stand-ins under LIM-1/DEV-5, 3 support-bundle lines, 1 other-server
note confirmation. All 18 go to the owner in one decision list.

## 25 Dec 2026: support bundle, admin note, cited lines

- Support bundle built as the prototype draws it. Helper op `bundle` always runs `--since 2h`, refuses any extra setting, needs administrator approval. Route `POST /api/blackbox/this-pc/doctor/bundle` answers path, zip size and file count only.
- Note for another server's admin now asks for `unravis-blackbox doctor` (owner's answer "Add the check command", cmsg_01DwkXosespyiK2P96Piv7XHJiFEh9xUoYPyXztNwcjZCi).
- Coverage 145/160 (91%) on a GOOS=windows build. The 15 lines left are cited in docs/requirements/screens.json `deviations`; S5 checks each one.
- "Take a snapshot" fault recorded as BL-1342 (read in code, not seen on Windows).
