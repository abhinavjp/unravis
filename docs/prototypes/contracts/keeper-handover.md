# Contract: keeper-handover

Prototype file: `docs/prototypes/keeper-handover/mongo-login-handover-PROTOTYPE.html` (committed 13 Dec 2026; the same file was kept git-ignored under `prototype/keeper-handover/` until then)
Approved by nachi: 7 Dec 2026 18:53 UTC (the wording-only fix round that followed is listed in `docs/prototypes/reviews/keeper-handover-triage.md`)
Research and reviews: `docs/prototypes/research/elevate-on-demand-dialog.md`, `docs/prototypes/reviews/keeper-handover-*.md`

Container: the existing modal "Place a Blackbox on this PC" over Start an investigation (`BlackboxMongoConnect.svelte` and its Redis twin). Same dialog, new states; no second modal, no new page. Mongo and Redis use the same states. Phone width: the dialog is full width and scrolls.

Regions: header (LocalPC and where), body (title row with status chip and help, the form, the one-line Windows note with How is it handled), status zone (live region, the message for the current state), footer (Back, Test only, primary).

| Component | Widget | Notes |
|---|---|---|
| Form | Existing fields. Locked (inputs and selects disabled) while waiting and done | Done hides the form and names the address in the message. |
| Windows note | Shield icon, one sentence, link-style button How is it handled? | Hidden while waiting, done and in today's blocked state. The link stays usable. |
| How is it handled | Inline list of four plain facts | Not a modal. Wording in the prototype is the spec. |
| Status zone | `role="status"` live region | One message at a time. Test only replaces the state message with its own result. |
| Waiting | Info message, "Waiting m:ss" counter, outlined Cancel | 2-minute wait (the app's real Windows wait). Cancel ignored for 0.8 s after it appears. |
| Primary | Start recording, then Try again after any failure | Disabled in No admin and Helper changed. Done shows Open status and Close. |

States (selector is the prototype's state bar button `#stateGrp [data-state=<name>]`): ready, how (ready plus How is it handled open), waiting, declined, noadmin, helper, timeout, testfail, done, blocked (today's wording, comparison only; not built). Variants: Mongo or Redis, This PC or Server over remote desktop (changes the waiting sentence and how-line 1 to 4).

Prototype-only parts, not to be built: the state bar, the "pretend to be Windows" box, Test only always passing, the demo's fixed placeholder password.
