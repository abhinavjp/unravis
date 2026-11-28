# Known confusions

One line each. Add a line whenever nachi (or a reviewer round that mattered) finds a confusion that the checklist and the reviewer missed. The author reads this list at pipeline step 0 and does not repeat these.

If the confusion points at a missing check, also add it to [UX-CHECKLIST.md](UX-CHECKLIST.md) or [GOLDFISH-REVIEW-PROMPT.md](GOLDFISH-REVIEW-PROMPT.md).

Format: `date | screen | what confused | what fixed it`

2026-11-27 | Homestretch run page after review rounds 1 and 2 | too much text: fixing clarity findings added inline explanations until the screen was a lot to read | text budget, "one in, one out", jargon help behind "?", scan test and balance check added to the pipeline, checklist and reviewer prompt.
2026-11-27 | all prototypes | monotone wall of text, same weight everywhere | ADHD-friendly visual style is now the default (see PIPELINE.md and the checklist).
2026-11-27 | Homestretch run page, live-run and release variants | the live-run variant and the release variant were separate screens, and the release variant was shown without a review round | every variant or state-set of a screen needs its own pipeline run (design gate plus goldfish), not just the first one.
2026-11-28 | Homestretch Overview, v6 round 1 | a first-time reader could not explain slot, shard, allow-list, drain, rc, stable, feed, promote, hold | deferred copy pass (jargon help behind '?'); do not add more jargon to the first screen.
