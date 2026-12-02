# Homestretch v6: external review mapping

Source: "Homestretch Overview and Queue UX Review" (relayed by nachi 2026-11-28). Method: each finding checked against the real UI, `queue.json`, `snapshot.json`, `machines.json` and `holds.json` captures. The review's backend guesses were not trusted. Rules kept from the review: no invented ETA, stage or progress; no UI-only release rules; "ready" never shown when evidence is missing; holds scoped honestly; visual identity unchanged; no new KPI tiles or graphs.

Decision: **Taken** (in v6), **Partly** (taken in part, rest in backlog), **Met** (already true in the real app), **Deferred** (backlog HS-xx), **Rejected**.

## Overview and Queue findings

| # | Finding | Decision | What v6 does, or why not |
|---|---|---|---|
| O01 | Headline "Not safe to ship" has no candidate or target | Taken | Titles now say what is known: "A main branch is failing / is being checked / Main branches pass their last full check". The passing line adds "A release also needs its own check and no hold." No eligibility rule is invented (rest: HS-01). |
| O02 | rc verified and stable unknown hidden in a fold | Taken | A feed line sits under the verdict: rc state, stable version or "stable unknown", and when it was read. Tooltip says why stable is unknown. |
| O03 | "Needs you" mixes action and information | Partly | The existing list already separates action items. The Dependabot refusal is CI-owned (BL-765, BL-771). Impact per item: HS-06. |
| O04 | Running hides the earlier failure | Taken | The verdict names the last failed check with its age and "re-checking"; the branch row keeps the last full result in its tooltip. |
| O05 | Local checks advisory vs gate unclear | Taken | The line reads "N agree, N disagree"; the body says the checks are advisory and GitHub decides merges until N in a row agree. Same-commit comparison: HS-02. |
| O06 | "Promotion is allowed" overclaims | Taken | "No hold is active. Holds stop Promote only; checks keep running. Other conditions can still block Promote." Lift-hold title scoped the same way. |
| O07 | Queue, releases collapsed on Overview | Partly | Queue line shows running and waiting counts plus the last job and its age. Releases carry the feed line. Full Now/Next/Just finished block left out to hold the first-screen word budget (120). |
| O08 | Narrow Overview column | Taken | Content cap raised from 1100 to 1240 px. |
| O09 | Push bars unclear | Taken | Tooltip names order, colours and window, and says holds do not change them. Keyboard detail already existed. |
| O10 | Mixed count scopes | Deferred | HS-05. v6 changes no counts. |
| Q01 | Stage and progress | Rejected for v6, backlog HS-03 | The queue record has no stage field. Showing one would be invented. v6 shows waited and running time instead. |
| Q02 | Wait reasons and order | Met | Waiting rows already carry the plain reason and "waiting N min". The capture has no waiting job, so none shows. Nothing invented. |
| Q03 | Recent outcomes hidden | Taken | "Recently finished" is open, shows the 10 newest, older ones behind "Show N older". |
| Q04 | "Queued" age for a running job | Taken | Running rows read "Waited X · running Y"; finished rows "Waited X · ran Y". |
| Q05 | Pause scope unclear | Taken | Pause title: "Stop every project on this PC from starting new jobs. Jobs already running finish." Cancel confirmation already existed. |
| Q06 | Job kind vs release | Taken | Queue help: "A passed check is not a finished release. Releases are on the Releases page." |
| X01 | "Later" actions look live | Taken | Every "later" button has a tooltip: "Not available yet. <why>". |
| X02 | Activity not linked to the entity | Deferred | HS-04. |

## Verification matrix (§9)

Most rows test backend behaviour the prototype cannot show. The prototype cannot change state (POSTs are no-ops), so these stay as implementation tests when the matching HS item is built.

| Scenario | Decision |
|---|---|
| Previous failed, same revision rerunning | Taken (O01, O04) |
| Verified RC, stable feed offline | Taken (O02): rc verified, stable unknown, shown together |
| Stable feed recovers with a different version | Deferred (HS-07) |
| Active or upcoming hold, scope and reason | Taken in wording (O06); the holds screen already shows scope, time and reason |
| Local fails, GitHub passes; different revisions | Deferred (HS-02) |
| Required PR failure vs unrelated PR | Deferred (HS-01) |
| Dependabot approval required | CI-owned (BL-765, BL-771) |
| All slots busy, no matching machine | Met (existing wait reasons, BL-770) |
| Waiting on dependency, no ETA | Met: reason shown, no time guessed |
| External release build | Not in the data; rejected for v6 |
| Completed CI vs completed release | Taken (Q06) |
| Superseded run and late result | Met: runs keep history; "replaced" label already shown |
| Pause or cancel races, repeated click, denied permission, hold created after page open | Backend revalidation: implementation test, not a prototype matter |
| Empty, degraded, loading states | Met in v5; unchanged |
| Navigate between screens without re-entering IDs | Partly met; Activity link is HS-04 |
| Narrow viewport, keyboard, themes, live refresh | Taken: checked at 390 and 1440, light and dark (CHANGES.md) |

## Differentiators (D01 to D10)

All deferred or rejected: they need data the app does not collect (policy, adoption, change baselines, recovery routes) or are new features, not a fix to Overview and Queue. Backlogged as HS-01, HS-02, HS-03, HS-07, HS-08. No new research pass was run.

## Packets (§8) to backlog

HS-01 and HS-02 of the review (readiness semantics, decision area) map to backlog HS-01 and the v6 changes. HS-03 (queue model) is mostly taken (Q03, Q04, Q06) with stage deferred. HS-04 (evidence links) is backlog HS-04. HS-05 (action audit) is a backend item; the existing CLI and UI semantics were not changed. HS-06 (visual and accessibility) is taken in v6. HS-07 and HS-08 are backlog HS-07 and HS-08.
