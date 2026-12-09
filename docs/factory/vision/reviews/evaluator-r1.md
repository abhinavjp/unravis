Reviewer model: sonnet, effort: default

# Evaluator R1: factory SPEC.md and ROADMAP.md (2026-12-07)

Read-only review. My gap list (section 1) was drafted from the raw files and code; SPEC.md was read first (it embeds some GAP-ANALYSIS numbers), GAP-ANALYSIS.md only after the list, so independence is partial. Re-ran: `gh pr list` (merged, with files), `gh api .../branches/develop/protection`, `queue.mjs --json`, state-file replay, `git log`. Severity: **B** blocker (must change before owner review), **M** major, **m** minor.

## Verdict: PASS WITH CHANGES (4 blockers, 16 majors, 9 minors)

Count: section 3.2 has B1-B4, M1-M13 and m1-m9; section 4 adds three more majors (A1 circular, A4 tautological, A5 gameable). Section 5 items are folded into M9/M11.

The diagnosis is right and verified (stages are a pointer nobody moves; facts are typed, not observed). The core (observe, derive, advance, done-on-merge, link hub jobs; SPEC W1 to W4) is the simplest design that closes the gaps. What is not ready: the autonomy end of it (who implements, who is trusted to attest, where state lives, who watches the conductor) and the acceptance table (several criteria are tautological or have a wrong baseline).

---

## 1. My own gap list (from raw material, before reading GAP-ANALYSIS)

| # | Gap | Evidence |
|---|---|---|
| G1 | Nothing moves stages. `advance` has one caller: the CLI table. 7 merged items have all gates met and sit at implement | `tools/factory/factory.mjs:25`; `state.mjs:294`; grep of `advance(` in tools; `evidence.json` `atImplementWithAllGatesMetAndNoBlocker` (7) |
| G2 | Gates cannot all be satisfied even if advance ran: of the 13 merged-PR items, 7 have prepush+packets pass, 3 have latest prepush = **fail** (`ci-fix-ops-acl`, `connect-tour-restore-p1`, `gate-speed-n3`), `pr-693` latest fail, `pr-714` and `pr-723` have no gates at all | state replay of `.forge/*/state.json` |
| G3 | `ci-green` is recordable only when the item is already at stage merge (`sync.mjs:67-76`), and no item reaches merge: chicken and egg. 0 `ci-green` records | `sync.mjs` `plan()`; 56 gate records, none for review/merge |
| G4 | Gate `rev` is stored but never compared with head (`unmetGates` checks only result and non-blank evidence); `prepush` is recorded `pass` even for `--skip-tests` / `--skip-web` (`pp_result` looks only at `fails[]`, skipped steps are not failures) | `state.mjs:24-31`; `prepush.sh:301` |
| G5 | A failed gate records no reason: evidence is `prepush:<sha7>`; 12 of 12 fails; 42 of 56 refs are labels | `sync.mjs:208`; `evidence.json` |
| G6 | CI never auto-starts; the routing check lives in `ci-tools`, which `fast-build` (the only required check) needs, so every product PR without an item goes red from 2026-12-08. Also a `no-factory:` line waives it | `fast-gate.yml:470-482`, `routing.json:2`, `check-routing.mjs:24-32` |
| G7 | Hub outcomes: sweep writes `unreviewed` only, `item` always null, window is `/api/jobs?limit=60` (if the list is newest first and before the owner filter, a burst of more than 60 jobs, or probe jobs on the local hub, can push real jobs out between passes); 17 of 29 ledger rows unreviewed | `sweep/hub-jobs.mjs:339,350`; `status.json` |
| G8 | The sweep reads work items from `origin/develop` only (`sweep.mjs:51-68`): an item on an open PR branch is invisible to status; develop protection requires a PR and `fast-build` but `enforce_admins` is false and 0 approvals are required, so only non-admin credentials need a bookkeeping PR (an owner-credential conductor could push straight to develop, which it must never do: see B3) | `sweep.mjs`; `gh api` protection |
| G9 | Watchdog sees PC sessions only; recovery allow-list = 2 commands; nobody reads `escalation.json`; the task runs only while the user is logged on (LogonType Interactive), 5 min limit, installed as a copy | `watchdog/lib/actions.mjs:7`; `Install-Watchdog.ps1`; README |
| G10 | No actor for judgment or implementation, and no inbox: decision answers trigger nothing ("Nothing is gated automatically"); `queue.mjs` is a report with no consumer (604 ready, 127 awaiting live check); advisory red checks are invisible (UI audit red since 26 Nov, "nothing blocked and nobody was told") | `decisions/README.md` step 7; `queue.mjs` counts; `GATE-SPEEDS.md:132` |

Compared with GAP-ANALYSIS: it has everything but G2 (gates unsatisfiable for 6 of 13 merged items), the `--skip-tests` pass, the `limit=60` hub window, G8 (origin/develop-only reader and PR-protected develop) and the advisory-red-checks blind spot. Those five are not in the SPEC either.

---

## 2. SPEC factual claims against code and data

| Claim (SPEC / GAP-ANALYSIS) | Result | Evidence |
|---|---|---|
| CI runs check-routing, never auto-start | **True** | only `check-routing` in `fast-gate.yml:470-482`; `auto-start` only in `prepush.sh:290` and tests |
| No tool calls `advance` | **True** | `advance(` called only from `factory.mjs:25` |
| Gate rev is not compared with head | **True** | `unmetGates`, `state.mjs:24` |
| Sweep writes `unreviewed` only | **True** | `hub-jobs.mjs:350,356` |
| Watchdog recovery allow-list has two actions | **True** | `actions.mjs:7` (Start-ScheduledTask Housekeeping, `docker start fj-hub`) |
| 0 `ci-green`, 12 of 12 fails with sha-only evidence, 56 gates, 42 labels | **True** | `evidence.json`; my replay of all state files agrees |
| 7 items with all gates met | **True** | evidence replay; but see G2: the other 6 merged items are not "stuck on a missing advance" |
| A2 "0 of 13" merged items done | **True** | 13 items link a merged PR, all at implement |
| A4 "13 of 78 merged PRs (17%)" | **Approximately true, wrong metric.** Merged since 12-06 UTC = 80 (3 dependabot). Of those, at least 30 touch product files (`isProductFile`; lower bound, 2 PRs hit the 100-file cap of the query), and all 13 item PRs are product PRs: **about 13 of 30 = 43%**. SPEC says product-only "not measured"; it is measurable in one `gh` call | my `gh pr list --json files` run |
| "Every number comes from evidence.mjs or a named file" | **Mostly true; one trap.** 78 comes from a named `gh pr list` call (I get 80 now; 2 merged since). But `evidence.json` `mergedPrs.total: 500` is truncated by `--limit 500` (real merged since 11-20 = 715) and must not be used as a denominator | `evidence.mjs:16`; `evidence.json` `mergedPrs.total: 500` |
| "29 bookkeeping commits on develop" | **Slight overcount:** 22 `sync gates for` + 5 `start` = 27 bookkeeping; 2 are feature commits. 27 of 1895 is about 1.4%: "state churn" is a weak motive for splitting observed from stored gates | `git log --grep` |
| 17 hub jobs unreviewed, none linked, 4 mappable by commit text | **True, and circular:** `item` is always null in `jobToEntry`, so "0 linked" is by construction | `status.json`; `hub-jobs.mjs:350` |
| 127 awaiting live check, 604 ready | **True** | `queue.mjs --json` counts |
| `docs/pipeline/README.md` still says "fresh Opus per PR" (GAP-ANALYSIS row 12, SPEC section 7, ROADMAP W9) | **False, already fixed.** Line 9 reads "...this line used to say Opus for every PR" | `docs/pipeline/README.md:9` |
| Usage 84% / 96% = nachi's quota | Marked "unverified" in GAP-ANALYSIS but **SPEC 2.1 / 2.5 / ROADMAP section 5 treat it as the guard and as "the week"** | `parseUsage` takes the max over `claude*` hub runners and says shared lanes belong to others (`hub-jobs.mjs:405`) |
| `claude -p` cost "not verified for this account" (SPEC 2.5 B) | **Unverifiable here.** How transport B is funded today is not in the raw material; Q2 is really a funding question. Confirm with the owner before choosing A then B as default | n/a |
| Baseline fast gate 280 s median / 400 s p90 | **Inconsistent sources:** BASELINE n=4 (280/400); GATE-SPEEDS 100 runs 238/432; GATE-SPEEDS table 350 s. S1 baseline should be the 100-run figure | `GATE-SPEEDS.md:111,159` vs `BASELINE.md` |
| R2 "14 of 56 refs resolve" | **True** (15 of 57 today); all path refs exist | my file-exists check |
| Hub-Job trailer "added by the hub-delegate result script" | **Unverifiable from repo:** the script is `~/.claude/skills/hub-delegate/hub-job.mjs`, outside git and outside CI; a commit-msg hook is local only, so cloud threads never run it | `ls ~/.claude/skills/hub-delegate` |

---

## 3. Architecture challenge

### 3.1 Is the conductor the simplest design?

Mostly yes for the deterministic half. Not for everything bundled with it.

| Part | Verdict |
|---|---|
| Level-triggered reconcile (observe, derive, advance, done-on-merge, orphan items, hub link) in the existing task | **Right.** Closes G1, G3 to G5, G7. Keep |
| Typed action list, one inbox | **Right**, cheap, useful even with no dispatcher |
| Observed vs attested gates | Right idea, **wrong mechanism for attested** (B3) |
| Request files + dispatcher + 3 transports + usage guard | Premature: needs Q2/Q5, no funded transport, and the cheaper event-driven option is missing (alt. D below) |
| Autonomy ladder L0 to L5 | L0 to L3 reasonable as a shadow-then-enable discipline. **L4 and L5 are speculative** (priority rule "to be frozen", rc schedule not asked for) |
| Router (W9), learning loop (W10), touch-chip taxonomy | **Speculative:** ledger has 12 hand-made rows; router needs 5 rows per task type at 70% acceptance; learning has "no target until data" |
| Board (local server + CLI + MCP) | Needed for the brief, but W7 is M-sized on top of W3; fine if the action list is the only contract |

**Simpler alternatives to consider**

- **A. Stamp, do not store.** Record attestations and observed facts as GitHub commit statuses or check-runs keyed by head SHA (`gh api repos/.../statuses/<sha>`), not as commits in `state.json`. Rev-binding is then automatic (a new push has no status), no commits to PR branches, no bookkeeping PRs on a protected develop, and cloud threads can read them. This replaces the "path set from the impact map" rev rule, which is a custom derived semantic that can pass wrongly (the impact map covers Go packages and e2e specs, not prototype HTML, docs or `tools/`).
- **D. Event-driven judgment on GitHub.** A workflow on `pull_request` / `check_suite` that runs the reviewer and writes a status. It sees cloud-thread PRs, runs when the PC is off, has no dispatcher or PC usage guard, and is not "scheduled". Cost is API billing, which is the real Q2. SPEC lists A, B, C only.
- **E. Cut the first release to W1 to W4 + the action list.** Ship L1, measure A1 to A5 for a week, then decide on dispatcher, router, board features with data.

### 3.2 Findings

| ID | Sev | Finding | Evidence | Change |
|---|---|---|---|---|
| **B1** | B | **P0 timing contradiction.** Routing turns to FAIL at 2026-12-08 00:00 UTC (today is 7 Dec) and sits inside `fast-build`'s dependency chain. ROADMAP says nothing starts before approvals and wave 1 (which holds P0) starts after the 9 Dec 03:00 UTC reset. P0's own fix ("auto-start in memory in CI") makes the check unable to fail, so it is a notification, not a gate | `routing.json:2`; `fast-gate.yml:413,727`; ROADMAP section 3 and 5; SPEC 2.7 | Pull P0 out of the roadmap: bump `enforceFrom` today (one line) and state that a CI-side auto-start turns routing into a warning. Decide that explicitly |
| **B2** | B | **No implementation actor.** The brief says implementation runs through `delegate` and `hub-delegate`. SPEC 2.4 has no `claude` action for implement, fix a red gate, address review comments, apply a hub patch or open a PR; L2 lists rebase and rerun only. Hub lanes return text or a patch, have no PC tools; `delegate` and `hub-delegate` are skills run by a Claude session, not commands a Node dispatcher can call. No packet in W1 to W13 builds it. The loop therefore stops at "planned" | SPEC 2.4 table, 2.5 last bullet (one sentence), ROADMAP W6 | Add an `implement` action kind (inputs: plan, packets, lane, worktree), a packet that applies a returned patch in a worktree, runs `prepush`, pushes, opens the PR, and say who verifies. Or state plainly that autonomy ends at planning until then |
| **B3** | B | **Attestation provenance and merge guard.** (a) Gate table 2.2 derives goldfish-review, spec-complete, plan-complete from files in the PR branch ("review file ... with header `Reviewer model:` and zero open blockers"): the builder can write that file. 2.1 says attestations come from `factory attest` by the judging job, 2.2 says from the file: contradictory. (b) L3 guard has no rule for the risky list: MODEL-EFFORT-POLICY requires an Opus review before merge for auth, deletion, installers, per-minute collectors; SPEC 5.7 limits Opus to three components. (c) PRs that edit the gates themselves (`tools/factory/**`, `.github/workflows/**`, `routing.json`, `tools/ci/**`) are not product files, so they are not routed (A4) and L3 would merge changes to its own judge. (d) develop requires 0 reviews and `enforce_admins` is false, so the factory becomes the only reviewer and a conductor on the owner's credentials could bypass `fast-build`: the L3 guard must merge only through the PR merge API and never push to a protected branch | `check-routing.mjs:18`; SPEC 2.1, 2.2, 5.7; `MODEL-EFFORT-POLICY.md` risky list; protection JSON | Attestation = written only by the dispatcher from a `result.json` bound to the request id and gate name; never parsed from a PR file. L3 guard excludes risky-list paths unless an Opus attestation at head exists, and excludes factory/CI/gate paths and non-owner authors (dependabot, forks) entirely |
| **B4** | B | **Where state lives is undefined.** (a) Observed gates are not stored, but `validateStage` requires every `passed` stage to hold recorded passing gates (`state.mjs:61-64`): `validate` (prepush and CI) would reject the new model. No packet changes it. (b) "Derived facts are never committed" vs orphan merged PRs get an item at `done` with derived gates (a file in git) vs idea-to-merge "derived from first observation" stored in `state.json` history. (c) Items on unmerged branches live on those branches; the existing reader sees only `origin/develop`; develop needs a PR, so "one conductor commit per hour" is an hourly bookkeeping PR through a 5 min gate. (d) A conductor commit pushed to a branch a builder is working on races with the builder | `state.mjs:48-65`; `sweep.mjs:51`; protection JSON; SPEC 2.1, 2.2, 4 | Pick one: statuses/check-runs (alt. A) for observed + attested, or state files with explicit writer, branch, PR and conflict rules and a validator change |
| M1 | M | **A1 vs A2 inconsistency.** "Stage = highest stage whose gates are satisfied" cannot move 6 of 13 merged items (G2); "merged PR to done in one pass 100%" (A2) then requires `done` that ignores unmet gates. Also prepush is a PC-local result; a cloud-thread PR has none, so implement can never complete for it. Define `done-on-merge` as a separate derived terminal that records which gates were unmet, and define the prepush equivalent for PRs without a local result | G2; SPEC 2.2 | Spec text |
| M2 | M | **`--skip-tests` counts as pass today** (`prepush.sh:301`). W1 writes `gate-result.json` with step statuses, but nothing says skipped or ended-early steps must not satisfy the gate. A derived gate that reads this file would pass on a skipped run | `prepush.sh:299-302` | W1 acceptance: gate passes only when every step is `ok` |
| M3 | M | **Recurring AI call contradiction.** Principle 2 and E1 say no recurring AI call; 2.7 adds a daily batched review of hub jobs, a weekly learning report that raises Claude actions, and a conductor that queues a diagnose request for every failing gate. E1 is measured as "scheduled tasks and triggers contain no AI call", which the dispatcher design passes by construction. The brief says "every avoidable recurring AI operation" | SPEC section 1, 2.7, E1 | Define E1 as the count of Claude jobs per week not triggered by an owner-visible event, with a cap and a per-key cooldown |
| M4 | M | **Usage guard is a proxy presented as a fact.** Hub `/api/usage` max over claude runners, not nachi's interactive or weekly quota; GAP-ANALYSIS says so, SPEC 2.1/2.5 and ROADMAP section 5 ("the week is at 96%") do not. Q5 "keep 10% of the five-hour window free" is unenforceable on the real quota | `hub-jobs.mjs:383-407`; GAP-LIST (quota not readable) | Name the proxy in Q5 and U4; state that interactive burn is invisible to the guard |
| M5 | M | **Cloud thread census cannot work as written.** "Any awake session that calls `list_threads` also writes `thread-census.json`" to the PC's `%LOCALAPPDATA%`: a cloud session cannot write there (non-goal "cloud-side control of the PC", and `/mnt/project-files` does not exist on the PC). The board is a local server, so nachi's cloud project thread cannot read it either | SPEC 2.7, 7; GAP-LIST | Say where the census is written (hub? a git branch? a status) or drop it and show "unknown" |
| M6 | M | **Nobody watches the conductor.** R4 is "measured by the watchdog check of `conductor.json`" but both run in the same task on the same PC (logged-on only, 5 min limit, `MultipleInstances IgnoreNew`). PC asleep, logged off or task hung = silence. 99% over 14 days has no baseline on a dev PC. The task runs an installed copy of the code (`Install-Watchdog.ps1` file list), so repo fixes do not reach it until re-installed; no version check | `Install-Watchdog.ps1`; watchdog README | Off-PC heartbeat (GitHub scheduled workflow that fails or comments when `conductor` status is older than N h), installed-copy hash check, lower R4 to a measured baseline |
| M7 | M | **The 90% claim is not honestly handled in SPEC.** A6 = "at most 10% of the **first measured week**": the denominator is a post-launch week, not the pre-factory state; the touch log lives on the board (W8 comes after W7), so the baseline week cannot be captured before automation; touches in chat with the cloud coordinator are not logged; classifying a message as "Nudge" is itself a chore for nachi. Default Q3 is L2: no auto-merge (L3), no auto-start (L4), so merges and starts stay manual and 90% is unreachable on defaults. GAP-ANALYSIS section 7 is candid, SPEC section 3 is not | SPEC A6, section 8; ROADMAP W8 | Move the touch instrument to wave 1 (CLI-only is enough), state the baseline method in A6, and say in section 8 that 90% needs Q3 at L3 or above |
| M8 | M | **W1 breaks existing state files.** "`validate` rejects label refs" would fail all 42 label refs in 14 committed state files, in prepush step 154 and CI `ci-tools`. No grandfather rule or migration packet | `fast-gate.yml:511`; `evidence.json` | Grandfather by `schema` or `at < cutoff`, or backfill |
| M9 | M | **Roadmap gaps.** Missing packets: the executor for `auto` actions (allow-list, commit batching, PAUSE, per-action log); task installer change and `conductor.json` heartbeat; `thread-census`; implement actor (B2); state migration (B4, M8); the `Hub-Job` hook cannot live in `~/.claude`. W3 is "shadow mode only" yet lists A1 to A4 as closed (they close at W11). W11 waits on W6 though L1 needs only W3 and W4, so the high-value deterministic part waits for Q2, Q5 and an Opus review | ROADMAP section 1 | Split W11 into L1 (after W3, W4) and L2 (after W6); fix "Closes" column |
| M10 | M | **Prompt injection is only half covered.** "Inserted as quoted data" does not stop injection; the reviewer text feeds the merge decision. Needs: result JSON schema, an attestation allowed only for the gate named in the request, no write tools in jobs that read untrusted text, no network. Transport B jobs on the PC run with local tools | SPEC 2.5, 9 | Add the three rules to 2.5 |
| M11 | M | **No coverage criterion; advisory red is invisible.** The brief says "no loss of coverage"; T1 only says new tools have tests. `ci-green` reads `requiredChecks: ["fast-build"]` only, so the UI audit (red since 26 Nov, not required) and nightly e2e never show on an item or the board. S1 to S4 are "owned by another thread" with no date, so the finished system's 5 and 15 minute targets depend on work this SPEC does not schedule | `routing.json:3`; `GATE-SPEEDS.md:132`; SPEC section 3 speed rows | Add a coverage ratchet criterion (matrix ratchet exists), surface advisory-red as a health finding, give S1 to S3 a dependency date |
| M12 | M | **Idempotency and state loss.** Request files and `key` dedupe live in a local folder that housekeeping-style cleanup or a reinstall can remove; a failing gate on every push creates a new `key` each time (new head). No per-item cooldown or retry cap is specified | SPEC 2.4, 2.5 | Cap Claude actions per item per day and per gate class |
| M13 | M | **Silent-failure risks in derivation.** (a) `packets-verified` runs the completeness checker over a diff (up to 120 s in `sync.mjs`) for each open item every pass: cache by head SHA or E3 (60 s) breaks. (b) The sweep's hub window is 60 jobs. (c) GitHub rate limits are only "capped". (d) "Merged and ci-green" for a squash merge must read check-runs of the PR head, not the merge commit, or `ci-green` stays unknown | `sync.mjs:105-137`; `hub-jobs.mjs:339` | Spec the cache key and paging |
| m1 | m | `evidence.mjs`: `--limit 500` truncates (715 real); it reads the working-tree `.forge` although its header says origin/develop (20 items here vs 19 in `status.json`, because `factory-board` is branch-only: G8 shows up in the instrument itself); `unmet()` hard-codes implement gates; `unresolvableEvidence.refs` is mislabelled (counts all refs); `unreviewedWithItem` is tautological. Re-run with a bounded date window and paging | `evidence.mjs:16,49,31` | Fix before it becomes the A1 instrument |
| m2 | m | ROADMAP W9 and SPEC section 7 "fix the contradictory doc line": already fixed | `docs/pipeline/README.md:9` | Delete |
| m3 | m | `enforceFrom` waiver `no-factory:` plus "any changed state.json counts as routed" (`check-routing.mjs:39`): a PR that touches an unrelated item's state file passes | `check-routing.mjs:35-42` | Link must match branch or PR; drop the `changed.has` shortcut when the factory owns linking |
| m4 | m | 7 of 15 "finished items stuck at Implement" (coordinator) vs 7 of 13 merged-linked in data; the 15 is not reproducible | `evidence.json` | Use 7 of 13 |
| m5 | m | `status.json` `usage` field name and "week" wording in ROADMAP section 5 | | wording |
| m6 | m | S4 (promote to verified release, 38 to 56 min) has no target while BASELINE headings call 15 minutes "release" | BASELINE table heading | Pick a target or relabel |
| m7 | m | `factory.mjs` is the CLI hot spot for W3, W5, W6, W7 (`board|actions|ask|answer|attest`): one writer per file set is not met | ROADMAP wave 3 | Split command modules |
| m8 | m | Dispatcher default `N=3` parallel jobs with "one per item" and one lane per packet: no per-file-set lock mentioned for worktrees | SPEC 2.5 | Reuse the existing lock |
| m9 | m | Principle 3 says "nobody types a gate", but `gate` and `advance` stay in the CLI with no rule against hand records; 2 hand-typed gates exist | `evidence.json` `bySource.hand` | Hand records allowed only with `--manual` and surfaced |

---

## 4. Acceptance criteria (SPEC section 3)

| ID | Instrument OK? | Problem | Sev |
|---|---|---|---|
| A1 | Circular: same `evidence.mjs` rule as the planner | 0 is also reached by never observing the gate (unobserved is not counted). Pair with A2 | M (new) |
| A2 | Yes, best criterion | Conflicts with gate satisfaction for 6 of 13 (M1) | M |
| A3 | Yes | Define head vs merge commit | m |
| A4 | Tautological after orphan creation (every merged product PR gets an item by construction) | Measure items created **before** merge (prospective routing) and report the 43% baseline (13 of 30) | M |
| A5 | Gameable | Reaches 0 by labelling `abandoned` or `derived`; require the `claude-verified` share and a sampled audit. Only 4 of 17 are mappable by text today | M |
| A6 | No | See M7 | M |
| A7 | Vacuous at default | "0 above L2" while default ceiling is L2 | m |
| R1, R2 | Yes | Good; R2 needs the grandfather rule | m |
| R3 | Circular | "covered paths" definition is the implementation | M (B4) |
| R4 | Weak | M6 | M |
| R5, R6 | Yes | R5 needs a definition of "derivation error" vs owner invalidation | m |
| U1 to U4 | Yes | Fine; U4 should list the usage proxy (M4) | m |
| E1 | Gameable | M3 | M |
| E2, E3 | Yes | E3 total task time must stay under 5 min with watchdog 150 s self-stop plus sweep 40 s plus conductor | m |
| E4 | OK | No target is honest | - |
| S1, S2 | Yes | Baseline sources disagree (280/400 n=4 vs 238/432 n=100); S2 target 900 s vs 930 s now is a 3% change | m |
| S3 | Undefined | "Impact-scoped local run" does not exist in `prepush.sh` (13 fixed steps); owned by another thread | M (M11) |
| T1 to T4 | Yes | T3 "no missed obvious move" is subjective; give a rule | m |

**5 min / 15 min / 90%:** the 5 min dev target has no deliverable in this SPEC (S3 depends on an undefined impact-scoped run). The 15 min target is met in median today (467 to 516 s) and is a p90 question (929 to 930 s vs 900 s). 90% is honest in GAP-ANALYSIS, hidden in SPEC (M7).

---

## 5. ROADMAP

| Check | Finding (severity) |
|---|---|
| Dependency errors (M) | W4 (A5) needs item links from W3 for orphans; W11 depends on W6 though L1 does not (M9); W8 touch log after W7 board (baseline too late); W5 needs `attest` semantics from B3 before it is built |
| Missing packets (M) | auto-action executor and allow-list; installer, heartbeat and off-PC watch; implement actor and patch-apply; state migration and validator change; `thread-census` (or cut); coverage ratchet criterion work |
| Unsafe parallelism (m) | Wave 3 W5, W6, W7 all edit `factory.mjs` and the action schema; wave 1 W1 edits `prepush.sh` while the CI-speed thread also edits it (acknowledged in risks, no merge order given) |
| Cut or defer (m) | W9 router, W10 learning loop, W13 (L4, L5), touch-chip taxonomy until W11 has one week of data; keep W1 to W5, W6 only after Q2 and a funded transport |
| Timing (B1) | P0 must leave wave 1 (B1). Critical path "8 to 10 days" assumes builders in every wave and weekly usage reset on 9 Dec while hub lanes show 96% |

---

## 6. Minimum changes before the owner reviews

1. **B1:** take P0 out of the roadmap; bump `enforceFrom` today; decide whether CI-side auto-start turns routing into a warning.
2. **B2:** add the implementation actor (action kind, patch apply, push, PR, verifier) or state the autonomy ends at planning.
3. **B3:** attestations written only by the dispatcher from a request-bound result; L3 guard excludes risky-list paths without an Opus attestation, gate and CI paths, and non-owner authors.
4. **B4:** one place for state: choose statuses/check-runs keyed by SHA or specify writers, branches, PR path and the `validateStage` change; remove the "never committed" contradictions.
5. Resolve M1, M2, M3, M7, M8 in the spec text (cheap) and M4, M5, M6, M9 in the roadmap.
6. Fix `evidence.mjs` paging and report the product-only baseline (13 of 30) in A4; replace A4 with prospective routing.
7. Cut W9, W10, W13 from the first release and mark L4/L5 as future.
