# Design gate: blackbox-investigate prototype

File: `docs/prototypes/blackbox-investigate/index.html` (sha256 4f9bdf696b5675b12ea91a6d0f15b2860f0892e809fe1c05cd1de37dff33d812). Nothing here is approved.

## Run 1 (2026-12-26, by the author)

- precheck on the first screen: FAIL 0, WARN 5 (contrast skipped because axe-core is not installed; four empty-gap notes). 117 words, budget 120. Exit 0.
- precheck on 25 other states: no dead clicks and no text collisions. **Result screens are over the 120 word budget**: A 212 (180 with SQL off), B 232, C 218, events 205. Quiet and stopped in B: 132 and 131. These are answer screens with long lists, but the budget is not met. The owner or lead decides.
- One sentence is 23 words (limit 20): the meaning of storvsc 129. It is the app's own text, so it was not changed here.
- viewport-run: 160 results (20 states, 4 sizes, 2 themes). The first run failed on double scrolling at 1536x864; fixed; the last run is clean.
- spec-check: refuses, on purpose, until the first-time review below is run.
- Decision round: Next, Back, custom answer, not sure, decide later, final review and answer block tried in a browser. Nothing is chosen in advance. Bug fixed: choosing A first copied a help sentence instead of "APPROVE A".

## Not run

- Impeccable and the AI slop detector: they live on the owner's PC.
- Goldfish round: the CLI is not signed in here and this session cannot start another agent. No reply file exists.
- A new recording after the uncommitted engine changes of 26 December (see the note in SPEC.md): some counts and reasons will change.
- Live data: every reading comes from the real engine code run on made-up recordings.

## Goldfish round owed

Give a fresh reader only the prototype file, no background. Save the unchanged reply as `docs/prototypes/reviews/blackbox-investigate-r1.md`.

1. "People say the web server was slow just after two in the afternoon. What was going on, and what would you do about it or who would you tell?" Try it in each of the three layouts.
2. "Someone asks: was it the disks? Was it Redis? Can you say for sure, for each?"
3. "Where on this server is the web server's error log, and what do the warnings Windows wrote mean?"

## Run 2 (2026-12-26, after the first fresh reader)

File sha256 02ffc060c8eec467e6adc52162892e74a7bbca03fe58d502f2586b34110aac08. Still not approved.

- precheck: FAIL 0, WARN 5 (contrast skipped because axe-core is not installed; four empty-gap notes). 82 words on the first screen. Exit 0.
- Words per state at 1440x900, counted with precheck's own counter: every listed state is at 120 or less (highest 120).
- viewport-run: 168 results (21 states, 4 sizes, 2 themes), clean. spec-check: OK.
- First reader: 28 findings, 28 fixed, 0 rejected (docs/prototypes/reviews/blackbox-investigate-r1.md).
- Answers recorded again from the engine as it stood on 26 December 2026.
- Owed: a second fresh reader on this version. Not run: Impeccable, the AI slop detector, live data.
- Decision round, now one question: nothing chosen in advance; Next, Back, review and all seven answers tried in a browser; the final answer for A reads "APPROVE A".

## Run 3 (2026-12-26, after the second fresh reader)

File sha256 13e32f573f7229430c5c7b6137d03ba3ae96433eab87ffc72fc7694a91949760. Still not approved.

- precheck: FAIL 0, 77 words on the first screen. spec-check: OK. viewport-run: 184 results (23 states, 4 sizes, 2 themes).
- Second reader: 28 findings (12 major, 16 minor), 28 fixed, 0 rejected. This version was checked by the author only.
- Answers recorded again from the working copy of the engine, 26 December 2026, 11:10, with changes still in progress (SPEC.md).
- Not run: Impeccable, the AI slop detector, axe-core, live data.
