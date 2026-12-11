Reviewer model: sonnet, effort: default

# Evaluator R2: factory board prototype (2026-12-07)

Method: rendered `factory-board-prototype.html` in the built-in browser (it runs), switched all 12 previews, opened every tab and the item, job, request, approve and decision panels, and read `src/app.js`. Cross-checked against `capture/snapshot.json`, `__EVIDENCE__` (same data as `evidence.json`), SPEC rev 2, and `gh run list`. Severity: **B** blocker (misleads a journey or the headline), **M** major, **m** minor.

## Verdict: PASS WITH CHANGES (1 blocker, 6 majors, 9 minors; majors: N2, N3, C1, C2, D1 and the missing local-run row; minors: N4-N9, C3, C4, C6)

The page is honest about almost everything it does not know ("not recorded", "unknown", "Conductor not built yet", proxy label on usage) and every real number I checked traces to the snapshot. One real-data classification error makes the headline wrong, and four things the SPEC calls essential are not on the page.

---

## 1. Coverage of documented gaps and end-state items

| Item | Shown? | Where / how well |
|---|---|---|
| Stuck stages and why | Yes | Headline, "13 Stuck" vital, Stuck panel, item story "What happens next: nothing moves it on by itself yet". **But see B1** |
| Derived (observed) vs attested gates | **No** | Gate rows say "by a tool / by hand / written afterwards"; no Observed / Attested / Owner kind (SPEC 2.2, principle 3) |
| Evidence, failure reason, honest "not recorded" | Yes | Item story: "Why it failed: not recorded. The factory kept only the commit"; Proof "Failure reasons 0 of 12"; "Evidence links that open 12 of 54"; commit-id links. Best part of the page |
| Hub job acceptance | Yes | Jobs tab (9 accepted, 17 not accepted yet, 3 redone or dropped), job panel "What it did: Not recorded", "Ask Claude to check it", floor action "Accept 17 hub jobs" |
| Decision round on the desk | Partly | Desk row "5 decisions, 6 min" is real (`docs/factory/vision/decisions/R1.round.json` says 6 min), but the panel's "Open the decision page" is a **disabled** button although `factory-decisions-round.html` exists (D1) |
| Ask Claude / Run back channel + request lifecycle | Yes | Run vs Ask distinguished, exact prompt shown and editable, six statuses (Waiting for usage, Queued, Working, Needs you, Done, Failed), request file path, cancel / retry. Statuses are previewed by a switch, labelled "Preview only" |
| Usage limit, hub down, source unreadable, conductor/watchdog stale, request needs answer, merged-with-unmet, advisory red, first run, healthy | Yes | Previews 1 to 11, each with a banner "Preview, not happening now" |
| Cloud blind spot | Weak | One line in Health ("Cloud threads cannot be seen from this PC"); no preview, no "last seen" age (SPEC 6.4, 2.7) |
| Several problems at once, one ordered verdict | No | Preview 7 combines two; none combines usage + hub + stale |
| 5 and 15 minute targets | Partly | Proof rows PR check 12 min vs 5, full CI 19 vs 15. GitHub only: the **local dev run (S3, 8 to 10 min vs 5)** is only a sentence in the Evidence tab ("not recorded") |
| 90% touch measure | Row only | "Routine human touches: unknown, target low": no baseline method, "low" is not the SPEC target (at most 10% of baseline) |
| Efficiency / cost | Yes, honest | "Cost per verified outcome: unknown", hub tokens 102,187, cost unknown; usage 84 / 96% |
| Blind-spot limits | Yes | Health "Sources and what each cannot see" |
| Implementation actor (SPEC 2.5), autonomy level / PAUSE, off-PC heartbeat, shadow mode, unrouted PRs (A4 13 of 30), hub outcome `derived` vs `claude-verified` (A5), routing enforcement 8 Dec | **No** | None appears. The only Claude request kinds are diagnose, finish checks, accept hub jobs, live-test steps; no "Implement", "Review this PR" or "Start next item" |

---

## 2. Numbers and claims not backed by the data

| # | Sev | Claim on the page | Backing | Issue |
|---|---|---|---|---|
| N1 | **B** | Real headline "Needs attention. 3 failing, 10 not moved"; "Failing 3" lists ops audit log (ci-fix-ops-acl), Restore the first-visit Connect step (connect-tour), Local runner fail-fast (gate-speed-n3); item story says "No pull request linked" and "Waits for a person" | `evidence.items.merged` shows all three merged (PRs 741, 769, 754, matched by branch); `snapshot.items[].links.pr` is null for them, and `build()` looks up merge state by `links.pr` only (`S.prState` has 289, 636, 693, 714, 723) | The three are already in the product. They are counted twice (Failing 3 and Proof "Merged with open checks 6 of 13"), and the headline hides the real fact (6 merged with unmet gates) behind preview 9. Journeys 3, 4 and 7 are misled |
| N2 | M | "Hub jobs accepted first time 9 of 12" | ledger `accepted` = 9 | `accepted` is not first-pass; the repo ledger has an accepted row with `firstPassAccepted: false`. Overclaim |
| N3 | M | Advisory preview: "UI audit has been red since 26 Nov" (verdict text, unlabelled inside the sentence) | Not in snapshot or evidence. `gh run list --workflow "UI audit"` today: red on the 13:22 scheduled develop run and on 3 PR runs, green on 14:15 and 6 Dec | "Red since 26 Nov" is not backed and is overstated (it alternates). `GATE-SPEEDS.md:120` also records a green run. Use "red on the latest scheduled run" and add the run data to the capture |
| N4 | m | Floor "Handled, 24 h: 42 gates, 1 advanced, 17 jobs noted" | Counts tool-recorded gates, any `advanced` event, ledger rows | "1 advanced" is a hand-run `advance` (the Factory board item); nothing is "handled for you" by a conductor yet. Rename "Recorded by tools" or count tool events only |
| N5 | m | Healthy preview Proof rows "PR check 4 min, Full CI 13 min" | Invented sample | Labelled only in the top banner ("every item handled"), not on the rows. Add "sample" on the row or hide Proof rows in sample previews |
| N6 | m | Usage tab heading "Claude plan limit"; Proof "Claude usage left 4% this week, target above 10%" | `fs.usage` = max over hub claude runners | Header tooltip and Proof row say "proxy", the Usage tab does not (SPEC U4). Target "above 10%" is the weekly figure; SPEC Q5 reserve is the 5 hour window |
| N7 | m | Proof speeds "PR check 12 min / Full CI 19 min" (p90 of the last 29 / 23 runs) vs SPEC S1/S2 baselines (432 s, 930 s over 100 runs) | snapshot `gateTimes` | Row says "Last 29 runs", which is right, but "slowest" means p90 and the figures disagree with SPEC and GATE-SPEEDS; show the window and the SPEC baseline in the note |
| N8 | m | Evidence tab "54 gates, recorded by hand 0" | `__EVIDENCE__` from origin/develop | The snapshot has 56 gate records, 2 by hand (factory-board); the tab and the drawer disagree. Name the ref ("on develop") |
| N9 | m | Hub jobs: "Hub jobs accepted first time" target text "set in spec" | n/a | Shown as a target; it is a placeholder |

No fabricated trend: the Proof footer says "One snapshot so far, so no trend is shown". Sample numbers elsewhere (reset time "2 h 10 min", "38 gates / 7 advanced / 11 jobs", "Claude asks: which branch?") are labelled sample or made up in the preview banner.

---

## 3. Contradictions with SPEC rev 2

| # | Sev | Prototype | SPEC | Fix |
|---|---|---|---|---|
| C1 | M | Legend and every prompt hard-code transport and model: "A Claude session on this PC (Sonnet)... Nothing goes to the cloud"; TAIL "Do not use Opus or the cloud" | 2.5: transport A for judging, B for implementation, D later; Q2 is undecided; the model policy requires Opus for risky reviews | Say "a Claude job (lane chosen by policy; default shown here)"; drop "Nothing goes to the cloud" and "Do not use Opus" |
| C2 | M | Gate rows show "by a tool / by hand / written afterwards" only | 2.2 gate kinds (observed, attested, owner) and 6.2 "gates with evidence links" | Add a kind tag per gate and a legend line |
| C3 | m | Free-text "Ask Claude" in the header and an editable prompt in every Ask panel | 2.5 "Free text exists only in direction"; prompts from templates | Keep the editable prompt (useful) but label it "template, you may edit"; or drop the header Ask box |
| C4 | m | Tell the factory chips: Direction, Priority, Feedback | Section 4 chips: Direction, Feedback, Nudge (the A6 instrument) | Use the SPEC chips |
| C5 | m | Zones, vitals, 7 rows per zone with "Show fewer", buttons, statuses, tabs | 6.1 to 6.3 | Match (no change) |
| C6 | m | Previews cover 6.4 except cloud blind spot and several-at-once | 6.4 | Add the two (see section 5) |

---

## 4. Journey walk-through (SPEC 6.5) and what the goldfish rounds missed

| Journey | Can a first-time operator complete it? | Blocking issue |
|---|---|---|
| 1 Is it OK | Yes, but the answer is partly wrong | N1 |
| 2 Does anything need me, answer it | **Partly** | "Open the decision page" is disabled even though the real round page exists, so the one real decision cannot be answered from the screen (D1, and the project rule "finish on the real data path") |
| 3 Item X has not moved, why | Yes for the 7 finished items; **misleading for the 3 merged "failing" ones** and for pr-693 | N1 |
| 4 A check failed, find the reason, ask Claude | Yes (reason honestly "not recorded") | The only failures shown are merged ones (N1); the sample reason is labelled sample |
| 5 Tell the factory | Yes | C4 |
| 6 Efficient, 5 and 15 min | Partly | Local dev run (5 min target) absent |
| 7 Degraded: what and what can I do | Yes in previews | Real state hides merged-with-open-checks (N1) |
| 8 Job and acceptance | Yes (honestly "not recorded") | N2 mislabel in Proof |

Not caught by the goldfish rounds: N1 (they judged within the snapshot, not against `evidence.items.merged`), N2, N3, the disabled decision button as a real-data gap, the missing gate kinds, and the absent local-run row.

---

## 5. Minimum prototype changes (small, listable)

| # | Change | Fixes |
|---|---|---|
| 1 | In `build()`/`classify()`, resolve merge state by branch via `__EVIDENCE__.items.merged` as well as `links.pr`. The 3 "Failing" items become merged items; Failing = 0; item story shows "PR 741 merged" and "merged with the pre-push check not passing"; real verdict names "6 merged changes have checks that never passed" (preview 9 text) | N1 (B), J1, J3, J7 |
| 2 | Decision panel: make "Open the decision page" a link to `docs/factory/vision/decisions/factory-decisions-round.html` (real R1 round) | D1 (M), journey 2 |
| 3 | Gate rows: add kind tag Observed / Attested / Owner / Hand-typed (map from `stages.json` plus SPEC 2.2) and one legend line in "?" | C2 |
| 4 | Replace "Nothing goes to the cloud", "(Sonnet)", "Do not use Opus or the cloud" with neutral wording "a Claude job on this PC (default transport)" | C1 |
| 5 | Rename "accepted first time" to "accepted" (or compute from `firstPassAccepted`) | N2 |
| 6 | Advisory preview: change to "red on the latest scheduled run"; add the run list to `capture.mjs` | N3 |
| 7 | (M) Add a Proof row "Local dev run, p90: not recorded, target 5 min (spec S3)" | 5 min target, journey 6 |
| 8 | Add a cloud-blind-spot preview ("cloud threads last seen: never") and a "several at once" preview ordered by what needs the owner first | C6, 6.4 |
| 9 | "Handled, 24 h": count tool-recorded events only, label "recorded by tools (no conductor yet)" | N4 |
| 10 | Mark sample Proof numbers per row in healthy and first-run previews; relabel the Usage tab "Hub Claude usage (a proxy)" | N5, N6 |
| 11 | Tell the factory chips: Direction, Feedback, Nudge | C4 |
| 12 | Evidence tab: "on develop" label and 56 vs 54 gate note | N8 |

Not required before the owner sees it (record in the open list): implementation actor and autonomy level, PAUSE, shadow mode, unrouted PR count, A5 derived vs verified share, 90% baseline row text. These belong to the build packets, not the prototype.
