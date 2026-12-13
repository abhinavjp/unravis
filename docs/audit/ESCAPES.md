## 4. How it escaped: structural causes, each with its fix

| # | Weakness (evidence) | Fix in this change |
|---|---|---|
| E1 | The fidelity registry (`docs/prototypes/registry.json`) gates 2 of the 12 approved prototypes with a contract. The other 10 (recorder-connect, scheduled-cadence, servers wizard, record-processes, status-charts, and so on) have no gate at all. | `docs/requirements/screens.json` lists all 12 with a ratchet; check S5. |
| E2 | The gate compares built screens with prototype states. Nothing enumerates what should exist, so a screen that was never built has nothing to fail. Prototype text present in rc.90: charts-iislog 44%, charts-iisqueue 43%, coverage 61%, servers 63%, servers-copy-progress 74%, wizard 75% (status 95%, the two gated ones). | S5 starts from the prototype's own text and looks in the binary; no code or test needed to fail. |
| E3 | rc scope was a free-text tag in the backlog. Six items tagged rc.90 (BL-1055, 1056, 1088, 1089, 1090 partial, 1103) were not in rc.90 and nothing compared tag to release. Replaying the new check against `v0.1.0-rc.90` refuses it with 6 problems. | `rc-scope.json` + check S1 (no silent omission) and S4 (deferral cites the owner's message id). |
| E4 | "In rc.90" came from commits that mention an id. BL-1089 is named by 3 rc.90 commits; none changes code for it (a backlog edit, a drift entry, and the BL-1040 screen that only mentions it). | Implementation evidence = id in the commit subject AND a non-doc, non-test file changed (S2). |
| E5 | On 13 Dec the status contract was edited to say SQL Server Authentication is the default "(amended 13 Dec 2026)", inside the rc.90 screen PR, after the owner had asked for the Windows account default on 11 Dec 09:25 UTC. The contract was bent to match the build. Reverted here. | S6: an approved contract or prototype changes only with the owner's message id. |
| E6 | 140 of 271 owner requirements have no backlog item at all (no id to trace). 57 more are built but no commit names the backlog id, so the chain cannot be followed. | The ledger carries the owner message id, exact words and the covering item; new asks need a backlog id and a scope entry (README). |
| E7 | An "immediate" ask (owner, 11 Dec 12:15 UTC, "We need to fix this as early as possible") became "after rc.90". Scope had no field for the owner's urgency. | `owner_scope` is in the ledger; an immediate ask not in the next scope or not deferred with the owner's id shows in the trace and fails S1/S4 once it has a backlog tag. |
| E8 | 37 backlog items are ticked with no commit that changes code for them; tick = "closed" was accepted without proof. | Listed in the trace (closed-without-code); S2 applies to anything put in a scope. |
| E9 | Approved prototypes missing from the repo: keeper-handover (git-ignored), homestretch-branch-runs (in D:/Scratch), homestretch-machines-v11 (no file). They cannot be checked by anyone. | Listed in `screens.json` note; the owning thread must commit them (backlog item). |
| E10 | Owner approvals lived only in chat. The repo had no copy with message ids. | `docs/audit/owner-statements.jsonl` (513 owner messages reduced to 634 asks/approvals/decisions with exact quotes and ids). |

What is not yet automated: a click-through of the packaged app per approved screen state (Playwright against the installed exe) and a per-state selector inventory from the contracts. S5 text coverage is the cheap first net; the factory thread owns the packaged-app journeys.

## 5. Decisions the owner has not made yet (the only list)

1. BL-1089 prototype approval: the SQL, Redis and Mongo connection prototype (PR 925) is an unapproved draft. The owner already decided: Windows account default with the grant script shown (11 Dec 09:25 UTC), "own login" opt-in, and a Save-connection offer for SQL, Redis and Mongo (09:32 UTC). Still open and parked on defaults: the restart-strip rule and the long list (questions 3 and 4 of the unanswered 11 Dec wizard). One wizard, after the fresh-eyes review.

Everything else in the wizard history is answered: BL1005-PROTO and BL1006-PROTO ("NOT SURE", 8 Dec 17:50 UTC) were resolved by BL1005-PROTO2 (A, 19:18 UTC) and BL1006-USE (C, 18:23 UTC). Decisions that said "NOT SURE ... go with the recommendation" were built on the recommendation as the owner's rule says.
