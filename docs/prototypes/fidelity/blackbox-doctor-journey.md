# Fidelity report: blackbox-doctor-journey (Check this PC)

Prototype: `docs/prototypes/blackbox-doctor-journey/index.html` (v2.2). Built: the Blackbox status pop-up, view `doctor`, built from `web/` into a temp folder and served on the demo exe's origin (`FID_DIST`).
Run (PIPELINE.md step 9): `node tools/prototypes/fidelity.mjs --proto docs/prototypes/blackbox-doctor-journey/index.html --built "<demo url#t=token>" --drive tools/prototypes/fidelity-blackbox-doctor.mjs --out docs/prototypes/fidelity/blackbox-doctor-journey`
Raw output: `blackbox-doctor-journey/fidelity-output.txt`; side-by-side pictures (1440x900): `blackbox-doctor-journey/*-1440-side-by-side.png`.

States: healthy, recorder-stopped, two-problems, sql-login-refused. Result: FAIL 0, WARN 7.

| Row | Result | Why |
|---|---|---|
| container kind | PASS all four (dialog) | The long-list states first read as "popover" because the shared pop-up was 93% of the viewport; the doctor view now caps it at 88vh. |
| headings | WARN x4 | The built header says "web-a This PC" (the existing pop-up header with its pill); the prototype's own heading text is the same sentence otherwise. |
| button (two-problems) | WARN 10 vs 7 | The prototype shows every step of the SQL list open with its buttons; the built page opens the current step only and folds the later lists ("Then ..."). Deliberate: one thing at a time. |
| button labels (two-problems) | WARN | Same cause. |
| pixel-diff | WARN, skipped | pixelmatch and pngjs are not installed on this machine; the side-by-side pictures were checked by eye. |

Not covered by this run (the prototype states exist; the built side was checked by the Playwright run instead, `D:\Scratch\bbrel-ui-shots`): outcomes of a change, failures of the check itself, skipped checks and the full check, port box, grant note.

## Merge blocker

`docs/prototypes/fidelity/blackbox-status.attest.json` is now stale. This change edits `BlackboxStatusDialog.svelte`, `BlackboxStatusOverview.svelte`, `BlackboxStatusDetail.svelte` and `lib/blackboxDetail.ts`, and adds `web/src/components/BlackboxDoctor*.svelte`, `lib/blackboxDoctor*.ts` and `lib/copy/blackboxDoctorCopy.ts`; all match the registry's `builtGlobs` for slug `blackbox-status` (`web/src/components/Blackbox*.svelte`, `web/src/lib/blackbox*.ts`, `web/src/lib/copy/blackbox*.ts`). The 50-minute `fidelity-gate` was NOT run here. Before merge, re-attest `blackbox-status` or record a waiver. The registry also needs a `blackbox-doctor-journey` entry (not added here).
