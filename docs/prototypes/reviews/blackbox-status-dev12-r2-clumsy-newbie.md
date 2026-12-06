# DEV-12 off-vs-problem: clumsy-user and newbie reviewers (6 Dec 2026)

Two separate fresh Sonnet reviewers (no context), run after the coordinator note of 6 Dec 02:44 UTC. Both opened the prototype in Chromium and used the rendered screen only.

## Result on the point under review
Clumsy user: "I found no grey card that claims to be broken and no red card that claims 'you did not turn this on'. Headline, row chip, card badge, detail and footers agree."
Newbie: simple states are clear (Off: "You have not turned this on", "Nothing is broken"; Redis "Not set up"); he named the grey/red difference as never stated in words.

## Triage (every finding, none of the 26 rejected round-1 findings came back as new evidence except item N4)
| # | Finding | Handling |
|---|---|---|
| N4 / C4 | The difference between grey and red is never said in words; two grey labels ("Off", "Not set up") | Rejected: the headline line already reads "Not in use (optional): SQL Server, Redis, MongoDB." and every detail says "Nothing is broken". "Not set up" is kept for Redis and MongoDB because nothing exists to turn on. Re-check on the build with a real first-time user. |
| C2 | "Copy a note for the server admin" on a healthy card says "needs help with" | Real, but it is the approved existing behaviour on both sides (prototype and app). Backlog FID-23, fix in both together. |
| C3 | "Last reading" jumps from 3 Dec 16:14 to 06:48 after an action | Demo artifact: the prototype mixes its fixed demo time with the browser clock. The app reads real times. No change. |
| C6 / N4b | The card names login blackbox_reader, the script grants NT SERVICE\UnravisBlackboxSql | Real. Already recorded as a truth fix (Opus memo, "Found on the way"); Backlog FID-24. Not part of DEV-12. |
| C7 | Empty Redis/Mongo form + Start recording says "Saved. Connection works." | Prototype demo only; the app validates and checks first. No change. |
| C1, C5, C8, C9, C10, C12, C13, N1-N3, N5-N14 | Existing flows not touched by DEV-12 (swallowed fast clicks guard, wizard words, SQL "What to record" jargon, stale folder wording, etc.) | Rejected for this change; same cause as round 1. The "Open the folder" mismatch (C11) is fixed in the main prototype. |

No prototype change was needed from these two reviews.
