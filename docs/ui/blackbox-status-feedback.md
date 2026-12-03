# Blackbox "Open status": owner feedback, per area

Owner rule (3 Dec 2026): nachi reviews the status screen one area at a time, SQL first. Every note he sends goes here under its area, with the date. An item is ticked only when it works on the real data path in an installed build.
Prototype: `web/prototype/blackbox-status-PROTOTYPE.html`. Research: `docs/prototypes/research/status-overview.md`. Reviews: `docs/prototypes/reviews/blackbox-status-*.md`.

## Whole screen
- [ ] 2026-12-03 "too much text, intimidating, confusing, cluttered, monotonous, boring, distracting". Prototype answer: one headline, cards only for what needs him, quiet tiles for the rest, details on click.
- [ ] 2026-12-03 "Open status is one huge, scrollable form". Prototype answer: cards, one detail at a time, no long form.
- [ ] 2026-12-03 Setup wizard is NOT part of this. Do not change it here.

## SQL Server (reviewed first)
- [ ] 2026-12-03 "Why can't I change the SQL things over here?" Cause: on this PC the recorder reads SQL with its own Windows login, so the pop-up has no server or port. The recorder already supports a saved SQL login (server, user, password), but the screen never offered it. Prototype shows a "How should the recorder sign in?" choice. Build waits for nachi's OK.
- [ ] 2026-12-03 Change SQL Server pop-up: cut the text (wording-only PR `claude/status-copy-cuts`).
- [ ] 2026-12-03 "I'm just reviewing SQL for now, I will pick up one by one." Next feedback goes here.

## Recorder
(no feedback yet)

## Redis
(no feedback yet)

## MongoDB
(no feedback yet)

## Disk space
(no feedback yet)

## Gaps
(no feedback yet)

## Time zone
(no feedback yet)

## Files
(no feedback yet)

## Open questions for nachi
- Should the SQL card have its own "Stop SQL recording" button? The recorder can only be stopped as a whole today; the prototype matches that. (Raised by the clumsy-user reviewer, round 2.)
