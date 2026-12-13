# Contract: blackbox-doctor-journey

Prototype file: `docs/prototypes/blackbox-doctor-journey/index.html` (built from `src/app.js`, `src/data.js`, `src/style.css`; test script `TESTING-CHECKLIST.md`; research `docs/research/blackbox-doctor-journey.md`)  
Approved by nachi: 11 Dec 2026

Container: modal. The screen is a view of the existing Blackbox status pop-up (`dialog.bb-status-pop`), view `doctor` in `web/src/lib/blackboxDetail.ts`. It opens on top of the cards and Back returns to them (or to the recorder or SQL Server card it was opened from). A different container is a deviation.

Layout regions: pop-up header (server name, "This PC"), body column (max width 860 px: headline, meta line, ordered steps, folds, scope note), footer with Back only.

| Component | Widget type | Notes |
|---|---|---|
| Headline | Banner with tone bar, big icon, `h3#dt`, buttons | Verdict by the UI from the checks (never the recorder's own verdict word). Button: Check now (Done + Check now after a fix). |
| Meta line | Text row | Checked time, "check n", "Done since the last check", re-check note, quiet-check spinner. |
| Stale / partial banner | Notice row | After 10 minutes, or when only part of the list was asked again. |
| Do this next | Numbered step cards | One list at a time. Later lists are collapsed "Then" disclosures. Done steps tick by themselves. |
| Consent block | Primary button + words | "Ask Windows, then run it". Windows approval box is the real one (3 minute wait, Cancel after 0.8 s). |
| Windows approval wait | Status panel with counter and Cancel | Replaces the prototype's simulated UAC. Esc stops waiting, never leaves the pop-up. |
| Ended panel | Alert (error or warning) + Try again / Check now | Cancelled, not an administrator, failed with the named reason, timed out, partial, refused, busy. |
| Copy fallback | `details` + command box + Copy | Closed unless running it here cannot work; select-by-hand text area if the clipboard is blocked. |
| SQL port box | Number input + link buttons | Filled with the port read from this PC. "Use a different port", "Use the one found". |
| SQL grant step | Script box + Copy + note + acknowledge | Copy only; Unravis never runs it. "Copy a note for the SQL administrator". |
| Skipped-check box | Notice + consent block | "Run the full check with approval" (Windows approval every time). |
| Folds | Three `details` | Could not check, Not in use (optional), Fine. A skipped check is never shown as fine. |
| Failed view | Banner + step card | The check itself could not be done (unavailable, too old, blocked, timed out, unreadable, rate limit, network, no session). |
| Cover help | "?" button + note | This check reads this PC only. |

Key states (screenshots at 1440x900, light and dark, in the review folder `D:\Scratch\bbrel-ui-shots\`, file `NN-<state>-<label>-<theme>.png`; selectors are those of the built screen):
1. healthy: Blackbox, Open status on this PC, footer `[data-key="doctor-foot"]`. Fine fold open: `[data-fold="fine"] > summary`.
2. trouble with ordered steps: headline `[data-key="doctor-why"]` (Find out why); copy fallback `[data-act="doctor-fallback"]`.
3. running: `[data-state="running"]` (while the recorder answers).
4. running a fix, waiting for Windows: `[data-act="doctor-run"]` then `[data-state="waiting"]`.
5. done and verified by itself (no Check now press): `.dc-head.good` after the quiet re-check.
6. cancelled / not an administrator / failed / timed out / partial / refused / busy: `[data-doctor-run] [data-state="<outcome>"]`.
7. check failed: `[data-state="failed"][data-fail="rate|unavailable|blocked|timeout|unreadable|network"]`, unsupported recorder; Try again recovers.
8. skipped checks: `[data-fold="skipped"] > summary`, `[data-doctor-full]`; full check not in this version: `[data-state="not-yet"]`.
9. SQL port box: `#dc-portin`; SQL grant: `[data-doctor-grant]`.
10. from the recorder card: `[data-key="doctor-recorder"]`; another server: no entry.

Primary buttons: Find out why, Check this PC, Ask Windows then run it, Run the full check with approval, Check now, Done, Back.

Reuse allowed: `BlackboxStatusDialog.svelte` (dialog, Back, Esc, focus), `BlackboxStatusOverview.svelte`, `BlackboxStatusDetail.svelte`, `BlackboxStatusIcon.svelte`, global `.btn` and `.pop-*` styles, `blackboxApproval.ts` (countdown, cancel guard), the copy-file pattern (`web/src/lib/copy/blackboxDoctorCopy.ts`, linted by `copylint.ts`).

Data: GET `/api/blackbox/this-pc/doctor` (`only=` ids, `quiet=1`), GET `.../doctor/fixes`, POST `.../doctor/fix`, GET `.../doctor/sql-port`. The recorder's answers are real; nothing is invented by the page.

Deviations (approved by the owner's instruction, or forced by the recorder as built; the PR lists them too):
1. The port step is run by the app with the port it read from this PC (nachi-directed; prototype v2.2 already shows it). The named-instance alternative (`probe.instance`) is dropped.
2. The prototype's read-only status steps (`status`, `sql-status`, `mongo-status`, `redis-status`, `doctor`) are not steps; the screen re-checks itself instead.
3. The prototype's simulated Windows approval is the recorder's real Windows approval (`POST .../doctor/fix`, up to 3 minutes). Cancel stops waiting; the request keeps running and its late answer is still checked.
4. Copy-only steps (12 Dec 2026): update, apply, enable-sql and the sc.exe repair lines now have "Ask Windows, then run it" (eight fixes in all: start-recorder, install-sql, set-sql-port, update-recorder, apply-settings, enable-sql, repair-service, repair-sql-service). Still copy-only by design: the SQL grant (SSMS, the owner's own), sql-fetch-cert (would change what TLS trusts), remove-sql (deletes a service), and installing the recorder (done from the This PC page, not from the check). These show the copy command with "Unravis cannot do this one for you yet".
5. The elevated full check (`POST .../doctor/full-check`, no body) is typed: always 200 with `{outcome:'done', elevated:true, report}` or `{outcome, reason, say, next, manual}`; 409 busy, 503 not ready. Windows approves it on every press, the consent sentence is shown before the button, and the automatic 10 second re-check stays un-elevated and never presses it. Until the recorder has the route, a 404, 405 or non-JSON answer shows the copy command and is remembered for the session.
6. The headline verdict is derived by the UI from the checks (the recorder's `verdict` says degraded for a normal pass).
7. Entry points built: footer Check this PC, headline Find out why, recorder card link, SQL Server card link. Deferred: host card in the drawer list, shell strip, header dot, post-install "installed" screen, SQL form and Collect SQL failure entry, remote-server note with the doctor command.
8. Copy: a few lines are reworded to pass the copy linter (grade 8.5, no causal words); meaning is the same.
