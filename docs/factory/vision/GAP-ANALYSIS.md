# Factory gap analysis (2026-12-07)

Evidence-backed audit of the factory as it runs today (revision 2: corrected after the independent evaluator, [reviews/evaluator-r1.md](reviews/evaluator-r1.md)). Extends `docs/factory/GAP-LIST.md` (6 Dec, initialisation scope) instead of replacing it; this file adds status per mechanism, the numbers from real data, and the architecture-level causes. Every number comes from `docs/factory/vision/evidence.mjs` (output in `evidence.json`, read-only, re-runnable) or from a file named in the row. "Unknown" means not observed, never guessed.

Status words: **Verified** (ran on real data, result seen), **Built** (code and offline tests exist, not shown on real data), **Partial**, **Missing**, **Unsupported** (a real constraint, evidence given).

## 1. The verdict in five lines

1. The parts exist and are good: state machine, ledger, hub sweep, watchdog, decision app, evidence report, matrix, prototype pipeline. The factory does not run itself because **every stage move waits for someone to type a command**, while the truth it needs already sits in git, GitHub and the hub.
2. Result on real data (origin/develop, 7 Dec): all 19 work items sit at *implement*. 13 of them have a merged PR. 7 have every required gate met; 4 more merged with a failed prepush and 2 with no gates at all, so they could never be advanced even by a perfect tool. **Zero items have ever reached review, merge or done.**
3. Facts are typed in, not observed: 0 `ci-green` gates exist, 0 hub jobs are accepted (17 of 17 swept jobs are `unreviewed`; the item field is null by construction), 12 of 12 failed gates record only a commit, and 42 of 54 evidence references are a label (`prepush:80b5a90`) that points at nothing. `prepush.sh` also records a pass for a `--skip-tests` run.
4. The human is the integration bus. nachi's open load today: 7 blocked threads, 10 review-ready threads, 127 backlog items "built, awaiting live check", 17 hub jobs, 7 stuck items. No deterministic process turns these into one queue, and "Ask Claude" has no transport.
5. Nothing found makes the target unreachable. Two limits are real and are written into the spec instead of being hidden: cloud threads cannot be seen from the PC, and a script cannot read nachi's interactive usage quota ahead of time.

## 2. Baseline numbers (the "before")

| Measure | Value now | Source |
|---|---|---|
| Work items on origin/develop | 19, all at implement (the factory board item exists only on a branch: the sweep and `evidence.mjs` read develop only) | `evidence.json` items |
| Items with every gate met but not advanced | 7 (`fix-bbpath-reader-race`, `localci-timeout-l1`, `ops-lint-windows-1796587639`, `ops-r4a-keeper-caller`, `ops-r4b-live-reader`, `ops-r4b-mark-cli`, `ops-r4b-policy-keeper`) | same |
| Items whose PR is already merged, stage still implement | 13 (of those, latest prepush: 7 pass, 4 fail, 2 none) | same |
| Items with empty links (a reconciler cannot see their PR) | 4 (`blackbox-wizard-popup`, `charts-engine-hardening`, `import-popup`, `investigation-timeline`) | same |
| Merged PRs since 6 Dec with a work item | 13 of 81 (3 dependabot). **Product-code PRs only: 13 of 30 (43%)**, and all 13 had their item created before the merge | `gh pr list --json files`, `isProductFile` |
| Gate records on develop | 54: 21 recorded by prepush, 21 by sync, 12 backfilled from prose, 0 by hand, **0 for review or merge** | `evidence.json` gates |
| Failed gate records that name the failing step | 0 of 12 | same |
| Evidence references that point at an artifact | 12 of 54 (42 are `<kind>:<sha7>` labels) | same |
| `advance` called by any tool | 0 callers (grep of `tools/factory`, `tools/ci/prepush.sh`) | code |
| Hub jobs accepted into the ledger | 0 of 17 swept; 27 job ids appear in develop commit text, only 4 of the 17 unreviewed ones among them. The sweep reads the newest 60 jobs per pass | `evidence.json` hub, `hub-jobs.mjs` |
| Repo ledger rows | 12 (all from building the factory); fields never observed: cost 12/12, Claude verify minutes 12/12 | `ledger report` |
| Bookkeeping commits on develop since 20 Nov | 27 to 29 of 1902 (`factory: ...`, about 1.5%): churn is real but small, so it is not a reason by itself to change where state lives | git log |
| Decision rounds answered by the owner | 0 (no `.forge/*/decisions/` folder exists) | file system |
| Real routine-touch baseline | **unobservable**: nothing records which of nachi's messages were routine. A sample of his first 8 chat messages in the project (19 Nov, morning): 5 were nudges ("continue any pending work", "keep working in parallel", "any code or review pending", "can you start multiple threads"). n=8, a hint, not a baseline | project chat |
| Usage | hub Claude lanes 84% (5 h), 96% (7 d), reading from `status.json`; equals nachi's own quota: unverified | `status.json` |

Speed, from `docs/ci/GATE-SPEEDS.md` and `docs/factory/BASELINE.md` (not re-measured here): PR fast gate median 280 s, p90 400 s (target about 300 s: p90 misses); full CI median 467 s, p90 929 s (target 900 s: p90 narrowly misses); local pre-push with Go steps 8 to 10 minutes (misses the 5 minute dev target every time); nightly e2e 22 min; promotion to verified release 38 to 56 min. BASELINE (n=4: 280/400 s) and GATE-SPEEDS (n=100: 238/432 s) disagree on the PR fast gate; the 100-run figure is the baseline. The thread "Cut all test and review gates to 15 min" owns these numbers; this analysis only adds acceptance criteria (SPEC section 3) and does not repeat its work.

## 3. Mechanism by mechanism

| # | Mechanism | Path | Status | What real data shows | Gap |
|---|---|---|---|---|---|
| 1 | Work-item state machine and CLI | `tools/factory/factory.mjs`, `lib/state.mjs`, `stages.json` | **Verified** (20 real items, `validate` in pre-push and CI) | The model is sound. Stages are a pointer that a human moves | No process advances it. A gate's `rev` is stored but never compared with the branch head, so a pass for an old commit still counts. Four items have no links |
| 2 | Routing check + auto-start | `check-routing.mjs`, `auto-start.mjs`, `routing.json` | **Verified** (dry run 7 Dec on 4 open PR heads: pass) | Fails from 2026-12-08 | CI runs `check-routing` but never `auto-start` (only `prepush.sh:290` does). A product-code PR that skips local pre-push (cloud thread, `--no-verify`) has no item and fails the fast gate tomorrow. Coordinator told at 16:47 UTC |
| 3 | Auto-gates (`sync`) | `tools/factory/sync.mjs` | **Partial** | prepush and packets-verified are recorded (42 gates). `fidelity-gate` and `ci-green` are coded; `ci-green` has 0 records because GitHub Actions cannot commit to a PR branch and nobody runs `sync --ci` | Level-triggered recording is missing. Failure reason is not captured (step, log tail, duration). Evidence is a label |
| 4 | Delegation ledger | `docs/factory/ledger.jsonl`, `lib/ledger.mjs`, `ledger-hub.mjs` | **Verified** for validate/report; **Partial** for use | 12 rows, 0 with cost, 0 with Claude verify effort. Report cannot say cost per accepted task | Acceptance is manual (`ledger-hub.mjs --outcome`). Job-to-PR link does not exist as a field; job ids live in free commit text |
| 5 | Hub sweep, `status.json`, queue | `tools/factory/sweep/*`, `queue.mjs` | **Verified** (file refreshed 20:40 local today) | Sees 17 finished hub jobs, 19 open items, usage | Writes `unreviewed` only. `queue` lists work but nothing consumes it: no process picks the next item |
| 6 | Watchdog | `tools/factory/watchdog/*`, task `Unravis-FactoryWatchdog` | **Verified** (log every 10 min; today 4 dead-records, 0 open episodes, 0 unknown) | Recovery allow-list has two actions (restart housekeeping task, start hub). Escalation file is written for a reader | **Unsupported** to see cloud threads (section 5). Nothing reads `escalation.json` automatically; it needs a Claude session |
| 7 | Decision app | `tools/decisions/*` | **Built**, headless-tested on a copy of a real item | Zero real rounds. Answers do not trigger anything: "the agent, not the app, records the gate" | First real use is the round attached to this work. No inbox ties rounds to the board |
| 8 | Profiles and stale check | `docs/factory/profiles/`, `profile-stale.mjs` | **Built** | Not re-audited here | Unknown. No router consumes them |
| 9 | Impact matrix + ratchet | `tools/factory/matrix/*` | **Built**, run on real data 6 Dec | 99 specs cited by no backlog item are baselined | Not re-audited; area-level (a journey is an area, a state is a screen id) |
| 10 | Evidence report | `tools/factory/evidence/*` | **Partial** | Built from 2 of 8 shards; no screenshots of passing tests (`E2E_EVIDENCE=1` never used in CI) | Not on any gate; nobody opens it |
| 11 | Prototype pipeline + build-fidelity gate | `docs/prototypes/PIPELINE.md`, `tools/prototypes/*` | **Verified** as process | 136 review files; 1 screen registered at fidelity at 6 Dec (not re-counted) | Process is a document read by a human-driven session. Gate results are not attached to the item (`goldfish-review`, `fidelity-gate`, `owner-approved` are hand-recorded) |
| 12 | Model and effort policy | `docs/ci/MODEL-EFFORT-POLICY.md` | **Built** as policy | The 6 Dec contradiction in `docs/pipeline/README.md` is already fixed (evaluator check) | No router code; ledger has 12 hand-made rows, too few to route on |
| 13 | Operator board | `docs/prototypes/factory-board/` | **Prototype only** (v2) | Reads a captured snapshot | No collector, server, request channel or dispatcher exists. 0 buttons do anything |
| 14 | The conductor: a loop that plans next actions | none | **Missing** | `queue.mjs` and `status.json` are two thirds of it | Single biggest gap (section 4) |
| 15 | Back channel from the board to Claude | none | **Missing** | v2 PLAN.md names a dispatcher but no way to start Claude | See section 5, "transport" |
| 16 | Human-touch measurement | none | **Missing** | Without it "90% less coordination" is not testable | Instrument first, then the target |
| 17 | Learning loop (retro to checks) | `convo-retro` skill, KNOWN-CONFUSIONS | **Missing** as a pipe | Findings live in prose | Not part of the conductor yet |

## 4. Architecture challenges (root causes, not features)

Ranked by how much of nachi's effort each removes.

1. **Push, not pull.** Every mechanism waits to be called. `advance`, `sync --ci`, `ledger-hub --outcome`, `gate goldfish-review` are all commands somebody remembers to run. The facts they record are already observable. A level-triggered reconciler (read the world, derive state, act on the difference) removes the whole class. This is a standard control-plane design (Kubernetes controllers, GitOps reconcilers); here it is a 10-minute pass inside the existing scheduled task, not a new service.
2. **Two kinds of gate are mixed.** *Observed* gates (prepush result, packets verified, CI green, PR merged, hub job outcome, fidelity gate) are facts a script can read. *Attested* gates (goldfish-review, merge-sentinel, owner-approved, spec-complete, plan-complete) are judgments. Today both are typed by hand. Observed gates must be derived; attested gates must be written by the judging job itself, with the artifact it produced.
3. **Evidence is a label.** A gate needs a resolvable artifact (a file, a check-run URL, a log slice), and a failure needs its reason. Without that a failed gate cannot be diagnosed except by a person, which is why failures turn into chat.
4. **No single inbox.** nachi's attention items come from six places (decision rounds, blocked threads, review-ready threads, live checks, hub jobs, stuck items). One typed action list, rendered on the board and by CLI, replaces the six.
5. **No actor for judgment stages.** Spec, plan, review, diagnosis need Claude. Nothing launches Claude from the factory, so those stages wait for a thread or for nachi. The dispatcher with a usage guard and one fixed transport is the missing actor.
6. **The factory sees 43% of the product work.** 13 of 30 merged product-code PRs since 6 Dec had an item (all created before merge, so routing works where it was applied). The other 17 bypassed every gate and every metric. Fix by seeing PRs as facts (the conductor counts and surfaces every merged product PR whose item is missing) instead of relying on discipline.
7. **Per-PR facts do not belong in committed state.** Every gate write is a commit to a PR branch (27 to 29 in 17 days), develop requires a PR through `fast-build`, and a conductor commit can race a builder's branch. A per-PR fact keyed by head SHA (a GitHub commit status) is bound to the revision automatically; the committed state file keeps intent and pre-PR attestations.
8. **Blind spots are not first-class.** Cloud threads, interactive usage, hub cost, first-prototype acceptance, feedback rounds, idea-to-merge time are all unobservable and nothing on any screen says so.
9. **Duplicate sources of truth.** Backlog (`docs/BACKLOG.md`, 604 ready items), `.forge` state, `.forge/*/progress.md` prose, thread titles, `status.json`. Rule for the spec: one owner per fact; the board only reads.
10. **Targets without instruments.** 5 and 15 minutes are tracked by hand-pasted tables. Per-step timing from pre-push (and a failure reason) comes free once the gate result is a structured file.

11. **Gates can be unsatisfiable.** 6 of 13 merged items have a failed or missing prepush; an `advance` rule alone cannot move them. A merged PR needs a separate terminal (`done` with the unmet gates listed). A cloud-thread PR has no local prepush at all.
12. **`prepush` passes on skipped steps.** `tools/ci/prepush.sh:301` records pass when a `--skip-tests` run has no failures; a derived gate must require every step `ok`.
13. **Readers see only develop.** The sweep reads work items from `origin/develop`; an item on an open PR branch is invisible. The hub window is the newest 60 jobs per pass.
14. **Advisory red is invisible.** `ci-green` reads the required check `fast-build` only; UI audit (red since 26 Nov) and nightly e2e never show on an item.
15. **Nothing implements.** `delegate` and `hub-delegate` are skills run by a Claude session; a plain-code loop cannot call them, so a factory that only plans stops at the plan. The hub-job script lives in `~/.claude/skills`, outside git and CI.
16. **Attestation provenance.** Review, spec and plan results derived from files inside a PR branch can be written by the builder; routing's `changed.has(path)` shortcut lets any PR that touches an unrelated state file pass.

## 5. Constraints established with evidence

| Constraint | Evidence | Consequence in the spec |
|---|---|---|
| **Cloud project threads are invisible to any script on the PC.** | `GAP-LIST.md` search (6 Dec, no API found); watchdog reads local sessions only; `list_threads` exists only as a tool inside a Claude session. 100 threads, 7 blocked, 10 review-ready were readable today only because this session called it | Cloud awareness is a by-product: any session that is awake writes a one-line census into the board's source file. The board shows "cloud threads: last seen <time>" and never a guessed count. A scheduled AI call only to look at threads is rejected |
| **Remaining interactive quota cannot be read ahead of time by a script.** | transcript marker appears after the fact; hub `/api/usage` covers hub Claude runners only | The dispatcher uses the hub percentage as the guard and the reset marker; the board states the proxy |
| **Hub reports tokens, not price; tokens on about a third of jobs.** | `GAP-LIST.md`, ledger rows | Cost is estimated (tokens times a dated price table) and labelled; the efficiency score uses tokens and minutes first |
| **A script cannot start an interactive Claude app session.** | no CLI for the desktop app was found; project coordinator `start_session` is a tool for Claude sessions | Transport for "Ask Claude" is one of three real options (section 6). Decision Q2 |
| **GitHub Actions cannot commit gate records to a PR branch.** | `tools/factory/README.md` | Observed gates are derived from check-runs at read time, so nothing needs to be committed |
| **Headless Claude (`claude -p`, Agent SDK) cannot ask questions and bills from a separate monthly Agent SDK credit from 15 Jun 2026 on subscriptions (vendor docs; not verified on this account).** | [Claude Code headless docs](https://code.claude.com/docs/en/headless.md), [GitHub Actions docs](https://code.claude.com/docs/en/github-actions) | A judgment job must be written to end in a result file or a `needs` question, never wait. Transport cost is a decision |

## 6. Unobservable today (instrument first, then target)

First-prototype acceptance; human feedback rounds per item; routine touches per week; Claude verify minutes and tokens; hub price; idea-to-merge time (state files carry no stage timestamps for real moves except from 6 Dec); cloud thread stalls; interactive quota ahead of time. SPEC section 4 names the instrument for each.

## 7. Where the ambition meets a real limit

| Ambition | Real limit | Best supported alternative |
|---|---|---|
| "At least 90% less routine coordination" | Not measurable today (no baseline). 127 live checks may need nachi's hands on a real server | Count touches from day one; 90% is judged against the first 7 days of measurement. Live checks split into "Claude can run read-only" and "needs your hands", decision Q1 |
| Dev tests 5 min | Local pre-push with Go steps is 8 to 10 min; GitHub PR gate median 280 s, p90 400 s | Impact-scoped local run as the dev loop (scope defined by the existing impact map), full pre-push stays as the push gate; owned by the CI-speed thread. Acceptance: p90, not median |
| Full release CI 15 min | median 467 s, p90 929 s; promote-to-verified 38 to 56 min | p90 under 900 s; promote path is owned by the CI-speed thread |
| Factory sees every thread | Cloud threads invisible | By-product census with an honest "last seen" |

## 8. Things deliberately not found (checked, not a gap)

- State schema, lock, exit codes, backfill: sound and tested; keep as is.
- Watchdog false positives: none seen (14 subjects 6 Dec, 0 unknown today).
- Prototype pipeline completeness: all steps exist; only the attachment of results to the item is missing.

## Operator-surface gaps (added 2026-12-08, from nachi's review of the control centre prototype)

Validated by rendering the prototype v3 at 1920, 1440, 1024 and 390 wide and reading the code. All 12 findings were confirmed; the seven extra gaps (G1 to G7) are in `PROTOTYPE-ITERATION-BRIEF.md`.

| Finding | Evidence in v3 | Fixed in prototype v4 | Needs new infrastructure in production |
|---|---|---|---|
| Unused desktop space, oversized summary, navigation low | 40% of a 1920 screen empty; verdict plus tiles 230 px; tabs at y=690 | yes: top navigation, fluid three columns, five-cell strip | no |
| Work and evidence behind tabs | 19 items in collapsed groups; evidence tab only counts | yes: board visible, groups expanded, detail pane | no |
| Merged item shows "All checks passed" | `classify()` treats merged as done regardless of gates | yes: truth status; test forbids the wording | revision compare needs gate `rev` against head (W1, W3) |
| Hub usage shown as Claude quota, used to predict execution | header chip, drawer lines, proof row | yes: relabelled, predictions removed | the guard itself stays a proxy (Q5) |
| No conductor | manual Run buttons | shown as plan table, Today vs spec preview | conductor W3 |
| Approval lacks exact revision and review evidence | drawer said "look at the prototype" | yes: approval page with commit, build hash, evidence, screenshots | approval view and attestation (W6, W7) |
| Counters inconsistent after approval | only the desk row changed | yes: one store, 13 consistency checks | same design in the board |
| Decision wizard incomplete | static drawer; R1 still shown pending | yes: Decisions page with real R1 answers | rounds reader W12 |
| Requests, approvals not persistent | in-memory arrays | prototype saves to the browser and says so | request store W7, W8 |
| Jobs not traceable to items | "Unknown" everywhere | honest "not linked" plus labelled design preview | `Hub-Job` trailer W4 |
| Evidence lacks diagnostics, screenshots, revision awareness | 8 counters | yes for the prototype's own screens (coverage matrix); diagnostics shown as "not recorded" | `gate-result.json` W1; build coverage step |
| Thread health, recovery, efficiency, learning not observable | sources and counts only | threads, recovery log, efficiency page with honest empty trends | per-session records, touch log, snapshots (W5) |

Limit stated plainly: with the real data the board can never show "Verified" today, because no head revision is captured; every merged item reads "merged, not verified". That is the truthful result, not a defect of the page.
