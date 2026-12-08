# R2 triage D-1010 (BL-1010 central pull)

Fixer for `.forge/bl-1010-central-pull/` (context.md, decisions.md, plan.md, packets/P-01 to P-22). Nothing was built, committed or tested; only read-only greps and file reads were run on this tree. SHARED-RULES (R1, R1b, R2, R3) was applied as final. Inputs: R2-adversarial.md (R2A-*), R2-newbie.md (R2N-*).

## Adversarial findings

| id | verdict | file | one line |
|---|---|---|---|
| R2A-06 | FIXED | plan.md, P-06, P-15, P-21 | The unordered pairs named for this item now have an edge: `servers.go` (P-06 depends on P-01), `servers.ts` (P-15 depends on P-19), `CENTRAL-PULL-FOOTPRINT.md` (P-21 depends on P-05); `entrypoints.json` and `BACKEND-ONLY.md` are handled under R2A-31. |
| R2A-08 | FIXED | P-12 | Eval 5 now names the 11 concurrency tests (7 in `internal/remote/keep`, 4 in `internal/server`) and counts passes with `-v`; it can no longer pass on a pattern that matches nothing. |
| R2A-21 | MOVED | state.json | Not done: `factory gate` records a gate only on the current stage, and the stage is `prototype`; recording `spec-complete` and `plan-complete` under their own stages needs `advance`, which needs the prototype gates (`owner-approved`). Hand-editing `state.json` would record gates that are not true. See "Open for the coordinator". |
| R2A-22 | FIXED | P-09 | Eval 4 uses an anchored `-run '^(...)$'` with the 11 names written out; the four existing `TestKeeper*` tests no longer match. |
| R2A-23 | FIXED | P-18 | Eval 5 now checks the real cap code: `git diff --name-only $BASE..HEAD` over `internal/server/tracing.go`, `tracing_audit.go`, `web/src/lib/tracing/sources.ts`, `appState.svelte.ts`, `types.ts` prints 0, and `MAX_EXPLICIT_SOURCES = 8` is found once (checked: it is 1 today). The Must-not line names the real files. |
| R2A-30 | FIXED | P-13, P-14, plan.md | Followed the FINAL lane K row, not the review's wording: P-13 waits for BL-1006 P-02 (`sources_import.go`), P-14 for BL-1007 P-03 (`matrix.go`, `matrix_test.go`, `drift_test.go`). P-13 no longer claims a place behind BL-1007 P-03; no BL-1010 packet claims to be FIRST. |
| R2A-31 | FIXED | P-09, P-14, P-22, P-15, plan.md | R1b applied: P-09, P-14, P-22 only add lines to `parity-routes.txt`, `entrypoints.json` and `BACKEND-ONLY.md`, so P-09 no longer waits for BL-1009's last screen packet, and the false edges P-13 -> P-09 and P-09 -> P-14 are gone (P-14 moves to W1 step 3, P-22 to step 4, P-15 and P-20 to step 5, P-18 to step 6). P-15 flips existing entries, so it is named a lane U packet (after BL-1009 P-18). |
| R2A-33 | FIXED | P-02, plan.md | P-02 says it is last before BL-1009 P-17 in lane D (BL-1009 P-14 -> P-02 -> P-17) and that P-17 starts after it merges; plan.md lanes, edges and contract paragraph say the same. |
| R2A-34 | FIXED | P-02, plan.md | BL-1010 side: P-02 names BL-1009 P-17 as its successor. The fixed fragment-writer list in P-17 is BL-1009's side. |
| R2A-35 | FIXED | P-06, plan.md | P-06 `## Depends on` is now P-01 (`servers.go` order); plan table and edges agree. BL-1006 P-02's side is below. |
| R2A-36 | FIXED | P-15, plan.md | P-19 added to P-15 `## Depends on`, to the plan row and to the edge list (`P-19 -> P-15`). |
| R2A-03, 04, 05, 07, 09, 11, 12-ref, 16, 18, 19, 27, 29 | no action | none | The reviewer marked these VERIFIED for BL-1010; re-read after my edits: no cycle (P-01 -> P-06 -> BL-1006 P-02 -> P-13 -> P-14 -> P-22 is a line; P-02 -> BL-1009 P-17 has no way back). |

## Newbie findings

| id | verdict | file | one line |
|---|---|---|---|
| R2N-01 | FIXED | decisions.md | Every D-n ends with "If you do not answer: ..." in plain words (what is built or held); the header says "type `BL-1010 D-2 A` or `BL-1010 all recommended`". |
| R2N-02 | FIXED | decisions.md | Every answer line reads "Your answer: ____ (type ... in chat)"; no message id or date; Forge clarify records the time. |
| R2N-06 | FIXED | decisions.md D-2 | Option A says that for each further server you ask the person who runs the Salt master to let account `rcagent` run commands there; Unravis cannot do it; until then that server cannot be copied. "You will need to:" line added. |
| R2N-09 | FIXED | decisions.md | "he", "the owner" and "What he sees" are gone; the file speaks to "you". |
| R2N-10 | FIXED | decisions.md | "Blocks:" lines state the plain effect first and put packet ids in brackets. File and line references (`registry.go:43`, `blackbox_host.go`, `serversTimeline.ts`, `BlackboxHostCard.svelte`) are removed from the questions. |
| R2N-11 | FIXED | decisions.md | "The requirements document" is defined once (R1, R3, R4, R8 explained). |
| R2N-14 | FIXED | decisions.md D-2 | `[unverified]` is replaced by "it has not been checked yet on binary files (I check it before building)". |
| R2N-22 | FIXED | decisions.md D-5, D-10 | D-5 is now two options (30 and 30, or 7 and 7) with the per-computer editable numbers stated as true in both cases; the "C" option is gone. D-10 keeps its id because P-09, P-15 and P-22 cite it; D-5 now says "the app asks you first (D-10)". |
| R2N-23 | FIXED | decisions.md D-8 | Rewritten as what the owner sees: low priority and a pause on scheduled copies, a changed command on a Live server, a security review first; C says what happens if nothing changes. No "grammar". |
| R2N-24 | FIXED | decisions.md D-1 | Now Kind: Confirm, one sentence, no A/B list; the two ruled-out options are inside the sentence. |
| R2N-25 | FIXED | decisions.md D-9 | Plain question, no file name; the step 9 card is described as "the card that shows host and network numbers". |
| R2N-26 | FIXED | decisions.md D-2 | `cmd.run`, `file.seek_read`, "binary safety" and "SYSTEM" replaced by "any program as the most powerful Windows account" and "a narrower command that only reads bytes of a file". |
| R2N-35 | FIXED | decisions.md D-3 | States the effect on screen: with 60 all 27 computers of the master fit on one saved server, with 20 they do not. |
| R2N-36 | FIXED | decisions.md | The header says this item only reads servers; D-2 says the permission change on the Salt master is made by its administrator, not by Unravis. |
| R2N-39 | FIXED | decisions.md | "BL-1011 meeting" and "Forge clarify" explained in the words box and the header. |
| R2N-40 | FIXED | context.md | Goal says "each server's Salt name (its minion id, for example `BG-SRV-UK-01`)"; "Your steps for the live proof" added to Done when (R2N-07 pattern). |
| Table rows 41-50 (Kind column) | FIXED | decisions.md | Each decision carries `Kind:` exactly as the table: Confirm D-1, D-3, D-6, D-7, D-9; Choice D-2 (needs your step), D-4, D-5, D-8, D-10. Confirm ones are one sentence. Choices are grouped first. |

## Own checks (not in the reviews)

| id | verdict | file | one line |
|---|---|---|---|
| OWN-1 | FIXED | P-01 | Eval 3 anchored (`-run '^(...)$'`): the prefix `TestServersListPullState` would also match tests P-09 and P-12 add later. |
| OWN-2 | FIXED | decisions.md D-8, P-12, P-11, P-20, plan.md | "If you do not answer" for D-8 was inconsistent: P-11 is not started while D-8 is open, but P-12 depended on it. Now written once: D-8 open means P-11 is not built and P-12 waits; D-8 A builds both; D-8 C builds P-12 without the low-priority call. P-20 notes P-11 only exists with D-8 A. |

Counts: FIXED 29 (R2A 10: R2A-06, 08, 22, 23, 30, 31, 33, 34, 35, 36; R2N 17: sixteen findings plus the Kind column; own checks 2), REJECTED 0, MOVED 1 (R2A-21). The no-action row (findings the reviewer marked VERIFIED) is not counted.

## Open for the coordinator

1. R2A-21, `state.json`: the six UI items cannot honestly show `spec-complete` and `plan-complete` under their own stages while the stage is `prototype` (the CLI records a gate on the current stage only, and `advance` needs the prototype gates). Options: leave as is (the gates sit under `prototype`, which is what `state.json` shows now) or change the stage model for grooming-only items. Needs a ruling; I did not hand-edit state.
2. Expected from other items' fixers (their side of cross-item edges):
   - BL-1009 P-17: `## Depends on` lists BL-1010 P-02 among the fixed fragment writers, and "merges after P-14 and P-16 and before BL-1010 P-02" becomes "after BL-1010 P-02" (SHARED-RULES R1 lane D ends BL-1009 P-14 -> BL-1010 P-02 -> BL-1009 P-17). BL-1009 plan.md lane D line (67) says the same.
   - BL-1006 P-02: `## Depends on` names BL-1010 P-01 and P-06 (P-06 now waits for P-01), drops "BL-1010 P-06 has no dependency of its own", and drops "FIRST in the lane" (R1 lane K puts it first only for `matrix.go` and `sources_import.go`; it waits for P-06). BL-1006 plan.md line 46-49 likewise.
   - BL-1007 P-03: waits for BL-1006 P-02 only (matrix lane), not for BL-1006 P-04 (entrypoints.json is append-only, R1b); plan.md line 47 "P-03 is FIRST" for `parity-routes.txt` goes. BL-1010 P-14 starts after BL-1007 P-03 is merged.
   - BL-1005 P-04: remove any "FIRST" claim for `parity-routes.txt`.
3. D-8 left open stops the scheduler (P-12) as well as the low-priority change; ask for the answer early (it is the one default whose absence holds core work). The security review (P-20) is the second gate on it.
4. The `docs/BACKLOG.md` lines in plan.md ("Backlog lines to add") are still for the caller.
5. P-04 and the BL-1011 round: the owner's prototype approval is still the only thing that opens P-15 to P-18.

## Final packet counts

BL-1010: 22 packets (P-01 to P-22), unchanged. No packet added or removed. Waves: W0 steps 1-2 (P-01 to P-05); W1 steps 1-6 (P-06, P-08, P-10, P-19; P-07, P-11, P-13; P-09, P-14, P-16, P-17; P-12, P-22; P-15, P-20; P-18); W2 (P-21). Changed steps: P-14 4 -> 3, P-22 5 -> 4, P-15 6 -> 5, P-20 6 -> 5, P-18 7 -> 6.
