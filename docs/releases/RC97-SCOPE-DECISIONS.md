# rc.97 scope: one batched owner decision

> **Superseded 20 Dec 2026.** The 72 approvals below were an out-of-date preflight list. A move under the owner's 15 Dec delegation needs no
> Owner-ack, and moving an item twice is a flag, not an approval (`SCHEDULING-AUTHORITY.md`). `rc-status.mjs` now honours that. At develop
> `bebf36b` the gates that really hold rc.97 are these three:
> - release scope: 57 open rc.97 items, none `Blocker: true`;
> - requirements chain: no `rc.97` entry in `rc-scope.json` (S0), and the same items again (S1);
> - What's new: no notes for rc.97.
>
> rc-status's own exit names BL-AUD-005, BL-AUD-009 and BL-AUD-075 (Musts with no commit). The one remaining policy question, whether the Factory
> may roll unfinished items forward by itself at each release, is decision round `2026-12-20-rolling-rc-scope` (project unravis).

Written 2026-12-19 from `node tools/release/rc-status.mjs --target 97 --preflight --base-ref v0.1.0-rc.96` on develop `ef04dd72f` (the newest green develop push; rc.96 is the last release). `Invoke-RcSlot.ps1 -DryRun` says the same: `skipped: release status constraints`, and `automatic rc: off` (no `rc-auto.json`; the "Unravis rc slot" task is disabled). Nothing here was changed in `docs/BACKLOG.md`, `rc-scope.json` or any Owner-ack.

The preflight asks for 72 approvals (21 untagged, 51 moved twice); 6 more items are promised to rc.97, not merged, and need a move. This file lists all 78. `rc-scope.json` also has no `rc.97` entry yet. An Owner-ack must carry your own message; none is written for you.

The preflight also reports partly merged feature groups (`blackbox-check`, `blackbox-flow`, `import-zone-fix`). The approvals below do not settle those: rerun the preflight afterwards; a group that still shows needs its UI finished or an off-by-default flag.

## The one decision

**Recommended: "Approve all recommendations below."** Or answer per group (A to E), or name exceptions.

After your yes, a thread writes the tags, the `Moved: rc.97 -> rc.K; <reason>` notes and the Owner-ack lines quoting your message, adds the `rc.97` entry to `rc-scope.json`, and reruns the preflight. Automatic releases stay off until you turn them on separately (`docs/ci/RC-CADENCE.md`, "Turn on").

## A. Must items promised to rc.97 (never dropped; decide where they ship) (9)

Recommendation: Move each to rc.98 with a written reason, keep them first in the queue. rc.97 then ships the merged work on time.

| Item | Level | What | Recommendation |
|---|---|---|---|
| BL-1211 | Must | Historical Blackbox investigation, highest product priority after the BL-1208 hotfix... | move to rc.98, top priority (your 18 Dec brief); built slices ship in rc.97 |
| BL-1207 | Must | The overnight run of 17 to 18 Dec stopped | move to rc.98; built, needs live proof of a resumed release |
| BL-1174 | Must | Recovery stage for every collection class | move to rc.98; status-screen part still open |
| BL-1176 | Must | Salt module trust | move to rc.98; Keeper pin proof and review open, PR 1162 conflicts. Security: do not rush |
| BL-1177 | Must | The open rest of BL-1173 | move to rc.98; status screen needs its prototype first |
| BL-1178 | Must | The open rest of BL-1172 | move to rc.98; needs live check on a real server |
| BL-AUD-005 | Must | Create case UI looks ugly overall | move to rc.98, do with the next UI pass |
| BL-AUD-009 | Must | Connection strings for SQL/Mongo at Blackbox install | move to rc.98 |
| BL-AUD-075 | Must | Unresolved CPU and memory spikes | move to rc.98; needs measurement of the spikes |

## B. Should features promised to rc.97 (15)

Recommendation: Move to rc.98, except BL-1084 which should be first (a person gets stuck).

| Item | Level | What | Recommendation |
|---|---|---|---|
| BL-1084 | Should | Blackbox status, SQL: "Give the login access" says Step 1 of 2 but step 2 and a "Check... | move to rc.98, first fix: the screen leaves a person stuck |
| BL-1085 | Should | Blackbox status, Redis | move to rc.98 with BL-1084 |
| BL-1086 | Should | Blackbox status words for a first-time investigator | move to rc.98 with BL-1084 |
| BL-1087 | Should | Blackbox status, restart state follow-up (BL-1049) | move to rc.98 with BL-1084 |
| BL-1052 | Should | Timeline answer lacks load correlation | move to rc.98 |
| BL-1053 | Should | Request pages | move to rc.98 |
| BL-1054 | Should | Breakdown | move to rc.98 |
| BL-1057 | Should | Operation view (one row per API and kind) and "slower than reference" scope | move to rc.98 |
| BL-1058 | Should | Activity | move to rc.98 |
| BL-1062 | Should | Case detail reads | move to rc.99 |
| BL-1063 | Should | Case health and verify (read) | move to rc.99 |
| BL-1064 | Should | In-app help missing on analysis screens | move to rc.99 |
| BL-1065 | Should | Time and range convenience | move to rc.99 |
| BL-1141 | Medium | Show the event provider and its one-line meaning in the web Windows events table and... | move to rc.99; needs prototype first |
| BL-1175 | Should | Longest single execution, blocking chain, plan changes, object and procedure names,... | move to rc.99; blocked behind BL-1174/1176 work |

## C. Audit: your past picks, not proven built (Should) (22)

Recommendation: Move to rc.98 as one "check, then tick or build" pass; most are marked partial or disputed, so some may already be done.

| Item | Level | What | Recommendation |
|---|---|---|---|
| BL-AUD-014 | Should | More protected branches than develop and master | move to rc.98, check against the app first |
| BL-AUD-022 | Should | fixes-batch-2 prototype approved | move to rc.98, check against the app first |
| BL-AUD-023 | Should | Blackbox whole-stack prototype approved | move to rc.98, check against the app first |
| BL-AUD-024 | Should | Lane picker approved | move to rc.98, check against the app first |
| BL-AUD-037 | Should | DEV-1 | move to rc.98, check against the app first |
| BL-AUD-046 | Should | BL1004-F02-QHASH A | move to rc.98, check against the app first |
| BL-AUD-047 | Should | BL1006-D1-REQ6 CUSTOM | move to rc.98, check against the app first |
| BL-AUD-049 | Should | BL1010-D8-LOWPRIO A | move to rc.98, check against the app first |
| BL-AUD-050 | Should | BL1007-D1-SWITCH B | move to rc.98, check against the app first |
| BL-AUD-051 | Should | BL1008-D1-SERVICES A | move to rc.98, check against the app first |
| BL-AUD-052 | Should | RC agent flow via Salt server and minion | move to rc.98, check against the app first |
| BL-AUD-053 | Should | BL1006-USE C | move to rc.98, check against the app first |
| BL-AUD-054 | Should | BL1006-PLACE CUSTOM | move to rc.98, check against the app first |
| BL-AUD-055 | Should | BL1005-USE B | move to rc.98, check against the app first |
| BL-AUD-056 | Should | BL1005-WINDOW B | move to rc.98, check against the app first |
| BL-AUD-057 | Should | BL1005-REFWIN A | move to rc.98, check against the app first |
| BL-AUD-058 | Should | BL1005-PROTO2 A | move to rc.98, check against the app first |
| BL-AUD-061 | Should | RC87-MONGO-DRIVER CUSTOM | move to rc.98, check against the app first |
| BL-AUD-062 | Should | RC87-SWITCH-WORDS WORDS-A | move to rc.98, check against the app first |
| BL-AUD-068 | Should | RC2 | move to rc.98, check against the app first |
| BL-AUD-069 | Should | RST: A update design, hide Start Blackbox service steps | move to rc.98, check against the app first |
| BL-AUD-010 | Should | Replace GitHub CI pipeline with local PC only | move to rc.99; needs the required-check switch, which stays yours |

## D. Audit: approved prototypes only partly present (Should) (11)

Recommendation: Move to rc.99 as one fidelity batch with a gate per screen.

| Item | Level | What | Recommendation |
|---|---|---|---|
| BL-AUD-076 | Should | Approved prototype web/prototype/blackbox-charts-iislog-PROTOTYPE.html is only 44%... | move to rc.99, fidelity batch |
| BL-AUD-077 | Should | Approved prototype web/prototype/blackbox-charts-iisqueue-PROTOTYPE.html is only 43%... | move to rc.99, fidelity batch |
| BL-AUD-078 | Should | Approved prototype web/prototype/blackbox-check.html is only 82% present in rc.90... | move to rc.99, fidelity batch |
| BL-AUD-079 | Should | Approved prototype web/prototype/blackbox-coverage-PROTOTYPE.html is only 61% present... | move to rc.99, fidelity batch |
| BL-AUD-080 | Should | Approved prototype web/prototype/recorder-connect.html is only 84% present in rc.90... | move to rc.99, fidelity batch |
| BL-AUD-081 | Should | Approved prototype web/prototype/scheduled-cadence.html is only 81% present in rc.90... | move to rc.99, fidelity batch |
| BL-AUD-082 | Should | Approved prototype web/prototype/servers-PROTOTYPE.html is only 63% present in rc.90... | move to rc.99, fidelity batch |
| BL-AUD-083 | Should | Approved prototype web/prototype/servers-copy-progress-PROTOTYPE.html is only 74%... | move to rc.99, fidelity batch |
| BL-AUD-084 | Should | Approved prototype web/prototype/servers-wizard-copy-progress-PROTOTYPE.html is only... | move to rc.99, fidelity batch |
| BL-AUD-085 | Should | Approved prototype web/prototype/whatsnew-window-PROTOTYPE.html is only 90% present in... | move to rc.99, fidelity batch |
| BL-AUD-086 | Should | Approved prototype docs/prototypes/blackbox-doctor-journey/index.html is only 86%... | move to rc.99, fidelity batch |

## E. Owner asks with no rc tag (Must unless shown) (21)

Recommendation: Tag each as listed. Nothing is removed.

| Item | Level | What | Recommendation |
|---|---|---|---|
| BL-1001 | Must | Finish every RC Agent requirement end to end | tag rc.99 (umbrella; closes when BL-1002 to 1010 do) |
| BL-1011 | Must | One decision round for all the prototypes of BL-1002 to BL-1007, BL-1008 and BL-1009... | tag rc.98 (one decision round unblocks the RC Agent items) |
| BL-1014 | Must | The RC Agent completion grooming package is `docs/research/rc-agent-grooming/`... | tag rc.98; grooming package exists, check and tick |
| BL-1025 | Must | rc.87 plan | tag rc.98; plan files exist, check and tick |
| BL-1016 | Must | IIS site names beside the site id wherever an IIS log is listed, so nobody has to open... | tag rc.98; built in part, finish with BL-1045 |
| BL-1045 | Must | Every place that shows an IIS site shows its name beside the id, and no place shows... | tag rc.98 with BL-1016 |
| BL-1017 | Must | The Blackbox records `\Processor Information(_Total)\% Processor Performance` (the... | tag rc.98 |
| BL-1018 | Must | Record every process | tag rc.99 |
| BL-1019 | Must | The Blackbox records the machine-wide total disk latency \PhysicalDisk(_Total)\Avg | tag rc.98 |
| BL-1040 | Must | The Blackbox on a SERVER accepts that server's own host name, full name and IP... | tag rc.98 (security, server access) |
| BL-1022 | Must | Read-only logs and diagnostics through the three doors, with the help of all three... | tag rc.99 |
| BL-1077 | Must | `unravis ops` says why the audit log could not be opened | tag rc.98, small and found live |
| BL-1031 | Must | Quality gates for UI, UX and performance, throttled | tag rc.99 |
| BL-1080 | Must | The factory control centre (board) runs on real data with its buttons wired to the factory | tag rc.98; the dashboard work covers part, check first |
| BL-765 | High | Homestretch streak stuck at 2 of 20 | tag rc.98 (CI trust, blocks the Home Stretch streak) |
| BL-766 | Medium | Environment differences on the agent PC: the Windows tests that write admin-only files... | tag rc.98 |
| BL-840 | High | What's new notes were missing for rc.70 to rc.74 (promoted and released with... | tag rc.98; says done on a branch, check merged and tick |
| BL-850 | Must | Servers copy | tag rc.99 |
| BL-851 | Must | "Get again" on the Servers copy step | tag rc.99; prototype first |
| BL-995 | Must | Open charts from the new Blackbox status pop-up | tag rc.99; prototype first |
| BL-998 | Must | A person on a "Just me" install who types a Mongo, Redis or SQL login for a Blackbox... | tag rc.99; your design decision is open |

BL-1114 and BL-AUD-074 are also untagged; the preflight lists them as commitments but asks no approval for them.
