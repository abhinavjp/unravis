# Design gate: Blackbox "Open status" cards (prototype)

Prototype: `web/prototype/blackbox-status-PROTOTYPE.html`. Research: `docs/prototypes/research/status-overview.md`.
Visual style (from the file head): calm card grid on the Unravis tokens, one accent for problems, big plain numbers, no tables.

## Run 1 (3 Dec 2026)

### Precheck (`tools/prototypes/precheck.mjs`)
FAIL 0, WARN 1. First screen 108 words (budget 120). Labels within 8 words, sentences within 20 words, no overflow at 390 or 1440, no contrast violations, no console errors, no inert clicks.
- WARN `empty-gap`: the 100 px band is the dimmed backdrop behind the pop-up (`.scrim`). Intended, not a layout gap. Accepted.
- Earlier run failed `sentence-length` (23 words) in the prototype note; reworded to under 20. Fixed.

### Impeccable read-through (critique / audit, text only)
- Hierarchy: one headline ("Recording. 1 thing needs you.") then a single attention card; healthy areas are small tiles. Matches the brief "problem must stand out".
- Never colour alone: every state has icon + word + colour (tick, triangle, cross).
- Numbers over words: "63% free", "682 gaps", "Every 15 s", "149 files".
- Jargon sits behind a "?" on each card; the detail view opens on click, not by default.
- Operate mode: scanability over expression; no decoration beyond the Unravis tokens.
- Open: nothing.

### AI-slop audit (`audit-ai-design-slop`, rendered at 1440 and 390)
| Priority | Pattern | Evidence | Action |
|---|---|---|---|
| P2 | Filler chips | "Info" state chip on tiles with no state to report | Removed (`stateEl` returns nothing for Info) |
| P2 | Restated text | Headline sub-line repeated what the needs-you list already said | Removed when something needs you; kept as "Last reading ..." when all is well |
| P2 | Duplicate action | Needs-you cards on This PC had both a fix button and "Details" | "Details" dropped; the fix button opens the detail view |
| P2 | Repeated button | On "Another server" every card repeated the admin-note button | One "Copy one note for the server admin" button for the whole screen |
Unknown: behaviour with a very long host name; keyboard focus order on the real app (prototype only).

### UX-CHECKLIST self-check (non-[auto] boxes)
- One focal point per screen: yes (headline).
- Next action visible for every attention card: yes (button on the card).
- Dead ends: none; Esc and Back return to the overview; focus moves to the headline or detail title.
- Text budget: first screen 108 words; densest block is the yellow prototype note (not part of the product).
- Real data: This PC / Real uses the 3 Dec reading from disk (files, settings, services); checks and saves are simulated and labelled so.

## Run 2 (after round-1 fixes F1..F20)
- precheck: FAIL 0 / WARN 0, first screen 41 words (budget 120), labels within 8 words, sentences within 20.
- AI-slop audit at 1440 and 390: no P0/P1. Yellow bar cut to one line plus "?"; repeated "Not set up" removed; one result line per screen.
- Impeccable read-through: hierarchy intact (headline, then needs-you cards, then quiet tiles); targets raised to 32 px; Esc steps back one level. Open: nothing.

## Run 3 (after round-2 fixes G1..G20)
- precheck (`D:/Scratch/pc-out/precheck4`): FAIL 0 / WARN 0, first screen 46 words, 9 clicked / 0 inert, no overflow at 390 or 1440, no contrast violations, no console errors.
- Builder's own Playwright run at 1440 and 390: 49 checks pass (stale card behind the pop-up, failed check and cleared result, drafts kept on Esc, stopped recorder under NEEDS YOU, no second click after Back, 44 px targets, no console errors).
- Screenshots checked: Real home, SQL form with failed check, Many problems at 390 (Recorder now first under NEEDS YOU; sticky footer). No clipping or collisions.
- AI-slop audit: no P0/P1. Decorative layers unchanged (flat pills, no glow); the card behind the pop-up now matches the list, so no contradicting restated text.
- Text budget: one in, one out held. Added one hint line ("Saves the current state to a file.") and one Gaps line; GRANT line replaced, size-cap line reworded (the real app has Size limit and Keep days in Apply settings).
- Unknown: real keyboard and screen-reader behaviour in the built app; the connection check is a stand-in here.
