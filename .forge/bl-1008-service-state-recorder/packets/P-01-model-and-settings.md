# P-01 Service state model, settings and privacy test

**Wave** W0 step 1 (first; nothing else in W0 can start before it). **Release** rc.84. **Risk** low. **Spec** REQ-002, REQ-003, REQ-004, REQ-005, REQ-006, REQ-007, REQ-009, REQ-018 (settings block only).

## Outcome

The pure part of the recorder exists and is tested without Windows: the sample type for the `services` block, the rules that turn successive readings into a state, a change time and a restart count, the default watch list, the owner's added names with their checks, and the privacy test. No group is registered yet, so the recorder behaves exactly as before.

## Write scope

- `internal/blackbox/services_model.go` (new: `ServicesGroup`, `ServiceRow`, state numbers and words, the tracker, the default-name rule, the safe-name rule)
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

1. Types: `ServicesGroup{Items []ServiceRow; Unreadable []string; Truncated bool}` and `ServiceRow{Name string; State uint8; Restarts uint32; ChangedAt *time.Time; ExitCode *uint32}`, all `omitempty` where the spec says "left out" (REQ-002, REQ-009). State numbers are Microsoft's 1 to 7 plus 0 for not installed; a function gives the plain word for each number.
2. A tracker that takes one reading per service per round (state, process id, exit code, or "unreadable", or "absent") and returns the rows. Rules exactly as REQ-007: first read never counts; came up again counts; process id change while running counts; `ChangedAt` is the round time of the first sight of a change; absent after seen gives state 0; unreadable gives no row and a name in `Unreadable`.
3. `defaultServiceWatch(name string) bool`: the list of D-1 option A (`W3SVC`, `WAS`, `MSSQLSERVER`, prefix `MSSQL$`, `SQLSERVERAGENT`, prefix `SQLAgent$`, `Redis`, prefix `Redis`, prefix `Memurai`, `MongoDB`, `UnravisBlackbox`, `UnravisBlackboxSql`, `UnravisKeeper`), case-insensitive, fixed in code. If the owner picks another option in D-1, only this list changes.
4. `ServicesSettings{Watch []string}` in `Config` as `services` (omitted when empty), `Validate` refuses: more than 8 names, a name outside letters, digits and `_ . $ - #` or longer than 64, a duplicate ignoring case, a wildcard character. Unknown keys inside the block are refused.
5. The cap of 16 recorded rows and the `Truncated` flag (REQ-003), sorted by name before the cut.
6. `services_privacy_test.go`: a fake reading carries the six markers `PLANTED_BINARY_PATH`, `PLANTED_CMDLINE`, `PLANTED_ACCOUNT`, `PLANTED_SID`, `PLANTED_DISPLAY`, `PLANTED_DESCRIPTION` in every field the fake reading type can hold; the test marshals the block and the whole `Sample` and fails if any marker appears. The reading type the tracker accepts has only name, state, process id, exit code and a read flag, so the test also proves that no such field can reach the block.

## Proof

Run the evals below. Then run `go test ./internal/blackbox -count=1` for the whole package once (the sample and config are shared).

## Depends on

Nothing. Owner decisions D-1, D-2, D-3 and D-4 as recommended (see `decisions.md`). If D-4 is answered no, drop `ExitCode` and its test lines.

## Eval

1. `go test ./internal/blackbox -run 'TestServicesTracker|TestServicesDefaultWatchList|TestServicesSettings|TestServicesPrivacySample' -count=1` exits 0 and the output lists the four test names.
2. `go test ./internal/blackbox -count=1` exits 0.
3. `go vet ./internal/blackbox` exits 0.
4. `grep -c "Services \*ServicesGroup" internal/blackbox/sample.go` prints 1.
5. `grep -n -i -E "PathName|StartName|DisplayName|ImagePath|QueryServiceConfig|CommandLine" internal/blackbox/services_model.go` prints nothing (grep exit 1).
6. `git diff --stat -- go.mod go.sum` prints nothing.
7. `go test ./internal/clioffline ./internal/server ./internal/mcp -count=1` exits 0 (an extra sample field breaks no reader).

## Parity

- CLI: no: model and settings only; the CLI doors are added by P-05, P-07 and P-08 of this item in the same release.
- MCP: no: model and settings only; the MCP doors are added by P-05 and P-06 of this item in the same release.
- Code mode: no: model and settings only; Code mode follows the MCP tools through P-05 and P-10.
