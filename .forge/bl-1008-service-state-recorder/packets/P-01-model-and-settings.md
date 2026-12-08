# P-01 Service state model, settings and privacy test

> **Update 2026-12-08.** The owner answered BL-1008 D-1 A (default services: IIS, SQL Server and instances, SQL Agent, Redis or Memurai, MongoDB, the three Unravis services). The merge gate now needs only D-2 to D-4 answered (gate renamed "OWNER BL-1008 D-2 to D-4" in the graph). The default list of this packet is final.

**Item folder** `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).
**Wave** W0 step 1. **Release** rc.84. **Risk** low. **Spec** REQ-002, REQ-003, REQ-004, REQ-005, REQ-006, REQ-007, REQ-009, REQ-018 (settings block only), REQ-022, REQ-023, REQ-024 (settings part).

## Outcome

The pure part of the recorder exists and is tested without Windows: the sample type for the `services` block, the rules that turn successive readings into a state, a change time and a restart count, the default watch list, the owner's added names with their checks, the 16-row cap with its order, and the privacy test. No group is registered yet, so the recorder behaves exactly as before.

## Write scope

- `internal/blackbox/services_model.go` (new: `ServicesGroup`, `ServiceRow`, state numbers and words, the tracker, the default-name rule, the safe-name rule, the cap and its order)
- `internal/blackbox/services_model_test.go` (new)
- `internal/blackbox/services_privacy_test.go` (new)
- `internal/blackbox/services_settings_test.go` (new)
- `internal/blackbox/sample.go` (one new field `Services *ServicesGroup` with json tag `services,omitempty`)
- `internal/blackbox/config.go` (the `services` settings block: `watch []string`, validation, included in `Validate`)

## Must not change

- `internal/blackbox/facts.go`, `facts_windows.go` (the hourly facts keep their own service list).
- The core tier list in `group_collector.go`; `catalogue.go`; `groups.go` (P-02 owns them).
- `go.mod` and `go.sum` (no new dependency).
- Existing field names and tags of `Sample`.

## Changes

1. Types: `ServicesGroup{Items []ServiceRow; Unreadable []string; NotFound []string; LeftOut []string; Truncated bool}` and `ServiceRow{Name string; State uint8; Restarts uint32; ChangedAt *time.Time; ExitCode *uint32}`, all `omitempty` where the spec says "left out" (REQ-002, REQ-009). State numbers are Microsoft's 1 to 7 plus 0 for not installed; a function gives the plain word for each number: 1 stopped, 2 starting, 3 stopping, 4 running, 5 resuming, 6 pausing, 7 paused, 0 not installed.
2. A tracker that takes one reading per service per round and returns the rows. The reading type has only: name, whether the name is owner-added, state, process id, exit code, and a flag "read ok, unreadable or absent". Rules exactly as REQ-007: the first read of a service in a run never counts; "came up again" (running, then not running, then running; or stopped or stopping, then starting or running) counts as a restart; a process id change while running counts; `ChangedAt` is the round time of the first sight of a change and stays until the next change; absent after seen gives state 0 and the change is recorded; unreadable gives no row and a name in `Unreadable`.
3. `defaultServiceWatch(name string) bool`: the list of D-1 option A (`W3SVC`, `WAS`, `MSSQLSERVER`, prefix `MSSQL$`, `SQLSERVERAGENT`, prefix `SQLAgent$`, `Redis`, prefix `Redis`, prefix `Memurai`, `MongoDB`, `UnravisBlackbox`, `UnravisBlackboxSql`, `UnravisKeeper`), case-insensitive, fixed in code. If the owner picks another option in D-1, only this list changes.
4. `ServicesSettings{Watch []string}` in `Config` as `services` (omitted when empty). `Validate` refuses: more than 8 names, a name outside letters, digits and `_ . $ - #` or longer than 64, a duplicate ignoring case, a wildcard character, and an unknown key inside the block. A hand-edited `blackbox.json` with such a block is refused by `ParseConfig` and the file is not rewritten (REQ-024).
5. The cap of 16 recorded rows (REQ-003, REQ-023): `capWatched(owner, targets, defaults []string) (kept, leftOut []string)`: owner-added names first, then per-process targets of kind `service`, then default names by name. `Truncated` is true when `leftOut` is not empty; `LeftOut` holds up to 16 names (names that fail the safe-name rule are counted, not named).
6. Owner-added names that were never found in this run are written to `NotFound` (at most 8); default names that are not installed stay silent (REQ-022, REQ-006a).
7. `services_privacy_test.go`: a fake reading carries the six markers `PLANTED_BINARY_PATH`, `PLANTED_CMDLINE`, `PLANTED_ACCOUNT`, `PLANTED_SID`, `PLANTED_DISPLAY`, `PLANTED_DESCRIPTION` in every field the fake reading type can hold; the test marshals the block and the whole `Sample` and fails if any marker appears. The reading type has only the fields of change 2, so the test also proves that no such field can reach the block.

## Proof

Run the evals below. Then run `go test ./internal/blackbox -count=1` for the whole package once (the sample and config are shared).

## Depends on

- Lane S (SHARED-RULES R1): this packet edits `internal/blackbox/sample.go`; it starts after BL-1004 P-01 and BL-1004 P-02 are merged to develop and rebases on develop first. Next in the lane: this item's P-04, then BL-1009 P-11.
- Owner decisions D-1 to D-4 as recommended (`decisions.md`; each `Status` must read `answered` before merge; if still `open`, build for the recommendation and say so in the PR). If D-4 is answered no, drop `ExitCode` and its test lines.

## Eval

1. `go test ./internal/blackbox -run '^(TestServicesTrackerFirstReadNeverCounts|TestServicesTrackerRestartRules|TestServicesTrackerAbsentAndUnreadable|TestServicesDefaultWatchList|TestServicesSettingsValidate|TestServicesSettingsBadBlockIsRefused|TestServicesPrivacySample|TestServicesTruncationKeepsOwnerAddedNames|TestServicesOwnerAddedMissingNameIsListed)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 9. All nine tests are created here. `TestServicesTruncationKeepsOwnerAddedNames` uses 12 SQL instance names plus 8 owner names and asserts all 8 are kept. `TestServicesOwnerAddedMissingNameIsListed` asserts `NotFound` holds an owner name that never appears and does not hold a default name that never appears.
2. `go test ./internal/blackbox -count=1` exits 0.
3. `go vet ./internal/blackbox` exits 0.
4. `grep -c "Services \*ServicesGroup" internal/blackbox/sample.go` prints 1.
5. `grep -n -i -E "PathName|StartName|DisplayName|ImagePath|QueryServiceConfig|CommandLine" internal/blackbox/services_model.go` prints nothing (grep exit 1).
6. `git diff --stat $BASE..HEAD -- go.mod go.sum` prints nothing.
7. `go test ./internal/clioffline ./internal/server ./internal/mcp -count=1` exits 0 (an extra sample field breaks no reader).
8. Scope: `git diff --name-only $BASE..HEAD | grep -vxFf <(sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-01-model-and-settings.md | grep -o '`[^`]*`' | tr -d '`')` prints nothing.

## Parity

- CLI: no: model and settings only; the CLI doors are added by P-05, P-07, P-08 and P-13 of this item in the same release.
- MCP: no: model and settings only; the MCP doors are added by P-05 and P-06 of this item in the same release.
- Code mode: no: model and settings only; Code mode follows the MCP tools through P-05 and P-10.
