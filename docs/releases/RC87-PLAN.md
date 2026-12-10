# Release plan in phases, rc.87 first (generated; edit build-rc87-plan.mjs, not this file)

Asked by nachi on 9 Dec 2026 16:16 UTC: plan IIS site names and the Blackbox gaps (CPU throttling, record-every-process, machine-wide disk latency) plus anything from the backlog after triage, grooming and MoSCoW, and pick the must-haves.

**Method.** 810 open backlog items (38 marked deferred) were groomed by a hub model (value, effort S/M/L = 1/3/6 builder-hours, risk, depends, UI, parity, MoSCoW) from each item's first 330 characters: `rc87-groomed.json`. That is a first pass. The lanes below are Claude's curation after reading the full text of every pick. I read all of the model's Must picks and the full text of every item in the lanes below; many "Must" items are already built and only wait for a live check on a real server, so they are not build work (lane 6).

**Budget.** One rc is one shift: about 22 builder-hours of new work (Must 10 h, the half-built and built packets about 12 h), three builders at a time, each change through hub-delegate or delegate and the factory gates, ledger and independent hub review.

## Phases (your answer, 9 Dec 17:09 UTC: phases, the Must list first, no single giant release)
### Phase 1: rc.87, The recording stops missing what an investigator needs
Picked by value for a real investigation (what would they miss without it), not by list order. Five items built in parallel; two small riders. Cut when all are merged.

| Item | What | Why it matters to an investigation | State |
|---|---|---|---|
| BL-1016 | IIS site names beside the site id | Without it a slow site is "W3SVC12" and the investigator guesses which site that is. | merged |
| BL-1017 | CPU speed (% Processor Performance) | Shows CPU throttling: a server can look "40% busy" while running at half speed, so slowness has no visible cause. | in the gate |
| BL-1019 | All disks together: read and write time | One number for "was the disk slow", without hunting across drives. | in the gate |
| BL-1018 | Record every process: a switch, OFF by default, easy to find, plainly labelled with its measured cost and a confirmation | Shows which process, not only the top few, was eating CPU or memory at the time. Costs about 550 MB a day, so it stays a choice. | half built; toggle prototype first |
| BL-827 | Self-update survives a refused rename and says why | A recorder left stopped after an update is a hole in the evidence (live incident on UK-01: 1 min 44 s). | Must, 3 h |
| BL-812 | Rider: SQL sampler measures load, never answer time | Otherwise a slow SQL Server shows as "failed" exactly when it is stressed: false evidence. | Must, 3 h |
| BL-1031 | Quality gates: UI, UX and performance as factory gates, throttled so your PC stays responsive (see the packet below) | Every later item is checked for layout, flows and speed by the same deterministic gates, with a CPU and memory ceiling each; without it a slow or broken screen is found by you, not by a gate. | planned; factory thread coordinates |
| BL-996 | Rider: factory routing check cannot fail a cloud-pushed PR | Not an investigation feature; it has a deadline (13 Dec) and takes 1 h. | Must, 1 h |

### Phase 2: rc.88, Evidence you can read at a glance
The chart set and the screens that tell an investigator what was recorded. Four to five in parallel; the long fidelity gates run once for all of them.

| Item | What | Why it matters to an investigation | State |
|---|---|---|---|
| BL-1002 | IIS request log chart screen | Which URLs and status codes spiked: the direct evidence for a web slowdown. | built; full gates owed |
| BL-1003 | Waiting requests (HTTP queue) screen | Queued requests are proof of overload that CPU charts do not show. | built; full gates owed |
| BL-1005 | Coverage window screen | Tells "nothing happened" from "nothing was recorded", so a gap is not mistaken for calm. | plan built |
| BL-1012 | Ranked answers | Answers "what was slowest" first instead of leaving the investigator to scan charts. | built |
| BL-1017/1019 | Chart-picker names for CPU speed and all-disks time | Makes the rc.87 counters findable in the chart picker. | rides with the chart set |
| RV-SEC-1, BL-873 | Riders: Keeper sql.import check (Opus security review), pipe listener hang | Security and reliability of the key keeper. | 1 to 2 h each |

### Phase 3: rc.89, SQL depth and old Mongo servers
The depth an investigator needs when the database is the cause, and Mongo that works on old and new servers.

| Item | What | Why it matters to an investigation | State |
|---|---|---|---|
| BL-1004 | SQL deadlocks and plan changes (P-01 built, P-02 next) | Deadlocks and a changed query plan are the commonest hidden causes of a SQL stall. | P-01 built |
| BL-816 | Newly hot SQL queries are not missed behind old ones | The query that started the incident is exactly the one a ranking of old queries hides. | L |
| BL-460 and BL-1027 | Go point release; Mongo driver chosen by the server version (3.4 and 4.4 kept); version checked at install, update and connect | Old Mongo servers stay investigable; the supply-chain scan goes blocking again. | M + S |
| BL-1028 | New: notice when a server's Mongo is updated and offer to update the driver choice (wizard if it needs UI) | Your answer on the Mongo call: Unravis detects the change itself instead of failing silently. | M |
| BL-1008 | Service state recorder | was it running: tells a stopped service from a missed sample (see below). | prototype first, then build |
| BL-813 | Recorder backs off from its own overspend only | Pairs with BL-812: our own load, never the server's latency. | M |

### Phase 4: rc.90, Reach and convenience
Faster paths and screens that save steps; each with its prototype and your approval first.

| Item | What | Why it matters to an investigation | State |
|---|---|---|---|
| BL-1009 | Fast paths: per-minute roll-ups | Long ranges open in seconds instead of minutes. | backend plus UI |
| BL-1010 | Central pull finished | Logs from many hosts in one place. | backend plus UI |
| BL-1007 | AI-readable mark screen | Hands a marked moment to an AI helper cleanly. | UI |
| BL-995 | Open charts from the status pop-up | One click from the problem to its chart. | UI |
| BBCHK-3, BL-1020 | Check-connection UI; shorter recorder fold | Fewer first-run stumbles. | UI |
| BL-828 | Self-update also restarts the SQL service | Same incident family as BL-827. | M |

### Phase 5: when ready, Not scheduled
Waits for you.

| Item | What | Why it matters to an investigation | State |
|---|---|---|---|
| Desktop app program | 152 items | Comes when the app is stable and its functions complete (your words). | not scheduled |
| Auto-updater spec | 23 items | Waits for your go. | not scheduled |
| Deferred or new collector or agent | 86 items | Never built without your go. | not scheduled |

BL-1008 goes to rc.89, decided on its value. Value: it tells an investigator whether a service (IIS, SQL Server, Redis, Mongo, the recorder) was running or stopped, which separates "the service was down" from "the recorder missed samples"; today only a gap in the charts hints at it, and Coverage (rc.88) and the BL-827 fix already cover part of that doubt, so its value is real but not first. Cost: large (about 6 h or more), a new screen with its prototype and your approval first. Its prototype is made while rc.87 and rc.88 build, so rc.89 can start on it at once.

## Your answers to the five calls
| Call | Answer | What it does to the plan |
|---|---|---|
| RC87-RECORD-ALL | OFF by default | Whatever is shown must be very clearly labelled and easy to understand, without a wall of text: shown gradually (the rest is one click away). Applied to BL-1018: off by default, easy to find (on the first screen of "What to record", not hidden), a short plain label aimed at first-time and ADHD readers, the cost on the second line, details behind "more", and a confirmation message when switched on or off (these are pass criteria of its prototype). |
| RC87-CUT-TIME | Custom: phases | Define phases for everything; the Must list first, the rest later; no single giant version. Applied: five phases above, each its own rc; each phase picks its 4 to 5 items by what an investigator would miss without them, built in parallel and merged before the rc is cut. |
| RC87-MONGO-DRIVER | Custom: keep old Mongo servers | Old Mongo servers must stay supported; if possible check or ask during installation. Applied: the driver is chosen by server version (3.4 and 4.4 kept); BL-1027 checks the version at install, update and connect; new BL-1028 notices a later Mongo update and offers to update the driver choice. |
| RC87-DESKTOP-OUT | Custom: not now | The Desktop app comes when it is stable and has its functions completed. Applied: Phase 5, not scheduled. |
| RC87-SERVICE-RECORDER | Custom: Claude decides on value | You asked me to place BL-1008 by its value. Applied: rc.89 (reasoning above). |

Your first copy was cut at about 200 characters by the wizard; your full text (9 Dec 17:30 UTC) is what these rows follow.

## Packet: quality gates, UI, UX and performance, throttled (BL-1031, your words, 9 Dec 17:49 UTC)
Goal: every item is checked for UI, UX and performance by gates that the factory runs by itself with deterministic pass or fail, without slowing your PC, and written so any product can reuse them (the engine knows no Unravis names; the product's commands live in a profile).
- **Use what exists first:** tools/uiaudit (every screen, four looks, verdict), the Playwright flow specs (UIT-, keyboard, empty and long states), the fidelity gate against the approved prototype, the footprint tests (bytes, allocations, heap) for the recorder.
- **Add only what is missing (research first):** a web performance gate with fixed budgets (bundle size, first render, layout shift, long tasks on three named screens, measured by Playwright, no network); a UX gate for first-time readers (copy reading-level lint, target size, focus order, confirmation on every switch).
- **Gate definition (one file per gate, same shape for every product):** id, command, what is measured, pass or fail rule with numbers, **CPU and memory ceiling**, evidence file. Registered in the factory gate list (tools/factory/stages.json) and shown in the evidence report.
- **Throttled by design:** the runner starts each gate at low process priority, one gate at a time through the machine-wide lock, with one browser worker, a watchdog that samples CPU and memory every 2 s and stops the gate if it passes its ceiling, and an optional "run when the PC is idle" switch. Never a parallel storm.
- **Doors and words:** CLI unravis factory gates and the MCP and Code mode equivalents list the gates and their last result; help text, guide page and a What's new note are part of the packet.
- **Owner of the files:** the factory thread owns tools/factory; this packet is coordinated with it, not built over it. Built through the hub, reviewed by a different lane, gate evidence in the pull request.

## Rules that apply to every item in every phase (your words, 9 Dec 17:32 UTC)
- **Doors and words are inside the item.** Each item and its pull request carries its CLI, MCP, Code mode, user guide, tooltips and help updates; there is no separate backlog item for them, and an item is not done until each is in or has a written reason (BL-1030).
- **What's new, visual where it helps.** Each item's note is a real screenshot, a silhouette or skeleton picture, or plain text, whichever explains it best; the rc is never held for pictures (BL-1029).
- **Record every process (BL-1018)** is part of the prototype's pass list: easy to find (not hidden), a short gradual text for first-time and ADHD readers, the cost line, and a confirmation message on switching on or off.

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
