# R1 triage F-1010 (BL-1010 central pull)

Fixer for `.forge/bl-1010-central-pull/` (context.md, decisions.md, spec.md, plan.md, packets/P-01 to P-22). Nothing was built, committed or run. Facts were checked by reading code. Shared rules R1 to R8 were applied as final.

Two review claims were partly wrong and were fixed the other way: ADV-04's primary fix (moving the matrix rows into P-13 fails `internal/clicore/cmdtree/parity_test.go:704`, which needs a command for every Human-Allow row), and CLU-24's "exit 7 for app not running" (the app-not-running exit already exists: `CodeAppNotRunning`, exit 3).

## Adversarial findings (ADV)

| id | verdict | where (file) | one line what changed or why rejected |
|---|---|---|---|
| ADV-02 | MOVED | BL-1009 P-17 (not mine) | The contract packet's scope belongs to BL-1009. BL-1010 now writes only a fragment (P-02) and names every generated file it changes with its generator command. |
| ADV-03 | FIXED | packets/P-14, P-22, plan.md lanes table | `drift_test.go` and `matrix_test.go` are in Write scope; P-14 adds one changing command (`servers pull`) and P-22 one (`servers keep-current`), each with the exact pinned count in its Eval. |
| ADV-04 | FIXED | packets/P-13, P-14, P-22 | Used the review's alternative: P-13 calls `RunServersWrite` directly (no matrix row needed), and P-14 and P-22 own the matrix rows, the parity flips and the entrypoints. Primary fix rejected (see above). |
| ADV-05 | FIXED | packets/P-09, P-14, P-22 | P-09 writes `ui-only <reason>` rows; P-14 and P-22 flip them to `cli` in the same packet that adds the op to `clicap`; the parity test is named and counted. |
| ADV-06 | FIXED | plan.md "Merge lanes", packets Depends on | Lane places (K, D, U) and the in-item shared-file order table are written; each packet's Depends on states its place. |
| ADV-07 | FIXED | packets/P-02, plan.md, spec.md REQ-054 | Only BL-1009 P-17 bumps the contract (R2); P-02 writes `docs/mcp/contract-fragments/BL-1010-P-02.md` and does not touch `contract.go` or the changelog. |
| ADV-08 | FIXED | all packets, plan.md "Eval conventions" | Every created test is counted with `-v ... grep -c '^--- PASS: '` and an expected N; subtests use `grep -c -- '--- PASS: Test/'`. |
| ADV-09 | FIXED | packets/P-01, P-09, P-14 | Eval names point to tests that exist or that the packet itself creates (parity test names corrected to the real `parity_routes_test.go`, `cmdtree/parity_test.go`). |
| ADV-11 | FIXED | packets/P-15, P-16, P-17, P-18 | Playwright runs as `cd tools/e2e && npx playwright test specs/<file>`; web unit tests as `node web/tests/<file>`. |
| ADV-16 | FIXED | packets/P-02, spec.md REQ-054, plan.md | Additive fields need no bump (changelog lines 5 and 49); no `ContractVersion` change in BL-1010. |
| ADV-17 | FIXED | decisions.md | Every "Blocks:" line now names real packet ids (P-07, P-09, P-11, P-12, P-15 to P-20, P-22); plan.md has a decision-to-packet table. |
| ADV-18 | FIXED | packets/P-18 | The batch reader is BL-1009 P-15 (planner) and P-16 (doors); P-18 only calls them and stops if P-16 is not merged. |
| ADV-20 | FIXED | spec.md REQ-037, REQ-080, packets/P-08, P-12, decisions.md D-5 | Trim now uses a ledger of when the server stopped listing a file (outside the pulled folder), not the file's own mtime. First sight deletes nothing. |
| ADV-21 | FIXED | packets/P-06, P-13 | The actor is derived on the server from the route, never from a client header (`TestNoActorHeaderHonoured`). BL-1006 P-02's header rule conflicts: its groomer must drop it (same file `sources_import.go`, lane K). |
| ADV-22 | FIXED | packets/P-21 | FAIL row count must be 0, at least 5 PASS, other rows SKIPPED with a reason, and a single `Owner go: <UTC time>` line that quotes the owner's message time. |
| ADV-23 | FIXED | packets/P-21 | Data rule for the live record (ids, counts, times, names already on screen; no address, label, token or password) and evals 6 and 7 enforce it by grep. |
| ADV-27 | FIXED | packets/P-18, P-17 | Greps that were already true now check a changed value or a count that is 0 before the packet. |
| ADV-38 | FIXED | spec.md REQ-023, REQ-037 | Path qualified as `internal/remote/pull/prune.go`. |

## Clumsy-user findings (CLU)

| id | verdict | where (file) | one line what changed or why rejected |
|---|---|---|---|
| CLU-01 | FIXED | spec.md REQ-080, packets/P-08, P-12 | No trim when the list is empty or unreadable, none when it would remove over half, audit line before any removal; `trimNote` `plan-unreliable`. |
| CLU-02 | FIXED | spec.md REQ-081, decisions.md D-10 (new), packets/P-09, P-15, P-22 | Lowering the window shows files and GB to be removed and needs a confirm (409 `needs-confirm`; CLI without `--yes`). |
| CLU-04 | FIXED | spec.md REQ-082, packets/P-12 | A run is skipped (`low-disk`) when the drive would have under 5 GiB free; D-5 cost note gives the total. |
| CLU-05 | FIXED | spec.md REQ-083, packets/P-09, P-15 | Switching on shows a first-copy hours estimate and how many computers are ahead (`estimate`). |
| CLU-06 | FIXED | spec.md REQ-084, packets/P-12, P-15 | After 3 refusals in a row the choice pauses with a plain reason until the owner saves again. |
| CLU-07 | FIXED | spec.md REQ-085, packets/P-07, P-12 | Exclusive lock file in the stable folder (refreshed, taken over after 2 minutes); "Already copying this computer". |
| CLU-08 | FIXED | spec.md REQ-086, packets/P-01, P-03, P-17 | A log counts as pulled only if `pull-record.json` names it with its size (`computer.pulled`); others are not filed under the computer. |
| CLU-09 | FIXED | spec.md REQ-087, packets/P-18, decisions.md D-7 | Confirm says entries (not files) go, that entries cannot return, and how many saved cases use a copy by name. |
| CLU-18 | FIXED | spec.md REQ-088, packets/P-01 | A pulled copy is identifiable (`pullstate.ForBlackbox`, `IsRecorded`) so BL-1005 can say "Saved copy". The wording on the coverage screen is BL-1005's. |
| CLU-23 | FIXED | spec.md REQ-089, packets/P-09, P-22 | A refused value names the field, the range in plain units, and that nothing changed; CLI exits 2. |
| CLU-24 | FIXED | spec.md REQ-090, packets/P-22 | Both or neither of `--on` and `--off` exit 2. App not running is the existing exit 3 (the review's "exit 7" is wrong; exit 6 is `ExitStopped`). |
| CLU-25 | FIXED | spec.md REQ-091, packets/P-09, P-15 | Second "Pull now" shows "Already copying this computer"; the switch is disabled while its request is in flight. |
| CLU-26 | FIXED | spec.md REQ-092, packets/P-01 | A future `lastPullAt` reads "The clock on this PC looks wrong" and never `up-to-date`. |
| CLU-27 | FIXED | spec.md REQ-007, packets/P-07 | Numeric suffix on a clash; cleaned and cut at 80 characters for the folder part only. |
| CLU-28 | FIXED | spec.md REQ-093, packets/P-09, P-12, P-15 | Row says "Not copying: this computer is no longer in the saved list" (or key changed) with a way to switch off. |

## Newbie findings (NEW)

| id | verdict | where (file) | one line what changed or why rejected |
|---|---|---|---|
| NEW-01 | FIXED | decisions.md | All Blocks ids corrected to real packets (same as ADV-17). |
| NEW-04 | FIXED | decisions.md | Each decision has `Status: open` and `Owner answer: ____`; top of file says how to answer and what a packet does while it is open. |
| NEW-05 | FIXED | all 22 packets | Every packet opens with an "Item folder" line pointing to spec.md, decisions.md and context.md. |
| NEW-06 | FIXED | packets/P-21 | Step 4 first checks that the saved Blackbox name is exactly `BG-SRV-UK-01`; a name clash is a FAIL row, not a silent miss. |
| NEW-07 | FIXED | decisions.md, context.md | "Words used here" box defines pull, Salt, master, computer, UK-01, rc.84/85, RC Agent, BL-1011 round, the doors, recorder; context.md says what ACL means. |
| NEW-11 | FIXED | decisions.md D-2, D-3, D-4, D-8 | Rewritten in plain words (what `cmd.run` can do, what 20 computers means, what "only while the app is open" means, what low priority is). |
| NEW-19 | FIXED | plan.md | Waves are `W0`, `W1`, `W2` with `step n` inside; no `W1.U1` or `P-03a` style labels remain. |
| NEW-21 | MOVED | BRIEF.md (owner / brief author) | BL-1010 is not on the brief's owner-go list; plan.md keeps its "confirm with the owner" line. Not mine to edit. |
| NEW-23 | FIXED | spec.md REQ-063, packets/P-15 | Screen states are "Up to date", "Not caught up", "Paused, will carry on", "Failed", "Never pulled"; BL-1005's "Behind"/"Stopped" are not reused. |
| NEW-24 | FIXED | spec.md, decisions.md, context.md, packets/P-15 | "Computer" on screens and in prose; the switch is "Keep this computer up to date"; `keep-current` stays only as the command and field name. |
| NEW-37 | FIXED | plan.md "Eval conventions" | One section states where evals run (Git Bash from the repo root), what `$BASE` is and how counted passes work. |
| NEW-38 | FIXED | decisions.md D-1, D-6, D-7 | Options that were not real choices moved to a "Considered and ruled out" line. |
| NEW-47 | FIXED | packets/P-05, P-11 | Paths named in full (`.forge/bl-1010-central-pull/context.md`, `docs/research/rc-agent-grooming/research/G-central-pull-primary.md`); "follow-up" removed. |
| NEW-48 | FIXED | packets/P-15 to P-18 | Prototype approval is a repo check: `docs/prototypes/registry.json` has slug `servers-keep-current` and `docs/prototypes/contracts/servers-keep-current.md` exists; otherwise stop. |

Counts: 47 rows: FIXED 45, REJECTED 0, MOVED 2 (ADV-02, NEW-21). Two findings were fixed by a different route than proposed (ADV-04 primary fix, CLU-24 exit code).

## Gaps found while fixing (not in the reviews)

- `docs/ui/entrypoints.json` and `docs/ui/BACKEND-ONLY.md` are tested by `internal/server/entrypoints_test.go`: P-09, P-14, P-22 and P-15 now own their entries in order (plan.md shared-file table).
- `web/src/lib/servers.ts` `MAX_MACHINES = 20` also caps the screen: P-19 changes both it and `maxMinions`.
- P-09 lacked the `Keep` field of `ServersDeps` and a test file; P-12's scheduler test location was missing. Both added.

## Open for the owner

New or reshaped decisions in `.forge/bl-1010-central-pull/decisions.md`:

- D-10 (new): lowering the number of days deletes older copies on this PC, so should the app stop and ask first (recommended: yes).
- D-5 (reshaped): pull 30 days; delete a local file 30 days after the server stops listing it (about 60 days, about 3 GB per computer; my arithmetic, not measured).
- All of D-1 to D-10 are still `Status: open`. D-1 (prototype round) and D-2 (who widens the Salt permission) gate the screens and the live proof; the build of the backend does not wait.

For the caller: P-22 is a BL-1010 packet added after lane K was written; add it at the end of lane K after P-14. BL-1006 P-02 must drop its `X-Unravis-Door` header rule (ADV-21).

## Packet count per item

- BL-1010: 22 packets (P-01 to P-22), up from 21. One new packet: P-22 `cli-verb-keep-current` (split out of P-14 to keep it small). P-14 was renamed `cli-verbs-pull-and-rows`.
