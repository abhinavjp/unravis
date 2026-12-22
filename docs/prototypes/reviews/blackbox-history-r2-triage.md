# Blackbox look back: round 2 triage

No third goldfish round (pipeline rule).

| # | finding | result |
|---|---|---|
| 1 | Parts such as Process list cannot be opened | fixed: a recorded part opens its readings; samples are made up |
| 2 | No mark for unusual values | rejected: the history answer carries no findings; owner decision |
| 3 | Load more adds a minute | fixed in part: the sample holds the first minutes of each hour, so it moves on by hour; an hour pick jumps |
| 4 | Servers stop at different times in one list | fixed: every server is sampled alike |
| 5 | Fix buttons only say "Opens ..." | rejected: prototype; those screens exist today |
| 6 | No cause for "Missed" | rejected: the contract gives no cause; the check is the next step |
| 7 | Zone change rewrites typed times | fixed in part: a line says they are the same moments |
| 8 | Look back shows nothing new after zone or servers | rejected: both apply at once and the screen already changed |
| 9 | Server card and list filter disagree | fixed: a card also picks the list |
| 10 | Hour marks do not show the picked time | fixed |
| 11 | Hour marks at 390 | rejected: desktop only product |
| 12 | Readings appear below the screen | fixed: they scroll into view |
| 13 | Part says Missed while mostly recorded | fixed: Partly recorded |
| 14 | Status text cut off | fixed: it wraps |
| 15 | "2 parts" without names | rejected: names are one click away; word budget |
| 16 | One group open at a time | rejected: keeps the screen short |
| 17 | Same words, two icons | fixed |
| 18 | Read the rest moves the reader | fixed: the picked hour is kept |
| 19 | No reason for "Read up to" | fixed |
| 20 | Days without a month | fixed |
| 21 | UTC line | rejected: the task requires UTC to be shown |
| 22 | Run as administrator | rejected: existing product phrase |
| 23 | "This could also be the wrong address or port." | rejected: owner-required line in UX-CHECKLIST |
| 24 | Busy state gives no advice | fixed |
| 25 | Loading shows no progress | rejected: a still picture of a moving state |
| 26 | "-" in Web queue | fixed: "Not read" |
| 27 | 30 rows of "Locked" | fixed: one line |
| 28 | Five "Keep recordings longer" buttons | fixed: one, on the top strip |
