# rc.87 plan (generated; edit build-rc87-plan.mjs, not this file)

Asked by nachi on 9 Dec 2026 16:16 UTC: plan IIS site names and the Blackbox gaps (CPU throttling, record-every-process, machine-wide disk latency) plus anything from the backlog after triage, grooming and MoSCoW, and pick the must-haves.

**Method.** 810 open backlog items (38 marked deferred) were groomed by a hub model (value, effort S/M/L = 1/3/6 builder-hours, risk, depends, UI, parity, MoSCoW) from each item's first 330 characters: `rc87-groomed.json`. That is a first pass. The lanes below are Claude's curation after reading the full text of every pick. I read all of the model's Must picks and the full text of every item in the lanes below; many "Must" items are already built and only wait for a live check on a real server, so they are not build work (lane 6).

**Budget.** One rc is one shift: about 22 builder-hours of new work (Must 10 h, the half-built and built packets about 12 h), three builders at a time, each change through hub-delegate or delegate and the factory gates, ledger and independent hub review.

## 1. Fixed scope (your asks)
| Item | What | State | Size | Still owed |
|---|---|---|---|---|
| BL-1016 | IIS site names beside the site id | Merged (PR 861) | S | Read on a real IIS host is owed. |
| BL-1017 | CPU speed: % Processor Performance | Backend PR in the gate; chart-picker names ride with the chart set | S | Read on a real server recording is owed. |
| BL-1019 | All disks together: read and write time | Backend PR in the gate (same PR); picker names with the chart set | S | Needs a multi-disk server to read. |
| BL-1018 | Record every process (opt-in setting) with a measured cost | Measurement and setting half built; the "What to record" toggle needs a prototype | M | Needs the cost numbers from this PC, then your call D1. |
| BL-1002 | IIS request log chart screen | Built to the approved prototype; full fidelity gates owed | M | Gate run, contact-sheet review, attestation, then one PR. |
| BL-1003 | Waiting requests (HTTP queue) screen | Built to the approved prototype; full fidelity gates owed | M | Same PR as BL-1002; site names per pool is your earlier open call. |

Already in develop, so rc.87 carries them with no more work:
- BL-1022: Logs and diagnostics through CLI, MCP and Code Mode (PR 860)
- BL-797: Scheduled tasks run hidden, output to log files (PR 797)
- PR 858: Releases "What's new" guideline: pictures where they explain better than text

## 2. Built, shipping through the gate now
| Item | What | State |
|---|---|---|
| BL-1005 | Coverage window plan and packet P-01b | Built in worktrees; ship one at a time through the gate |
| BL-1004 | SQL deadlocks and plan changes packet P-01 | Built; P-02 waits for P-01 to merge |
| BL-1012 | Ranked answers packet P-01 | Built; ships after the plan PR |

## 3. Must (new work, 10 builder-hours)
| Item | What | Size | Why Must |
|---|---|---|---|
| BL-996 | Factory routing check can no longer fail a cloud-pushed PR | S | Without it any PR pushed without local prepush fails the fast gate on 13 Dec (stop-gap date). |
| BL-827 | Blackbox self-update survives a refused rename and says why | M | Live incident: UK-01 recorder stayed stopped 1 min 44 s after an update. Not built yet. |
| BL-812 | SQL sampler must not treat a slow answer as failure | M | Your rule "server latency is not ours": limit our own load, never enforce server latency. Not built yet. |
| BL-460 | Clear the govulncheck findings, make the scan blocking again | M | Supply-chain gate is off until this lands. Mongo driver bump risks MongoDB 3.4 (call D3). |

## 4. Should (take in order if the Must set finishes early: first four 8 h)
| Item | What | Size | Why |
|---|---|---|---|
| BL-813 | Recorder backs off from its own overspend only | M | Pairs with BL-812 (same rule). |
| BL-828 | Self-update also stops and restarts the SQL service | M | Same live-incident family as BL-827. |
| BL-873 | Key Keeper pipe listener hang (same bug as BL-745) | S | Small, same bug class as one already fixed. |
| RV-SEC-1 | Keeper sql.import accepts records Save would refuse | S | Security (medium); needs the Opus security review before merge. |
| BL-1005 | Coverage screen packets P-12 to P-16 | L | Prototype approved; builds after the plan PR merges. |
| BL-816 | Newly hot SQL queries are not missed behind old ones | L | Root-cause gap G2 from the 29 Nov analysis. |

## 5. Could (rc.88, prototype first where marked)
| Item | What | Note |
|---|---|---|
| BL-1007 | AI-readable mark screen | UI, prototype first |
| BL-1008 | Service state recorder (narrow go given 8 Dec) | Backend plus UI, prototype first (call D5) |
| BL-1009 | Fast paths: per-minute roll-ups | Backend plus UI |
| BL-1010 | Central pull finished (logs filed under the minion id) | Backend plus UI |
| BL-995 | Open charts from the Blackbox status pop-up | UI, prototype first |
| BBCHK-3 | Check connection UI on the first Blackbox screen | UI |
| BL-1020 | Shorter "More about this recorder" fold | UI |

## 6. Built, waiting for a live check (not build work)
50 open items say "built, awaiting live check" or "not verified on a real server" (the umbrella is BL-992). They ride rc.87 as they are; the read-only live checks tick them. Ids: BL-001, BL-002, BL-003, BL-004, BL-007, BL-008, BL-009, BL-010, BL-011, BL-012, BL-014, BL-015, BL-016, BL-017, BL-041, BL-807, BL-810, BL-171, BL-100, BL-102, BL-103, BL-104, BL-106, BL-107, BL-108, BL-109, BL-111, BL-112, BL-114, BL-115, BL-116, BL-118, BL-119, BL-120, BL-121, BL-495a, BL-495b, BL-495c, BL-495f, BL-495g, BL-495h, BL-495j, BL-495n, BL-537, BL-671, BL-725, BL-728, BL-992, OPS-R4B-I1, BL-1001.

## 7. Won't in rc.87
| What | Items | Why |
|---|---|---|
| Desktop app (Tauri) program | 152 | A separate program of its own (docs/desktop); not an rc.87 item (call D4). |
| Auto-updater spec | 23 | Build waits for your go (docs/auto-updater/SPEC.md). |
| Marked deferred or needing a new collector or agent | 86 | Never built without your go, by your standing rule. |
| Unravis Lite (BL-616) | 1 | Own program, conditions set 26 Nov. |

## 8. Everything else
The model's first-pass split of all 810 items: Must 61, Should 431, Could 196, Won't 119. Largest sections: Desktop app (155); Planned now (90); Whole-project review 2026-11-26 (77); Blackbox coverage gaps (42); Blackbox expansion (34); Remote operations and full UI/CLI parity (31); UI audit (27); Build-fidelity gate and drift log (24); Auto-updater (23); Homestretch overview and queue UX review (22); RC Agent completion: no UI gap, no backend gap, all of it vi (22); Blackbox flow audit (21). The explorer page lists every item with its grooming row.

## Calls for you (decision wizard)
- **D1 BL-1018 record every process: default off or on?** Recommended: A. Off for everyone, a switch on "What to record" with its measured cost beside it (recommended).
- **D2 When is rc.87 cut?** Recommended: A. As soon as the Must set and the counter PR are merged; the chart set follows in rc.88 (recommended).
- **D3 BL-460 Mongo driver: bump it?** Recommended: A. Take the fixed driver v1.17.7 only if a MongoDB 3.4 check passes; else take the Go point release alone (recommended).
- **D4 Confirm the Desktop app program is out of rc.87?** Recommended: A. Yes, 152 items stay out; plan it as its own release train (recommended).
- **D5 BL-1008 service state recorder: when?** Recommended: A. rc.88, backend and prototype together (recommended).

## Rules this plan keeps
Deferred items are never built without your go. Every UI change gets a prototype first. Every new feature gets its CLI, MCP and Code Mode twin or a reason. Nothing is ticked until it works on real data. Implementation goes through delegate or hub-delegate; a hub review from a different lane comes before a merge.
