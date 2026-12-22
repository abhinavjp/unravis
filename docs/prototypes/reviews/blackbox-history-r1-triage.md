# Blackbox look back: round 1 triage

Goldfish findings (blackbox-history-r1.md). Fixed unless marked rejected.

| # | finding | result |
|---|---|---|
| 1 | "Complete" above rows with no record | fixed: one coverage model for any range; no hour falls through |
| 2 | Readings show only UK-WEB-01 with This PC picked | fixed: one list for all servers, server filter, a line for each server with none |
| 3 | Typed From/To lost on opening Servers | fixed: typed values are kept |
| 4 | Old results under new dates | fixed: results dim with "Press Look back to update" |
| 5 | Coverage blocks do nothing | fixed: a block picks its time |
| 6 | Hour strip unreadable at 390 | rejected: desktop only product |
| 7 | Table ignores selected server | fixed: the list states it is for all servers and has its own filter |
| 8 | Hour pick shows under a minute | partly rejected: prototype holds a sample; the list now continues into later hours |
| 9 | No mark for unusual values | rejected: the history answer carries no findings; inventing them would mislead |
| 10 | Whole group striped though only events missed | fixed: "Partly recorded" mark |
| 11 | "Missed" gives no why | fixed: the next-step box says the recorder could not read it |
| 12 | "The other server is shown" with nothing shown | fixed: reworded, "Show This PC" added |
| 13 | Read the rest swaps the range | fixed: range is kept |
| 14 | Start from kept hours changes statuses | fixed: same coverage for every range |
| 15 | "Recording began" versus "Deleted before" | fixed: one line, "Kept since" with why |
| 16 | Zone change rewrites From/To | rejected: keeps the same moment, by design; UTC line shows it did not move |
| 17 | Last server cannot be unticked silently | fixed: menu says "Keep at least one" |
| 18 | UTC line and unnamed clock | fixed in part: axis and table name the zone; UTC line stays, the task requires it |
| 19 | Fix buttons only say "Opens ..." | rejected: prototype; those screens exist today |
| 20 | Key hidden behind "?" | rejected: every row names its status in words; word budget |
| 21 | Run as administrator wording | rejected: existing product phrase |

Also fixed from the adversarial and polish reviews (evidence/review-round-2, 3): crashes on late or empty dates, 31 day cut, missing SQL kinds, server menu layout and focus, focus loss, spoken hour ranges, axis contrast, field errors.

Round 2: run, because round 1 had 3 blockers.
