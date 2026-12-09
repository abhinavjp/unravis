# Factory control centre: prototype v3 brief (2026-12-07)

For the worker thread that owns `docs/prototypes/factory-board/`. Read first: `docs/prototypes/PIPELINE.md` (steps 0 to 8), `KNOWN-CONFUSIONS.md`, `GOLDFISH-REVIEW-PROMPT.md`, the v2 reviews in `docs/prototypes/reviews/factory-board-*.md`, `docs/factory/vision/evidence.json` (real counts), `docs/factory/vision/GAP-ANALYSIS.md` and `SPEC.md` section 6 (operator experience) when they land. Prototype only: nothing is wired, no production code.

## Why v3

nachi (7 Dec): "think an order of magnitude beyond"; a calm control centre where in seconds he knows what is happening and why, what is done, queued, blocked or unhealthy, whether anything needs him, and whether the factory is efficient. v2 feedback to keep: clear bifurcation of what is on screen, and a back connection to Claude with buttons. v2 is a status board with action buttons. v3 is a control centre with three separated zones and a story for every item.

## Layout: three zones, never mixed

| Zone | Holder | Contents | Rule |
|---|---|---|---|
| **A. Your desk** | nachi only | decision rounds (3 to 5 questions each), prototypes waiting for approval, live checks that need his hands, a "Tell the factory" box (direction, priorities, feedback) | empty most of the time; an empty desk says "Nothing needs you" and when the factory last checked |
| **B. Factory floor** | the factory | pipeline by stage with counts and the items in each; "Running now" (each job: who, what, since when); "Handled for you" (the last 24 h of automatic moves: gates recorded, stages advanced, hub jobs accepted, with counts, so autonomy is visible) | rows are read-only except Ask Claude / Run buttons |
| **C. Proof** | nachi, on demand | scorecard against the targets in SPEC section 3: routine touches, stuck items, hub jobs waiting, gate reasons recorded, speed against 5 and 15 min, first-pass acceptance, cost per verified outcome, usage left | calm numbers with target, today and trend; red only when a target is missed |

Top strip (the 5-second answer): one sentence verdict in plain words ("Healthy. Nothing needs you." / "Degraded. 2 things need you, 1 is unhealthy") and four vitals: Needs you, Moving, Stuck or unhealthy, Efficiency. The verdict is derived from the same data as the zones, never typed.

## Progressive disclosure

1. Home: verdict + three zones, at most 7 rows per zone, "show all" per zone.
2. Item story (side panel, from any row): where it is in the 8 stages, the gates with each result and its evidence link, the PR and checks, the delegated jobs (lane, model, outcome, tokens), the failure reason when a gate failed (failed step, last lines), what the factory will do next and when, buttons.
3. Detail tabs under the zones: Work items, Delegated jobs, Evidence and tests, Health (watchdog, hub, sources and what each cannot see), Cost and usage, Activity log (every Run and every request).

## The way back to Claude

Two kinds of button, same as v2 (Run = safe factory command, runs at once and is logged; Ask Claude = judgment, shows the exact request first, then queues). Add: a global "Tell the factory" box on Your desk (direction becomes a queued request of kind `direction`); "Answer" on a decision row opens the reusable decision round page (`tools/decisions`), not a new form. One vocabulary everywhere: Waiting for usage, Queued, Working, Needs you, Done, Failed.

## Scenario switcher (prototype only, labelled "Preview a state")

Base data is the real snapshot (refresh with `capture.mjs`; the old one has 16 items, 20 exist now). The switcher overlays each state on the real data and says plainly "this is a preview, not happening now":

1. Healthy and idle
2. Needs you (a decision round and a prototype approval waiting)
3. Gate failed with a reason (step name and log tail) leading to Ask Claude
4. Usage limit reached (jobs wait for the reset time, the board says when)
5. Hub unreachable (jobs cannot be sent or read)
6. A source could not be read (GitHub rate limit): the number shows "unknown", never zero
7. Watchdog stale (no run for 30 min) and the cloud blind spot
8. A request needs your answer (Claude asked something)
9. First run, empty factory

## Journeys the Goldfish reviewer must complete from the screen alone (no explanation)

1. Is the factory OK right now, and how do you know?
2. Does anything need you? Answer the decision that does.
3. Item X has not moved: why? What does the board offer?
4. A check failed: find the reason and have Claude look into it.
5. You want the factory to work on something new: tell it.
6. Is the factory efficient and reliable? Is it meeting the 5 and 15 minute targets?
7. The board says degraded: what is wrong and what can you do?
8. Find out what a delegated job did and whether it was accepted.

## Real data and honesty (must stay on the page)

- Every number from the snapshot or `evidence.json`; anything not measurable says "unknown" with why (see GAP-ANALYSIS "unobservable"). No invented trend lines: where only one point exists, show one point.
- Limits panel: the watchdog sees only sessions on this PC; usage ahead of time is not readable; hub cost is estimated from tokens.
- Counts shown for "Handled for you" are what the finished conductor will do; in the prototype they are labelled "target behaviour, sample" unless the snapshot has a real event. Do not present them as achieved.

## Pipeline obligations (nachi, mandatory)

Research is reused (`research/factory-board.md`, `agent-action-board.md`; one extra pass only for control-centre or ops-dashboard patterns if neither covers it). Then: build, `node tools/prototypes/precheck.mjs`, Impeccable, AI Slop Detector, self-check against UX-CHECKLIST, then ONE goldfish round with the journeys above (fresh agent, Sonnet, no context). Round 2 only if the pipeline trigger fires. Desktop layout first (1440 wide); phone must not break. Standalone single HTML file.

## Output

`docs/prototypes/factory-board/factory-board-prototype.html` (rebuild with `build.mjs`), reviews in `docs/prototypes/reviews/factory-board-v3-*.md`, a short triage table, then report back to the vision thread. Commit and push to `claude/project-thread-b3qrts`. Do not open Chrome or make Desktop shortcuts: the vision thread does that after the evaluator pass.
