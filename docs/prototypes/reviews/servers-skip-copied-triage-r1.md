# Triage of goldfish round 1 (servers-skip-copied)

Source: servers-skip-copied-r1.md. Fixes were applied in one batch to the prototype; precheck and design gate re-run (see design-gate Run 2).

| # | Severity | Finding | Decision |
|---|---|---|---|
| 1 | blocker | Continue and Back greyed with no reason | Fixed: both enabled as inert demo buttons; Continue is the primary action |
| 2 | major | Top bar looks like app tabs; Get again appears twice | Fixed: bar labelled "Demo states:" |
| 3 | major | Copied-now rows buried at the bottom of 52 rows | Fixed: copied-now rows sort first, in the list and the Review popup |
| 4 | major | "unchanged" is unverifiable | Fixed: row says "Already on this PC"; summary says "with the same size and date" |
| 5 | major | Outcome sentence repeated | Fixed: shown once, in the overall panel; first copy has none |
| 6 | major | "Earlier copies are kept" is ambiguous | Fixed: "into a new folder. Your earlier copy stays where it is" / "is untouched" |
| 7 | major | Review popup shows "Done" only, unlike Show files | Fixed: same labels as the main list, plus a one-line note |
| 8 | major | Subtitle and breadcrumb are the same in every state | Rejected: existing app copy of the Servers step, outside this change |
| 9 | minor | Jargon: Blackbox recordings, host name, .ndjson, manifest.json | Rejected: real names and app vocabulary from other Servers steps |
| 10 | minor | Get again shows 52 "Waiting" rows although files are kept | Rejected as a bug: Get again really reads all 52 into a new folder; hint now says so, and the list starts closed |
| 11 | minor | Popup has Close only | Rejected: a read-only list needs nothing else |
| 12 | minor | No reason given for when to use Get again | Fixed: hint starts "Use this if a file looks wrong." |
| 13 | minor | Mobile: top buttons wrap | Rejected: demo bar only, not part of the app |

Round 2: required by the pipeline rule (round 1 had a blocker and 6 majors), run by a new fresh agent.
