# BL-1005 plan

## Mode: detailed

Deciding factor: the work crosses five code areas that all read the same answer (shared coverage code, the MCP bridge, the file reader, the app server route, the web screen), changes a published tool output (Contract entry, three golden files), and has a cross-item edge (BL-1008). A compact plan would hide the order, and the order is the risk: the app server cannot import `internal/mcp` (cycle), so the shared code must move to a neutral package BEFORE anything else.

## Packet list

| Packet | What | Wave | Release | Risk | Builder |
|---|---|---|---|---|---|
| P-01 coverage-core | New package: types, group table, classes, judge, detail builder | W0 | rc.84 | medium | Sonnet medium |
| P-01b coverage-sql-retention-move | Move SQL verdict and retention into the package, unchanged | W0 | rc.84 | medium | Sonnet medium |
| P-02 coverage-mcp-door | MCP, CLI, Code mode use it; new fields, seven rows, Contract entry, goldens | W0 | rc.84 | high | Sonnet high |
| P-03 coverage-ops-reader | `ops coverage` and `ops_coverage` use it | W0 (after P-02) | rc.84 | medium | Sonnet medium |
| P-04 coverage-app-route | `POST /api/blackbox/{id}/coverage` for the web app | W0 (after P-02) | rc.84 | high | Sonnet high + security review |
| P-05 coverage-docs | COVERAGE-MATRIX, MCP.md, live-check cross reference | W0 (after P-03) | rc.84 | low | Haiku or Sonnet low |
| P-06 coverage-services-type | `services` row when BL-1008's group exists | W0 late | rc.84 or rc.85 | low | Haiku or Sonnet low |
| P-07 coverage-prototype | Standalone prototype for the BL-1011 round | W0 (no product code) | gates P-08..P-10 | low | Sonnet medium |
| P-08 coverage-ui-lib | `api.coverage`, shape check, words | W1 | rc.84 or rc.85 | low | Sonnet medium |
| P-09 coverage-ui-screen | The view, contract, state spec | W1 | rc.84 or rc.85 | medium | Sonnet high |
| P-10 coverage-ui-entrypoints | Button in status pop-up, link on charts page, reachability spec | W1 | rc.84 or rc.85 | medium | Sonnet medium |
| P-11 coverage-live-proof | Live reads, owner steps, BACKLOG tick | W2 | same as build | low | builder + owner |

Model note: Opus only for the security review of P-04 if the project rule "Opus reviews only high risk" calls for it (it is a read route with no secrets and no rights change, so a fresh Sonnet reviewer is enough; escalate if P-04 touches the scoped-bridge refusal).

## Dependency edges (real ones only)

```
P-01 -> P-01b -> P-02 -> P-03 -> P-05
                    \-> P-04
                    \-> P-07 (real fields)            [P-07 -> BL-1011 owner approval]
P-02, P-03, BL-1008 recorder packet -> P-06
P-04, BL-1011 approval -> P-08 -> P-09 -> P-10
P-02, P-03, P-04, P-09, P-10 (P-06 for the services check) + owner steps -> P-11
```

Why each edge is real:
- P-01 -> P-01b: P-01b adds files to the package P-01 creates, and both rewrite `internal/mcp/blackbox_coverage.go` pieces.
- P-01b -> P-02: P-02 edits the same file and needs the SQL and retention adapters in their final place.
- P-02 -> P-03: both rewrite `internal/codemode/bindings/testdata/unravis.d.ts` and the Contract entry; sequential, not parallel (shared path).
- P-02 -> P-04: the agreement test compares the route to the MCP answer.
- P-03 and P-04 share no path and run in parallel.
- P-04 -> P-08: the screen needs a route.
- Prototype approval -> P-08/09/10: build-fidelity gate, nothing buildable before.

Critical path: P-01, P-01b, P-02, P-04, P-08, P-09, P-10, P-11 (eight serial steps). W0 ends after P-04/P-03; if the owner approves the prototype late, the rc.85 target applies to the UI only, and the backend and doors (P-01..P-06) still ship in rc.84 and already fix the live finding for the CLI, MCP and agent.

## Waves

- W0, now (code and docs only): coding of every W0 packet may start now. MERGE GATES: P-01 and P-01b can merge at once; P-02, P-03 and P-04 merge only after the owner answers D-1 and D-2 (decisions.md). P-07 starts after P-02; P-06 when BL-1008's recorder packet merges.
- W1, after the owner approves the prototype in the BL-1011 round: P-08, P-09, P-10.
- W2, live: P-11.

Packets of one wave that share a write path are SERIAL and carry a step label; they never run together: P-01 / P-06 (`types.go`, `groups_test.go`), P-01b / P-02 (`internal/mcp/blackbox_coverage.go`), P-02 / P-03 (`unravis.d.ts`, goldens), P-03 / P-06 (`blackbox_window.go`). Steps: W0 step 1 P-01; step 2 P-01b; step 3 P-02; step 4 P-03, P-04, P-07 in parallel (disjoint paths, checked); step 5 P-05 and P-06 (P-06 also waits for BL-1008). W1: P-08, P-09, P-10 serial.

## Cross-item collisions (must be handled by whoever merges second)

| Shared path | Other item | Rule |
|---|---|---|
| `docs/mcp/CHANGELOG.md`, `internal/mcp/contract.go` | BL-1008 (new `## Contract` section), BL-1004/1009 if they add tools | The number is "next free at merge". Whoever merges second renumbers its section and re-runs `TestBL893ChangelogMatchesContract`. |
| `internal/codemode/bindings/testdata/unravis.d.ts`, MCP output golden files | any item that changes a tool | Regenerate with `-update` on the merged base, never hand-merge. |
| `internal/clioffline/blackbox_window.go` (`groupPresent`) | BL-1008 (service group), BL-1002/1003 | P-06 only edits it if BL-1008 did not. |
| `internal/blackbox/coverage/types.go` mapping | BL-1008 | one mapping line, P-06. |
| `web/src/components/BlackboxCharts.svelte` | BL-1002, BL-1003, BL-1008 chart lanes, open-charts work | P-10 adds one link and one prop only; run after the freeze. |
| `docs/prototypes/registry.json`, `docs/BACKLOG.md` | every UI item | serialise; BACKLOG is touched only by P-11. |
| `docs/ui/entrypoints.json`, `blackbox_routes_parity_test.go` | other new routes | one row each, merge conflicts are line-level. |

## Existing tests that must be rewritten (not deleted)

`TestBBCoverageDetailPerDataType` (`internal/mcp/blackbox_host_test.go:684`), `TestBBCoverageDetailDropsSQLWhenItIsNotRecorded` (`:787`), `TestBBCoverageDetailWithNothingRecordedIsStaleNotFresh` (`:818`), `TestBBCoverageStaleUsesTheBucketEndForBucketAccurateTypes` (`blackbox_review_test.go:96`), the two coverage table tests in `internal/clicore/cmdtree/blackbox_review_cli_test.go:32,66`. Kept as they are: `TestOpsCoverageStaleIsTrueAtTenMinutesAndFalseAtOne` (`ops_blackbox_test.go:761`), `TestOpsCoverageKeysAreTheKeysOfTheMCPCoverage` (`:869`, extended), the SQL and retention tests (`blackbox_coverage_sql_test.go`, `blackbox_coverage_retention_test.go`), `TestBL893ChangelogMatchesContract` (`contract_test.go:59`).

## Parity map (every door, what proves it)

| Door | Name | Test that proves it returns the new types and the corrected staleness |
|---|---|---|
| CLI | `unravis blackbox coverage [--id ID \| --host NAME]` | `TestBL1005BlackboxCoverageJSONEqualsMCP` (new, `internal/clicore/cmdtree/blackbox_host_cli_test.go`, P-02), beside the existing `TestBlackboxCoverageDetailFreshAndStale` |
| MCP | `blackbox_get_coverage` | `TestBL1005CoverageEventsQuietWhileHostFresh`, `...StoppedHostEveryRowStopped`, `...SteadyTypeBehind`, `...AlwaysSevenRowsInOrder`, `...IISLogAndQueueRows` (new, `internal/mcp/blackbox_coverage_policy_test.go`, P-02) |
| Code mode | `unravis.blackbox_get_coverage` | `TestBL1005CoverageInACliRunMatchesTheDirectTool` (new, `internal/codemode/coverage_tools_test.go`, P-02; pattern `TestCasesToolsInACliRunMatchTheDirectTool`) and the d.ts golden `go test ./internal/codemode/bindings` |
| Reader CLI | `unravis ops coverage` | `TestBL1005OpsCoverageSameStatusAsMCP`, `TestBL1005OpsCoverageEventsQuietWhileHostFresh` (P-03) |
| Reader MCP | `ops_coverage` | the same, plus `TestOps*` in `internal/mcp` (schema) and `TestBL1005OpsCoverageInACliRunMatchesTheDirectTool` (Code mode, P-03) |
| Web route | `POST /api/blackbox/{id}/coverage` | `TestBL1005CoverageRouteAgreesWithMCP` (P-04) |
| Screen | coverage view | Playwright `BL-1005` table-equals-route test (P-09 Eval 3) |

## Contract rule

REQ-013: a `## Contract N` section is required because `stale` changes meaning for events and processes, rows are always present and fields are added. `docs/mcp/CHANGELOG.md:5` says a changed output "an existing caller could trip over" needs a bump. Content and tests: P-02 changes 7, Evals 10 and 11.

## Footprint

No collector, no recorder change, no new polling. Budget: two series reads per open or manual refresh, counted by the existing read counter (`TestBL1005CoverageRouteReadsTwoWindowsOnly`, P-04). Measurement command: the test above; no wall-time limit (repo rule `docs/blackbox/LOAD-NOT-DURATION.md`). The `throttled` marker eval does not apply (nothing is sampled).

## Live-proof steps and who does them

| Step | Who |
|---|---|
| Read This PC and `web` through CLI, MCP, ops reader and the screen; compare | builder (read only), P-11 |
| Confirm events is quiet, not stale, on a fresh host | builder, P-11 |
| SQL line against `unravis-blackbox sql-status` on this PC | builder (read only) |
| Allow Salt `cmd.run` for `rcagent` on BG-SRV-UK-01 and read UK-01 | OWNER (access), then builder |
| Stop a test recorder 6 minutes and see "Stopped" within 5 (R7 done-when) | OWNER (a write; his own typed go) |
| `services` row on a host with the service group | after BL-1008 is live |

## Not verified at groom time

- Everything in `context.md` "Unavailable".
- The vendor staleness numbers were read with a fetch tool that returns an extraction, not the raw page (`docs/research/rc-agent-grooming/research/D-coverage-table-primary.md`, "Method and limits").
- No test was run, nothing was compiled; every packet eval is a command for the builder to run.

## Risks

1. Contract number collision with BL-1008 (table above).
2. The `dataTypes` array grows to seven rows and `stale` changes meaning for events and processes: an agent that relied on "events stale means no events" must read the new `status`. Mitigation: the Contract text and the `note` field say it.
3. The shared-code move (P-01, P-01b) is a refactor of live code that other items edit; keep the packets small and merge in order.
4. `host_metrics` gap counts shift slightly once `http` and `iisLog` leave it (gap counting is over the union of group times today). A test pins the new number on the existing fixture, and the PR says so.
5. Remote recorders still give SQL `not-reported` (rule C11); the screen must say so in words (prototype question 4). Only a recorder status-page change would fix it, which is out of scope.
6. The 24 hour "first" is not a first-ever time (D-3). If the owner wants first-ever per type, that is a recorder change and needs his go.
7. Prototype approval timing decides whether the UI ships in rc.84 or rc.85.
8. `BlackboxCharts.svelte` is 1030 lines and other items edit it (BL-1002, 1003, 1008): conflicts. P-10 touches it minimally.
