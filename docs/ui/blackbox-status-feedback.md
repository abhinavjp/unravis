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

## Round 2 feedback (2026-12-03, on the prototype, nachi's words)
- [ ] 1. Redis: "I clicked on Save. It's not going back to the main list, so I had to click on Check Connection explicitly. Instead, on Save, we can just do the Check Connection by default and then automatically go for Save. If it doesn't, just give a warning or just block it." Same for Mongo and SQL (saved SQL login and recorder's Windows login).
- [ ] 2. "When there are multiple issues, the card system needs to improve again. Same card system where everything is working, and then give red over there ... positive/negative layout consistent. If needed, increase the size of the pop-up."
- [ ] 3. "Analyze whether this is enough information without being too cluttered, monotonous, complicated, intimidating."
- [ ] 4. "Is there a way to change the recorder settings? Capture more or less, not just for the recorder but for each and every card. Research it."

## Round 3 feedback (2026-12-03 13:32 UTC, nachi's words)
- [ ] 5. Help where help is needed, only when a check fails or a permission is missing, never every time. Example: the SQL service is there but the login lacks permission; give the script needed, and the script must raise no error when run twice (an `IF NOT EXISTS` style guard before CREATE LOGIN, check before GRANT or ALTER). Same pattern for everything the recorder offers (Redis, Mongo, Windows, service rights).
- [ ] 6. Help is a guided tour: slow, steady, gradual, one step at a time, not everything at once. Not always an accordion or a slideshow: a pop-up, a separate pop-up or another style, chosen by research. Show it for SQL permission missing, Redis auth failed, Mongo auth failed, service not running. Copy button for each script, and an "I ran it, check again" button.
