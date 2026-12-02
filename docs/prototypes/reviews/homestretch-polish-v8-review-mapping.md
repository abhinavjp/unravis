# Homestretch v8, mapping of the v7 role-based review

Source: `Homestretch-v7-Role-Based-Overview-Review.md`. Each point checked against the real UI (`cmd/unravis-releases/ui/`) and the captured data (`overview`, `snapshot`, `queue`, `machines`, `holds`).

## What the data does and does not support

| Fact | Evidence | Effect |
|---|---|---|
| PR rows have author, branch, head SHA, workflow, result, agent, request. | `overview.pulls[]` (6 entries) | Author and branch can be shown. |
| No PR title anywhere. | No `title` field in `pulls[]`, runs or queue. | Cannot use a title as the label (R06). |
| No merge state, merge commit or open/closed state. | Absent from all captures. | Merge column would be invented (R11). |
| Releases carry no source SHA, commit or PR link. | `snapshot.releases[]` | Change-to-release membership is not provable (R11, section 5). |
| rc feed ok (0.1.0-rc.69); stable feed unreachable. | `snapshot` feeds | "Stable unknown" is true and shown. |
| Queue records have no stage field. | `queue.json` | No stage or percentage (R09). |
| develop and master have no pass in the captured window (6 and 2 failed full checks). | `overview` branch runs | "Last passing head" is not supportable; "No pass in the last N checks" is honest. |

## Review points

| ID | Review point | Decision | Note |
|---|---|---|---|
| R01 | Branch banner dominates; release data muted. | Taken | Verdict reworded to the known fact; feed line kept in the Releases summary. No readiness rule invented (HS-01). |
| R02 | Last failure and current attempt are different facts. | Taken | Branch table now has Last full check and Now columns. |
| R03 | "Failing for" shows time of last failure, not duration. | Taken | "Failing for X" only when the streak start is in the window, else "No pass in the last N checks". |
| R04 | Generic Log action for refusals and disagreements. | Deferred | Extends HS-06 and HS-12; the Dependabot rule is CI-owned (BL-765, BL-771). |
| R05 | Needs-you rows repeat in the PR table. | Taken | Table stays open; summaries stay short. |
| R06 | PR titles as primary label. | Rejected for v8 | No title in data; author added instead. Title is HS-15. |
| R07 | Multi-workflow and revision identity in rollup; not compared is not agrees. | Deferred | HS-09 (already open) and HS-02. |
| R08 | Check bars unlabeled. | Already done | v6 tooltip names order, colours and window. |
| R09 | Execution snapshot, stage, capacity. | Deferred | Extends HS-03 and HS-13; no stage field. |
| R10 | Count scopes in the nav. | Rejected | Counts kept; scopes are HS-05. |
| R11 | No change-to-release link. | Deferred (HS-15) | Scope note added on the page so absence is not read as "not in a release". |
| R12 | Per-source freshness. | Deferred | Extends HS-11. |
| S5.2 | Change search; "My changes". | Taken (search) / Rejected (My changes) | Search is refresh-safe with a scope note. No GitHub-to-PC identity map, so no personal filter. |
| S6 | Last passing head line. | Rejected | Not supportable from the window. |
| S7 | Release delta, receipt, away summary, blast radius. | Deferred (HS-16) | Needs exact source identities or new events. |
| S6 | Friction signals. | Deferred (HS-17) | Needs sample size and a window per signal. |
| S9 | Multi-project capability model. | Deferred (HS-18) | Out of scope for one project's Overview. |
| S11 | Persona task tests. | Deferred (HS-19) | Needs real participants. |
| S8 | Keep branch and PR sections visible. | Taken | PR section is open; branches already visible. |
| S4.1 | First viewport complete without a giant banner. | Partly | PR table in view; word budget broken (197 of 120). |
| Return context, refresh stability | Preserve filters and scroll. | Partly taken | Search survives refresh; Runs return paths stay HS-14. |

## Test scenarios from section 11 covered by v8

| Scenario | Result |
|---|---|
| Developer finds own PR by number or author | Search box on Overview; link to all PR runs. |
| Lead assesses branch health during recheck | Last full check and Now are separate; no false duration. |
| Stable feed unreachable | "Stable unknown" kept; tooltip explains. |
| Merged fix not yet published | Not answerable; page says merge state and membership are not recorded (HS-15). |
| 100+ changes | Bounded to the latest run per PR; search note links to full list. |
