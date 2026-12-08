# P-02 The `services` group, the Windows reader, the catalogue entry and the footprint row

> **Update 2026-12-08.** D-1 is answered A (see decisions.md); the default list is final.

**Item folder** `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).
**Wave** W0 step 2 (parallel with P-04). **Release** rc.84. **Risk** medium (new native read; first live use). **Spec** REQ-001, REQ-002, REQ-005, REQ-006, REQ-008 (a, b, c, d, f), REQ-022, REQ-023, REQ-025.

## Outcome

The recorder samples the watched services every round on Windows and writes the `services` block. The group is in the collector catalogue as `host.services`, can be switched on or off, accepts only the cadences every optional group accepts, and has its per-group footprint budget row, so CI stays green. On other systems it answers "not applicable". A function `ServicesWatchReport` gives the same watched, not-found and left-out lists to `config show` (P-08).

## Write scope

- `internal/blackbox/services.go` (new: group factory, `Collect`, name resolution, throttle hooks through the framework, `ServicesWatchReport`)
- `internal/blackbox/services_windows.go` (new: the Windows reader)
- `internal/blackbox/services_other.go` (new: non-Windows answer, `errNotApplicable` with the plain reason)
- `internal/blackbox/services_group_test.go` (new: fake reader tests)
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

1. `RegisterGroup("services", true, newServicesGroup)`; optional tier. On Windows the factory opens the service manager with the connect and enumerate rights only and keeps the handle; on any open error it answers `errGroupUnavailable` so the framework retries (REQ-005); on other systems it answers `errNotApplicable`.
2. `Collect`: build the watched set (default rule of P-01 over the installed names, plus the owner's names, plus watch targets of kind `service`; the cap and its order are P-01's `capWatched`), ask once per watched service for its status with the status right only (`SERVICE_QUERY_STATUS`), never the configuration, feed the tracker, return the block. Fixed listing rule (REQ-008a): the installed names are listed once when the group starts (names only), again when a status read answers "service does not exist", and about every 30 minutes; a normal round never lists all services. P-03 only measures this rule; it does not choose between rules.
3. A name that fails with access denied goes to `Unreadable`; a name that does not exist is "absent" (REQ-006, REQ-022). When nothing is installed return `errNotApplicable` with the reason sentence of REQ-006(b).
4. `ServicesWatchReport(cfg Config) (watched, notFound, leftOut []string, ok bool)`: the same listing, rule and cap as `Collect`, for `config show`; `ok` is false on a system that is not Windows.
5. Catalogue: `{ID: "host.services", Kind: KindCommand, Title: "Windows services: running or stopped, and when it changed", Group: "services", Load: LoadLight}`. The cadence rule is the existing one (`catalogue.go:128-133`: 5, 15, 30, 60, 300, 900 or 3600, a whole multiple of the sample interval; REQ-025).
6. Footprint row: the rig gets a fake reader with 12 services and one change per round; the row limits are about twice the measured figure and at most 4,000 bytes and 40 allocations (REQ-008d). The row's `fake:` text names the fake.
7. Group tests on a fake reader: one status query per watched service per round and no listing on a normal round (count the calls); the manager is opened with connect and enumerate and each service with status only (REQ-004 second test); the handle is reopened after an error; unreadable is never stopped; the group stops cleanly on `Close`; the cadence values 1, 7 and -5 are refused by `Validate` with the allowed list and 60 is accepted.

## Proof

Evals below. The Windows test that reads this machine is in P-03 (it needs the real reader built here).

## Depends on

- P-01.
- `docs/ui/entrypoints.json` is an append-only file (SHARED-RULES R1b): the one added line is a collectors entry, not a screen, so this packet waits for no other packet (it does not wait for BL-1005 P-04 or P-10). It rebases on develop before the push, keeps both sides on a conflict and re-runs `TestEntrypointsCoverEverything`. This packet is not "first" in that file.
- Decisions D-1 to D-4 as recommended.

## Eval

1. `go test ./internal/blackbox -run '^(TestServicesGroupRoundWritesRows|TestServicesGroupNoneInstalledIsNotApplicable|TestServicesGroupOneQueryPerService|TestServicesGroupReopensAfterSCMError|TestServicesGroupUnreadableIsNeverStopped|TestServicesGroupAskedRightsAreLeast|TestServicesGroupCloseReleasesHandle|TestServicesBudgetRowIsWithinCeiling|TestServicesEveryBounds|TestServicesWatchReportMatchesCollect)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 10 (all ten created here; `TestServicesBudgetRowIsWithinCeiling` reads `pgBudgets["services"]` and fails if it is missing, above 4,000 bytes or above 40 allocations).
2. `go test ./internal/blackbox -run 'TestCatalogueMatchesRegistry|TestPerGroupTableCoversCatalogue|TestPerGroupFootprintBudget|TestPerGroupCadenceDeclaredAndVisible|TestCoreTier|TestPerGroupCoreTierNeverThinned|TestCollectorStatesCoverCatalogue' -count=1` exits 0 (all seven exist today: `catalogue_test.go:41`, `:166`, `budget_pergroup_test.go:674`, `:725`, `:872`, `:1000`, `throttle_test.go:12`).
3. `GOOS=windows go vet ./internal/blackbox` exits 0 and `GOOS=linux go vet ./internal/blackbox` exits 0.
4. `grep -c '"host.services"' internal/blackbox/catalogue.go` prints 1.
5. `grep -n -E "SERVICE_QUERY_CONFIG|QueryServiceConfig|\.Config\(\)|SERVICE_ALL_ACCESS|SC_MANAGER_ALL_ACCESS|StartService|ControlService" internal/blackbox/services.go internal/blackbox/services_windows.go` prints nothing (grep exit 1): no config read and no write right.
6. `node tools/ci/windows-risk.mjs` exits 0 (every new Windows-sensitive test line is clean or carries `// winok: <reason>`).
7. `go test ./internal/server -run TestEntrypointsCoverEverything -count=1` exits 0.
8. `go test ./internal/blackbox -count=1` exits 0.
9. Scope: `git diff --name-only $BASE..HEAD | grep -vxFf <(sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-02-windows-group-and-catalogue.md | grep -o '`[^`]*`' | tr -d '`')` prints nothing.

## Parity

- CLI: `unravis-blackbox config set host.services on|off` (the catalogue verb exists; this packet adds the id it acts on) and `unravis-blackbox config show` (lists the id).
- MCP: no: the recorder group only; the read doors are P-05 and P-06 of this item.
- Code mode: no: the recorder group only; Code mode follows the MCP tools through P-05.
