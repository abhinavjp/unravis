# Design gate: Blackbox status, Disk space "Which drives to watch" (prototype)

Prototype: `web/prototype/drives/blackbox-status-PROTOTYPE-drives.html` (a copy of `web/prototype/blackbox-status-PROTOTYPE.html`; the main prototype is untouched). Research: `docs/prototypes/research/disk-drive-selection.md`. Backlog: FID-22.
Visual style: the existing Open status tokens, the "What to record" grouped ticks (`wz-row`, `wz-h3` groups, master tick with mixed state, locked row, sticky Save and Discard bar), one small bar per drive with icon plus word, never colour alone.
Owner question (nachi, 5 Dec): "Shouldn't there be an option to capture specific but multiple drives or all drives?"

## Run 1 (6 Dec 2026)

### Precheck
`node tools/prototypes/precheck.mjs <file> --out <scratch>`: FAIL 0, WARN 4. First screen 96 words (budget 120). Labels within 8 words, sentences within 20, no overflow at 390 or 1440, no console errors, 30 clicks changed state.
- WARN x3 `click-hidden-state` on the Case screen tiles and WARN contrast (axe-core not installed): all exist in the main prototype, not part of this change.
- The precheck does not open the Disk detail, so a Playwright sweep covered it: 8 states (This PC real C: and D:, Three drives, E: nearly full, Share not reachable, Many problems, Another server, Light) at 1440 and 390. No horizontal overflow (page and pop-up), card line fits its card, no console errors.
- Consistency (`tools/prototypes/gate/consistency.mjs`, `consistencyDiffs` on the pop-up text lines of every state and of the card list): no hit in any of the 8 states, both viewports, nor in the draft, validation and saved states.

### Impeccable read-through (critique and audit text, launcher not run)
Degraded run: single context, no sub-agents, `detect` not run (not installed). Mode: Operate.
- Hierarchy: status chip and one plain sentence first, then the per-drive list, then facts, then two folded settings. One focal point. OK.
- Duplicate information: the recordings drive was named in three places (Facts row "Recordings drive", tag, and the floor sentence in the picker row). Fixed: removed the Facts row and the floor sentence on the picker row (the note above the list says it once). One in, one out.
- Ambiguity: "Open the folder" with several drives could mean any drive. Fixed: reads "Open the recordings folder" when several places are watched.
- Contrast: the disabled USB row used opacity .7. Fixed: .85.
- Discoverability: the picker is folded, so the screen carries a visible entry: "Watch other drives too" (one drive) or "Change what is watched" (several).
- Keyboard and states: Enter in the path box adds, Esc and Back ask "Save your changes?" when ticks or a typed path are unsaved, focus returns to the pressed control. Checked by Playwright.
- Open: nothing.

### AI-slop audit (`audit-ai-design-slop`, rendered at 1440 and 390)
| Priority | Class | Pattern | Evidence | Action |
|---|---|---|---|---|
| P2 | Slop | Restated text | "Recordings drive D:" fact and "Recording stops below 10% free" on the D row repeated the note and the bar line | Removed both |
| P2 | Quality | Low contrast | Disabled USB row at opacity .7 | Raised to .85 |
| P2 | Quality | Ambiguous action | "Open the folder" beside several drives | Renamed when several are watched |
| P3 | Slop | Nested containers | per-drive cards inside a section | Kept: each card carries its own state, bar and chip, so the grouping communicates state |
No P0 or P1. Unknown: keyboard and screen reader behaviour on the real app.

### UX-CHECKLIST self-check (non-[auto] boxes)
- Next step: after Save the status line says "Saved. Now: ..." and the per-drive list above updates in place; Back (1 click) shows the new card line. Flow continuity: 0 extra clicks to see the result, 1 click to finish.
- Failed state: a drive that is too full or a path that is not reachable says what is affected ("Recording keeps going, because it writes to D:" or "Recording is not affected") and offers Check again; Another server gets the admin note with the same drive lines.
- Plain words: "drive", "share", "path" with an example under the box ("\\fileserver\backups", "E:\Archive"); no jargon; "floor" is never used, the screen says "Recording stops below 10% free".
- Same name everywhere: card word (All fine, Getting full, Too full, Not reachable) equals the chip on the detail and in the per-drive list.
- Real data: This PC shows the real C: and D: (read on 6 Dec; D: as in the 3 Dec snapshot, 63%, 349.6 GB). E:, the USB stick F: and the share are made up and the prototype note says so.
- Confirm-consistency: see the Consistency line above.
- Light and dark: checked once each.

## Review rounds
See `blackbox-status-drives-r1.md` and its triage.

## Run 2 (after round 1 fixes) and Run 3 (final, after round 2 fixes)
- Round 1 fixes: entry points are buttons, fold chip shows "Not saved yet", Save status scrolled into view, slash message, one chip on the recordings drive. Round 2 fixes: "Getting full" or "Too full" tag on a picker row under 20% free, a path on a letter this PC does not have is "Not reachable".
- precheck (both runs): FAIL 0, WARN 4 (same as Run 1, all in the main prototype), first screen 96 words.
- Playwright sweep (8 states, 1440 and 390) and the click flow (tick, master mixed state, six validation messages, Test, Add, Enter, duplicate, unadded text on Save, Save, Back with unsaved changes, Keep editing, Discard): no console error, no overflow, `consistencyDiffs` empty on every state.
- AI-slop and Impeccable read-throughs repeated on the fixed screens: no P0 to P2 open.
- Rounds: 2 (round 1 had 6 majors). Findings left open after triage are in `blackbox-status-drives-r2.md`; none is in this change's scope.
