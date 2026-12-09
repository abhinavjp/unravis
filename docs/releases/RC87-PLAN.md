# Release plan in phases, rc.87 first (generated; edit build-rc87-plan.mjs, not this file)

Asked by nachi on 9 Dec 2026 16:16 UTC: plan IIS site names and the Blackbox gaps (CPU throttling, record-every-process, machine-wide disk latency) plus anything from the backlog after triage, grooming and MoSCoW, and pick the must-haves.

**Method.** 810 open backlog items (38 marked deferred) were groomed by a hub model (value, effort S/M/L = 1/3/6 builder-hours, risk, depends, UI, parity, MoSCoW) from each item's first 330 characters: `rc87-groomed.json`. That is a first pass. The lanes below are Claude's curation after reading the full text of every pick. I read all of the model's Must picks and the full text of every item in the lanes below; many "Must" items are already built and only wait for a live check on a real server, so they are not build work (lane 6).

**Budget.** One rc is one shift: about 22 builder-hours of new work (Must 10 h, the half-built and built packets about 12 h), three builders at a time, each change through hub-delegate or delegate and the factory gates, ledger and independent hub review.

## Phases (your answer, 9 Dec 17:09 UTC: phases, the Must list first, no single giant release)
### Phase 1: rc.87, Must list first
What you asked for that is ready, plus the four Must fixes. Cut as soon as these are merged.

| Item | What | State |
|---|---|---|
| BL-1016 | IIS site names beside the site id | merged |
| BL-1017 | CPU speed (backend, series answers, export) | in the gate |
| BL-1019 | All-disks read and write time (backend) | in the gate |
| BL-1018 | Record every process: a switch, OFF by default, plainly labelled with its measured cost | half built; toggle needs a prototype |
| BL-996 | Factory routing check cannot fail a cloud-pushed PR | Must, 1 h |
| BL-827 | Self-update survives a refused rename and says why | Must, 3 h |
| BL-812 | SQL sampler: load, never duration | Must, 3 h |
| BL-460 | Go point release; the Mongo driver only if old servers keep working | Must, 3 h |

### Phase 2: rc.88, Chart set and Coverage
The screens that need the long fidelity gates, and the Should fixes.

| Item | What | State |
|---|---|---|
| BL-1002 | IIS request log chart screen | built; full gates owed |
| BL-1003 | Waiting requests screen | built; full gates owed |
| BL-1017/1019 | Chart-picker names for CPU speed and all-disks time | web change, rides with the chart set |
| BL-1005 | Coverage window plan and screen (P-01b, P-12 to P-16) | plan built |
| BL-1004 | SQL deadlocks and plan changes (P-01, then P-02) | P-01 built |
| BL-1012 | Ranked answers (P-01) | built |
| Should | BL-813, BL-828, BL-873, RV-SEC-1 (Opus security review), BL-816 | 1 to 6 h each |

### Phase 3: rc.89, New screens and recorders, prototype first
Bigger features; each gets its prototype and your approval before it is built.

| Item | What | State |
|---|---|---|
| BL-1008 | Service state recorder | placed here on its value (see below) |
| BL-1009 | Fast paths: per-minute roll-ups | backend plus UI |
| BL-1010 | Central pull finished | backend plus UI |
| BL-1007 | AI-readable mark screen | UI |
| BL-995 | Open charts from the status pop-up | UI |
| BBCHK-3, BL-1020 | Check-connection UI; shorter recorder fold | UI |
| BL-1027 | Old-Mongo-server check at connect (new, from your answer D3) | S |

### Phase 4: when ready, Not scheduled
Waits for you.

| Item | What | State |
|---|---|---|
| Desktop app program | 152 items | waits until the app is stable and feature-complete (your words) |
| Auto-updater spec | 23 items | waits for your go |
| Deferred or new collector or agent | 86 items | never built without your go |

Placed in Phase 3 on its value. Value: it tells an investigator whether a service (IIS, SQL Server, Redis, Mongo, the recorder) was up or down when things went wrong, which no chart answers today. Cost: large (about 6 h or more), a new screen, and it needs a prototype and your approval first, so it cannot sit in a Must-first release. Its prototype can be made while Phase 2 builds.

## Your answers to the five calls
| Call | Answer | What it does to the plan |
|---|---|---|
| RC87-RECORD-ALL | OFF by default | Whatever is shown must be very clearly labelled and easy to understand, without a wall of text: shown gradually (the rest is one click away). Applied to BL-1018: off by default, a short plain label, the cost on the second line, details behind "more". |
| RC87-CUT-TIME | Custom: phases | Define phases for everything; the Must list first, the rest later; no single giant version. Applied: the four phases above, each its own rc. |
| RC87-MONGO-DRIVER | Custom: keep old Mongo servers | Old Mongo servers must stay supported; if possible check or ask during installation. Applied: BL-460 takes the Go point release first and the driver bump only after an old-server check passes; new item BL-1027 detects the server version at connect and warns. |
| RC87-DESKTOP-OUT | Custom: not now | The Desktop app comes when it is stable and has its functions completed. Applied: Phase 4, not scheduled. |
| RC87-SERVICE-RECORDER | Custom: Claude decides on value | You asked me to place BL-1008 by its value. Applied: Phase 3 (reasoning above). |

The wizard cut your notes at about 200 characters when copying (a bug in the answer block, fixed in a follow-up PR). The sentences above follow the cut text, so tell me if a note meant more.

## Lane detail (the grooming view behind the phases)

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

## Rules this plan keeps
Deferred items are never built without your go. Every UI change gets a prototype first. Every new feature gets its CLI, MCP and Code Mode twin or a reason. Nothing is ticked until it works on real data. Implementation goes through delegate or hub-delegate; a hub review from a different lane comes before a merge.
