# Drift: recorder-connect (Redis connect popup)

Prototype: web/prototype/recorder-connect.html (approved 2026-12-01 06:53Z). Built: BlackboxRedisConnect.svelte in the shared WizardDialog (`flat` mode). Contract: docs/prototypes/contracts/recorder-connect.md. Scope of this PR: the Redis popup on this PC. Mongo and SQL steps follow in their own PRs.

## How it was checked
- `node tools/prototypes/fidelity.mjs` was run (9 FAIL, 8 WARN). It does not describe the popups. The tool takes one URL and one click per state, and the built popup needs the Blackbox drawer, the status popup and a card click, plus mocked server answers. The FAILs compare the app page behind the dialog with the prototype shell. Not a result for this screen.
- Instead a bespoke capture (`capture.mjs`, a real demo build with mocked status/credential/check answers, real clicks) took nine states at 1440x900 and 390x844 on both sides. Two fresh `claude -p` Sonnet reviewers compared the sets (round 1, round 2), and one ran the AI-slop audit on the built shots. Round 2: 0 blockers; the container matched in every state. The P21 round then fixed the real defects (below) and the shots were re-taken and looked at.
- Verified on the mocked path only. Not verified: a real key keeper, a real Redis or Memurai, UK-01.

## Fixed after the reviews
First-run dead end (the sentence pointed at a button not on screen, now the button shows), errors that looked like success (now in the error colour with padding), a clipped script box, the old-Redis tick hidden under the foot on phone, a password hint that contradicted the box, head order, foot layout, phone stepper, disabled-Next look, outlined old-Redis panel, "Undo later" as a real disclosure.

## Differences and rulings
| Difference | Ruling |
|---|---|
| No saved-connection select and no address input; a fixed line "Redis on this PC, port 6379" | Not buildable as drawn: only this PC is wired (no remote Redis, no saved-connections list yet). Follow-up. |
| No step 3 "Recorder access" screen; the password is saved when you press Check, and the step list shows "Already set" at step 4 | Our decision: one fewer step for the owner. The contract's "Save for the recorder" button does not exist. |
| "I accept this" tick for Redis before 6 (password sent without a user) | Our decision: sending a password in the clear to an old server needs a conscious tick. |
| Password field shows "Not shown again" and a Show password toggle; the script carries `PASTE_A_PASSWORD` until Show is pressed (Copy always copies the real one) | Our decision: the password is never echoed by default. The hint now says so. |
| Fixed user line "The new user is called unravis-bb." | Our decision: one name keeps the recorder's allowlist simple. |
| "Check again" as a third manage button | Matches the contract; the prototype shot shows two. |
| First-reading time in the recording state shows the time only | Our decision: shows the server's own clock reading. |
| "In an investigation, these readings join the timeline as a Redis lane." omitted | Our decision: not true until the timeline feed ships. Add it then. |
| "UTC" dropped from result sentences | Minor, accepted. |
| Prototype state picker | Not built, per the contract. |
