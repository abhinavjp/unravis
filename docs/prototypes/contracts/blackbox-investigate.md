# Contract: blackbox-investigate

**NOT APPROVED: draft, waits for the owner's answer.** Do not build from this file.

Prototype file: docs/prototypes/blackbox-investigate/index.html
Approved by nachi: not yet. Questions: docs/prototypes/blackbox-investigate/approval-round.html

Container: the existing Charts pop-up and the existing Server details pop-up. No new container.
The files section, the event columns and the doorway from Charts to Server details are built as drawn under the owner's standing authority of 26 December 2026 for minor, reversible additions. Only the layout is a question.
Layout regions: drawn for layout A (recommended). If the owner picks B or C, rewrite the first part.

| Component | Widget type | Notes |
|---|---|---|
| Find the cause | third tab beside Counters and Busiest programs | A only |
| Slow time | From and To text boxes, Check this time button, drag on a chart | always hold real times; the zone is named under them; keeps what was typed after a mistake and shows no answer until it is fixed |
| Where to start | one line under the title | the findings in the engine's earliest shared minute, always first; the rest behind "Show N more" under their own line |
| Finding | card: plain name, one number with its first time, Next, Chart, Details | "Places to look, not proof." always visible; comparison times behind "?"; website findings have "Where are the logs?" |
| Over 60 minutes | one line | pick only the slow part |
| Charts drawn | processor, disk, web, plus the charts of the findings to start with | fixed order; marks on the finding's own chart, with how many of how many |
| SQL not checked | line above the findings | off, with "What to record" beside it; or locked, with who to ask |
| Cannot tell, Ruled out | folds, closed, one row per check | missing data is always Cannot tell; Redis and MongoDB are never Ruled out |
| Files and folders | one fold under Current setup, closed; could not be read and not found are folds inside it | place, size, time; Unravis never opens the files; opened from Charts it has "Back to Charts" |
| Windows events | table with Source, Count, When and Meaning; small cards on a phone | an old recording says the source was not kept |

Key states: the 23 in `docs/prototypes/blackbox-investigate/SPEC.md`, reached with `steps.mjs`.

Primary buttons: Check this time, Try again, Go to the last reading, Use the last 24 hours
Needs first: the engine changes listed in SPEC.md, "Needs engine change, in progress"
Never shown: SQL statement text. Fingerprints and numbers only.
Reuse allowed: the parts listed in SPEC.md.
Deviations: none so far
