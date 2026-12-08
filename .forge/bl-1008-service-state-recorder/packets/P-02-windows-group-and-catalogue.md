# P-02 The `services` group, the Windows reader, the catalogue entry and the footprint row

**Wave** W0 step 2 (parallel with P-04, P-07, P-08, P-09). **Release** rc.84. **Risk** medium (new native read; first live use). **Spec** REQ-001, REQ-002, REQ-005, REQ-006, REQ-008 (a, b, c, d, f).

## Outcome

The recorder samples the watched services every round on Windows and writes the `services` block. The group is in the collector catalogue as `host.services`, can be switched on or off, and has its per-group footprint budget row, so CI stays green. On other systems it answers "not applicable".

## Write scope

- `internal/blackbox/services.go` (new: group factory, `Collect`, name resolution, throttle hooks through the framework)
- `internal/blackbox/services_windows.go` (new: the Windows reader)
- `internal/blackbox/services_other.go` (new: non-Windows answer, `errNotApplicable` with the plain reason)
- `internal/blackbox/services_group_test.go` (new: fake reader tests)
- `internal/blackbox/services_windows_test.go` (new: Windows-only test that reads this machine)
- `internal/blackbox/groups.go` (one `case "services"` in `applyGroup`)
- `internal/blackbox/catalogue.go` (one entry)
- `internal/blackbox/budget_pergroup_test.go` (a `services` row in `pgBudgets` and a fake in the rig)
- `docs/ui/entrypoints.json` (one line in `collectors`: `"host.services": {"cli":"blackbox series"}`; `TestEntrypointsCoverEverything` fails for a collector with no entry)

## Must not change

- `internal/blackbox/facts_windows.go`, `resolve_map_windows.go` (read as prior art; do not edit).
- `coreTier` in `group_collector.go` and `TestCoreTier` (the group is optional).
- Any existing `pgBudgets` row or limit.
- `internal/blackbox/events.go` allow-list.
- `go.mod`, `go.sum`.

## Changes

1. `RegisterGroup("services", true, newServicesGroup)`; optional tier. On Windows the factory opens the service manager with the connect right only and keeps the handle; on any open error it answers `errGroupUnavailable` so the framework retries (REQ-005); on other systems it answers `errNotApplicable`.
2. `Collect`: build the watched set (default rule from P-01 over the installed names, plus the owner's names, plus watch targets of kind `service`), ask once per watched service for its status with the status right only (`SERVICE_QUERY_STATUS`), never the configuration, feed the tracker, return the block. No listing of all services each round: installed names come from one listing at start and again when a read says "service does not exist", and every 30 minutes (UNVERIFIED which is cheaper; the builder measures both with P-03's benchmark and keeps the cheaper that also meets REQ-006(c)).
3. A name that fails with access denied goes to `Unreadable`; a name that does not exist is "absent" (REQ-006). When nothing is installed return `errNotApplicable` with the reason sentence of REQ-006(b).
4. Catalogue: `{ID: "host.services", Kind: KindCommand, Title: "Windows services: running or stopped, and when it changed", Group: "services", Load: LoadLight}`.
5. Footprint row: the rig gets a fake reader with 12 services and one change per round; the row limits are about twice the measured figure and at most 4,000 bytes and 40 allocations (REQ-008d). The row's `fake:` text names the fake.
6. Group tests on a fake reader: one status query per watched service per round and no listing (count the calls); status-only rights asked (REQ-004 second test); the handle is reopened after an error; unreadable is never stopped; the group stops cleanly on `Close`.

## Proof

Evals below. Also a Windows run (the builder's PC is Windows) of `TestServicesWindowsReadsThisMachine`, which adds `RpcSs` as an owner-added name, reads it through the real reader and asserts a state in 1..7 (`RpcSs` is present on every Windows version that runs this recorder: UNVERIFIED on Server Core; if absent the test picks `EventLog`).

## Depends on

P-01. Decisions D-1 to D-4 as recommended.

## Eval

1. `go test ./internal/blackbox -run 'TestServicesGroup' -count=1` exits 0 and lists at least these names: `TestServicesGroupRoundWritesRows`, `TestServicesGroupNoneInstalledIsNotApplicable`, `TestServicesGroupOneQueryPerService`, `TestServicesGroupReopensAfterSCMError`, `TestServicesGroupUnreadableIsNeverStopped`, `TestServicesGroupAskedRightsAreStatusOnly`.
2. `go test ./internal/blackbox -run 'TestCatalogueMatchesRegistry|TestPerGroupTableCoversCatalogue|TestPerGroupFootprintBudget|TestPerGroupCadenceDeclaredAndVisible|TestCoreTier|TestPerGroupCoreTierNeverThinned|TestCollectorStatesCoverCatalogue' -count=1` exits 0.
3. `GOOS=windows go vet ./internal/blackbox` exits 0 and `GOOS=linux go vet ./internal/blackbox` exits 0.
4. On Windows: `go test ./internal/blackbox -run TestServicesWindowsReadsThisMachine -count=1 -v` exits 0 and the output contains `PASS`.
5. `grep -c '"host.services"' internal/blackbox/catalogue.go` prints 1.
6. `grep -n -E "SERVICE_QUERY_CONFIG|QueryServiceConfig|\.Config\(\)|SERVICE_ALL_ACCESS|SC_MANAGER_ALL_ACCESS|StartService|ControlService" internal/blackbox/services.go internal/blackbox/services_windows.go` prints nothing (grep exit 1): no config read and no write right.
7. `go test ./internal/blackbox -run TestServicesBudgetRowIsWithinCeiling -count=1` exits 0 (a test in `services_group_test.go` reads `pgBudgets["services"]` and fails if it is missing, above 4000 bytes or above 40 allocations; add `TestServicesBudgetRowIsWithinCeiling` to the test list of Eval 1 as well).
8. `node tools/ci/windows-risk.mjs` exits 0 (every new Windows-sensitive test line is clean or carries `// winok: <reason>`).
9. `go test ./internal/server -run TestEntrypointsCoverEverything -count=1` exits 0.
10. `go test ./internal/blackbox -count=1` exits 0.

## Parity

- CLI: `unravis-blackbox config set host.services on|off` (the catalogue verb exists; this packet adds the id it acts on) and `unravis-blackbox config show` (lists the id).
- MCP: no: the recorder group only; the read doors are P-05 and P-06 of this item.
- Code mode: no: the recorder group only; Code mode follows the MCP tools through P-05.
