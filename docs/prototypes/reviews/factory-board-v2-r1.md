# Factory board v2: goldfish review, round 1

Cost: 1 fresh Sonnet agent, effort medium, about 112k tokens, 21 tool calls, 3.5 min. Round 2 not run (coordinator stopped the thread; the work moves to "Design complete autonomous factory vision").

Reviewer reply below is the findings list in short; triage follows. Reviewer answered Partly on all three tasks. Headline findings: contradictory counts, queued row does not change, no reset time, "Needs you" rows carry the same button as Claude's rows, jargon.

## Triage (19 findings)

| # | Finding | Action |
|---|---|---|
| 1 | "running" vs "failing", Hub jobs none vs 17 to accept, third failure count (PRs) | fixed: row now "Hub jobs / 0 running"; the PR count is a different thing and stays in Health (note there). Headline kept |
| 2 | queued row keeps its button | fixed: the row's button becomes the request state (Queued, Waiting for usage...), opens the request |
| 3 | no reset time | fixed in words; real gap reported: the usage data has no reset time, the build must read it |
| 4 | "Handed to" before send, file path means nothing | fixed: "Will be handed to"; the path is marked "Prototype only" |
| 5 | Needs-you rows have the Claude button | fixed: outlined "Get help" with a tooltip; filled blue stays for Claude's own work |
| 6 | approval item counted in lane but not in the group | fixed: approvals are "Your turn" items in the list too |
| 7 | developer titles and "pre-push check" | partly: "tests before push", "build steps verified"; real titles stay (real data) |
| 8 | "Move 4 finished items on" | fixed: "Advance 4 finished items", "Record CI for 3 merged PRs" |
| 9 | stage dots and counts unexplained | partly: tooltip on counts; key stays in "?" (word budget) |
| 10 | "packets" | fixed: "build steps" |
| 11 | long prompt box | rejected: it is the real text Claude gets and is editable; collapsed by default is a later option |
| 12 | Failed shows Done bold on the bar | fixed |
| 13 | no next action after Done | fixed: "Ask a follow-up" |
| 14 | help popover stays behind the drawer | fixed |
| 15 | free ask has no hint | fixed: one sentence on what Claude can do |
| 16 | "over" for Full CI | fixed: "slowest 1 in 10: 19 min, over the limit" |
| 17 | By hand not tied to me | fixed in the sentence on that tab |
| 18, 19 | usage header, chevrons | rejected: tooltip and "?" explain usage; chevrons are the standard disclosure |

After fixes: precheck 0 FAIL, 120 words first screen, contrast script clean (light and dark). Not re-reviewed by a fresh agent.
