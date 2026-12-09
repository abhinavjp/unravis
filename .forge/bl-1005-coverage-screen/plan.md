# BL-1005 plan

## Mode: detailed

Deciding factor: the work crosses five code areas that all read the same answer (shared coverage code, the MCP bridge, the file reader, the app server route, the web screen), changes a published tool output (Contract entry, three golden files), and has a cross-item edge (BL-1008). A compact plan would hide the order, and the order is the risk: the app server cannot import `internal/mcp` (cycle), so the shared code must move to a neutral package BEFORE anything else.

## How to read this plan

- Evals: run in Git Bash from the repository root. Go test evals use the counted form `go test <pkg> -run '^(A|B)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` and print N. "Only the write scope changed" evals use `git diff --name-only $BASE..HEAD | grep -vxF -e <path> ... | wc -l` and print 0. `$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message (SHARED-RULES R3). Playwright titles are `BL-1005: ...` (the e2e runner matches the id followed by a colon).
- Owner go: your answers D-1 to D-3 and the prototype approval are recorded in `decisions.md` (`Status: answered`; you answer in chat, Forge clarify writes it down). Assumption of this plan: no explicit go is needed to START coding P-01 to P-06 (they follow the BL-1001 order and the recommended options); the gates below say which merges wait for an answer. P-07 waits for P-02. P-08 to P-10 wait for the prototype approval line.
- Words: coverage, kinds of data (types), sign of life (heartbeat), steady and quiet kinds, "the doors" and rc numbers are defined in `decisions.md` ("Words used here").

## Names used by the packets

| Name | What |
|---|---|
| `internal/blackbox/coverage` | the new neutral package (leaf: imports neither `internal/mcp` nor `internal/server`) |
| `coverage.Judge`, `coverage.Detail`, `coverage.TypeOfGroup`, `coverage.ClockAhead`, `coverage.PulledThrough` | the shared functions every door and the route call |
| `blackbox-coverage` | the prototype id (BL-1011 round) |
| `docs/mcp/contract-fragments/BL-1005-P-02.md`, `...-P-03.md` | contract text, folded into the rc.84 bump by BL-1009 P-17 (SHARED-RULES R2) |
| `docs/blackbox/LIVE-CHECK-BL-1005.md` | live evidence file written by P-11 |

## Merge lanes (SHARED-RULES R1) used by this item

| Lane | Packets of this item, in order | Waits for |
|---|---|---|
| C coverage | P-01, P-01b, P-02, P-03, P-05, P-06 | nothing before P-01; BL-1008 P-06 and P-09 start after P-06 |
| D doors | P-02 (after BL-1004 P-02), P-03, P-06 (lists only; it edits no lane D file) | BL-1004 P-02 merged; BL-1009 P-17 (the one contract bump) starts after P-02 and P-03 are merged, because it folds their fragments |
| Append-only files (SHARED-RULES R1b, not a lane) | P-04 adds one row each to `parity-routes.txt`, `docs/ui/entrypoints.json` and `docs/ui/BACKEND-ONLY.md`; it waits for nobody, rebases on develop and keeps both sides on a conflict | nothing |
| U web screens (rc.85) | P-08, P-09, P-10 (P-10 edits existing lines of `entrypoints.json` and `BACKEND-ONLY.md`, so it is a lane U packet; P-04's one added row is not) | all BL-1004 lane-U packets, then BL-1006 starts after P-10 |

## Packet list

| Packet | What | Wave | Release | Risk | Builder |
|---|---|---|---|---|---|
| P-01 coverage-core | New package: types, group table, classes, judge, detail builder, saved-copy reader | W0 step 1 | rc.84 | medium | Sonnet medium |
| P-01b coverage-sql-retention-move | Move SQL verdict and retention into the package, unchanged | W0 step 2 | rc.84 | medium | Sonnet medium |
| P-02 coverage-mcp-door | MCP, CLI, Code mode use it; new fields, seven rows, contract fragment, goldens | W0 step 3 | rc.84 | high | Sonnet high |
| P-03 coverage-ops-reader | `ops coverage` and `ops_coverage` use it; saved copy and clock | W0 step 4 | rc.84 | medium | Sonnet medium |
| P-04 coverage-app-route | `POST /api/blackbox/{id}/coverage` for the web app; entrypoints, BACKEND-ONLY and parity rows | W0 step 4 | rc.84 | high | Sonnet high + security review |
| P-05 coverage-docs | COVERAGE-MATRIX, MCP.md, live-check cross reference | W0 step 5 | rc.84 | low | Haiku or Sonnet low |
| P-06 coverage-services-type | Tests that prove the `services` row (data side is BL-1008 P-06, SHARED-RULES R5) | W0 step 6 | rc.84 | low | Haiku or Sonnet low |
| P-07 coverage-prototype | Standalone prototype and real snapshot fixture for the BL-1011 round | W0 step 4 (no product code) | gates P-08..P-10 | low | Sonnet medium |
| P-08 coverage-ui-lib | `api.coverage`, shape check, words | W1 step 1 | rc.85 | low | Sonnet medium |
| P-09 coverage-ui-screen | The view, contract, state spec, refresh rule | W1 step 2 | rc.85 | medium | Sonnet high |
| P-10 coverage-ui-entrypoints | Button in status pop-up, link on charts page, reachability spec, entrypoint flip | W1 step 3 | rc.85 | medium | Sonnet medium |
| P-11 coverage-live-proof | Live reads, owner steps, evidence file (PR 1), tick (PR 2) | W2 | rc.85 | low | builder + owner |

Model note: Opus only for the security review of P-04 if the project rule "Opus reviews only high risk" calls for it (it is a read route with no secrets and no rights change, so a fresh Sonnet reviewer is enough; escalate if P-04 touches the scoped-bridge refusal).

## Dependency edges (real ones only)

```
P-01 -> P-01b -> P-02 -> P-03 -> P-05
                    \-> P-04
                    \-> P-07 (real fields)            [P-07 -> BL-1011 owner approval]
P-05 -> P-06 -> (BL-1008 P-06, lane C)
P-04, BL-1011 approval -> P-08 -> P-09 -> P-10
P-02, P-03, P-04, P-09, P-10 (P-06 and BL-1008 live for step 7) + owner steps -> P-11
P-02, P-03 -> BL-1009 P-17 (cross-item: the fragments they write are folded by P-17; P-06 writes no fragment)
```

Why each edge is real:
- P-01 -> P-01b: P-01b adds files to the package P-01 creates, and both rewrite `internal/mcp/blackbox_coverage.go` pieces.
- P-01b -> P-02: P-02 edits the same file and needs the SQL and retention adapters in their final place.
- P-02 -> P-03: both rewrite `internal/codemode/bindings/testdata/unravis.d.ts` and the Contract entry; sequential, not parallel (shared path).
- P-02 -> P-04: the agreement test compares the route to the MCP answer.
- P-03 and P-04 share no path and run in parallel.
- P-04 -> P-08: the screen needs a route.
- P-05 -> P-06 (lane C order) and P-06 -> BL-1008 P-06: this item owns the seven-kinds list and the `services` row (SHARED-RULES R5), so its row tests merge before the data side; P-06 does NOT wait for BL-1008.
- P-07 -> P-08: P-07 writes the snapshot fixture P-08 reads.
- Prototype approval -> P-08/09/10: build-fidelity gate, nothing buildable before.

Critical path: P-01, P-01b, P-02, P-04, P-08, P-09, P-10, P-11 (eight serial steps). W0 ends after P-04/P-03; if the owner approves the prototype late, the rc.85 target applies to the UI only, and the backend and doors (P-01..P-06) still ship in rc.84 and already fix the live finding for the CLI, MCP and agent.

## Waves

- W0, now (code and docs only), release rc.84 (backend and doors, SHARED-RULES R6): coding of every W0 packet may start now. MERGE GATES: none (the owner answered D-1 A and D-2 A on 2026-12-08, so P-02, P-03 and P-04 have no owner merge gate any more). P-07 starts after P-02. P-06 does not wait for BL-1008.
- W1, release rc.85 (needs the approved prototype), after the owner approves the prototype in the BL-1011 round (`decisions.md`, Prototype approval): P-08, P-09, P-10.
- W2, live, release rc.85: P-11 (PR 1 evidence, PR 2 tick; SHARED-RULES R7 and R8).

Packets of one wave that share a write path are SERIAL and carry a step label; they never run together: P-01b / P-02 (`internal/mcp/blackbox_coverage.go`), P-02 / P-03 (`unravis.d.ts`, goldens, capabilities), P-03 / P-05 (lane C docs). Steps: W0 step 1 P-01; step 2 P-01b; step 3 P-02; step 4 P-03, P-04, P-07 in parallel (disjoint paths, checked: P-04 writes `internal/server`, `docs/ui`, parity rows; P-03 writes `internal/clicore`, `ops`; P-07 writes prototype files); step 5 P-05; step 6 P-06. W1: P-08, P-09, P-10 serial.

## Cross-item collisions (must be handled by whoever merges second)

| Shared path | Other item | Rule |
|---|---|---|
| `docs/mcp/CHANGELOG.md`, `internal/mcp/contract.go` | BL-1009 P-17 (the one bump, SHARED-RULES R2) | This item never edits them: P-02 and P-03 write fragments `docs/mcp/contract-fragments/BL-1005-P-02.md` and `...-P-03.md`; BL-1009 P-17 folds them in. |
| `internal/codemode/bindings/testdata/unravis.d.ts`, MCP output golden files | any item that changes a tool | Regenerate with `-update` on the merged base, never hand-merge. |
| `internal/clioffline/blackbox_window.go` (`groupPresent`) | BL-1008 P-06 (service group), BL-1002/1003 | This item never edits it (P-03 touches it only if the reader needs it, lane D). BL-1008 P-06 adds the group name `services`. |
| `internal/blackbox/coverage/types.go` mapping | BL-1008 | P-01 already maps `services`; BL-1008 edits no line here (SHARED-RULES R5). |
| `internal/server/testdata/parity-routes.txt` | BL-1007 P-03, BL-1010 P-09 and others | Append-only (SHARED-RULES R1b): P-04 adds its one row, rebases on develop, keeps both sides on a conflict. No claim to a place in any order. |
| `web/src/components/BlackboxCharts.svelte` | BL-1002, BL-1003, BL-1008 chart lanes, open-charts work | P-10 adds one link and one prop only; run after the freeze. |
| `docs/prototypes/registry.json`, `docs/BACKLOG.md` | every UI item | Append-only (SHARED-RULES R1b): add the one entry, keep both sides on a conflict. BACKLOG is touched only by P-11 PR 2 (SHARED-RULES R8). |
| `docs/ui/entrypoints.json`, `docs/ui/BACKEND-ONLY.md`, `blackbox_routes_parity_test.go` | other new routes | Append-only for additions (SHARED-RULES R1b): P-04 adds a `backendOnly` row and one line and waits for nobody. P-10 turns that row into a `ui` row and removes the line, so P-10 is a lane U packet (it follows every BL-1004 lane U packet and P-09). |

## Existing tests that must be rewritten (not deleted)

`TestBBCoverageDetailPerDataType` (`internal/mcp/blackbox_host_test.go:684`), `TestBBCoverageDetailDropsSQLWhenItIsNotRecorded` (`:787`), `TestBBCoverageDetailWithNothingRecordedIsStaleNotFresh` (`:818`), `TestBBCoverageStaleUsesTheBucketEndForBucketAccurateTypes` (`blackbox_review_test.go:96`), the two coverage table tests in `internal/clicore/cmdtree/blackbox_review_cli_test.go:32,66`. Kept as they are: `TestOpsCoverageStaleIsTrueAtTenMinutesAndFalseAtOne` (`ops_blackbox_test.go:761`), `TestOpsCoverageKeysAreTheKeysOfTheMCPCoverage` (`:869`, extended), the SQL and retention tests (`blackbox_coverage_sql_test.go`, `blackbox_coverage_retention_test.go`), `TestBL893ChangelogMatchesContract` (`contract_test.go:59`).

## Parity map (every door, what proves it)

| Door | Name | Test that proves it returns the new types and the corrected staleness |
|---|---|---|
| CLI | `unravis blackbox coverage [--id ID \| --host NAME]` | `TestBL1005BlackboxCoverageJSONEqualsMCP` (new, `internal/clicore/cmdtree/blackbox_host_cli_test.go`, P-02), beside the existing `TestBlackboxCoverageDetailFreshAndStale` |
| MCP | `blackbox_get_coverage` | `TestBL1005CoverageEventsQuietWhileHostFresh`, `...StoppedHostEveryRowStopped`, `...SteadyTypeBehind`, `...AlwaysSevenRowsInOrder`, `...IISLogAndQueueRows`, `...SavedCopyUsesPulledThrough`, `...ClockAhead`, `...ServicesRowNotRecordedWithoutGroup` (new, `internal/mcp/blackbox_coverage_policy_test.go`, P-02) |
| Code mode | `unravis.blackbox_get_coverage` | `TestBL1005CoverageInACliRunMatchesTheDirectTool` (new, `internal/codemode/coverage_tools_test.go`, P-02; pattern `TestCasesToolsInACliRunMatchTheDirectTool`) and the d.ts golden `go test ./internal/codemode/bindings` |
| Reader CLI | `unravis ops coverage` | `TestBL1005OpsCoverageSameStatusAsMCP`, `TestBL1005OpsCoverageEventsQuietWhileHostFresh`, `...SavedCopy`, `...ClockAhead` (P-03) |
| Reader MCP | `ops_coverage` | the same, plus `TestOps*` in `internal/mcp` (schema) and `TestBL1005OpsCoverageInACliRunMatchesTheDirectTool` (Code mode, P-03) |
| Web route | `POST /api/blackbox/{id}/coverage` | `TestBL1005CoverageRouteAgreesWithMCP` (P-04) |
| Screen | coverage view | Playwright `BL-1005` table-equals-route test (P-09 Eval 3) |

## Contract rule

REQ-013 and SHARED-RULES R2: a contract entry is required because `stale` changes meaning for events and processes, rows are always present and fields are added (`docs/mcp/CHANGELOG.md:5`: a changed output "an existing caller could trip over" needs a bump). This item does not bump: P-02 (change 7) and P-03 (change 8) each write a plain-text fragment, and BL-1009 P-17 writes the one rc.84 bump. Proof that no packet edited the contract files: P-02 Eval 8, P-03 Eval 9.

## Footprint

No collector, no recorder change, no new polling. Budget: two series reads per open or manual refresh, plus at most one read of one small file (`pull-record.json`, at most 1 MiB, only for a folder Blackbox), counted by the existing read counter (`TestBL1005CoverageRouteReadsTwoWindowsOnly`, P-04). Measurement command: the test above; no wall-time limit (repo rule `docs/blackbox/LOAD-NOT-DURATION.md`). The `throttled` marker eval does not apply (nothing is sampled).

## Live-proof steps and who does them

| Step | Who |
|---|---|
| Read This PC and `web` through CLI, MCP, ops reader and the screen; compare | builder (read only), P-11 step 1 |
| Read a saved copy (a pulled folder Blackbox) and see "Saved copy" | builder (read only), P-11 step 6 |
| Confirm events is quiet, not stale, on a fresh host | builder, P-11 |
| SQL line against `unravis-blackbox sql-status` on this PC | builder (read only) |
| Allow Salt `cmd.run` for `rcagent` on BG-SRV-UK-01 and read UK-01 | OWNER (access), then builder |
| Stop a test recorder 6 minutes and see "Stopped" within 5 (R7 done-when) | OWNER (a write; his own typed go) |
| `services` row on a host with the service group | after BL-1008 is live, P-11 step 7 |

## Not verified at groom time

- Everything in `context.md` "Unavailable".
- The vendor staleness numbers were read with a fetch tool that returns an extraction, not the raw page (`docs/research/rc-agent-grooming/research/D-coverage-table-primary.md`, "Method and limits").
- No test was run, nothing was compiled; every packet eval is a command for the builder to run.

## Risks

1. Contract text lost or reworded: the fragments of P-02 and P-03 are folded by BL-1009 P-17; if P-17 ships without them the changed meaning of `stale` is not announced. P-02 Eval 8 and P-03 Eval 9 prove the fragment files exist.
2. The `dataTypes` array grows to seven rows and `stale` changes meaning for events and processes: an agent that relied on "events stale means no events" must read the new `status`. Mitigation: the Contract text and the `note` field say it.
3. The shared-code move (P-01, P-01b) is a refactor of live code that other items edit; keep the packets small and merge in order.
4. `host_metrics` gap counts shift slightly once `http` and `iisLog` leave it (gap counting is over the union of group times today). A test pins the new number on the existing fixture, and the PR says so.
5. Remote recorders still give SQL `not-reported` (rule C11); the screen must say so in words (prototype question 4). Only a recorder status-page change would fix it, which is out of scope.
6. The 24 hour "first" is not a first-ever time (D-3). If the owner wants first-ever per type, that is a recorder change and needs his go.
7. Prototype approval timing: the UI ships in rc.85 in any case (SHARED-RULES R6); a late approval moves it later, and rc.84 still carries the fix for the CLI, MCP and agents.
8. `BlackboxCharts.svelte` is 1030 lines and other items edit it (BL-1002, 1003, 1008): conflicts. P-10 touches it minimally, in lane U order.
9. Fidelity attest: P-10 edits `BlackboxStatusDialog.svelte`, which matches the `builtGlobs` of the registry screen `blackbox-status`, so `tools/ci/check-fidelity-attest.mjs` wants a re-attestation (about 50 minutes) or a `Fidelity-Waiver:` line the owner approved (P-10 Depends on).
10. Saved copy: `pull-record.json` is owned by BL-1010. If BL-1010 renames the file or the `finished` key, `coverage.PulledThrough` returns false and the screen shows today's rules (a stopped-looking old copy). `TestBL1005PulledThroughReadsRecord` reads the key; BL-1010 must keep the file name and the key (the coordinator tells BL-1010).

## Factory gates

`goal-recorded` is recorded with evidence `.forge/bl-1005-coverage-screen/context.md`; `spec-complete` with `spec.md`; `plan-complete` with `plan.md`. The `prototype` stage is `pending` (the prototype round is BL-1011 and runs after this plan; UI packets P-08 to P-10 wait for its approval line in `decisions.md`). The `clarify` stage is skipped with an honest reason (the owner decisions are listed in `decisions.md`, with a Status line each; they are asked by the coordinator, not here). No later gate is recorded.

## Packet count

12 packets: P-01, P-01b, P-02 to P-11. No packet was added or removed in the review round.

## Owner answers 2026-12-08

D-1 A (only Windows events and crash dumps follow the host sign of life; a steady kind shows Behind after 5 minutes) and D-2 A (the answer always lists all seven kinds; a never-recorded kind reads Not recorded). The merge gate "OWNER BL-1005 D-1 and D-2" on P-02, P-03 and P-04 is removed. D-3 and the prototype approval stay open.


## Cross-reference update 2026-12-08

**Update 2026-12-08 (owner chose BL-1007 D-1 B).** Wherever this file says BL-1007 P-03, read BL-1007 P-13 then BL-1007 P-15 (the old P-03 is held); BL-1007 P-05 is now BL-1007 P-17 (lane U); BL-1007 P-07 is now BL-1007 P-19 (the Opus code review). The lane order is in `docs/research/rc-agent-grooming/SHARED-RULES.md` R1.

