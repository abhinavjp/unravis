# recorder-connect: design gate log

## Run 1 (before goldfish round 1)
- Precheck: FAIL 0, WARN 16. Playwright: 149 checks, 0 fail.
- Impeccable read-through and slop audit (1440 and 390), P0/P1 only, 4 P1:
  1. The tour popover covers the Redis/Mongo block it explains. Action: spotlight the block, place the popover beside it (fix A).
  2. After saving, the screen keeps no saved-password state, and the button and the confirm use different verbs. Action: persistent "A password is saved" with Replace / Remove saved password (fix E).
  3. Redis too old (before 6): says "Use Redis's own password" with no warning it is the main password, and has no way to finish. Action: say it, add a done action, qualify the tour line (fix F).
  4. Mongo too many rights: does not name the account or say what happens until it is replaced. Action: name it, say the recorder keeps using it until step 2 (fix G).
- Builder's additions ruled: chip wording, "Cannot reach Mongo", placeholder `unravis-blackbox set-mongo-password`, clearer remote server name: all kept; the Mongo command is listed as a deviation (to build).

## Run 2 (after fix round 1)
Redesign (calm modal, owner: "congested, cluttered, intimidating"). Verified by me, not the builder's word alone.
- Precheck re-run: FAIL 0, WARN 14 (axe-core not installed; 2 empty-gap on prototype bar; 11 click-failed on shell buttons behind inert layers). First screen 56 words (budget 120). No console errors.
- Playwright (builder's script re-run by me): 804 checks, 804 pass at 1440 and 390: all states of both servers, all modal paths, copy fallback, focus trap, tour, 44 px targets.
- Screenshots read at 1440 and 390 (pop-up, step 1, step 2, step 4, tour): pop-up is three quiet rows, one primary button, one step per screen.
- Slop audit, P0/P1 only: 1 P1 found and fixed: after "Check", the refused/failed result line sat under the footer and was not visible (Redis step 1 at 1440). Fix: the result is scrolled into view after focus; re-measured: result bottom is above the footer at 1440 and 390.
- Open, not blocking: step 1 is 62-69 words (target 60) and 102 for old Redis, mostly mandated copy; contrast not measured (no axe-core); no screen-reader pass.


## Run 3 (after goldfish round 3 fixes, 30 Nov 2026 about 20:20 UTC)

- precheck: FAIL 0, WARN 16 (same kinds as Run 2: empty-gap in the drawer, click-failed behind the modal, no axe-core). First-screen words 56 (budget 120).
- Playwright: 804/804 (script updated for the new wording) plus 20 new checks at 1440 and 390: two card buttons, "Connect Mongo" from the card, the "Next" reason, "Tested at", result and Check button above the footer, the step 2 password reaching the script, the green "recording" chip on the card.
- Screenshot read-through: step 1 result at 1440 and 390, step 2 at 390, the card. P1 found: the result's outline touched the footer; fixed with a scroll margin.
- Slop pass (read the 1440 step 2, 390 step 1 and 390 step 1 result shots; P0/P1 only): none found. One shot taken mid fade-in looked see-through; the settled shot is opaque. This round only removed words and added short hints, so no new decorative layers; the green chip uses the existing chip shape. Nothing open.
- Open items (listed for nachi): the "Start the tutorial" copies (owner rule), the shell stubs, the status-window "Step 9" block, and the missing "run the script for me" button.
