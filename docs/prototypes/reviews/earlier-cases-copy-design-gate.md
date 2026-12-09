# Design gate: earlier-cases-copy

Prototype: `web/prototype/earlier-cases-copy-PROTOTYPE.html`. Research: `docs/prototypes/research/earlier-cases-copy.md`. Precheck output: `docs/prototypes/reviews/earlier-cases-copy-precheck/`.
Goal: on a PC set up for everyone, the start card "Your cases on this computer" offers to COPY the person's earlier cases into the shared list instead of the dead-end note.

## Run 1 (after the build)

Auto gate (`node tools/prototypes/precheck.mjs`, Playwright from `tools/e2e/node_modules`):

| Check | Result |
|---|---|
| first-screen words, state "Ready" at 1440x900 | 82 (budget 120), prototype bar included (15 words) |
| label length | first run FAIL: panel heading "3 earlier cases of yours are not in this list." (10 words). Fixed: "Your 3 earlier cases are not here yet." (8). Now PASS |
| sentence length, overflow 390 and 1440, console errors, layout (collision, far icon, gaps) | PASS |
| dead buttons | PASS, 12 clicked, 12 changed, 0 inert |
| contrast | WARN, axe-core is not installed on this PC. Checked by hand: text-2 on surface-2 is about 7:1 dark and 6.7:1 light (app tokens); nothing new uses a colour the app does not |

Extra checks I ran (own Playwright script, not part of precheck): every state at 1440 and 390 in dark and light, whole flows by click and by keyboard (Ready to Copying to Done; One case to Done; Failed, Try again to Done; Locked to the unlock stand-in, empty key message, unlock, back on the card with Copy focused; a state switch during copying is not overwritten by the timer; reduced motion stops the bar; "?" and "What does this do?" open), 20 of 20 OK, no console errors. Words per state (page without the prototype bar): Ready 70, Copying 57, Done 109, Mixed 114, Failed 85, One case 69, Locked 66. Done and Mixed are over 100 because three real list rows are data, not prose.

Impeccable read-through (critique and audit references, read by hand; the bundled `detect` launcher is not installed, nothing fetched with npx):

| # | Finding | Action |
|---|---|---|
| I1 | In the result states the summary panel had the same fill and border as the case rows below it, so the "Copied 2 of 3" line looked like a fourth row (hierarchy blur) | Fixed: in result states the panel is a plain status line (icon plus words, no box); the box stays only on the states that ask for an action |
| I2 | Dense first text: 13-word second sentence in the result summary and a repeated "unchanged" sentence in the skipped block | Fixed: "Your own folder is unchanged. Ledger theories were not copied." and the skipped block says only the reason |
| I3 | The Create card text pushed the Done and Mixed states to about 125 words | Fixed: the dimmed placeholder cards carry titles only |
| I4 | Copy button is outlined (secondary) while the real "Create a new case" button stays primary (filled) on the same screen | Kept on purpose, see "Owner decisions" below |
| I5 | Rows on a phone: the Open button drops under the meta line and "Code ..." wraps | Not changed: this is how the real list row behaves (same CSS). Not part of this change |
| I6 | Prototype bar takes 4 lines on a phone | Kept: prototype only, not part of the real screen |

AI slop read (`audit-ai-design-slop`, rendered page at 1440 and 390, dark and light). P0 none, P1 none.

| Priority | Class | Pattern | Evidence | Action |
|---|---|---|---|---|
| P2 | Slop pattern | Nested containers (panel inside card) | the offer panel sits inside the card | Kept for the offer and the error: the box tells the person "this is an action", rows are data. Removed the box where it only wrapped a status line (see I1) |
| P2 | Slop pattern | Repeated confirmation | "Copied" chip on every row repeats "Copied 3 earlier cases." | Kept: the chip marks rows that just arrived when the shared list already holds other cases; it is one word |
| P3 | Quality | Dashed border on the skipped block | looks like a disabled drop zone | Kept: a dashed edge reads as "not part of the list", and it carries a lock icon and a sentence, so it does not rely on the edge |

No gradient, no emoji, no glow, no identical card grid beyond the real three-card layout, one flat radius (2px, the app's), icons are plain strokes and each one carries a distinct meaning (copy, check, lock, warning).

Open items after run 1: none. Owner decisions listed below are not defects.

## Owner decisions and facts the prototype relies on

- Copy is a secondary button so the screen keeps one primary button (the real Create button). If nachi wants Copy to be the primary while earlier cases wait, Create has to become secondary on this screen.
- The panel sits ABOVE the list (the old note was below it), so it is seen even when the shared list is long. While earlier cases are waiting and the shared list is empty, the line "No cases yet. Create a new case to begin." is hidden, because it points the other way. This changes the existing empty-state behaviour.
- Ledger theories and notes are not copied: said in one short line in the result ("Ledger theories were not copied.") and in the collapsed "What does this do?". Not said before copying, because the originals stay untouched, so nothing is lost by waiting to read it.
- The old note's advice (ask the person who looks after this PC before removing the old folder) lives in "What does this do?".
- "Copying" is an indeterminate bar with no count or percent: the real call is one POST with no progress stream.
- Failure sentence: the prototype uses its own one sentence, "The earlier cases could not be copied, and nothing in your own folder was changed." The server's `oldCasesFailedText` is three sentences; the UI should keep its own line for the `copy-old-failed` error.
- Skipped reason wording: the server sentence today is "This case is sealed with its own key or a master key, so it cannot be copied without it." (`internal/casestore/sqlite/importold.go`). The prototype shows "It has its own key, so it cannot be copied without that key." The UI needs a plain mapping, or the server strings need rewording; "sealed" and "unseal" appear in other reasons ("Windows would not unseal this case...").
- What the real API does NOT give, so the prototype does not show it: the list call returns only a count, so titles of earlier cases are not known before copying. A skipped line from the own-key case has an EMPTY title (the title is read from the sealed list entry), so the Mixed state shows "1 case was not copied" with no name. An `already` line has no title either.
- A skipped case still counts in `OldCasesLeft` (only copied cases are remembered), so after a reload the note and the Copy button come back for a case that can never be copied, and a second run says "skipped" again. Needs a server answer such as a separate "cannot be copied" count; the screen cannot know it today.
- Locked state: on the real start screen a locked master key replaces the whole screen with the unlock step, so the card never shows. State "Locked" is only reachable if the key locks after the list loaded and `POST /api/cases/copy-old` answers 423. The prototype shows a short line plus "Unlock the shared list", which leads to a stand-in of the existing unlock screen (real wording), then back to the card with Copy focused.
- Old card actions: Open (row button), Erase and Restore for rows whose working copy is missing, Show more cases, the archived toggle, Clear on an erased line, Try again on a failed list load all stay exactly as they are; this change only replaces the `data-old-cases` note. Not drawn in the prototype beyond Open (they are unchanged real controls).
- Parity (PIPELINE step 12): expected CLI `unravis cases copy-old`, MCP `cases_copy_old`, Code mode `cases.copyOld()`. None exists yet; today the CLI and MCP list calls only report the count.

## Step 4: self-check against UX-CHECKLIST.md (non-[auto] boxes)

Next step
- [x] Every state has one clear next action: Ready and One case (Copy), Copying (wait, button disabled with a moving bar), Done and Mixed (Open on each row), Failed (Try again), Locked (Unlock the shared list).
- [x] Failed state: the action is about the failure (Try again), plus who to ask.
- [x] Done state says it is finished (Copied N earlier cases, own folder unchanged) and the next thing is Open on the rows.
- [x] Nothing important is reachable only by guessing (details behind "What does this do?" are not needed to act).
- [x] Flow continuity: Done and Mixed land on the card with the new rows and Open buttons, 0 extra clicks; after Unlock the person lands on the card with Copy focused, 1 click to finish.
- [x] Nothing the old screen did is lost: the old note's two facts (cases still in your own Windows folder, not deleted; ask the person who looks after this PC before removing the folder) are in the panel and in "What does this do?"; every other control of the card is unchanged.
- [x] No dead ends: Failed has Try again and who to ask; Mixed says why and that nothing more can be done for that case; Locked leads to the unlock step. ("Change the whole connection" applies to connection cards, not this one.)

State shown in place
- [x] State is shown with words and an icon shape (copy, check, lock, warning triangle), not colour alone.
- [x] A change shows next to what changed (the panel itself), with an aria-live line for screen readers.
- [x] The failing piece and its reason are visible without opening anything.
- [x] "Is everything fine?" is answered by the first line of the panel.

Plain words
- [x] No jargon in the main text (no sealed, DPAPI, layout). Detail is behind "What does this do?".
- [x] Buttons say what happens ("Copy 3 earlier cases", "Try again", "Unlock the shared list").
- [x] Numbers carry meaning ("Copied 2 of 3 earlier cases").

Everything connects
- [x] The same thing has the same name: "earlier cases" everywhere; rows are the normal list rows.
- [x] Every row leads to the case (Open).

Real data and look
- [x] Real data shapes: titles from the brief, row meta as the real list prints it (created, imports and sources, Code of 8 characters), API field names as in `old_cases.go`. The three cases are sample titles, not a snapshot of a live PC (no live data was available to this run).
- [x] Impeccable and slop read done, findings above, none open.
- [x] Light and dark both checked (screenshots at 1440 and 390).
- [x] Nothing hides what the real screen would show, except the two dimmed neighbour cards (placeholders by request).

Layout and states
- [x] Every action clicked and looked at at 390 and 1440, every state of the switcher.
- [x] Keyboard: real buttons, visible focus, focus moves to the panel after Copy and after the result, to the key field on the unlock stand-in, back to Copy after Unlock. There is no dialog, so no Esc or focus trap is needed.
- [x] State label comes from the cause: "locked" only appears when the shared list answered locked.

Section review
- [x] The panel is relevant on this card only, and only while earlier cases exist or a result is shown; it is not a dialog because nothing here has consequences (originals are never changed).

Text budget
- [x] A stranger gets the point from heading, count and one button in 5 seconds.
- [x] Jargon help is behind "What does this do?". Detail (eight short lines) is collapsed.
- [x] No text repeats what the layout shows, except the one-word "Copied" chip (see slop P2).

Visual style
- [x] One focal point (the panel), at most three things compete (panel, rows, dimmed neighbours). State uses icon plus colour. Progress is a bar, not a paragraph. Same pattern for the same thing. Squint test: the panel and the rows read as two groups.

Not ticked (cannot be done by the author): comparing with a built screen (the screen is not built yet), the goldfish review (the main session runs it).

## Round 1 triage (goldfish `earlier-cases-copy-r1.md`) and Run 2 of the gate

Where this section differs from "Run 1" and "Owner decisions" above, this section wins (wording of the Ready, Done, Mixed, Failed and Locked texts, the dimmed cards, the skipped line).

| # | Finding | Decision |
|---|---|---|
| 1 | Greyed cards with empty bars looked broken | Fixed: both neighbour cards show at full strength with their real labels (Case code, Open case, Restore from a case file, Create a new case), inert, not dimmed. "Other cards unchanged" sits in the prototype-only bar |
| 2 | Skipped case has no name, no action | Fixed: titled "Case sealed with its own key (code tb3nqe)" (server fallback, first 6 letters of the old folder name); line "Still safe in your own folder. Nothing was lost." No button |
| 3 | Partial result used the success check | Fixed: Mixed uses the warning triangle in the warning colour; the check stays for full success |
| 4 | "own key" / "master key" jargon | Fixed: one plain line next to the result, "A case locked with its own password cannot be copied without that password." Help says key once with a gloss. The title string is the server's own fallback and still says "key" |
| 5 | Failed: no reason, no named person | Fixed: one sentence plus the cause line "The shared case list was busy or not writable."; "Ask the administrator of this PC." |
| 6 | Ledger and 30-day lines hidden in the help | Fixed: Ledger line is visible in every result; "30-day timer" sentence removed; help is now 4 short lines |
| 7 | "Ledger theories" jargon | Fixed: "Your Ledger notes (the theories you wrote) were not copied. They stay in your own folder." |
| 8 | Copying flips by itself; Open and Unlock notices at screen bottom | Fixed: the panel is the live region and the result replaces the Copying panel in place; Copying says "Please wait." The Open note now appears inside the row, next to the button (the bottom toast is gone). Unlock opens the stand-in screen and its note is in the prototype bar |
| 9 | Unlock stand-in: Glossary pointer, prototype text | Fixed: line replaced by "Use the master password you chose when you protected your cases."; the stand-in carries no prototype wording (the note about it is in the bar: "Any text unlocks.") |
| 10 | "Windows folder", "shared list", "sign in" | Fixed: "your own folder on this PC", "the list everyone on this PC uses"; "Others copy theirs when they sign in" dropped, it says nothing a person needs |
| 11 | Titles before copying | Rejected: the list endpoint returns a count only. Instead the Ready panel says "Copy copies all 3. Your own folder on this PC is not changed." |
| 12 | Page subtitle and "?" belong to the page | Rejected: real page elements, this prototype does not change them |
| 13 | Same headline in Ready and Failed | Fixed: Failed headline is "The copy did not finish" |
| 14 | Row "Code k7qd2xab" unexplained | Rejected: existing real row format, not changed by this prototype |
| 15 | Nothing points on after Done | Fixed: "They are in the list below. Open one to continue." |

One in, one out: the help lost four lines (8 to 4), "Copy them here. The originals stay where they are." became one 13-word line, the old Windows/sign-in sentences are gone. Net text grew only where the owner asked for it: the neighbour cards now show real text, and the Ledger and password lines are visible. Also changed beyond the list: the Locked headline is now "The list is locked." with the button "Unlock the list", to keep the label under 8 words and use the plain term. The panel keeps `role="status"` so a change is announced where it happens.

### Run 2 (auto gate and own click-through)

| Check | Result |
|---|---|
| first-screen words, Ready, 1440x900 | 113 (budget 120), prototype bar included (98 without it) |
| label length, sentence length, overflow 390 and 1440, console errors, layout, dead buttons (12 clicked, 12 changed) | PASS |
| contrast | WARN, axe-core is not installed; colours are the app's tokens plus the existing `--warn` and `--bad` |
| own click-through, 20 of 20 OK, no console errors | PASS. The panel is the live region and says the result; Open shows a note in its row; Unlock and the empty key message work; reduced motion stops the bar |
| words per state, page without the bar | Ready 98, Copying 83, Done 149, Mixed 166, Failed 113, One case 96, Locked 90. Done and Mixed carry three real rows plus the neighbour cards at full strength; the first screen (Ready) is the budgeted one |

Impeccable and slop read of Run 2: no new gradient, glow, emoji or repeated tiles; the warning, lock and check icons each carry one meaning; the neighbour cards at full strength remove the "looks broken" signal. Open items: none.

## Round 2 triage (goldfish `earlier-cases-copy-r2.md`) and Run 3 of the gate (last fix round)

Where this section differs from the sections above, this section wins.

| # | Finding | Decision |
|---|---|---|
| 1 | Locked case in Mixed has no action | Fixed: the box says plainly "It needs its own password, so it cannot be copied here. It stays in your own folder, untouched." No button, because no action exists |
| 2 | Inert neighbour cards look broken | Fixed: full strength kept; the bar now says "Prototype: only the Copy panel works", the state switcher sits under "Show state:", and the cards have a not-allowed cursor and the tooltip "Not part of this prototype" |
| 3 | "Unlocked" line far from the panel | Fixed: "Unlocked. Copy is ready." is the first line inside the copy panel (and Copy has focus) |
| 4 | Skipped case code 6 letters, no name | Fixed: title is exactly "Case locked with its own password (code tb3nqe5k)", 8 letters like the rows |
| 5 | Three names for places | Fixed: "your own folder on this PC" for the old place, "this list" for the destination everywhere visible. Removed "the shared case list" and "the list everyone on this PC uses"; the collapsed help says "the list everyone on this PC shares" once |
| 6 | Ledger notes: where are they | Fixed: "Your Ledger notes (the theories you wrote) are not copied. They stay in your own folder and cannot be read here." Shown in Done and Mixed only |
| 7 | key / password / master key / sealed mixed | Fixed: visible words are "password" (a case's own password) and "master key" (the real unlock screen's own label). No "sealed", no bare "key", no "master password". Stand-in line: "Use the master key you set when you protected your cases." |
| 8 | Collapsed help too long and repeats the box | Fixed: 3 lines (what is copied and that the folder is never changed; Ledger notes not copied and password-locked cases skipped; ask the administrator before removing the old folder) |
| 9 | Help open state shifts between states | Fixed: the help closes on every state change |
| 10 | Try again turns straight to success | Rejected: the real server makes whole cases or none, so there is nothing to explain |
| 11 | Open shows a prototype note | Rejected: prototype-only behaviour |
| 12 | Bar looks like product | Fixed with 2 |
| 13 | "4 imports, 2 sources" | Rejected: existing real row format |
| 14 | Subtitle and "?" text | Rejected: real page text, not changed by this prototype |
| 15 | Mobile list is tall | Rejected: existing real row layout |
| 16 | Unlock screen has no help without the key | Fixed: "No master key? Ask the administrator of this PC." and a Back link that returns to the Locked state |

Other copy edits to match 5 and 7: Locked is now "This list is locked." with "Unlock this list"; Failed cause is "This list was busy or not writable."; Done says "They are in this list. Open one to continue."

### Run 3

| Check | Result |
|---|---|
| first-screen words, Ready, 1440x900 | 116 (budget 120), prototype bar included |
| label and sentence length, overflow 390 and 1440, console errors, layout, dead buttons (13 clicked, 13 changed) | PASS, 0 FAIL |
| contrast | WARN, axe-core not installed (same colours as before) |
| own click-through | 25 checks, all OK, no console errors. Added: the Unlocked line is inside the panel, Back returns to Locked, help is closed after a state change |
| words per state, page without the bar | Ready 98, Copying 83, Done 153, Mixed 166, Failed 111, One case 96, Locked 85 |

Slop and Impeccable read of Run 3: nothing new added visually; no open items. No third goldfish round, per the stop rule. Still open for the owner: the Done and Mixed screens carry about 150 words (three real rows plus the full-strength neighbour cards).
