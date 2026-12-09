# Factory cutover plan (9 Dec 2026)

Purpose: get real work flowing through the factory as early as possible. This file defines the minimum viable factory (MVF), the build order for it, which work moves first, how the backlog hands items over, and what stays manual.

## 1. Minimum viable factory (17 packets still to build)

A backlog item can go through intake, plan, implement by a hub job, gate and PR with these packets. The merge itself stays a person's or Claude's click until the merge guard (13.x) is built; that is deliberate and needs no packet.

| Level | Packets | What it gives |
| --- | --- | --- |
| 1 (in review fixes now) | 03.1 gate derivation, 03.2 closed-by-merge | every item's gates, derived from facts, never from claims |
| 2 | 03.3 planner | the typed action list (auto, claude, you, wait) |
| 3 | 03.4 executor, 03.8 desk actions for escalations | runs only allow-listed auto actions, logs each |
| 4 | 03.5 conductor, 08.2 autonomy level file and guard | one entry point (`factory conduct`), ladder and PAUSE enforced |
| 5 | 09.1 attest | a judged result is bound to artifact and revision |
| 6 | 09.2 trust rules for judging jobs, 09.3 hand records labelled | injection defence and honest labels |
| 7 | 10.2 prompt templates, 18.1 conductor wiring | what a job is told, and the conductor calling the pieces |
| 8 | 10.4 dispatcher loop with hub transport | signed requests become hub jobs within caps and the usage reserve |
| 9 | 10.5 recovery and resume, 12.1 spec and plan judge, 12.2 review and diagnosis judge | restart-safe, and Claude-free plan and review |
| 10 | 11.1 implement actor | a hub job implements a plan in a worktree and opens the PR |

Ten sequential levels. Packets inside a level run in parallel. Each level costs about 45 to 60 minutes (build, independent review, fix pass); merging is batched in the background.

Already built and merged: gate result and prepush writer, statuses, observer (git, GitHub, hubs, usage, sessions), sync from gate evidence, hub job and trailer, request store and signing, usage guard, ledger, rounds reader, learn reports.

## 2. Reordered remaining build (everything else after the MVF)

Not needed to start: control centre screens (07.x), shadow week and report (08.1, 08.3), chaos suite (03.6), real-state rehearsal (03.7), off-PC liveness (06.1 to 06.7), merge guard and executor (13.x), verifier (11.2), live check runner (11.3), transport B (10.6), scheduled invocation (18.3), the integration wiring that needs those (18.2, 18.4, 18.5), the proof phase (16.x), resource measurement (14.5) and the remaining small learners (14.3, 14.6, 04.4, 12.3). They follow the MVF in the existing wave order.

Until the screens exist, the factory reports through `factory conduct` output, the daily summary file and the project chat; no UI change is needed to switch on.

## 3. Cutover: which work moves first

Stage A (supervised, as soon as level 10 is merged and one rehearsal passes): tooling, tests and documentation items from `docs/BACKLOG.md` with a clear write scope. The factory plans, a hub job implements, the gate runs, the PR opens; Claude or nachi merges. Every run is logged with who touched what.

Stage B (after ten clean Stage A runs and the shadow comparison): the same item kinds merge on green through the merge guard (13.x) at autonomy level L2.

Stays manual until stated otherwise: product code that changes UI (prototype pipeline applies), security and crypto code, releases and promotions, anything that deletes user data, changes to the autonomy ladder, PAUSE and merge exclusions themselves, secrets and the server password.

## 4. Backlog and releases thread handoff

The backlog thread stops starting builder sessions for items that fit Stage A. It adds the item with `factory queue` (id, title, write scope, definition of done from BACKLOG.md) and reads the item's state with `factory status`. The factory answers in the item's state file and in the daily summary. Release work stays with the release thread.

## 5. What is needed from nachi

Nothing to start building. To switch Stage A on: nothing beyond the standing approvals (hub credentials already present on this PC). Two later items are his by design: setting the autonomy level above L1, and re-entering secrets such as the server password.

## 6. Timing

Started 9 Dec about 11:30 UTC. The MVF engine (level 10 built, reviewed, merged) is expected tonight, about 8 to 10 hours of work, if reviews do not force redesigns. The first real backlog item through the factory (rehearsal, then supervised) is expected the morning of 10 Dec.
