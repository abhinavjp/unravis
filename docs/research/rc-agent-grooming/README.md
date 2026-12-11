# RC Agent completion: the grooming package (BL-1002 to BL-1010, BL-1012)

> **Updated 8 Dec 2026 after your answers: read `REPLAN-2026-12-08.md` first.** It lists what changed (no common Unravis for now, the source manager, the real AI-readable switch, deferred-last label), the new counts, and the questions still open. The numbers below are the new ones.

Prepared 8 Dec 2026 for nachi. Nothing here is built. This package is the plan, ready for builders to start.

## The answer in five lines

1. **Ten items are groomed**: Discover, Spec and Plan are written for each, plus **141 small work packets** (107 to build now, 21 deferred last, 13 held: 9 superseded and 4 for the dropped Bulk add screen), each with checks a builder can run (a command and an expected result), including a CLI, AI tool (MCP) and Code mode check.
2. **64 packets go into rc.84** (backend, doors, recorder, docs, five prototypes). **43 go into rc.85** (the screens, the source manager, the AI-readable switch and the live proofs that need them). **21 are deferred last** (the central pull, BL-1010: it needs one Unravis reaching many servers, which the new main flow does not have). **13 are held** (the old BL-1007 plan, and the four Bulk add screen packets of BL-1006 that you dropped on 8 Dec 2026: the command line is enough).
3. **rc.84 is a line of 23 merges at the longest** (rc.85: 13), because several packets edit the same files and must merge in a fixed order (see GRAPH.md). Builders can still work at the same time; the order only decides who merges first. 17 packets can start right now (13 for rc.84 and 4 for rc.85).
4. **54 decisions are written: 9 are answered (8 Dec 2026), 20 real choices and 25 confirmations are open.** None blocks the first builders. Each has a recommended answer and says what happens if you do not answer (DECISIONS.md).
5. **Opus security reviews** are planned for BL-1004, BL-1006 (now including the source manager), BL-1007 (two: design and code, because of the administrator helper) and BL-1010 (deferred last). Remote writes (a recorder update, a Salt permission, the first pull) always wait for your own typed message.

## Read in this order

| # | File | What it gives you | Time |
|---|---|---|---|
| 1 | this README | the answer and the map | 3 min |
| 2 | `DECISIONS.md` | the 54 decisions (answered ones first), recommended answers, what happens if you stay silent | 10 min |
| 3 | `GRAPH.md` | rounds for rc.84, rc.85 and deferred last, the longest chain, who must approve what | 10 min |
| 4 | `SHARED-RULES.md` | rules that apply to every packet (merge order, one contract bump, evals, R10 one PC one Unravis) | 5 min |
| 5 | `REPLAN-2026-12-08.md` | what changed after your answers | 3 min |
| 6 | `.forge/bl-10xx-*/` | per item: `context.md`, `decisions.md`, `spec.md`, `plan.md`, `packets/` | as needed |
| 7 | `reviews/` | what the reviewers found and what was done about it | as needed |
| 8 | `research/`, `source/` | hub research notes (leads, not facts), your requirements text, the backlog text | as needed |

A visual explorer of this package (`explorer.html`, one file, no server) shows the same story with cards, Back and Next.

## The ten items

| Item | What it is | Packets (rc.84 / rc.85 / deferred last / held) | Needs from you |
|---|---|---|---|
| BL-1002 | IIS request log chart in Open charts (requests, errors, slow, per site) | 14 (8 / 6) | prototype approval; D-1 (recorder says why a site has no line) |
| BL-1003 | IIS request queue per app pool chart | 11 (6 / 5) | prototype approval; confirmations |
| BL-1004 | SQL deadlocks, plan changes and top statements | 10 (4 / 6) | F-02 answered A (plan-cache read, Deep only); Opus review first; D-3 before Deep recording on UK-01; prototype |
| BL-1005 | Blackbox coverage screen (what is recorded, per host and type) | 12 (8 / 4) | prototype approval; D-1 and D-2 answered A |
| BL-1006 | Bulk add by command line (`unravis sources import-list`; the Bulk add screen is dropped, owner 2026-12-08), and a manager so the agent reads every saved source (8 open at a time) | 12 (0 / 8, 4 held) | Opus review; you run the command line on your own list and type your go for the real save; the cut-off sentence and the cap question in the replan |
| BL-1007 | AI-readable switch (real switch through the Windows administrator prompt) | 20 (0 / 11 / 0 / 9 held) | prototype approval (own gate); two Opus reviews; you press the switch and accept the Windows prompt yourself |
| BL-1008 | Windows service state recorder and chart lane | 13 (12 / 1) | D-1 answered A; D-2 to D-5 before merge; one real service stop and start on a test host |
| BL-1009 | Fast paths (per-minute roll-ups, resolution, still-running handle, audit batches) | 19 (18 / 1) | disk number approval; D-2, D-6; recorder updates on each Live host |
| BL-1010 | Central pull finished (keep a computer up to date, filing, scheduler): deferred last, except the audit actor helper | 22 (0 / 1 / 21) | nothing now; D-2 answered (any server), D-8 answered A |
| BL-1012 | Ranked answers (two lists, up to 10 each; D-1 C) | 8 (8 / 0) | deploy of the Salt module to UK-01 (your typed message) |

BL-1011 (the one prototype round) stays yours: GRAPH.md lists which prototypes are packets here and which the round itself makes (BL-1004, BL-1008, BL-1009).

## How it was checked (and what was not)

- **Research:** six hub research battles (web snippets only, low confidence) plus a primary-source check per topic by the groomers. Hub claims are leads, never facts.
- **Goldfish round 1:** three fresh reviewers (adversarial, clumsy user, newbie) read all ten items: 131 findings, 13 blockers. Six fixers answered every finding in `reviews/R1-triage-*.md`.
- **Goldfish round 2:** a fresh adversarial reviewer verified the blockers and ran 438 of the packets' own check commands against the current tree (all 7 round-1 blockers verified, one fixed wrong and corrected; 0 dependency cycles), and a fresh reader judged every decision as the owner would (40 findings). Four fixers answered all of them in `reviews/R2-triage-*.md`. Two rounds is the limit; there is no third.
- **Mechanical checks (scripts kept in this folder or run in scratch):** all 141 packets have the eight required headings in order, appear in their plan, name their merge-lane predecessor, and no check diffs against `origin/develop`; the dependency graph has no cycle, no rc.84 or rc.85 packet waits for a deferred-last or held packet, and held packets carry no edge (all by `build-graph.mjs`).
- **Not verified:** no packet was built or run. The checks are written, not executed, against code that does not exist yet. Hub research is snippet-level. Any path or symbol that could not be found is marked `UNVERIFIED` in its packet. Nothing was tested on live servers or with live data; live proof is a packet per item (W2), and BL-145 / BL-995 / BL-998 are still unverified live.

## Rulings made while grooming (override older packet text)

See `SHARED-RULES.md`: merge lanes for files several items edit (R1, R1b), one contract bump for rc.84 owned by BL-1009 P-17 (R2), a recorded `$BASE` for scope checks (R3), standalone packets (R4), BL-1005 owns the coverage `services` row (R5), release split (R6), remote writes only on your typed message (R7), BACKLOG ticks only after live proof (R8), the fidelity gate for the shared status screen (R9), one PC and one Unravis until you decide otherwise (R10, 8 Dec).

## Risks to know

- **The merge line.** Packets that touch the same doors files merge one at a time; if you want rc.84 sooner, move packets out of it (GRAPH.md section d shows which packets are on the longest chain) rather than reorder the lanes.
- **Hot shared files** (`blackbox_series.go`, `mcp/blackbox.go`, generated manifests) will conflict when builders rebase; generated files are regenerated, never merged by hand.
- **Feature groups** (BL-1002, BL-1003, BL-1008) ship backend in rc.84 and screens in rc.85, so each needs a partial-group allowance line (R6); the packet that adds it carries a placeholder date to confirm.
- **UI waits for you.** Every screen packet starts with a check that your prototype approval exists; if it does not, it stops.
- **Factory state:** the items sit at the factory stage the CLI allows (`prototype` or `not-needed`); the real gate for screens is each UI packet's approval check, not the state file.

## What I need from you, in order

1. Read `REPLAN-2026-12-08.md`, then `DECISIONS.md`; answer the 20 open choices (or say "all recommended"), and the questions at the end of the replan.
2. Run the BL-1011 prototype round (GRAPH.md gate list).
3. Say go for the Opus security reviews (BL-1004 P-00 and BL-1007 P-10 can start now).
4. Later, per live proof: your own typed messages for remote writes (listed in GRAPH.md section e).
